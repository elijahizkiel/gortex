package server

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zzet/gortex/internal/codemap"
	"github.com/zzet/gortex/internal/graphview"
	"github.com/zzet/gortex/internal/indexer"
	"go.uber.org/zap"
)

//go:embed mapui/*
var mapFiles embed.FS

type mapRepositories interface {
	RepoPrefixes() []string
	RepositoryReindexState() (uint64, []string)
	RepoRoot(string) (string, bool)
}
type mapPublication struct {
	bundle   *codemap.Bundle
	root     string
	revision uint64
	source   graphview.RawRepositorySourceWitness
}
type sourceMaps struct {
	mu        sync.RWMutex
	published map[string]mapPublication
}

func (h *Handler) RunSourceMaps(ctx context.Context, repos mapRepositories, ready func() bool) {
	revisions, ok := h.graph.(interface{ MutationRevision() uint64 })
	if !ok {
		return
	}
	epoch := time.Now().UnixNano()
	dirty := map[string]bool{}
	var events <-chan indexer.GraphChangeEvent
	if h.eventHub != nil {
		id, ch := h.eventHub.Subscribe()
		defer h.eventHub.Unsubscribe(id)
		events = ch
	}
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-events:
			if !ok {
				events = nil
			} else {
				dirty[event.RepoPrefix] = true
			}
			continue
		case <-ticker.C:
		}
		if !ready() {
			continue
		}
		prefixes := repos.RepoPrefixes()
		h.maps.mu.Lock()
		for repo := range h.maps.published {
			if !slices.Contains(prefixes, repo) {
				delete(h.maps.published, repo)
			}
		}
		h.maps.mu.Unlock()
		_, busy := repos.RepositoryReindexState()
		for _, repo := range prefixes {
			if ctx.Err() != nil {
				return
			}
			if slices.Contains(busy, repo) {
				continue
			}
			if h.refreshSourceMap(ctx, repos, repo, revisions.MutationRevision, epoch, dirty[repo] || dirty[""]) {
				delete(dirty, repo)
			}
		}
		delete(dirty, "")
	}
}

func (h *Handler) refreshSourceMap(ctx context.Context, repos mapRepositories, repo string, revision func() uint64, epoch int64, force bool) bool {
	root, ok := repos.RepoRoot(repo)
	if !ok {
		return false
	}
	var pin *graphview.BasePin
	if h.baseLeases != nil {
		pin = h.baseLeases.AcquireBaseCorpus(repo)
		defer pin.Release()
	}
	source, scoped := pin.AcceptedSource()
	// On restart a persisted base can precede the process-local source
	// receipt. Its SQLite transaction and graph revision still identify a
	// coherent read. Use the receipt once the indexer has accepted one.
	rev := revision()
	h.maps.mu.RLock()
	old := h.maps.published[repo]
	h.maps.mu.RUnlock()
	if !force && old.root == root && old.bundle != nil && ((scoped && old.source == source) || (!scoped && old.revision == rev)) {
		return true
	}
	started := time.Now()
	b, err := codemap.Build(ctx, h.graph, repo, fmt.Sprintf("%x-%x-%x", epoch, rev, started.UnixNano()))
	if err != nil {
		if ctx.Err() == nil {
			h.logger.Warn("relationship map build failed", zap.String("repo", repo), zap.Error(err))
		}
		return false
	}
	if (scoped && pin.ValidateAcceptedCurrent() != nil) || (!scoped && rev != revision()) {
		return false
	}
	if latest, ok := repos.RepoRoot(repo); !ok || latest != root {
		return false
	}
	h.maps.mu.Lock()
	if h.maps.published == nil {
		h.maps.published = map[string]mapPublication{}
	}
	h.maps.published[repo] = mapPublication{bundle: b, root: root, revision: rev, source: source}
	h.maps.mu.Unlock()
	h.logger.Info("relationship maps published", zap.String("repo", repo), zap.Duration("elapsed", time.Since(started)))
	return true
}

func (h *Handler) registerMaps() {
	assets, _ := fs.Sub(mapFiles, "mapui")
	h.mux.Handle("GET /v1/maps/assets/", http.StripPrefix("/v1/maps/assets/", http.FileServerFS(assets)))
	h.mux.HandleFunc("GET /v1/maps/ui", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		html, _ := mapFiles.ReadFile("mapui/index.html")
		w.Write(html)
	})
	h.mux.HandleFunc("GET /v1/maps", func(w http.ResponseWriter, r *http.Request) {
		list := []codemap.Manifest{}
		h.maps.mu.RLock()
		for _, p := range h.maps.published {
			list = append(list, p.bundle.Manifest)
		}
		h.maps.mu.RUnlock()
		sort.Slice(list, func(i, j int) bool { return list[i].Repo < list[j].Repo })
		w.Header().Set("Cache-Control", "no-store")
		WriteJSON(w, 200, list)
	})
	h.mux.HandleFunc("GET /v1/maps/view", h.mapRead)
	h.mux.HandleFunc("GET /v1/maps/source", h.mapRead)
}
func (h *Handler) mapRead(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	h.maps.mu.RLock()
	pub := h.maps.published[q.Get("repo")]
	h.maps.mu.RUnlock()
	b := pub.bundle
	if b == nil {
		http.Error(w, "Repository map unavailable", 404)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if q.Get("revision") != b.Revision {
		http.Error(w, "Map revision changed", 409)
		return
	}
	if r.URL.Path == "/v1/maps/source" {
		c := b.Cards[q.Get("id")]
		start, _ := strconv.Atoi(q.Get("start"))
		end, _ := strconv.Atoi(q.Get("end"))
		allowed := false
		if c != nil && start > 0 && end >= start {
			for _, comment := range c.Comments {
				if comment.Start == start && comment.End == end {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			http.Error(w, "Unknown source range", 404)
			return
		}
		root, err := os.OpenRoot(pub.root)
		if err != nil {
			http.Error(w, "Source unavailable", 404)
			return
		}
		defer root.Close()
		path := strings.TrimPrefix(c.Path, b.Repo+"/")
		if !fs.ValidPath(path) {
			http.Error(w, "Invalid source path", 404)
			return
		}
		data, err := root.ReadFile(path)
		if err != nil {
			http.Error(w, "Source unavailable", 404)
			return
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != b.Digests[c.Path] {
			http.Error(w, "Source changed since indexing", 409)
			return
		}
		lines := strings.Split(string(data), "\n")
		if end > len(lines) {
			http.Error(w, "Source range unavailable", 404)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, strings.Join(lines[start-1:end], "\n"))
		return
	}
	view := q.Get("view")
	if view != "calls" && view != "types" && view != "imports" && view != "files" {
		http.Error(w, "Unknown view", 400)
		return
	}
	offset := 0
	if raw := q.Get("offset"); raw != "" {
		var err error
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 {
			http.Error(w, "Invalid offset", 400)
			return
		}
	}
	if focus := q.Get("focus"); focus != "" && b.Cards[focus] == nil {
		http.Error(w, "This card is no longer indexed.", 404)
		return
	}
	WriteJSON(w, 200, b.Page(view, q.Get("q"), q.Get("focus"), offset))
}
