"""Run the viewer acceptance test against a disposable Linux daemon and repository."""

import argparse
import os
from pathlib import Path
import shutil
import socket
import subprocess
import tempfile
import time
from urllib.parse import urljoin

from playwright.sync_api import expect, sync_playwright


SOURCE = """package checkout

type Checkout struct{}

// Submit forwards the order.
func (c Checkout) Submit() {
    Charge()
}

func Charge() {}
func Refund() {}
func Recursive() { Recursive() }
func Ping() { Pong() }
func Pong() { Ping() }
"""


def write_fixture(root):
    root.mkdir()
    subprocess.run(["git", "init", "-q", str(root)], check=True)
    (root / "go.mod").write_text("module example.org/checkout\n\ngo 1.22\n")
    (root / "checkout.go").write_text(SOURCE)
    (root / "other.go").write_text(
        "package checkout\ntype Other struct{}\nfunc (o Other) Submit() { Refund() }\n"
    )
    (root / "many.go").write_text(
        "package checkout\nfunc Hub() {}\n" +
        "".join(f"func Worker{i:03}() {{ Hub() }}\n" for i in range(105))
    )


def exercise(page, base, root):
    page.goto(base + "/ui")
    cards = page.locator("#cards")
    detail = page.locator("#detail")

    def named(container, name):
        return container.get_by_role("link", name=name, exact=True)

    def search(term):
        page.locator("#query").fill(term)
        page.locator("#query").press("Enter")

    def edge(source, target):
        return page.locator(f'#lines path[data-from="{source}"][data-to="{target}"]')

    def selected():
        return cards.locator(".selected").get_attribute("data-id")

    named(page, "Next page").click(timeout=120000)
    second_page = page.url
    selection = cards.locator("article a").first
    selection.focus()
    selection.press("Enter")
    expect(detail.locator("h2")).to_be_visible()
    page.go_back()
    expect(page).to_have_url(second_page)
    expect(page.locator("#status")).to_contain_text("101")

    search("Submit")
    expect(cards.locator("article")).to_have_count(2)
    expect(cards).to_contain_text("other.go")
    expect(cards).to_contain_text("checkout.go")
    search("Checkout")
    named(cards, "Checkout").click()
    klass = selected()
    expect(page.locator("#status")).to_contain_text("No direct relationships")
    page.select_option("#view", "types")
    method_id = cards.locator("article").filter(has=named(page, "Submit")).get_attribute("data-id")
    expect(edge(klass, method_id)).to_have_count(1)
    page.select_option("#view", "calls")
    named(detail, "Submit").first.click()
    expect(detail.locator("pre")).to_have_text("Submit forwards the order.")
    source = detail.get_by_role("link", name="Source lines").get_attribute("href")
    response = page.request.get(urljoin(base, source))
    assert response.ok and response.text().strip() == "// Submit forwards the order."
    charge = named(cards, "Charge")
    charge_id = charge.locator("..").get_attribute("data-id")
    expect(edge(method_id, charge_id)).to_have_count(1)
    charge.click()
    expect(detail.locator("h2")).to_have_text("Charge")
    page.go_back()
    expect(detail.locator("h2")).to_have_text("Submit")
    bookmark = page.url

    search("Recursive")
    named(cards, "Recursive").click()
    expect(edge(selected(), selected())).to_have_count(1)
    expect(cards).to_contain_text("Calls itself")
    search("Ping")
    named(cards, "Ping").click()
    expect(named(cards, "Pong")).to_have_count(1)
    expect(page.locator("#lines g path")).to_have_count(2)
    page.set_viewport_size({"width": 390, "height": 844})
    incoming = named(cards, "Pong").bounding_box()
    focus = cards.locator(".selected").bounding_box()
    assert incoming["y"] < focus["y"]
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")

    search("Hub")
    named(cards, "Hub").click()
    expect(cards.locator("article")).to_have_count(100)
    named(page, "Next page").click()
    expect(cards.locator("article")).to_have_count(7)
    expect(cards.locator(".selected")).to_contain_text("Hub")
    named(page, "Previous page").click()
    expect(cards.locator("article")).to_have_count(100)

    page.goto(bookmark)
    expect(detail.locator("h2")).to_have_text("Submit")
    path = root / "checkout.go"
    updated = SOURCE.replace("forwards the order", "records the order")
    path.write_text(updated)
    expect(detail.locator("pre")).to_have_text("Submit records the order.", timeout=60000)
    path.write_text(updated.replace("    Charge()", "    Refund()"))
    expect(named(cards, "Refund")).to_be_visible(timeout=60000)
    expect(named(cards, "Charge")).to_have_count(0)
    path.write_text(updated[:updated.index("// Submit")] + updated[updated.index("func Charge"):])
    expect(page.locator("#status")).to_contain_text("no longer in the map", timeout=60000)
    named(page, "Back to directory").click()
    expect(page.locator("#query")).to_have_value("Checkout")
    expect(page.locator("#detail")).to_be_hidden()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path, help="Path to the freshly built Gortex CLI")
    args = parser.parse_args()
    binary = str(args.binary.resolve())
    with tempfile.TemporaryDirectory(prefix="map-viewer-") as tmp:
        root = Path(tmp) / "shop"
        write_fixture(root)
        env = dict(os.environ, GORTEX_EMBEDDINGS="0")
        for group in ["CONFIG_HOME", "CACHE_HOME", "DATA_HOME", "RUNTIME_DIR"]:
            path = Path(tmp) / group.lower()
            path.mkdir(mode=0o700)
            env["XDG_" + group] = str(path)
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            address = f"127.0.0.1:{sock.getsockname()[1]}"

        def cli(*args, check=True):
            return subprocess.run([binary, *args], cwd=root, env=env, check=check)

        cli("daemon", "start", "--detach", "--http-addr", address)
        try:
            for _ in range(5):
                result = cli("track", "--loading-wait", "1m", "--wait", str(root), check=False)
                if result.returncode != 75:
                    result.check_returncode()
                    break
                time.sleep(1)
            else:
                raise RuntimeError("Fixture daemon stayed busy")
            with sync_playwright() as pw:
                browser = pw.chromium.launch(executable_path=shutil.which("chromium"))
                exercise(browser.new_page(), "http://" + address + "/v1/maps", root)
                browser.close()
            print("Map viewer acceptance test passed.")
        finally:
            cli("daemon", "stop")


if __name__ == "__main__":
    main()
