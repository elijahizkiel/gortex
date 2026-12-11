package languages

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zzet/gortex/internal/graph"
	"github.com/zzet/gortex/internal/parser"
)

// Formats sharing delimiters use the same free-standing source fixture.
// Entries with no native comments exercise data containing a marker literal.
var commentFixtures = []struct{ languages, source string }{
	{"actionscript aiken al apex asciidoc ballerina bicep c c3 cairo carbon ceesafe cedar cel circom cpp csharp jasmin cuda cue d dart dataweave dbml devicetree dot effekt gdshader gleam go gomod gowork gritql groovy hack hare haxe hjson hocon ispc java javascript jsonnet jule kdl koka kotlin kusto mlir moonbit motoko move mql noir objc odin pkl pony prisma protobuf ql quint ralph rescript ron rust scala scss shader smithy solidity sourcepawn structurizr swift systemverilog tact templ thrift typescript typespec typst v vala wgsl wing wit yang zig ziggy", "// Original wording"},
	{"awk bash bitbake caddy capnp cmake coffeescript crystal desktop dockerfile dotenv earthfile editorconfig elixir elvish fish gdscript gherkin git_config gitattributes gitcommit gitignore gn gnuplot gpg graphql hcl hurl hyprlang janet jq julia just kcl kconfig makefile meson mojo nftables nickel nim ninja nix nushell perl po poe_filter powershell promql properties prql python r raku rbs rego requirements robot roc ruby scfg snakemake sparql ssh_config starlark sxhkdrc tcl textproto tmux toml turtle usd verse vrl yaml zeek", "# Original wording"},
	{"ada agda dhall eiffel elm gren haskell idris lua luau purescript sql surrealql vhdl", "-- Original wording"},
	{"assembly autohotkey beancount clojure commonlisp elisp fennel firrtl godot_project godot_resource ini ledger llvm pioasm racket scheme", "; Original wording"},
	{"astro dotnet dtd html markdown mybatis quarto spring superhtml svelte vue xaml", "<!-- Original wording -->"},
	{"fsharp mathematica ocaml ocamllex sml pascal", "(* Original wording *)"},
	{"css linkerscript sas", "/* Original wording */"},
	{"erlang matlab stata", "% Original wording"},
	{"jinja tera twig htmldjango", "{# Original wording #}"},
	{"ejs erb", "<%# Original wording %>"},
	{"abap vim", "\" Original wording"}, {"vbnet plantuml", "' Original wording"},
	{"mermaid", "%% Original wording"}, {"fortran", "! Original wording"}, {"blade", "{{-- Original wording --}}"},
	{"handlebars", "{{!-- Original wording --}}"}, {"helm", "{{/* Original wording */}}"}, {"razor", "@* Original wording *@"},
	{"cobol", "       *> Original wording"}, {"jcl", "//* Original wording"}, {"pug", "//- Original wording"},
	{"clarity", ";; Original wording"}, {"cooklang", "[- Original wording -]"}, {"haml", "-# Original wording"},
	{"slim", "/ Original wording"}, {"heex", "<%!-- Original wording --%>"}, {"liquid", "{% comment %}Original wording{% endcomment %}"},
	{"tlaplus", "\\* Original wording"}, {"pgn", "{Original wording}"}, {"qbe", "# Original wording"},
	{"batch", "REM Original wording"}, {"orgmode", "# Original wording"}, {"vento", "{{# Original wording #}}"},
	{"djot", "{% Original wording %}"}, {"norg", "%Original wording%"}, {"bibtex", "@comment{Original wording}"},
	{"ziggy_schema", "/// Original wording\nstruct Example {}"}, {"php", "<?php // Original wording"},
}

