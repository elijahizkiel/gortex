const el = id => document.getElementById(id);
const views = {calls: "Calls", types: "Types and methods", files: "Files and modules", imports: "Imports"};
const relations = {
  calls: ["Calls", "Called by"], member_of: ["Declares", "Belongs to"],
  defines: ["Defines", "Defined by"], contains: ["Contains", "Contained by"],
  implements: ["Implements", "Implemented by"], extends: ["Extends", "Extended by"],
  overrides: ["Overrides", "Overridden by"], composes: ["Composes", "Composed by"],
  imports: ["Imports", "Imported by"], re_exports: ["Re-exports", "Re-exported by"],
  depends_on_module: ["Depends on", "Dependency of"], package_workspace_member: ["Includes package", "Member of workspace"]
};
let manifest = [], generation = 0, drawn = [];
const params = () => new URLSearchParams(location.search);

function add(parent, tag, text) {
  const node = document.createElement(tag);
  node.textContent = text;
  parent.append(node);
  return node;
}

function navigate(p) {
  history.pushState(null, "", "?" + p);
  render();
}

function link(parent, text, p) {
  const a = add(parent, "a", text);
  a.href = "?" + p;
  a.onclick = event => {
    if (event.button || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    navigate(p);
  };
  return a;
}

function current() {
  const p = params();
  p.set("repo", el("repo").value);
  p.set("view", el("view").value);
  return p;
}

function cardLink(parent, name, id) {
  const p = current();
  if (!p.has("focus") && p.has("offset")) p.set("directoryOffset", p.get("offset"));
  p.delete("offset");
  p.set("focus", id);
  return link(parent, name, p);
}

function directory() {
  const p = current();
  p.delete("focus");
  p.delete("offset");
  if (p.has("directoryOffset")) p.set("offset", p.get("directoryOffset"));
  p.delete("directoryOffset");
  return p;
}

function relation(edge, outgoing) {
  return relations[edge.kind]?.[outgoing ? 0 : 1] ||
    (outgoing ? "Outgoing " : "Incoming ") + edge.kind.replaceAll("_", " ");
}

function card(parent, c, selected) {
  const node = add(parent, "article", "");
  node.dataset.id = c.id;
  if (selected) {
    node.className = "selected";
    add(node, "strong", c.name);
  } else {
    cardLink(node, c.name, c.id);
  }
  add(node, "small", [c.kind, c.path].filter(Boolean).join(" · "));
  return node;
}

function draw() {
  const svg = el("lines"), layer = svg.querySelector("g");
  layer.replaceChildren();
  if (!drawn.length) return;
  const box = svg.getBoundingClientRect();
  const rects = new Map(Array.from(el("cards").querySelectorAll("article"), node => [node.dataset.id, node.getBoundingClientRect()]));
  const narrow = matchMedia("(max-width:760px)").matches;
  for (const edge of drawn) {
    const a = rects.get(edge.from), b = rects.get(edge.to);
    const y1 = a.top + a.height / 2 - box.top, y2 = b.top + b.height / 2 - box.top;
    let d;
    if (edge.from === edge.to) {
      const x = a.right - box.left;
      d = 'M '+x+' '+(y1-9)+' c 27 -15 27 32 0 18';
    } else if (narrow) {
      const x = a.left - box.left, rail = x - (y2 > y1 ? 10 : 20);
      d = 'M '+x+' '+y1+' H '+rail+' V '+y2+' H '+(b.left-box.left);
    } else {
      const right = a.left < b.left;
      const x1 = (right ? a.right : a.left) - box.left, x2 = (right ? b.left : b.right) - box.left;
      const shift = right ? -4 : 4;
      d = 'M '+x1+' '+(y1+shift)+' L '+x2+' '+(y2+shift);
    }
    const path = document.createElementNS(svg.namespaceURI, "path");
    for (const [key,value] of Object.entries({d, fill:"none", stroke:"#14786d", "marker-end":"url(#arrow)"})) path.setAttribute(key,value);
    path.dataset.from = edge.from;
    path.dataset.to = edge.to;
    layer.append(path);
  }
}

function diagram(page, focus) {
  const cards = el("cards");
  cards.className = "diagram";
  function group(title) {
    const section = add(cards, "section", "");
    section.className = "group";
    add(section, "h2", title);
    return section;
  }
  const incoming = group("Incoming"), center = group("Selected component"), outgoing = group("Outgoing");
  const selected = card(center, focus, true);
  const byNeighbor = new Map();
  drawn = page.edges.filter(e => e.from === focus.id || e.to === focus.id);
  for (const edge of drawn) {
    if (edge.from === edge.to) {
      add(selected, "small", relation(edge,true) + " itself");
      continue;
    }
    const id = edge.from === focus.id ? edge.to : edge.from;
    if (!byNeighbor.has(id)) byNeighbor.set(id, []);
    byNeighbor.get(id).push(edge);
  }
  for (const c of page.cards) {
    const edges = byNeighbor.get(c.id);
    if (!edges) continue;
    const node = card(edges.some(e => e.to === focus.id) ? incoming : outgoing, c, false);
    for (const edge of edges) add(node, "small", relation(edge, edge.from === c.id) + " " + focus.name);
  }
  draw();
}

function details(bundle, page, focus) {
  const panel = el("detail");
  panel.hidden = false;
  add(panel, "h2", focus.name);
  if (!focus.comments?.length) add(panel,"p",focus.indexed ? "No source comments" : "Comments not indexed yet");
  for (const c of focus.comments || []) {
    add(panel,"pre",c.text);
    add(panel,"a","Source lines "+c.start+"–"+c.end).href = "/v1/maps/source?" +
      new URLSearchParams({repo:bundle.repo,revision:bundle.revision,id:focus.id,start:c.start,end:c.end});
  }
  if (page.members?.length) add(panel,"h3","Methods");
  for (const member of page.members || []) {
    cardLink(add(panel,"p",""), member.card.name, member.card.id);
    for (const edge of member.calls || []) related(panel, page, member.card.id, edge);
  }
  if (page.links?.length) add(panel,"h3","Related cards");
  for (const edge of page.links || []) related(panel, page, focus.id, edge);
}

function related(panel, page, id, edge) {
  const outgoing = edge.from === id, target = outgoing ? edge.to : edge.from;
  cardLink(add(panel,"div",relation(edge,outgoing)+" "), page.names[target] || target, target);
}

async function loadManifest() {
  const r = await fetch("/v1/maps",{cache:"no-store"});
  if (!r.ok) throw Error("Cannot load map list");
  return r.json();
}

async function render(retry = true, preserveInput = false) {
  const ticket = ++generation, p = params();
  const repo = p.get("repo") || manifest[0]?.repo, view = p.get("view") || "calls";
  const focus = p.get("focus") || "", offset = Number(p.get("offset")) || 0;
  el("repo").replaceChildren(...manifest.map(b => new Option(b.repo,b.repo)));
  el("repo").value = repo || "";
  el("view").replaceChildren(...Object.entries(views).map(([k,v]) => new Option(v,k)));
  el("view").value = view;
  if (!preserveInput) el("query").value = p.get("q") || "";
  for (const id of ["return","pages","detail","cards"]) el(id).replaceChildren();
  el("cards").className = "";
  el("detail").hidden = true;
  drawn = [];
  draw();
  if (focus) link(el("return"), "Back to directory", directory());
  const b = manifest.find(row => row.repo === repo);
  if (!b || !views[view]) {
    el("status").textContent = b ? "Choose a relationship map." : "Waiting for indexed repository maps.";
    return;
  }
  try {
    const request = new URLSearchParams({repo,view,q:p.get("q") || "",focus,offset,revision:b.revision});
    const r = await fetch("/v1/maps/view?" + request);
    if (ticket !== generation) return;
    if (r.status === 409 && retry) {
      const latest = await loadManifest();
      if (ticket === generation) { manifest = latest; await render(false,preserveInput); }
      return;
    }
    if (r.status === 404 && focus) {
      el("status").textContent = "This component is no longer in the map.";
      return;
    }
    if (!r.ok) throw Error(await r.text());
    const page = await r.json();
    if (ticket !== generation) return;
    if (focus) {
      const selected = page.cards.find(c => c.id === focus);
      diagram(page,selected);
      details(b,page,selected);
      el("status").textContent = drawn.length ? drawn.length + " direct relationships on this page" : "No direct relationships on this page.";
    } else {
      for (const c of page.cards) card(el("cards"),c,false);
      el("status").textContent = page.cards.length ? "Components "+(offset+1)+"–"+(offset+page.cards.length) : "No matching components.";
    }
    const pageSize = focus ? 99 : 100;
    function pageLink(label, index) {
      const dest = current();
      if (index) dest.set("offset", index); else dest.delete("offset");
      link(el("pages"), label, dest);
    }
    if (offset > 0) pageLink("Previous page", Math.max(0,offset-pageSize));
    if (page.next) pageLink("Next page",page.next);
  } catch (err) {
    if (ticket === generation) el("status").textContent = err.message;
  }
}

function change(keepFocus) {
  const p = current();
  p.delete("offset");
  p.delete("directoryOffset");
  if (!keepFocus) p.delete("focus");
  if (el("query").value) p.set("q",el("query").value); else p.delete("q");
  navigate(p);
}
el("repo").onchange = () => change(false);
el("view").onchange = () => change(true);
el("controls").onsubmit = event => {event.preventDefault(); change(false);};
window.onpopstate = () => render();
new ResizeObserver(draw).observe(el("cards"));
async function poll() {
  try {
    const latest = await loadManifest();
    if (!generation || JSON.stringify(latest) !== JSON.stringify(manifest)) {
      manifest = latest;
      await render(true,generation > 0);
    }
  } catch (err) { el("status").textContent = err.message; }
  finally { setTimeout(poll,3000); }
}
poll();
