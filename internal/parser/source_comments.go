package parser

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"

	"github.com/zzet/gortex/internal/graph"
	sitter "github.com/zzet/gortex/internal/parser/tsitter"
)

const CommentKey = "source_comments_v1"
const CommentDigestKey = "source_comment_digest_v1"

type SourceComment struct {
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}
type locatedComment struct {
	SourceComment
	declaration int
	docSyntax   bool
}

func indexSourceComments(e Extractor, src []byte, r *ExtractionResult) {
	if r.treeCommentSource != nil && len(src) == len(r.treeCommentSource) && (len(src) == 0 || &src[0] == &r.treeCommentSource[0]) {
		attachLocated(r, src, r.treeComments)
		r.treeComments = nil
		r.treeCommentSource = nil
		return
	}
	if tree := r.Tree.Tree(); tree != nil {
		attachLocated(r, src, treeComments(r, tree.RootNode(), src))
		return
	}
	if grammar, ok := e.(interface{ CommentGrammar() *sitter.Language }); ok && grammar.CommentGrammar() != nil {
		if tree, err := ParseFile(src, grammar.CommentGrammar()); err == nil {
			defer tree.Close()
			attachLocated(r, src, treeComments(r, tree.RootNode(), src))
			return
		}
	}
	attachLocated(r, src, scanCommentLines(e.Language(), src))
}

// CaptureTreeComments preserves source ranges until the outer extractor has
// finished adding or rebasing its declarations.
func CaptureTreeComments(r *ExtractionResult, root *sitter.Node, src []byte) {
	r.treeComments = treeComments(r, root, src)
	r.treeCommentSource = src
}
func treeComments(r *ExtractionResult, root *sitter.Node, src []byte) []locatedComment {
	var comments []locatedComment
	var walk func(*sitter.Node)
	walk = func(n *sitter.Node) {
		kind := n.Type()
		token := strings.ToLower(kind)
		// Markdown exposes HTML blocks as opaque leaves; only a complete
		// HTML comment in such a block can supply an explanation.
		htmlBlock := kind == "html_block" && strings.HasPrefix(strings.TrimSpace(n.Content(src)), "<!--") && strings.HasSuffix(strings.TrimSpace(n.Content(src)), "-->")
		if htmlBlock || token == "comment" || token == "linecomment" || token == "blockcomment" || token == "doccomment" || strings.HasSuffix(token, "_comment") || strings.HasPrefix(token, "comment_") {
			raw := n.Content(src)
			if strings.EqualFold(raw, "@comment") && len(r.Nodes) > 0 && r.Nodes[0].Language == "bibtex" {
				if next := n.NextNamedSibling(); next != nil && next.Type() == "junk" && next.StartByte() == n.EndByte() {
					raw = string(src[n.StartByte():next.EndByte()])
				}
			}
			if len(r.Nodes) > 0 && r.Nodes[0].Language == "vento" {
				raw = strings.TrimSuffix(raw, "#")
			}
			trimmed := strings.TrimSpace(raw)
			start := int(n.StartPoint().Row) + 1 + strings.Count(raw[:len(raw)-len(strings.TrimLeft(raw, " \r\n\t"))], "\n")
			if trimmed != "" {
				comments = append(comments, makeComment(trimmed, start))
			}
			return
		}
		if (kind == "function_definition" || kind == "class_definition") && len(r.Nodes) > 0 && r.Nodes[0].Language == "python" {
			if c, ok := pythonComment(n, src); ok {
				comments = append(comments, c)
			}
		}
		for child := range n.NamedChildren() {
			walk(child)
		}
	}
	walk(root)
	return comments
}
func pythonComment(n *sitter.Node, src []byte) (locatedComment, bool) {
	body := n.ChildByFieldName("body")
	if body == nil {
		return locatedComment{}, false
	}
	for stmt := range body.NamedChildren() {
		if stmt.Type() == "comment" {
			continue
		}
		if stmt.Type() != "expression_statement" || stmt.NamedChildCount() != 1 {
			break
		}
		lit := stmt.NamedChild(0)
		if lit.Type() != "string" {
			break
		}
		raw := lit.Content(src)
		for _, q := range []string{strings.Repeat("\"", 3), strings.Repeat("'", 3), "\"", "'"} {
			if len(raw) >= 2*len(q) && strings.HasPrefix(raw, q) && strings.HasSuffix(raw, q) {
				return locatedComment{SourceComment: SourceComment{Kind: "doc", Text: strings.TrimSpace(raw[len(q) : len(raw)-len(q)]), Start: int(lit.StartPoint().Row) + 1, End: int(lit.EndPoint().Row) + 1}, declaration: int(n.StartPoint().Row) + 1}, true
			}
		}
		break
	}
	return locatedComment{}, false
}