func TestMapCommentRegistry(t *testing.T) {
	r := parser.NewRegistry()
	RegisterAll(r)
	cases := map[string]string{}
	for _, group := range commentFixtures {
		for _, lang := range strings.Fields(group.languages) {
			cases[lang] = group.source
		}
	}
	data := map[string]string{"dfm": "object Form: TForm\nend", "gosum": "example.org/pkg v1.0.0 h1:test", "json": "{\"text\":\"// text\"}", "jupyter": "{\"cells\":[],\"nbformat\":4}", "liquid_json": "{\"sections\":{}}", "mcp_config": "{\"mcpServers\":{}}", "passwd": "user:x:1:1::/:/bin/sh", "pem": "-----BEGIN CERTIFICATE-----", "psv": "a|b", "soql": "SELECT Id FROM Account", "sosl": "FIND {word}", "strace": "close(1) = 0", "todotxt": "write a test", "tsv": "a\tb"}
	for _, lang := range r.SupportedLanguages() {
		t.Run(lang, func(t *testing.T) {
			e, _ := r.GetByLanguage(lang)
			if parser.AssetClassOf(e) != "" {
				switch lang {
				case "image", "pdf", "data", "pptx", "xlsx", "text":
				default:
					t.Fatal("new asset registration needs classification")
				}
				return
			}
			markup, expect := cases[lang]
			if !expect {
				var ok bool
				markup, ok = data[lang]
				if !ok {
					t.Fatal("new registration requires fixture")
				}
			}
			file := "sample"
			if ext := e.Extensions(); len(ext) > 0 {
				file += ext[0]
			}
			source := "\n" + markup + "\n"
			if lang == "ziggy_schema" {
				source = "root = Example\n" + markup + "\n"
			}
			res, err := parser.Extract(e, file, []byte(source), parser.ExtractionOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer res.ReleaseTree()
			for _, n := range res.Nodes {
				if n.Kind != graph.KindFile {
					continue
				}
				var got []parser.SourceComment
				if raw, ok := n.Meta[parser.CommentKey].(string); ok {
					if err := json.Unmarshal([]byte(raw), &got); err != nil {
						t.Fatal(err)
					}
				}
				if expect {
					if len(got) != 1 || got[0].Start != 2 || got[0].End != 2 || got[0].Text != "Original wording" {
						t.Fatalf("file comment = %+v", got)
					}
				} else if len(got) != 0 {
					t.Fatalf("unexpected comments %+v", got)
				}
				return
			}
			t.Fatal("no file")
		})
	}
}

func TestMapDeclarationOwnership(t *testing.T) {
	registry := parser.NewRegistry()
	RegisterAll(registry)
	cases := []struct {
		lang, path, source, owner string
		doc, inline               int
	}{
		{"go", "sample.go", "package sample\ntype Order struct{}\n// Submit sends payment.\nfunc (o Order) Submit(){\n _ = \"// fake\"\n // Keep receipt.\n}\nfunc (o Order) Cancel(){}", "Submit", 3, 6},
		{"python", "sample.py", "class Order:\n def submit(self):\n  \"\"\"Submit sends payment.\"\"\"\n  value = '# fake'\n  # Keep receipt.\n  return value\n def cancel(self): pass", "submit", 3, 5},
		{"java", "Order.java", "class Order {\n /** Submit sends payment. */\n void submit(){\n String value=\"// fake\";\n // Keep receipt.\n }\n void cancel(){}\n}", "submit", 2, 5},
		{"typescript", "order.ts", "class Order {\n /** Submit sends payment. */\n submit(){\n const value='// fake';\n // Keep receipt.\n }\n cancel(){}\n}", "submit", 2, 5},
		{"javascript", "order.js", "class Order {\n /** Submit sends payment. */\n submit(){\n const value='// fake';\n // Keep receipt.\n }\n cancel(){}\n}", "submit", 2, 5},
		{"csharp", "Order.cs", "class Order {\n /// Submit sends payment.\n void Submit(){\n string value=\"// fake\";\n // Keep receipt.\n }\n void Cancel(){}\n}", "Submit", 2, 5},
		{"rust", "order.rs", "struct Order;\nimpl Order {\n /// Submit sends payment.\n fn submit(&self){\n let value=\"// fake\";\n // Keep receipt.\n }\n fn cancel(&self){}\n}", "submit", 3, 6},
		{"cpp", "order.cpp", "class Order {\n /** Submit sends payment. */\n void submit(){\n const char* value=\"// fake\";\n // Keep receipt.\n }\n void cancel(){}\n};", "submit", 2, 5},
		{"kotlin", "Order.kt", "class Order {\n /** Submit sends payment. */\n fun submit(){\n val value=\"// fake\"\n // Keep receipt.\n }\n fun cancel(){}\n}", "submit", 2, 5},
		{"swift", "Order.swift", "class Order {\n /// Submit sends payment.\n func submit(){\n let value=\"// fake\"\n // Keep receipt.\n }\n func cancel(){}\n}", "submit", 2, 5},
		{"dart", "order.dart", "class Order {\n /// Submit sends payment.\n void submit(){\n var value='// fake';\n // Keep receipt.\n }\n void cancel(){}\n}", "submit", 2, 5},
		{"php", "Order.php", "<?php class Order {\n /** Submit sends payment. */\n function submit(){\n $value='// fake';\n // Keep receipt.\n }\n function cancel(){}\n}", "submit", 2, 5},
		{"ceesafe", "order.cee", "/// Submit sends payment.\nfn submit(){\n const value=\"// fake\";\n // Keep receipt.\n}\nfn cancel(){}", "submit", 1, 4},
		{"vue", "Order.vue", "<script setup>\n/** Submit sends payment. */\nfunction submit(){\n const value='// fake';\n // Keep receipt.\n}\nfunction cancel(){}\n</script>", "submit", 2, 5},
		{"svelte", "Order.svelte", "<script>\n/** Submit sends payment. */\nfunction submit(){\n const value='// fake';\n // Keep receipt.\n}\nfunction cancel(){}\n</script>", "submit", 2, 5},
		{"astro", "Order.astro", "---\n/** Submit sends payment. */\nfunction submit(){\n const value='// fake';\n // Keep receipt.\n}\nfunction cancel(){}\n---", "submit", 2, 5},
		{"razor", "Order.razor", "@code {\n /// Submit sends payment.\n void Submit(){\n string value=\"// fake\";\n // Keep receipt.\n }\n void Cancel(){}\n}", "Submit", 2, 5},
	}
	for _, c := range cases {
		t.Run(c.lang, func(t *testing.T) {
			e, _ := registry.GetByLanguage(c.lang)
			result, err := parser.Extract(e, c.path, []byte(c.source), parser.ExtractionOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer result.ReleaseTree()
			var found bool
			for _, n := range result.Nodes {
				raw, _ := n.Meta[parser.CommentKey].(string)
				if raw == "" {
					continue
				}
				if n.Name != c.owner {
					t.Fatalf("unexpected comments on %s: %s", n.ID, raw)
				}
				var comments []parser.SourceComment
				if err := json.Unmarshal([]byte(raw), &comments); err != nil {
					t.Fatal(err)
				}
				if len(comments) != 2 || comments[0] != (parser.SourceComment{Kind: "doc", Text: "Submit sends payment.", Start: c.doc, End: c.doc}) || comments[1] != (parser.SourceComment{Kind: "inline", Text: "Keep receipt.", Start: c.inline, End: c.inline}) {
					t.Fatalf("comments: %+v", comments)
				}
				found = true
			}
			if !found {
				t.Fatal("missing owner", c.owner)
			}
		})
	}
}
