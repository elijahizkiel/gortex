package parser

import "strings"

// Lexical fallback for extractors with no syntax tree. Ignore quoted data
// before recognizing a marker, including multiline and escaped strings.
func scanCommentLines(lang string, src []byte) []locatedComment {
	var line, open, close string
	switch lang {
	case "astro", "svelte", "vue", "xaml", "spring", "mybatis", "dotnet", "quarto":
		open, close = "<!--", "-->"
	case "liquid":
		open, close = "{% comment %}", "{% endcomment %}"
	case "blade":
		open, close = "{{--", "--}}"
	case "jinja", "twig":
		open, close = "{#", "#}"
	case "ejs", "erb":
		open, close = "<%#", "%>"
	case "razor":
		open, close = "@*", "*@"
	case "helm":
		open, close = "{{/*", "*/}}"
	case "handlebars":
		open, close = "{{!", "}}"
	case "ceesafe", "cairo", "noir", "move", "tact", "odin", "apex", "al", "shader", "solidity", "zig", "groovy", "d", "v", "hare", "carbon", "actionscript", "rescript", "gleam", "vala", "objc", "ballerina":
		line, open, close = "//", "/*", "*/"
	case "elisp", "racket", "clojure", "assembly", "autohotkey", "godot_project", "godot_resource":
		line = ";"
	case "crystal", "nim", "perl", "raku", "makefile", "cmake", "powershell", "nix", "gdscript", "tcl", "coffeescript", "mojo", "verse":
		line = "#"
	case "ada", "haskell":
		line = "--"
	case "fsharp", "mathematica":
		open, close = "(*", "*)"
	case "stata", "matlab", "erlang":
		line = "%"
	case "fortran":
		line = "!"
	case "batch": // REM is recognized only in command position below.
	case "cobol":
		line = "*>"
	case "jcl":
		line = "//*"
	case "vim", "abap":
		line = "\""
	case "vbnet":
		line = "'"
	case "sas":
		open, close = "/*", "*/"
	case "pug":
		line = "//"
	default:
		return nil
	}
	s := string(src)
	var out []locatedComment
	row := 1
	for i := 0; i < len(s); {
		n := i + 1
		if lang == "batch" && (i == 0 || s[i-1] == '\n') {
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				end = len(s) - i
			}
			raw := strings.TrimLeft(s[i:i+end], " \t@")
			if len(raw) > 3 && strings.EqualFold(raw[:3], "rem") && (raw[3] == ' ' || raw[3] == '\t') {
				out = append(out, makeComment("REM "+strings.TrimSpace(raw[3:]), row))
				i += end
				continue
			}
		}
		switch {
		case open != "" && strings.HasPrefix(s[i:], open):
			end := strings.Index(s[i+len(open):], close)
			if end < 0 {
				return out
			}
			n = i + len(open) + end + len(close)
			out = append(out, makeComment(s[i:n], row))
		case line != "" && strings.HasPrefix(s[i:], line):
			n = strings.IndexByte(s[i:], '\n')
			if n < 0 {
				n = len(s)
			} else {
				n += i
			}
			out = append(out, makeComment(s[i:n], row))
		case s[i] == '"' || s[i] == '\'' || s[i] == '`':
			quote := string(s[i])
			if strings.HasPrefix(s[i:], strings.Repeat(quote, 3)) {
				quote = strings.Repeat(quote, 3)
			}
			n = i + len(quote)
			for n < len(s) {
				if strings.HasPrefix(s[n:], quote) {
					n += len(quote)
					break
				}
				if s[n] == '\\' && n+1 < len(s) {
					n++
				}
				n++
			}
		}
		row += strings.Count(s[i:n], "\n")
		i = n
	}
	return out
}
