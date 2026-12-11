package server

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zzet/gortex/internal/codemap"
	"github.com/zzet/gortex/internal/graph"
	"github.com/zzet/gortex/internal/parser"
	"go.uber.org/zap"
)

func TestSourceMapPublicationAndSource(t *testing.T) {
	root := t.TempDir()
	const src = "package payment\n// Submit the order.\n"
	path := filepath.Join(root, "payment.go")
	require.NoError(t, os.WriteFile(path, []byte(src), 0600))
	g := graph.New()
	const file = "shop/payment.go"
	for _, n := range []*graph.Node{
		{ID: file, Name: "payment.go", Kind: graph.KindFile, Meta: map[string]any{parser.CommentDigestKey: fmt.Sprintf("%x", sha256.Sum256([]byte(src)))}},
		{ID: "type", Name: "Checkout", Kind: graph.KindType},
		{ID: "member", Name: "Submit", Kind: graph.KindMethod, Meta: map[string]any{parser.CommentKey: `[{"kind":"doc","text":"Submit the order.","start":2,"end":2}]`}},
		{ID: "callee", Name: "Charge", Kind: graph.KindFunction},
	} {
		n.RepoPrefix = "shop"
		n.FilePath = file
		g.AddNode(n)
	}
	for _, e := range []*graph.Edge{
		{From: "member", To: "type", Kind: graph.EdgeMemberOf},
		{From: "member", To: "callee", Kind: graph.EdgeCalls, Line: 5},
		{From: "member", To: "callee", Kind: graph.EdgeCalls, Line: 8},
		{From: file, To: "type", Kind: graph.EdgeDefines},
		{From: file, To: "external", Kind: graph.EdgeImports},
	} {
		g.AddEdge(e)
	}
	b, err := codemap.Build(context.Background(), g, "shop", "v1")
	require.NoError(t, err)
	require.Len(t, b.Views, 4)
	page := b.Page("calls", "", "type", 0)
	require.Empty(t, page.Edges)
	require.Len(t, page.Members, 1)
	require.Len(t, page.Members[0].Calls, 1)
	call := page.Members[0].Calls[0]
	require.Equal(t, "callee", call.To)
	require.Equal(t, []int{5, 8}, call.Sites)
	require.Equal(t, "type", b.Page("types", "", "type", 0).Edges[0].From)
	h := NewHandler(nil, g, "test", zap.NewNop())
	h.maps.published = map[string]mapPublication{"shop": {bundle: b, root: root}}
	request := func(route string, q url.Values) (int, string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", route+"?"+q.Encode(), nil))
		return w.Code, w.Body.String()
	}
	q := url.Values{"repo": {"shop"}, "revision": {"v1"}, "id": {"member"}, "start": {"2"}, "end": {"2"}}
	status, body := request("/v1/maps/source", q)
	require.Equal(t, 200, status)
	require.Equal(t, "// Submit the order.", body)
	q.Set("end", "3")
	status, _ = request("/v1/maps/source", q)
	require.Equal(t, 404, status)
	q.Set("end", "2")
	require.NoError(t, os.WriteFile(path, []byte("// newer content"), 0600))
	status, _ = request("/v1/maps/source", q)
	require.Equal(t, 409, status)
	q.Set("view", "calls")
	q.Set("focus", "deleted")
	status, _ = request("/v1/maps/view", q)
	require.Equal(t, 404, status)
	q.Set("revision", "old")
	status, _ = request("/v1/maps/view", q)
	require.Equal(t, 409, status)
}
