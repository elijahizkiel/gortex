// Package codemap projects one repository's indexed relationships into immutable views.
package codemap

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"github.com/zzet/gortex/internal/graph"
	"github.com/zzet/gortex/internal/parser"
)

type Card struct {
	ID       string                 `json:"id"`
	Name     string                 `json:"name"`
	Kind     graph.NodeKind         `json:"kind"`
	Path     string                 `json:"path,omitempty"`
	Language string                 `json:"language,omitempty"`
	Comments []parser.SourceComment `json:"comments,omitempty"`
	Indexed  bool                   `json:"indexed"`
}
type Link struct {
	From  string         `json:"from"`
	To    string         `json:"to"`
	Kind  graph.EdgeKind `json:"kind"`
	Sites []int          `json:"sites,omitempty"`
	View  string         `json:"view,omitempty"`
}
type View struct {
	ID    string `json:"id"`
	Cards int    `json:"cards"`
	Edges int    `json:"edges"`
}
type Manifest struct {
	Repo     string `json:"repo"`
	Revision string `json:"revision"`
	Views    []View `json:"views"`
}
type Bundle struct {
	Manifest
	Cards     map[string]*Card
	Digests   map[string]string
	adjacency map[string][]*Link
	ordered   map[string][]string
}

var views = []string{"calls", "types", "files", "imports"}

func viewOf(e *graph.Edge, c *Card) string {
	switch e.Kind {
	case graph.EdgeCalls:
		return "calls"
	case graph.EdgeMemberOf:
		if c != nil && (c.Kind == graph.KindPackage || c.Kind == graph.KindModule || c.Kind == graph.KindFile) {
			return "files"
		}
		if c != nil && (c.Kind == graph.KindType || c.Kind == graph.KindInterface) {
			return "types"
		}
		return ""
	case graph.EdgeOverrides, graph.EdgeComposes, graph.EdgeExtends, graph.EdgeImplements:
		return "types"
	case graph.EdgeDefines, graph.EdgeContains, graph.EdgePackageWorkspaceMember:
		return "files"
	case graph.EdgeImports, graph.EdgeReExports, graph.EdgeDependsOnModule:
		return "imports"
	}
	return ""
}

type snapshotReader interface {
	VisitRelationshipMap(context.Context, string, func(*graph.Node), func(*graph.Edge)) error
}

func Build(ctx context.Context, s graph.Store, repo, revision string) (*Bundle, error) {
	b := &Bundle{Manifest: Manifest{Repo: repo, Revision: revision}, Cards: map[string]*Card{}, Digests: map[string]string{}, adjacency: map[string][]*Link{}, ordered: map[string][]string{}}
	addNode := func(n *graph.Node) {
		c := &Card{ID: n.ID, Name: n.Name, Kind: n.Kind, Path: n.FilePath, Language: n.Language}
		if digest, ok := n.Meta[parser.CommentDigestKey].(string); ok && n.Kind == graph.KindFile {
			b.Digests[n.FilePath] = digest
		}
		if raw, ok := n.Meta[parser.CommentKey].(string); ok {
			_ = json.Unmarshal([]byte(raw), &c.Comments)
		}
		b.Cards[n.ID] = c
	}
	type key struct {
		from, to string
		kind     graph.EdgeKind
	}
	unique := map[key]*Link{}
	sets := map[string]map[string]bool{}
	counts := map[string]int{}
	for _, v := range views {
		sets[v] = map[string]bool{}
	}
	addEdge := func(e *graph.Edge) {
		from, to := e.From, e.To
		for _, id := range []string{from, to} {
			if b.Cards[id] == nil {
				b.Cards[id] = &Card{ID: id, Name: id, Kind: "external"}
			}
		}
		view := viewOf(e, b.Cards[to])
		if e.Kind == graph.EdgeMemberOf {
			from, to = to, from
		}
		k := key{from, to, e.Kind}
		l := unique[k]
		if l == nil {
			l = &Link{From: from, To: to, Kind: e.Kind, View: view}
			unique[k] = l
			b.adjacency[from] = append(b.adjacency[from], l)
			if from != to {
				b.adjacency[to] = append(b.adjacency[to], l)
			}
			if view != "" {
				sets[view][from] = true
				sets[view][to] = true
				counts[view]++
			}
		}
		if e.Kind == graph.EdgeCalls && e.Line > 0 {
			l.Sites = append(l.Sites, e.Line)
		}
	}
	if reader, ok := s.(snapshotReader); ok {
		if err := reader.VisitRelationshipMap(ctx, repo, addNode, addEdge); err != nil {
			return nil, err
		}
	} else {
		for _, n := range s.GetRepoNodes(repo) {
			addNode(n)
		}
		for _, e := range s.GetRepoEdges(repo) {
			addEdge(e)
		}
	}
	for _, c := range b.Cards {
		c.Indexed = b.Digests[c.Path] != ""
	}
	for _, l := range unique {
		if len(l.Sites) > 1 {
			slices.Sort(l.Sites)
			l.Sites = slices.Compact(l.Sites)
		}
		if l.Kind == graph.EdgeMemberOf && sets["calls"][l.To] && b.Cards[l.To].Kind == graph.KindMethod {
			sets["calls"][l.From] = true
		}
	}
	for _, v := range views {
		for id := range sets[v] {
			b.ordered[v] = append(b.ordered[v], id)
		}
		sort.Strings(b.ordered[v])
		b.Views = append(b.Views, View{v, len(sets[v]), counts[v]})
	}
	return b, nil
}

