// Package pageviews provides privacy-friendly SQLite post view counters and an admin dashboard for GoBlog.
package pageviews

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"go.goblog.app/app/pkgs/bufferpool"
	"go.goblog.app/app/pkgs/htmlbuilder"
	"go.goblog.app/app/pkgs/plugintypes"
)

type plugin struct {
	app plugintypes.App
}

// GetPlugin registers the SQLite pageview plugin with GoBlog.
func GetPlugin() (
	plugintypes.SetApp,
	plugintypes.Exec,
	plugintypes.AssetInitializer,
	plugintypes.Routes,
	plugintypes.UI2,
	plugintypes.UIFilter,
) {
	p := &plugin{}
	return p, p, p, p, p, p
}

func (p *plugin) SetApp(app plugintypes.App) {
	p.app = app
}

func (p *plugin) Exec() {
	if p.app == nil {
		return
	}
	db := p.app.GetDatabase()
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS plugin_pageviews (
			path TEXT PRIMARY KEY,
			views INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS plugin_pageviews_daily (
			path TEXT NOT NULL,
			day TEXT NOT NULL,
			views INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (path, day)
		);
	`)
	if err != nil {
		fmt.Println("pageviews: failed to initialize SQLite tables:", err.Error())
	}
}

func (p *plugin) InitAssets() {
	if p.app == nil {
		return
	}
	if err := p.app.CompileAsset("pageviews.css", strings.NewReader(pageviewsCSS)); err != nil {
		fmt.Println("pageviews: failed to compile css:", err.Error())
		return
	}
	if err := p.app.CompileAsset("pageviews.js", strings.NewReader(pageviewsJS)); err != nil {
		fmt.Println("pageviews: failed to compile js:", err.Error())
	}
}

func (p *plugin) Routes() []plugintypes.Route {
	var routes []plugintypes.Route
	for _, blog := range []string{"en", "vi"} {
		routes = append(routes,
			plugintypes.Route{
				Method:  http.MethodGet,
				Path:    "/x/views",
				Blog:    blog,
				Handler: http.HandlerFunc(p.handleGetViews),
			},
			plugintypes.Route{
				Method:  http.MethodPost,
				Path:    "/x/views",
				Blog:    blog,
				Handler: http.HandlerFunc(p.handleTrackView),
			},
			plugintypes.Route{
				Method:  http.MethodGet,
				Path:    "/x/analytics",
				Blog:    blog,
				Handler: http.HandlerFunc(p.handleAnalyticsDashboard),
			},
		)
	}
	return routes
}

func (p *plugin) ShouldRender(rc plugintypes.RenderContext) bool {
	if rc == nil || rc.GetPost() == nil {
		return false
	}
	post := rc.GetPost()
	return post.GetStatus() == "published" && post.GetVisibility() == "public"
}

func (p *plugin) RenderWithDocument(rc plugintypes.RenderContext, doc *goquery.Document) {
	if p.app == nil || p.app.AssetHash("pageviews.css") == "" || p.app.AssetHash("pageviews.js") == "" {
		return
	}
	post := rc.GetPost()
	if post == nil {
		return
	}

	bufCSS, bufBadge, bufJS := bufferpool.Get(), bufferpool.Get(), bufferpool.Get()
	defer bufferpool.Put(bufCSS, bufBadge, bufJS)

	hbCSS := htmlbuilder.NewHTMLBuilder(bufCSS)
	hbCSS.WriteElementOpen("link", "rel", "stylesheet", "href", p.app.AssetPath("pageviews.css"))
	doc.Find("head").AppendHtml(bufCSS.String())

	hbBadge := htmlbuilder.NewHTMLBuilder(bufBadge)
	hbBadge.WriteElementOpen("p", "class", "pv-meta")
	hbBadge.WriteElementOpen("span", "id", "pv-counter", "data-post-path", post.GetPath(), "data-endpoint", pageviewsBlogBase(rc.GetBlog())+"/x/views")
	hbBadge.WriteEscaped("— views")
	hbBadge.WriteElementClose("span")
	hbBadge.WriteElementClose("p")

	target := doc.Find("main.h-entry article .e-content")
	if target.Length() > 0 {
		target.BeforeHtml(bufBadge.String())
	} else {
		doc.Find("main").PrependHtml(bufBadge.String())
	}

	hbJS := htmlbuilder.NewHTMLBuilder(bufJS)
	hbJS.WriteElementOpen("script", "src", p.app.AssetPath("pageviews.js"), "integrity", p.app.AssetHash("pageviews.js"), "defer", "")
	hbJS.WriteElementClose("script")
	doc.Find("main").AppendHtml(bufJS.String())
}

func pageviewsBlogBase(blog string) string {
	if blog == "" || blog == "en" {
		return "/blog"
	}
	return "/blog/" + blog
}

func pageviewsBlogBaseFromPath(path string) string {
	if path == "/blog/vi" || strings.HasPrefix(path, "/blog/vi/") {
		return "/blog/vi"
	}
	return "/blog"
}

func isLikelyBot(ua string) bool {
	u := strings.ToLower(ua)
	if u == "" {
		return true
	}
	bots := []string{"bot", "spider", "crawl", "slurp", "headless", "curl/", "wget/", "python-requests", "go-http-client", "uptime", "monitor"}
	for _, b := range bots {
		if strings.Contains(u, b) {
			return true
		}
	}
	return false
}

func (p *plugin) queryViews(postPath string) int64 {
	row, err := p.app.GetDatabase().QueryRow("SELECT views FROM plugin_pageviews WHERE path = ?", postPath)
	if err != nil || row == nil {
		return 0
	}
	var count int64
	if err := row.Scan(&count); err != nil {
		return 0
	}
	return count
}

func writeJSONViews(w http.ResponseWriter, views int64) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]int64{"views": views})
}

func (p *plugin) handleGetViews(w http.ResponseWriter, r *http.Request) {
	postPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if postPath == "" || !strings.HasPrefix(postPath, "/") {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	writeJSONViews(w, p.queryViews(postPath))
}

func (p *plugin) handleTrackView(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&payload); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	postPath := strings.TrimSpace(payload.Path)
	if postPath == "" || !strings.HasPrefix(postPath, "/") {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}

	post, err := p.app.GetPost(postPath)
	if err != nil || post == nil || post.GetStatus() != "published" || post.GetVisibility() != "public" {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	// Do not inflate counts for logged-in blog owner or automated crawlers
	if p.app.IsLoggedIn(r) || isLikelyBot(r.UserAgent()) {
		writeJSONViews(w, p.queryViews(postPath))
		return
	}

	now := time.Now().UTC()
	day := now.Format("2006-01-02")
	ts := now.Format(time.RFC3339)

	db := p.app.GetDatabase()
	_, _ = db.Exec(
		`INSERT INTO plugin_pageviews (path, views, updated_at) VALUES (?, 1, ?)
		 ON CONFLICT(path) DO UPDATE SET views = views + 1, updated_at = excluded.updated_at`,
		postPath, ts,
	)
	_, _ = db.Exec(
		`INSERT INTO plugin_pageviews_daily (path, day, views) VALUES (?, ?, 1)
		 ON CONFLICT(path, day) DO UPDATE SET views = views + 1`,
		postPath, day,
	)

	writeJSONViews(w, p.queryViews(postPath))
}

func (p *plugin) handleAnalyticsDashboard(w http.ResponseWriter, r *http.Request) {
	if !p.app.IsLoggedIn(r) {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	db := p.app.GetDatabase()
	var totalViews, last7Days, last30Days int64

	if row, err := db.QueryRow("SELECT COALESCE(SUM(views), 0) FROM plugin_pageviews"); err == nil && row != nil {
		_ = row.Scan(&totalViews)
	}
	day7 := time.Now().UTC().AddDate(0, 0, -7).Format("2006-01-02")
	if row, err := db.QueryRow("SELECT COALESCE(SUM(views), 0) FROM plugin_pageviews_daily WHERE day >= ?", day7); err == nil && row != nil {
		_ = row.Scan(&last7Days)
	}
	day30 := time.Now().UTC().AddDate(0, 0, -30).Format("2006-01-02")
	if row, err := db.QueryRow("SELECT COALESCE(SUM(views), 0) FROM plugin_pageviews_daily WHERE day >= ?", day30); err == nil && row != nil {
		_ = row.Scan(&last30Days)
	}

	type rowItem struct {
		path  string
		views int64
	}
	var topPosts []rowItem
	if rows, err := db.Query("SELECT path, views FROM plugin_pageviews ORDER BY views DESC, path ASC LIMIT 50"); err == nil && rows != nil {
		defer rows.Close()
		for rows.Next() {
			var item rowItem
			if err := rows.Scan(&item.path, &item.views); err == nil {
				topPosts = append(topPosts, item)
			}
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	blogBase := pageviewsBlogBaseFromPath(r.URL.Path)
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Pageview Analytics — phatpham.work/blog</title>`)
	if initHash := p.app.AssetHash("portfoliotheme-init.js"); initHash != "" {
		b.WriteString(`<script src="` + html.EscapeString(p.app.AssetPath("portfoliotheme-init.js")) + `" integrity="` + html.EscapeString(initHash) + `"></script>`)
	}
	if themeCSSPath := p.app.AssetPath("portfoliotheme.css"); themeCSSPath != "/" {
		b.WriteString(`<link rel="stylesheet" href="` + html.EscapeString(themeCSSPath) + `">`)
	}
	b.WriteString(`<link rel="stylesheet" href="` + html.EscapeString(p.app.AssetPath("pageviews.css")) + `"></head><body class="pv-admin">`)
	b.WriteString(`<main class="pf-main-panel"><div class="pf-panel-header"><div class="pf-panel-title"><span class="pf-dot pf-dot-brand"></span><span>METRICS / PAGEVIEW ANALYTICS</span></div><span class="pf-panel-sub">` + html.EscapeString(blogBase) + `/x/analytics</span></div>`)
	b.WriteString(`<h1>Post Analytics</h1><p><a href="` + html.EscapeString(blogBase) + `">← Back to blog</a> · <a href="` + html.EscapeString(blogBase) + `/editor">Editor</a> · <a href="` + html.EscapeString(blogBase) + `/settings">Settings</a></p>`)
	b.WriteString(fmt.Sprintf(`<div class="pv-cards"><div class="pv-card"><strong>%d</strong><span>Last 7 days</span></div><div class="pv-card"><strong>%d</strong><span>Last 30 days</span></div><div class="pv-card"><strong>%d</strong><span>All-time views</span></div></div>`, last7Days, last30Days, totalViews))
	b.WriteString(`<h2>Top Posts</h2><table><thead><tr><th>Post</th><th>Views</th></tr></thead><tbody>`)
	if len(topPosts) == 0 {
		b.WriteString(`<tr><td colspan="2">No public views recorded yet.</td></tr>`)
	}
	for _, item := range topPosts {
		ep := html.EscapeString(item.path)
		b.WriteString(fmt.Sprintf(`<tr><td><a href="%s">%s</a></td><td>%d</td></tr>`, ep, ep, item.views))
	}
	b.WriteString(`</tbody></table></main></body></html>`)
	_, _ = w.Write([]byte(b.String()))
}

