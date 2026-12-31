package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestResolveCredentialsPreservesURLWithoutToken(t *testing.T) {
	blogURL, token, err := resolveCredentials("http://localhost:8080/blog", "", &syncState{})
	if err == nil {
		t.Fatal("expected missing token error")
	}
	if blogURL != "http://localhost:8080" {
		t.Fatalf("unexpected normalized URL: %q", blogURL)
	}
	if token != "" {
		t.Fatalf("expected empty token, got %q", token)
	}
}

func TestParseFrontMatterAndCanonicalURL(t *testing.T) {
	md := `---
title: "SQLite FTS5 Internals"
blog: vi
slug: sqlite-fts5-internals
section: posts
status: published
visibility: public
translationkey: sqlite-fts5-internals-series
---

Body text.
`
	fm := parseFrontMatter(md)
	if fm.Slug != "sqlite-fts5-internals" {
		t.Fatalf("unexpected slug: %q", fm.Slug)
	}
	if fm.Blog != "vi" || fm.Section != "posts" || fm.Status != "published" || fm.Visibility != "public" {
		t.Fatalf("unexpected frontmatter: %+v", fm)
	}
	if fm.TranslationKey != "sqlite-fts5-internals-series" {
		t.Fatalf("unexpected translation key: %q", fm.TranslationKey)
	}
	gotURL := guessCanonicalURL("https://phatpham.work", "/blog", fm)
	if gotURL != "https://phatpham.work/blog/vi/posts/sqlite-fts5-internals" {
		t.Fatalf("unexpected canonical url: %q", gotURL)
	}
	if orig := normalizeOriginURL("https://phatpham.work/blog/"); orig != "https://phatpham.work" {
		t.Fatalf("unexpected normalized origin: %q", orig)
	}
}

func TestSyncCreateUpdateAndImageUpload(t *testing.T) {
	var mu sync.Mutex
	posts := map[string]string{}
	mediaUploads := 0

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/micropub/media":
			mu.Lock()
			mediaUploads++
			mu.Unlock()
			w.Header().Set("Location", srv.URL+"/m/diagram-hash.png")
			w.WriteHeader(http.StatusCreated)

		case r.Method == http.MethodGet && r.URL.Path == "/micropub" && r.URL.Query().Get("q") == "source":
			target := r.URL.Query().Get("url")
			mu.Lock()
			content, ok := posts[target]
			mu.Unlock()
			if !ok {
				http.Error(w, "not found", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"type": []string{"h-entry"},
				"properties": map[string]any{
					"name":        []string{"Test Post"},
					"mp-slug":     []string{"test-post"},
					"post-status": []string{"published"},
					"visibility":  []string{"public"},
					"category":    []string{"golang"},
					"content":     []string{content},
				},
			})

		case r.Method == http.MethodPost && r.URL.Path == "/micropub":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if body["action"] == "update" {
				target, _ := body["url"].(string)
				rep, _ := body["replace"].(map[string]any)
				cSlice, _ := rep["content"].([]any)
				mu.Lock()
				posts[target] = cSlice[0].(string)
				mu.Unlock()
				w.Header().Set("Location", target)
				w.WriteHeader(http.StatusOK)
				return
			}
			props, _ := body["properties"].(map[string]any)
			cSlice, _ := props["content"].([]any)
			postURL := srv.URL + "/blog/posts/test-post"
			mu.Lock()
			posts[postURL] = cSlice[0].(string)
			mu.Unlock()
			w.Header().Set("Location", postURL)
			w.WriteHeader(http.StatusCreated)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tmpDir := t.TempDir()
	imgPath := filepath.Join(tmpDir, "arch.png")
	if err := os.WriteFile(imgPath, []byte("fake-png-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	mdPath := filepath.Join(tmpDir, "post.md")
	initialMD := "---\ntitle: Test Post\nslug: test-post\nsection: posts\nstatus: published\n---\n\nSee ![Arch](./arch.png)\n"
	if err := os.WriteFile(mdPath, []byte(initialMD), 0o644); err != nil {
		t.Fatal(err)
	}

	st := &syncState{
		Posts: map[string]string{},
		Media: map[string]string{},
	}

	// First push -> uploads media and creates post
	action, loc, err := syncSingleFile(srv.Client(), srv.URL, "/blog", "test-secret", mdPath, "post.md", st, false)
	if err != nil {
		t.Fatalf("first sync failed: %v", err)
	}
	if action != "created" || loc != srv.URL+"/blog/posts/test-post" {
		t.Fatalf("unexpected create result: action=%s loc=%s", action, loc)
	}
	if mediaUploads != 1 {
		t.Fatalf("expected 1 media upload, got %d", mediaUploads)
	}
	if !strings.Contains(posts[loc], srv.URL+"/m/diagram-hash.png") {
		t.Fatalf("expected rewritten remote image URL in stored post, got: %s", posts[loc])
	}

	// Second push -> reuses cached media hash and updates existing post
	updatedMD := initialMD + "\nUpdated paragraph.\n"
	if err := os.WriteFile(mdPath, []byte(updatedMD), 0o644); err != nil {
		t.Fatal(err)
	}
	action, loc2, err := syncSingleFile(srv.Client(), srv.URL, "/blog", "test-secret", mdPath, "post.md", st, false)
	if err != nil {
		t.Fatalf("second sync failed: %v", err)
	}
	if action != "updated" || loc2 != loc {
		t.Fatalf("unexpected update result: action=%s loc=%s", action, loc2)
	}
	if mediaUploads != 1 {
		t.Fatalf("expected cached media hash (1 upload total), got %d", mediaUploads)
	}
	if !strings.Contains(posts[loc], "Updated paragraph.") {
		t.Fatalf("expected updated content on server, got: %s", posts[loc])
	}
}

func TestMF2JSONToMarkdown(t *testing.T) {
	raw := []byte(`{"properties":{"name":["My Note"],"mp-slug":["my-note"],"post-status":["published"],"visibility":["public"],"category":["go","sqlite"],"content":["Hello world\n"]}}`)
	md, err := mf2JSONToMarkdown(raw, "https://phatpham.work/posts/my-note")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`title: "My Note"`, "slug: my-note", "  - go", "  - sqlite", "goblog_url: https://phatpham.work/posts/my-note", "Hello world"} {
		if !strings.Contains(md, want) {
			t.Fatalf("missing %q in generated markdown:\n%s", want, md)
		}
	}
}