// ShiftSourceComments follows a delegated symbol from a virtual source slice
// into its host file. The host file owns the digest used for verification.
func ShiftSourceComments(n *graph.Node, offset int) {
	raw, ok := n.Meta[CommentKey].(string)
	if !ok || offset == 0 {
		return
	}
	var list []SourceComment
	if json.Unmarshal([]byte(raw), &list) != nil {
		delete(n.Meta, CommentKey)
		return
	}
	for i := range list {
		list[i].Start += offset
		list[i].End += offset
	}
	data, _ := json.Marshal(list)
	n.Meta[CommentKey] = string(data)
}
func makeComment(raw string, start int) locatedComment {
	c := locatedComment{SourceComment: SourceComment{Kind: "inline", Start: start, End: start + strings.Count(raw, "\n")}}
	c.docSyntax = strings.HasPrefix(raw, "///") || strings.HasPrefix(raw, "/**") || strings.HasPrefix(raw, "-- |")
	for _, p := range [][2]string{{"@comment{", "}"}, {"<%!--", "--%>"}, {"{{#", "#}}"}, {"[-", "-]"}, {"<!--", "-->"}, {"/*", "*/"}, {"(*", "*)"}, {"{-", "-}"}, {"{{!--", "--}}"}, {"{{!", "}}"}, {"{{--", "--}}"}, {"<%#", "%>"}, {"{#", "#}"}, {"@*", "*@"}, {"<#", "#>"}, {"{{/*", "*/}}"}, {"--[[", "]]"}, {"{% comment %}", "{% endcomment %}"}, {"{%", "%}"}, {"{", "}"}, {"%", "%"}} {
		if strings.HasPrefix(raw, p[0]) && strings.HasSuffix(raw, p[1]) {
			raw = strings.TrimSuffix(strings.TrimPrefix(raw, p[0]), p[1])
			lines := strings.Split(raw, "\n")
			for i, line := range lines {
				if rest, ok := strings.CutPrefix(strings.TrimLeft(line, " \t"), "*"); ok && p[0] == "/*" {
					lines[i] = strings.TrimPrefix(rest, " ")
				}
			}
			c.Text = strings.TrimSpace(strings.Join(lines, "\n"))
			return c
		}
	}
	for _, p := range []string{"-#", "\\*", "REM ", "///", "//!", "//-", "//*", "//", "/ ", "-- |", "--", "*>", ";;", ";", "%%", "%", "##", "#", "!", "'", "\""} {
		if strings.HasPrefix(raw, p) {
			raw = strings.TrimPrefix(raw, p)
			break
		}
	}
	c.Text = strings.TrimSpace(raw)
	return c
}
func attachLocated(r *ExtractionResult, src []byte, comments []locatedComment) {
	var file *graph.Node
	starts := map[int][]*graph.Node{}
	var functions []*graph.Node
	for _, n := range r.Nodes {
		if n.Kind == graph.KindFile {
			if file == nil {
				file = n
			}
			continue
		}
		starts[n.StartLine] = append(starts[n.StartLine], n)
		if n.Kind == graph.KindMethod || n.Kind == graph.KindFunction {
			functions = append(functions, n)
		}
	}
	if file == nil {
		return
	}
	if file.Meta == nil {
		file.Meta = map[string]any{}
	}
	digest := sha256.Sum256(src)
	file.Meta[CommentDigestKey] = hex.EncodeToString(digest[:])
	sort.SliceStable(comments, func(i, j int) bool { return comments[i].Start < comments[j].Start })
	owners := map[*graph.Node][]SourceComment{}
	for i, c := range comments {
		if c.Text == "" {
			continue
		}
		owner := file
		for _, n := range functions {
			if n.StartLine <= c.Start && n.EndLine >= c.End && (owner == file || n.EndLine-n.StartLine < owner.EndLine-owner.StartLine) {
				owner = n
			}
		}
		line := c.declaration
		if line == 0 {
			line = c.End + 1
			for j := i + 1; j < len(comments) && comments[j].Start == line; j++ {
				line = comments[j].End + 1
			}
		}
		for _, n := range starts[line] {
			doc, _ := n.Meta["doc"].(string)
			if c.declaration != 0 || c.docSyntax || doc != "" && strings.Contains(doc, c.Text) {
				owner = n
				c.Kind = "doc"
				break
			}
		}
		owners[owner] = append(owners[owner], c.SourceComment)
	}
	for n, list := range owners {
		if n.Meta == nil {
			n.Meta = map[string]any{}
		}
		b, _ := json.Marshal(list)
		n.Meta[CommentKey] = string(b)
	}
}