type Member struct {
	Card  *Card   `json:"card"`
	Calls []*Link `json:"calls"`
}
type Page struct {
	Cards   []*Card           `json:"cards"`
	Edges   []*Link           `json:"edges"`
	Links   []*Link           `json:"links"`
	Members []Member          `json:"members"`
	Names   map[string]string `json:"names"`
	Next    int               `json:"next"`
}

func (b *Bundle) Page(view, q, focus string, offset int) Page {
	p := Page{Cards: []*Card{}, Edges: []*Link{}, Names: map[string]string{}}
	shown := map[string]bool{}
	ids := b.ordered[view]
	if focus != "" {
		ids = []string{}
		if b.Cards[focus] != nil {
			p.Cards = append(p.Cards, b.Cards[focus])
			shown[focus] = true
		}
		seen := map[string]bool{focus: true}
		for _, l := range b.adjacency[focus] {
			p.Links = append(p.Links, l)
			other := l.To
			if other == focus {
				other = l.From
			}
			p.Names[other] = b.Cards[other].Name
			if l.View == view && !seen[other] {
				ids = append(ids, other)
				seen[other] = true
			}
			if l.From == focus && l.Kind == graph.EdgeMemberOf && b.Cards[l.To].Kind == graph.KindMethod {
				m := Member{Card: b.Cards[l.To]}
				for _, call := range b.adjacency[l.To] {
					if call.View == "calls" {
						m.Calls = append(m.Calls, call)
						p.Names[call.To] = b.Cards[call.To].Name
						p.Names[call.From] = b.Cards[call.From].Name
					}
				}
				p.Members = append(p.Members, m)
			}
		}
		sort.Strings(ids)
		q = ""
	}
	matches := 0
	q = strings.ToLower(q)
	for _, id := range ids {
		c := b.Cards[id]
		if !strings.Contains(strings.ToLower(c.Name), q) {
			continue
		}
		matches++
		if matches <= offset {
			continue
		}
		if len(p.Cards) == 100 {
			p.Next = matches - 1
			break
		}
		p.Cards = append(p.Cards, c)
		shown[id] = true
	}
	for _, c := range p.Cards {
		for _, l := range b.adjacency[c.ID] {
			if l.View == view && l.From == c.ID && shown[l.To] {
				p.Edges = append(p.Edges, l)
			}
		}
	}
	return p
}