const pageviewsCSS = `
.pv-meta {
  font-size: 0.8rem;
  opacity: 0.85;
  margin: 0.25rem 0 1rem 0;
}
.pv-cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
  gap: 1rem;
  margin: 1.5rem 0;
}
.pv-card {
  border: 1px solid rgb(var(--color-border, 63 63 70));
  background: rgb(var(--color-zinc-950, 9 9 11));
  padding: 1rem;
}
.pv-card strong {
  display: block;
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 1.6rem;
  color: rgb(var(--color-brand, 19 206 102));
}
.pv-card span {
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 0.75rem;
  color: rgb(var(--color-zinc-400, 161 161 170));
}
`

const pageviewsJS = `
(function () {
  var el = document.getElementById('pv-counter');
  if (!el) return;
  var path = el.getAttribute('data-post-path');
  var endpoint = el.getAttribute('data-endpoint') || '/blog/x/views';
  if (!path) return;

  var key = 'pv:' + path;
  var seen = false;
  try {
    seen = window.sessionStorage.getItem(key) === '1';
  } catch (_) {}

  function render(n) {
    if (typeof n !== 'number') return;
    el.textContent = n + (n === 1 ? ' view' : ' views');
  }

  if (seen) {
    fetch(endpoint + '?path=' + encodeURIComponent(path), { credentials: 'same-origin' })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (d) { if (d) render(d.views); })
      .catch(function () {});
    return;
  }

  fetch(endpoint, {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ path: path })
  })
    .then(function (r) { return r.ok ? r.json() : null; })
    .then(function (d) {
      if (!d) return;
      try { window.sessionStorage.setItem(key, '1'); } catch (_) {}
      render(d.views);
    })
    .catch(function () {});
})();
`
