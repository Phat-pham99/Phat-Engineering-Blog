// Package portfoliotheme unifies GoBlog's UI, header, footer, typography, and
// 7-palette light/dark theme state with https://phatpham.work.
package portfoliotheme

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"go.goblog.app/app/pkgs/bufferpool"
	"go.goblog.app/app/pkgs/htmlbuilder"
	"go.goblog.app/app/pkgs/plugintypes"
)

type plugin struct {
	app                plugintypes.App
	portfolioURL       string
	blogPath           string
	githubURL          string
	sourceURL          string
	redirectRootToBlog bool
}

// GetPlugin registers the portfoliotheme plugin with GoBlog's iXGo runtime.
func GetPlugin() (
	plugintypes.SetApp,
	plugintypes.SetConfig,
	plugintypes.AssetInitializer,
	plugintypes.Routes,
	plugintypes.UI2,
) {
	p := &plugin{
		portfolioURL: "/",
		blogPath:     "/blog",
		githubURL:    "https://github.com/Phat-pham99",
		sourceURL:    "https://github.com/Phat-pham99/Phat-pham99.github.io",
	}
	return p, p, p, p, p
}

func (p *plugin) SetApp(app plugintypes.App) {
	p.app = app
}

func (p *plugin) SetConfig(cfg map[string]any) {
	for k, raw := range cfg {
		switch {
		case strings.EqualFold(k, "portfolioURL"):
			if v, ok := raw.(string); ok && strings.TrimSpace(v) != "" {
				p.portfolioURL = strings.TrimSpace(v)
			}
		case strings.EqualFold(k, "blogPath"):
			if v, ok := raw.(string); ok && strings.TrimSpace(v) != "" {
				p.blogPath = "/" + strings.Trim(strings.TrimSpace(v), "/")
			}
		case strings.EqualFold(k, "githubURL"):
			if v, ok := raw.(string); ok && strings.TrimSpace(v) != "" {
				p.githubURL = strings.TrimSpace(v)
			}
		case strings.EqualFold(k, "sourceURL"):
			if v, ok := raw.(string); ok && strings.TrimSpace(v) != "" {
				p.sourceURL = strings.TrimSpace(v)
			}
		case strings.EqualFold(k, "redirectRootToBlog"):
			if v, ok := raw.(bool); ok {
				p.redirectRootToBlog = v
			}
		}
	}
}

func (p *plugin) InitAssets() {
	if p.app == nil {
		return
	}
	if err := p.app.CompileAsset("portfoliotheme-init.js", strings.NewReader(themeInitJS)); err != nil {
		fmt.Println("portfoliotheme: failed to compile init js:", err.Error())
		return
	}
	if err := p.app.CompileAsset("portfoliotheme.css", strings.NewReader(themeCSS)); err != nil {
		fmt.Println("portfoliotheme: failed to compile css:", err.Error())
		return
	}
	if err := p.app.CompileAsset("portfoliotheme.js", strings.NewReader(themeControlsJS)); err != nil {
		fmt.Println("portfoliotheme: failed to compile controls js:", err.Error())
	}
}

func (p *plugin) Routes() []plugintypes.Route {
	if !p.redirectRootToBlog || p.blogPath == "" || p.blogPath == "/" {
		return nil
	}
	target := p.blogPath
	return []plugintypes.Route{
		{
			Method: http.MethodGet,
			Path:   "/",
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, target, http.StatusFound)
			}),
		},
	}
}

func panelLabelForPath(reqPath, blogPath string, isPost bool) (string, string) {
	if isPost {
		return "POST / ARTICLE", reqPath
	}
	rel := strings.TrimPrefix(reqPath, blogPath)
	switch {
	case rel == "" || rel == "/" || strings.HasPrefix(rel, "/page/"):
		return "BLOG / FEED", "engineering notes & deep dives"
	case strings.HasPrefix(rel, "/posts"):
		return "SECTION / POSTS", "long-form architecture & systems"
	case strings.HasPrefix(rel, "/notes"):
		return "SECTION / NOTES", "short TILs & debugging logs"
	case strings.HasPrefix(rel, "/tags"):
		return "TAXONOMY / TAGS", "indexed topics"
	case strings.HasPrefix(rel, "/search"):
		return "SEARCH / SQLITE FTS5", "full-text index"
	case strings.HasPrefix(rel, "/statistics"):
		return "METRICS / WRITING STATS", "activity by year & month"
	case strings.HasPrefix(rel, "/editor"):
		return "ADMIN / LIVE EDITOR", "markdown + websocket preview"
	case strings.HasPrefix(rel, "/settings"):
		return "ADMIN / SETTINGS", "blog & security config"
	case strings.HasPrefix(rel, "/comment"):
		return "INTERACTIONS / COMMENTS", "reader discussions"
	case reqPath == "/login":
		return "AUTH / LOGIN", "passkey · totp · password"
	default:
		return "SYSTEM / BLOG", reqPath
	}
}

func isNavActive(currentPath, itemHref, blogPath string) bool {
	if itemHref == blogPath {
		return currentPath == blogPath || currentPath == blogPath+"/" || strings.HasPrefix(currentPath, blogPath+"/page/")
	}
	if strings.HasSuffix(itemHref, ".rss") {
		return false
	}
	return currentPath == itemHref || strings.HasPrefix(currentPath, itemHref+"/")
}

type languageInfo struct {
	code      string
	label     string
	portfolio string
	blog      string
	posts     string
	notes     string
	tags      string
	search    string
	stats     string
}

var supportedLanguages = []languageInfo{
	{code: "en", label: "English", portfolio: "← Portfolio", blog: "Blog", posts: "Posts", notes: "Notes", tags: "Tags", search: "Search", stats: "Stats"},
	{code: "vi", label: "Tiếng Việt", portfolio: "← Trang chính", blog: "Blog", posts: "Bài viết", notes: "Ghi chú", tags: "Thẻ", search: "Tìm kiếm", stats: "Thống kê"},
}

func languageForCode(code string) languageInfo {
	for _, lang := range supportedLanguages {
		if lang.code == code {
			return lang
		}
	}
	return supportedLanguages[0]
}

func (p *plugin) blogPathForCode(code string) string {
	if code == "" || code == "en" {
		return p.blogPath
	}
	return p.blogPath + "/" + code
}

func (p *plugin) RenderWithDocument(rc plugintypes.RenderContext, doc *goquery.Document) {
	if p.app == nil ||
		p.app.AssetHash("portfoliotheme-init.js") == "" ||
		p.app.AssetHash("portfoliotheme.css") == "" ||
		p.app.AssetHash("portfoliotheme.js") == "" {
		return
	}

	reqPath := ""
	blogCode := "en"
	loggedIn := false
	hasPost := false
	if rc != nil {
		reqPath = rc.GetPath()
		blogCode = languageForCode(rc.GetBlog()).code
		loggedIn = rc.IsLoggedIn()
		hasPost = rc.GetPost() != nil
	}

	// 1. Head assets: theme-color meta, Inter + JetBrains Mono fonts, synchronous zero-FOUC bootstrap script, and btop stylesheet
	bufHead := bufferpool.Get()
	defer bufferpool.Put(bufHead)
	hbHead := htmlbuilder.NewHTMLBuilder(bufHead)
	hbHead.WriteElementOpen("meta", "name", "theme-color", "content", "#0a0a0a")
	hbHead.WriteElementOpen("link", "rel", "preconnect", "href", "https://fonts.googleapis.com")
	hbHead.WriteElementOpen("link", "rel", "preconnect", "href", "https://fonts.gstatic.com", "crossorigin", "")
	hbHead.WriteElementOpen("link", "rel", "stylesheet", "href", "https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600;700&family=JetBrains+Mono:wght@400;500;600;700&display=swap")
	hbHead.WriteElementOpen("script", "src", p.app.AssetPath("portfoliotheme-init.js"), "integrity", p.app.AssetHash("portfoliotheme-init.js"))
	hbHead.WriteElementClose("script")
	hbHead.WriteElementOpen("link", "rel", "stylesheet", "href", p.app.AssetPath("portfoliotheme.css"))
	doc.Find("head").AppendHtml(bufHead.String())

	doc.Find("body").SetAttr("id", "top")

	// 2. Replace default GoBlog header with phatpham.work btop sticky navbar
	navHTML := p.buildHeaderHTML(reqPath, loggedIn, blogCode)
	origHeader := doc.Find("body > header").First()
	if origHeader.Length() > 0 {
		origHeader.ReplaceWithHtml(navHTML)
	} else {
		doc.Find("body").PrependHtml(navHTML)
	}

	// 3. Frame <main> inside a btop TUI panel container matching phatpham.work
	mainSel := doc.Find("body > main").First()
	if mainSel.Length() > 0 {
		panelTitle, panelRight := panelLabelForPath(reqPath, p.blogPathForCode(blogCode), hasPost)
		panelBar := fmt.Sprintf(
			`<div class="pf-panel-header"><div class="pf-panel-title"><span class="pf-dot pf-dot-brand" aria-hidden="true"></span><span>%s</span></div><span class="pf-panel-sub">%s</span></div>`,
			html.EscapeString(panelTitle),
			html.EscapeString(panelRight),
		)
		mainSel.PrependHtml(panelBar)
		mainSel.AddClass("pf-main-panel")
	}

	// Wrap post reactions / edit actions / interactions so they align with the main panel width
	doc.Find("#reactions, #posteditactions, #interactions, body > .actions").AddClass("pf-aux-panel")

	// 4. Replace default footer with phatpham.work btop shortcut bar
	footerHTML := p.buildFooterHTML(blogCode)
	origFooter := doc.Find("body > footer").First()
	if origFooter.Length() > 0 {
		origFooter.ReplaceWithHtml(footerHTML)
	} else {
		doc.Find("body").AppendHtml(footerHTML)
	}

	// 5. Deferred interactive controller (theme/palette <select>, storage sync, mobile menu, [t] top shortcut)
	bufJS := bufferpool.Get()
	defer bufferpool.Put(bufJS)
	hbJS := htmlbuilder.NewHTMLBuilder(bufJS)
	hbJS.WriteElementOpen("script", "src", p.app.AssetPath("portfoliotheme.js"), "integrity", p.app.AssetHash("portfoliotheme.js"), "defer", "")
	hbJS.WriteElementClose("script")
	doc.Find("body").AppendHtml(bufJS.String())
}

type navItem struct {
	label string
	href  string
}

func (p *plugin) buildHeaderHTML(currentPath string, loggedIn bool, blogCode string) string {
	lang := languageForCode(blogCode)
	bp := p.blogPathForCode(blogCode)
	items := []navItem{
		{label: lang.portfolio, href: p.portfolioURL},
		{label: lang.blog, href: bp},
		{label: lang.posts, href: bp + "/posts"},
		{label: lang.notes, href: bp + "/notes"},
		{label: lang.tags, href: bp + "/tags"},
		{label: lang.search, href: bp + "/search"},
		{label: lang.stats, href: bp + "/statistics"},
		{label: "RSS", href: bp + "/posts.rss"},
	}

	palettes := []struct {
		id, label string
	}{
		{"btop", "btop"},
		{"monokai", "Monokai"},
		{"gruvbox", "Gruvbox"},
		{"ayu", "Ayu"},
		{"github", "GitHub"},
		{"green", "Green"},
		{"pink", "Pink"},
	}

	var b strings.Builder
	b.WriteString(`<header class="pf-header">`)
	b.WriteString(`<nav class="pf-nav" aria-label="Primary">`)

	// Left: prompt + telemetry strip
	b.WriteString(`<div class="pf-nav-left">`)
	b.WriteString(`<a class="pf-brand-box" href="` + html.EscapeString(bp) + `">`)
	b.WriteString(`<span class="pf-brand-dot" aria-hidden="true"></span>`)
	b.WriteString(`<span class="pf-brand-text"><span class="pf-c-brand">phat</span>@<span class="pf-c-host">phatpham.work</span><span class="pf-c-path">:` + html.EscapeString(bp) + `</span><span class="pf-cursor" aria-hidden="true">█</span></span>`)
	b.WriteString(`</a>`)
	b.WriteString(`<div class="pf-telemetry" aria-hidden="true">`)
	b.WriteString(`<span>engine: <span class="pf-c-cpu">go+sqlite</span></span>`)
	b.WriteString(`<span>index: <span class="pf-c-mem">fts5</span></span>`)
	b.WriteString(`</div>`)
	b.WriteString(`</div>`)

	// Center: desktop navigation links
	b.WriteString(`<div class="pf-nav-links">`)
	for _, it := range items {
		cls := "pf-nav-link"
		if it.href != p.portfolioURL && isNavActive(currentPath, it.href, bp) {
			cls += " is-active"
		}
		b.WriteString(`<a class="` + cls + `" href="` + html.EscapeString(it.href) + `">` + html.EscapeString(it.label) + `</a>`)
	}
	b.WriteString(`</div>`)

	// Right: Language toggle, Theme + Palette <select>, GitHub icon, Mobile hamburger
	b.WriteString(`<div class="pf-nav-right">`)
	b.WriteString(`<div id="pf-lang-toggle" class="pf-lang-toggle" role="group" aria-label="Language" data-current="` + html.EscapeString(blogCode) + `" data-blog-root="` + html.EscapeString(p.blogPath) + `">`)
	for _, supported := range supportedLanguages {
		pressed := "false"
		if supported.code == blogCode {
			pressed = "true"
		}
		b.WriteString(`<button type="button" class="pf-lang-option" data-lang="` + supported.code + `" lang="` + supported.code + `" aria-pressed="` + pressed + `" title="` + html.EscapeString(supported.label) + `">` + strings.ToUpper(supported.code) + `</button>`)
	}
	b.WriteString(`</div>`)

	b.WriteString(`<label class="pf-icon-cell pf-theme-label" id="pf-theme-label" title="Theme &amp; Palette">`)
	b.WriteString(paletteSVG)
	b.WriteString(`<span class="visually-hidden">Theme</span>`)
	b.WriteString(`<select id="pf-theme-select" class="pf-theme-select" aria-label="Select color palette and theme">`)
	for _, pal := range palettes {
		b.WriteString(`<optgroup label="` + html.EscapeString(pal.label) + `">`)
		b.WriteString(`<option value="` + pal.id + `:dark">` + html.EscapeString(pal.label) + ` Dark</option>`)
		b.WriteString(`<option value="` + pal.id + `:light">` + html.EscapeString(pal.label) + ` Light</option>`)
		b.WriteString(`</optgroup>`)
	}
	b.WriteString(`</select>`)
	b.WriteString(`</label>`)

	b.WriteString(`<a class="pf-icon-cell" href="` + html.EscapeString(p.githubURL) + `" target="_blank" rel="noreferrer" aria-label="GitHub profile" title="GitHub">`)
	b.WriteString(githubSVG)
	b.WriteString(`</a>`)

	b.WriteString(`<button type="button" id="pf-menu-toggle" class="pf-icon-cell pf-mobile-btn" aria-expanded="false" aria-controls="pf-mobile-menu" aria-label="Toggle menu">`)
	b.WriteString(menuSVG)
	b.WriteString(`</button>`)
	b.WriteString(`</div>`)
	b.WriteString(`</nav>`)

	// Mobile collapsible menu
	b.WriteString(`<div id="pf-mobile-menu" class="pf-mobile-menu" hidden>`)
	for _, it := range items {
		cls := "pf-mobile-link"
		if it.href != p.portfolioURL && isNavActive(currentPath, it.href, bp) {
			cls += " is-active"
		}
		b.WriteString(`<a class="` + cls + `" href="` + html.EscapeString(it.href) + `">` + html.EscapeString(it.label) + `</a>`)
	}
	b.WriteString(`</div>`)

	// Admin bar (only rendered when authenticated)
	if loggedIn {
		b.WriteString(`<div class="pf-admin-bar"><div class="pf-admin-inner">`)
		b.WriteString(`<span class="pf-admin-tag">// root@goblog</span>`)
		adminLinks := []navItem{
			{"Editor", bp + "/editor"},
			{"Analytics", bp + "/x/analytics"},
			{"Comments", bp + "/comment"},
			{"Webmentions", "/webmention"},
			{"Notifications", "/notifications"},
			{"Settings", bp + "/settings"},
			{"Logout", "/logout"},
		}
		for _, al := range adminLinks {
			b.WriteString(`<a href="` + html.EscapeString(al.href) + `">` + html.EscapeString(al.label) + `</a>`)
		}
		b.WriteString(`</div></div>`)
	}

	b.WriteString(`</header>`)
	return b.String()
}

func (p *plugin) buildFooterHTML(blogCode string) string {
	year := strconv.Itoa(time.Now().UTC().Year())
	bp := p.blogPathForCode(blogCode)
	var b strings.Builder
	b.WriteString(`<footer class="pf-footer">`)
	b.WriteString(`<div class="pf-footer-inner">`)
	b.WriteString(`<div class="pf-footer-copy">© ` + year + ` Phat Pham · GoBlog + SQLite + Caddy</div>`)
	b.WriteString(`<div class="pf-footer-actions">`)
	b.WriteString(`<a href="` + html.EscapeString(p.portfolioURL) + `"><span class="pf-c-brand">[p]</span> portfolio</a>`)
	b.WriteString(`<a href="` + html.EscapeString(bp+"/posts.rss") + `"><span class="pf-c-brand">[r]</span> rss</a>`)
	b.WriteString(`<a href="` + html.EscapeString(p.sourceURL) + `" target="_blank" rel="noreferrer"><span class="pf-c-brand">[s]</span> source</a>`)
	b.WriteString(`<a href="#top"><span class="pf-c-brand">[t]</span> top</a>`)
	b.WriteString(`</div>`)
	b.WriteString(`</div>`)
	b.WriteString(`</footer>`)
	return b.String()
}

const paletteSVG = `<svg class="pf-svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="13.5" cy="6.5" r=".5" fill="currentColor"/><circle cx="17.5" cy="10.5" r=".5" fill="currentColor"/><circle cx="8.5" cy="7.5" r=".5" fill="currentColor"/><circle cx="6.5" cy="12.5" r=".5" fill="currentColor"/><path d="M12 2C6.5 2 2 6.5 2 12s4.5 10 10 10c.926 0 1.648-.746 1.648-1.688 0-.437-.18-.835-.437-1.125-.29-.289-.438-.652-.438-1.125a1.64 1.64 0 0 1 1.668-1.668h1.996c3.051 0 5.555-2.503 5.555-5.554C21.965 6.012 17.461 2 12 2z"/></svg>`

const githubSVG = `<svg class="pf-svg" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 0c-6.626 0-12 5.373-12 12 0 5.302 3.438 9.8 8.207 11.387.599.111.793-.261.793-.577v-2.234c-3.338.726-4.033-1.416-4.033-1.416-.546-1.387-1.333-1.756-1.333-1.756-1.089-.745.083-.729.083-.729 1.205.084 1.839 1.237 1.839 1.237 1.07 1.834 2.807 1.304 3.492.997.107-.775.418-1.305.762-1.604-2.665-.305-5.467-1.334-5.467-5.931 0-1.311.469-2.381 1.236-3.221-.124-.303-.535-1.524.117-3.176 0 0 1.008-.322 3.301 1.23.957-.266 1.983-.399 3.003-.404 1.02.005 2.047.138 3.006.404 2.291-1.552 3.297-1.23 3.297-1.23.653 1.653.242 2.874.118 3.176.77.84 1.235 1.911 1.235 3.221 0 4.609-2.807 5.624-5.479 5.921.43.372.823 1.102.823 2.222v3.293c0 .319.192.694.801.576 4.765-1.589 8.199-6.086 8.199-11.386 0-6.627-5.373-12-12-12z"/></svg>`

const menuSVG = `<svg class="pf-svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="4" x2="20" y1="6" y2="6"/><line x1="4" x2="20" y1="12" y2="12"/><line x1="4" x2="20" y1="18" y2="18"/></svg>`

// Synchronous bootstrap script executed in <head> before first paint.
// Uses the exact same localStorage keys as https://phatpham.work.
const themeInitJS = `
(function () {
  var THEME_KEY = 'portfolio-theme';
  var PALETTE_KEY = 'portfolio-palette';
  var LANGUAGE_KEY = 'portfolio-lang';
  var PALETTES = ['btop', 'monokai', 'gruvbox', 'ayu', 'github', 'green', 'pink'];
  var LANGUAGES = ['en', 'vi'];
  var theme = null;
  var palette = null;
  var language = null;

  try {
    var params = new URLSearchParams(window.location.search);
    var qTheme = params.get('theme');
    var qPalette = params.get('palette');
    var qLanguage = params.get('lang');
    if (qTheme === 'light' || qTheme === 'dark') {
      localStorage.setItem(THEME_KEY, qTheme);
    }
    if (qPalette && PALETTES.indexOf(qPalette) !== -1) {
      localStorage.setItem(PALETTE_KEY, qPalette);
    }
    if (qLanguage && LANGUAGES.indexOf(qLanguage) !== -1) {
      localStorage.setItem(LANGUAGE_KEY, qLanguage);
    }
  } catch (_) {}

  try {
    theme = localStorage.getItem(THEME_KEY);
    palette = localStorage.getItem(PALETTE_KEY);
    language = localStorage.getItem(LANGUAGE_KEY);
  } catch (_) {}

  if (theme !== 'light' && theme !== 'dark') {
    theme = (window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) ? 'dark' : 'light';
  }
  if (PALETTES.indexOf(palette) === -1) {
    palette = 'btop';
  }
  if (LANGUAGES.indexOf(language) === -1) {
    language = 'en';
  }

  var normalizedPath = window.location.pathname.replace(/\/$/, '') || '/';
  if (normalizedPath === '/blog' && language !== 'en') {
    window.location.replace('/blog/' + language + window.location.search + window.location.hash);
    return;
  }

  var root = document.documentElement;
  root.dataset.theme = theme;
  root.dataset.palette = palette;
  root.classList.toggle('dark', theme === 'dark');
})();
`

const themeControlsJS = `
(function () {
  var THEME_KEY = 'portfolio-theme';
  var PALETTE_KEY = 'portfolio-palette';
  var LANGUAGE_KEY = 'portfolio-lang';
  var PALETTES = ['btop', 'monokai', 'gruvbox', 'ayu', 'github', 'green', 'pink'];
  var LANGUAGES = ['en', 'vi'];
  var LABELS = {
    btop: 'btop',
    monokai: 'Monokai',
    gruvbox: 'Gruvbox',
    ayu: 'Ayu',
    github: 'GitHub',
    green: 'Green',
    pink: 'Pink'
  };

  var select = document.getElementById('pf-theme-select');
  var labelEl = document.getElementById('pf-theme-label');
  var languageToggle = document.getElementById('pf-lang-toggle');
  var currentBlog = languageToggle ? languageToggle.getAttribute('data-current') : 'en';
  var blogRoot = languageToggle ? languageToggle.getAttribute('data-blog-root') : '/blog';

  function validTheme(t) { return t === 'light' || t === 'dark'; }
  function validPalette(p) { return PALETTES.indexOf(p) !== -1; }
  function validLanguage(l) { return LANGUAGES.indexOf(l) !== -1; }

  function readStoredTheme() {
    try {
      var t = localStorage.getItem(THEME_KEY);
      return validTheme(t) ? t : null;
    } catch (_) { return null; }
  }

  function readStoredPalette() {
    try {
      var p = localStorage.getItem(PALETTE_KEY);
      return validPalette(p) ? p : 'btop';
    } catch (_) { return 'btop'; }
  }

  function applyThemeAndPalette(palette, theme, persist) {
    if (!validPalette(palette)) palette = 'btop';
    if (!validTheme(theme)) {
      theme = (window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) ? 'dark' : 'light';
    }
    var root = document.documentElement;
    root.dataset.theme = theme;
    root.dataset.palette = palette;
    root.classList.toggle('dark', theme === 'dark');

    if (persist) {
      try {
        localStorage.setItem(THEME_KEY, theme);
        localStorage.setItem(PALETTE_KEY, palette);
      } catch (_) {}
    }

    var bg = getComputedStyle(root).getPropertyValue('--color-bg').trim();
    var meta = document.querySelector('meta[name="theme-color"]');
    if (meta && bg) {
      meta.setAttribute('content', 'rgb(' + bg + ')');
    }

    if (select) {
      select.value = palette + ':' + theme;
    }
    if (labelEl) {
      var modeName = theme === 'dark' ? 'Dark' : 'Light';
      labelEl.title = 'Theme: ' + (LABELS[palette] || palette) + ' · ' + modeName;
    }

    try {
      window.dispatchEvent(new CustomEvent('portfoliotheme:change', {
        detail: { theme: theme, palette: palette }
      }));
    } catch (_) {}
  }

  var initialTheme = document.documentElement.dataset.theme === 'light' ? 'light' : 'dark';
  var initialPalette = validPalette(document.documentElement.dataset.palette) ? document.documentElement.dataset.palette : 'btop';
  applyThemeAndPalette(initialPalette, initialTheme, false);

  if (select) {
    select.addEventListener('change', function (e) {
      var parts = (e.target.value || '').split(':');
      if (parts.length === 2 && validPalette(parts[0]) && validTheme(parts[1])) {
        applyThemeAndPalette(parts[0], parts[1], true);
      }
    });
  }

  function translatedURL(language) {
    var alternate = document.querySelector('link[rel~="alternate"][hreflang="' + language + '"]');
    if (alternate) return alternate.getAttribute('href');

    var currentBase = currentBlog === 'en' ? blogRoot : blogRoot + '/' + currentBlog;
    var nextBase = language === 'en' ? blogRoot : blogRoot + '/' + language;
    var relative = window.location.pathname.indexOf(currentBase) === 0
      ? window.location.pathname.slice(currentBase.length)
      : '';

    if (document.querySelector('main.h-entry') && relative) {
      return nextBase;
    }
    return nextBase + relative + window.location.search + window.location.hash;
  }

  if (languageToggle) {
    languageToggle.addEventListener('click', function (e) {
      var button = e.target.closest('[data-lang]');
      if (!button) return;
      var language = button.getAttribute('data-lang');
      if (!validLanguage(language) || language === currentBlog) return;
      try { localStorage.setItem(LANGUAGE_KEY, language); } catch (_) {}
      window.location.assign(translatedURL(language));
    });
  }

  window.addEventListener('storage', function (e) {
    if (!e.key || e.key === THEME_KEY || e.key === PALETTE_KEY) {
      var t = readStoredTheme();
      if (!t) {
        t = (window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) ? 'dark' : 'light';
      }
      applyThemeAndPalette(readStoredPalette(), t, false);
    }
  });

  if (window.matchMedia) {
    var mq = window.matchMedia('(prefers-color-scheme: dark)');
    if (mq.addEventListener) {
      mq.addEventListener('change', function (e) {
        if (!readStoredTheme()) {
          applyThemeAndPalette(readStoredPalette(), e.matches ? 'dark' : 'light', false);
        }
      });
    }
  }

  var menuBtn = document.getElementById('pf-menu-toggle');
  var mobileMenu = document.getElementById('pf-mobile-menu');
  if (menuBtn && mobileMenu) {
    menuBtn.addEventListener('click', function () {
      var open = mobileMenu.hasAttribute('hidden');
      if (open) {
        mobileMenu.removeAttribute('hidden');
        menuBtn.setAttribute('aria-expanded', 'true');
      } else {
        mobileMenu.setAttribute('hidden', '');
        menuBtn.setAttribute('aria-expanded', 'false');
      }
    });
  }

  document.addEventListener('keydown', function (e) {
    if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return;
    var tag = (e.target && e.target.tagName) ? e.target.tagName.toLowerCase() : '';
    if (tag === 'input' || tag === 'textarea' || tag === 'select' || (e.target && e.target.isContentEditable)) return;
    if (e.key === 't') {
      window.scrollTo({ top: 0, behavior: 'smooth' });
    }
  });
})();
`

// Exact 7-palette x 2-theme color tokens from https://phatpham.work + btop TUI layout for GoBlog.
const themeCSS = `
:root,
:root[data-palette="btop"][data-theme="dark"] {
  color-scheme: dark;
  --color-brand: 19 206 102;
  --color-bg: 10 10 10;
  --color-fg: 224 224 224;
  --color-border: 51 51 51;
  --color-panel: 17 17 17;
  --color-panelHeader: 26 26 26;
  --color-cpu: 0 212 255;
  --color-mem: 19 206 102;
  --color-disk: 245 158 11;
  --color-net: 217 70 239;
  --color-temp: 239 68 68;
  --color-dim: 102 102 102;
  --color-zinc-50: 250 250 250;
  --color-zinc-100: 244 244 245;
  --color-zinc-200: 228 228 231;
  --color-zinc-300: 212 212 216;
  --color-zinc-400: 161 161 170;
  --color-zinc-500: 113 113 122;
  --color-zinc-600: 82 82 91;
  --color-zinc-700: 63 63 70;
  --color-zinc-800: 39 39 42;
  --color-zinc-900: 24 24 27;
  --color-zinc-950: 9 9 11;
  --coffee-glow: 234 179 8;
  --color-star: 250 204 21;
}

:root[data-theme="light"],
:root[data-palette="btop"][data-theme="light"] {
  color-scheme: light;
  --color-brand: 4 115 58;
  --color-bg: 247 247 248;
  --color-fg: 39 39 42;
  --color-border: 212 212 216;
  --color-panel: 255 255 255;
  --color-panelHeader: 244 244 245;
  --color-cpu: 0 115 138;
  --color-mem: 4 115 58;
  --color-disk: 29 78 216;
  --color-net: 162 28 175;
  --color-temp: 185 28 28;
  --color-dim: 96 96 108;
  --color-zinc-50: 9 9 11;
  --color-zinc-100: 24 24 27;
  --color-zinc-200: 39 39 42;
  --color-zinc-300: 63 63 70;
  --color-zinc-400: 82 82 91;
  --color-zinc-500: 96 96 108;
  --color-zinc-600: 104 104 115;
  --color-zinc-700: 161 161 170;
  --color-zinc-800: 212 212 216;
  --color-zinc-900: 244 244 245;
  --color-zinc-950: 255 255 255;
  --coffee-glow: 0 115 138;
  --color-star: 21 128 61;
}

:root[data-palette="monokai"][data-theme="dark"] {
  --color-brand: 166 226 46;
  --color-bg: 39 40 34;
  --color-fg: 248 248 242;
  --color-border: 73 72 62;
  --color-panel: 46 47 40;
  --color-panelHeader: 62 61 50;
  --color-cpu: 102 217 239;
  --color-mem: 166 226 46;
  --color-disk: 253 151 31;
  --color-net: 174 129 255;
  --color-temp: 255 97 136;
  --color-dim: 117 113 94;
  --color-zinc-50: 248 248 242;
  --color-zinc-100: 240 239 230;
  --color-zinc-200: 230 228 216;
  --color-zinc-300: 207 207 194;
  --color-zinc-400: 168 166 150;
  --color-zinc-500: 135 132 115;
  --color-zinc-600: 117 113 94;
  --color-zinc-700: 89 87 72;
  --color-zinc-800: 62 61 50;
  --color-zinc-900: 50 51 43;
  --color-zinc-950: 30 31 26;
  --coffee-glow: 230 219 116;
  --color-star: 230 219 116;
}

:root[data-palette="monokai"][data-theme="light"] {
  --color-brand: 29 122 82;
  --color-bg: 250 244 242;
  --color-fg: 41 36 42;
  --color-border: 216 207 204;
  --color-panel: 255 251 250;
  --color-panelHeader: 240 232 229;
  --color-cpu: 21 106 128;
  --color-mem: 29 122 82;
  --color-disk: 59 91 181;
  --color-net: 112 88 190;
  --color-temp: 184 50 90;
  --color-dim: 112 102 105;
  --color-zinc-50: 25 21 26;
  --color-zinc-100: 41 36 42;
  --color-zinc-200: 56 50 57;
  --color-zinc-300: 76 69 76;
  --color-zinc-400: 92 84 92;
  --color-zinc-500: 106 98 104;
  --color-zinc-600: 112 102 108;
  --color-zinc-700: 168 158 162;
  --color-zinc-800: 216 207 204;
  --color-zinc-900: 240 232 229;
  --color-zinc-950: 255 251 250;
  --coffee-glow: 21 106 128;
  --color-star: 29 122 82;
}

:root[data-palette="gruvbox"][data-theme="dark"] {
  --color-brand: 184 187 38;
  --color-bg: 40 40 40;
  --color-fg: 235 219 178;
  --color-border: 80 73 69;
  --color-panel: 50 48 47;
  --color-panelHeader: 60 56 54;
  --color-cpu: 131 165 152;
  --color-mem: 184 187 38;
  --color-disk: 250 189 47;
  --color-net: 211 134 155;
  --color-temp: 251 100 80;
  --color-dim: 146 131 116;
  --color-zinc-50: 251 241 199;
  --color-zinc-100: 242 229 188;
  --color-zinc-200: 235 219 178;
  --color-zinc-300: 213 196 161;
  --color-zinc-400: 189 174 147;
  --color-zinc-500: 168 153 132;
  --color-zinc-600: 146 131 116;
  --color-zinc-700: 102 92 84;
  --color-zinc-800: 80 73 69;
  --color-zinc-900: 60 56 54;
  --color-zinc-950: 29 32 33;
  --coffee-glow: 254 128 25;
  --color-star: 250 189 47;
}

:root[data-palette="gruvbox"][data-theme="light"] {
  --color-brand: 102 98 10;
  --color-bg: 251 241 199;
  --color-fg: 60 56 54;
  --color-border: 213 196 161;
  --color-panel: 249 245 215;
  --color-panelHeader: 242 229 188;
  --color-cpu: 7 102 120;
  --color-mem: 102 98 10;
  --color-disk: 54 104 74;
  --color-net: 143 63 113;
  --color-temp: 157 0 6;
  --color-dim: 110 99 90;
  --color-zinc-50: 40 40 40;
  --color-zinc-100: 60 56 54;
  --color-zinc-200: 80 73 69;
  --color-zinc-300: 90 81 74;
  --color-zinc-400: 102 92 84;
  --color-zinc-500: 106 96 88;
  --color-zinc-600: 110 99 90;
  --color-zinc-700: 189 174 147;
  --color-zinc-800: 213 196 161;
  --color-zinc-900: 242 229 188;
  --color-zinc-950: 249 245 215;
  --coffee-glow: 7 102 120;
  --color-star: 102 98 10;
}

:root[data-palette="ayu"][data-theme="dark"] {
  --color-brand: 230 180 80;
  --color-bg: 11 14 20;
  --color-fg: 191 189 182;
  --color-border: 36 41 54;
  --color-panel: 13 16 23;
  --color-panelHeader: 19 23 33;
  --color-cpu: 89 194 255;
  --color-mem: 170 217 76;
  --color-disk: 255 180 84;
  --color-net: 210 166 255;
  --color-temp: 240 113 120;
  --color-dim: 108 115 128;
  --color-zinc-50: 230 225 207;
  --color-zinc-100: 214 212 205;
  --color-zinc-200: 191 189 182;
  --color-zinc-300: 172 182 191;
  --color-zinc-400: 140 147 158;
  --color-zinc-500: 108 115 128;
  --color-zinc-600: 86 93 106;
  --color-zinc-700: 61 66 77;
  --color-zinc-800: 36 41 54;
  --color-zinc-900: 19 23 33;
  --color-zinc-950: 8 10 15;
  --coffee-glow: 255 143 64;
  --color-star: 230 180 80;
}

:root[data-palette="ayu"][data-theme="light"] {
  --color-brand: 74 120 0;
  --color-bg: 248 249 250;
  --color-fg: 92 97 102;
  --color-border: 214 218 222;
  --color-panel: 252 252 252;
  --color-panelHeader: 239 241 243;
  --color-cpu: 30 112 184;
  --color-mem: 74 120 0;
  --color-disk: 26 122 140;
  --color-net: 122 82 168;
  --color-temp: 196 56 56;
  --color-dim: 108 114 120;
  --color-zinc-50: 36 40 46;
  --color-zinc-100: 52 57 62;
  --color-zinc-200: 70 75 80;
  --color-zinc-300: 82 87 92;
  --color-zinc-400: 92 97 102;
  --color-zinc-500: 100 106 112;
  --color-zinc-600: 108 114 120;
  --color-zinc-700: 168 174 180;
  --color-zinc-800: 214 218 222;
  --color-zinc-900: 239 241 243;
  --color-zinc-950: 252 252 252;
  --coffee-glow: 30 112 184;
  --color-star: 74 120 0;
}

:root[data-palette="github"][data-theme="dark"] {
  --color-brand: 63 185 80;
  --color-bg: 13 17 23;
  --color-fg: 230 237 243;
  --color-border: 48 54 61;
  --color-panel: 22 27 34;
  --color-panelHeader: 33 38 45;
  --color-cpu: 88 166 255;
  --color-mem: 63 185 80;
  --color-disk: 210 153 34;
  --color-net: 188 140 255;
  --color-temp: 248 81 73;
  --color-dim: 125 133 144;
  --color-zinc-50: 240 246 252;
  --color-zinc-100: 230 237 243;
  --color-zinc-200: 201 209 217;
  --color-zinc-300: 177 186 196;
  --color-zinc-400: 139 148 158;
  --color-zinc-500: 125 133 144;
  --color-zinc-600: 110 118 129;
  --color-zinc-700: 72 79 88;
  --color-zinc-800: 48 54 61;
  --color-zinc-900: 33 38 45;
  --color-zinc-950: 1 4 9;
  --coffee-glow: 210 153 34;
  --color-star: 227 179 65;
}

:root[data-palette="github"][data-theme="light"] {
  --color-brand: 26 127 55;
  --color-bg: 246 248 250;
  --color-fg: 31 35 40;
  --color-border: 208 215 222;
  --color-panel: 255 255 255;
  --color-panelHeader: 246 248 250;
  --color-cpu: 9 105 218;
  --color-mem: 26 127 55;
  --color-disk: 27 124 131;
  --color-net: 130 80 223;
  --color-temp: 209 36 47;
  --color-dim: 101 109 118;
  --color-zinc-50: 1 4 9;
  --color-zinc-100: 31 35 40;
  --color-zinc-200: 50 56 62;
  --color-zinc-300: 66 74 83;
  --color-zinc-400: 87 96 106;
  --color-zinc-500: 101 109 118;
  --color-zinc-600: 101 109 118;
  --color-zinc-700: 140 149 159;
  --color-zinc-800: 208 215 222;
  --color-zinc-900: 234 238 242;
  --color-zinc-950: 255 255 255;
  --coffee-glow: 9 105 218;
  --color-star: 26 127 55;
}

:root[data-palette="green"][data-theme="dark"] {
  --color-brand: 156 214 92;
  --color-bg: 18 30 16;
  --color-fg: 222 240 210;
  --color-border: 52 78 46;
  --color-panel: 24 38 22;
  --color-panelHeader: 32 50 28;
  --color-cpu: 110 200 230;
  --color-mem: 156 214 92;
  --color-disk: 220 200 110;
  --color-net: 200 150 230;
  --color-temp: 255 120 110;
  --color-dim: 120 150 110;
  --color-zinc-50: 240 250 232;
  --color-zinc-100: 230 244 220;
  --color-zinc-200: 222 240 210;
  --color-zinc-300: 196 220 180;
  --color-zinc-400: 160 190 145;
  --color-zinc-500: 130 160 118;
  --color-zinc-600: 110 138 100;
  --color-zinc-700: 72 100 64;
  --color-zinc-800: 52 78 46;
  --color-zinc-900: 32 50 28;
  --color-zinc-950: 12 22 10;
  --coffee-glow: 156 214 92;
  --color-star: 156 214 92;
}

:root[data-palette="green"][data-theme="light"] {
  --color-brand: 56 118 29;
  --color-bg: 234 245 222;
  --color-fg: 34 52 30;
  --color-border: 184 218 160;
  --color-panel: 244 251 238;
  --color-panelHeader: 214 236 196;
  --color-cpu: 20 100 150;
  --color-mem: 56 118 29;
  --color-disk: 0 112 100;
  --color-net: 120 60 160;
  --color-temp: 185 30 30;
  --color-dim: 80 105 75;
  --color-zinc-50: 20 34 18;
  --color-zinc-100: 34 52 30;
  --color-zinc-200: 46 66 40;
  --color-zinc-300: 58 80 52;
  --color-zinc-400: 68 92 62;
  --color-zinc-500: 76 100 70;
  --color-zinc-600: 80 105 75;
  --color-zinc-700: 160 200 140;
  --color-zinc-800: 184 218 160;
  --color-zinc-900: 214 236 196;
  --color-zinc-950: 244 251 238;
  --coffee-glow: 56 118 29;
  --color-star: 56 118 29;
}

:root[data-palette="pink"][data-theme="dark"] {
  --color-brand: 255 110 160;
  --color-bg: 36 18 28;
  --color-fg: 248 220 232;
  --color-border: 92 44 68;
  --color-panel: 46 24 36;
  --color-panelHeader: 60 30 46;
  --color-cpu: 120 190 255;
  --color-mem: 255 110 160;
  --color-disk: 200 150 255;
  --color-net: 255 140 220;
  --color-temp: 255 100 100;
  --color-dim: 170 120 140;
  --color-zinc-50: 255 240 246;
  --color-zinc-100: 250 228 238;
  --color-zinc-200: 248 220 232;
  --color-zinc-300: 230 190 208;
  --color-zinc-400: 200 150 172;
  --color-zinc-500: 170 120 140;
  --color-zinc-600: 140 96 116;
  --color-zinc-700: 110 60 84;
  --color-zinc-800: 92 44 68;
  --color-zinc-900: 60 30 46;
  --color-zinc-950: 26 12 20;
  --coffee-glow: 255 110 160;
  --color-star: 255 110 160;
}

:root[data-palette="pink"][data-theme="light"] {
  --color-brand: 184 20 86;
  --color-bg: 250 222 232;
  --color-fg: 61 36 48;
  --color-border: 240 190 210;
  --color-panel: 253 240 245;
  --color-panelHeader: 248 207 222;
  --color-cpu: 30 100 170;
  --color-mem: 184 20 86;
  --color-disk: 110 70 180;
  --color-net: 150 30 130;
  --color-temp: 180 30 30;
  --color-dim: 122 70 92;
  --color-zinc-50: 40 20 30;
  --color-zinc-100: 61 36 48;
  --color-zinc-200: 78 48 62;
  --color-zinc-300: 92 58 74;
  --color-zinc-400: 104 66 84;
  --color-zinc-500: 115 72 92;
  --color-zinc-600: 122 70 92;
  --color-zinc-700: 230 160 188;
  --color-zinc-800: 240 190 210;
  --color-zinc-900: 248 214 226;
  --color-zinc-950: 253 240 245;
  --coffee-glow: 184 20 86;
  --color-star: 184 20 86;
}

/* Bridge GoBlog's built-in variables to phatpham.work's active theme */
html {
  --background: rgb(var(--color-bg));
  --primary: rgb(var(--color-fg));
  background-color: rgb(var(--color-bg));
  color: rgb(var(--color-fg));
  font-family: Inter, system-ui, -apple-system, sans-serif;
  scrollbar-color: rgb(var(--color-zinc-700)) rgb(var(--color-bg));
  scroll-behavior: smooth;
}

body {
  background-color: rgb(var(--color-bg)) !important;
  color: rgb(var(--color-fg)) !important;
  font-family: Inter, system-ui, -apple-system, sans-serif !important;
  max-width: none !important;
  margin: 0 !important;
  padding: 0 !important;
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  -webkit-font-smoothing: antialiased;
  -moz-osx-font-smoothing: grayscale;
}

::selection {
  background: rgb(var(--color-brand)) !important;
  color: rgb(var(--color-bg)) !important;
}

@keyframes pf-blink {
  0%, 100% { opacity: 1; }
  50% { opacity: 0; }
}

.pf-c-brand { color: rgb(var(--color-brand)); }
.pf-c-host { color: rgb(var(--color-zinc-300)); }
.pf-c-path { color: rgb(var(--color-cpu)); }
.pf-c-cpu { color: rgb(var(--color-cpu)); }
.pf-c-mem { color: rgb(var(--color-mem)); }
.pf-cursor {
  color: rgb(var(--color-brand));
  margin-left: 2px;
  animation: pf-blink 1.1s step-end infinite;
}

@media (prefers-reduced-motion: reduce) {
  html { scroll-behavior: auto; }
  .pf-cursor { animation: none; }
}

/* Sticky btop Header (1:1 with phatpham.work) */
.pf-header {
  position: sticky;
  top: 0;
  z-index: 50;
  width: 100%;
  background-color: rgb(var(--color-bg));
  border-bottom: 1px solid rgb(var(--color-zinc-800));
  padding: 0 !important;
}

.pf-nav {
  max-width: 80rem;
  margin: 0 auto;
  display: flex;
  align-items: stretch;
  justify-content: space-between;
  border-left: 1px solid rgb(var(--color-zinc-800));
  border-right: 1px solid rgb(var(--color-zinc-800));
}

.pf-nav-left {
  display: flex;
  align-items: stretch;
  min-width: 0;
}

.pf-brand-box {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.5rem 0.75rem;
  background-color: rgb(var(--color-zinc-900) / 0.45);
  border-right: 1px solid rgb(var(--color-zinc-800));
  text-decoration: none !important;
  min-width: 0;
}

.pf-brand-dot {
  width: 0.5rem;
  height: 0.5rem;
  flex-shrink: 0;
  background-color: rgb(var(--color-brand));
}

.pf-brand-text {
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 0.75rem;
  color: rgb(var(--color-zinc-400));
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.pf-telemetry {
  display: none;
  align-items: center;
  gap: 1rem;
  padding: 0.5rem 0.75rem;
  border-right: 1px solid rgb(var(--color-zinc-800));
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 0.75rem;
  color: rgb(var(--color-zinc-500));
}

@media (min-width: 1200px) {
  .pf-telemetry { display: flex; }
}

.pf-nav-links {
  display: none;
  align-items: center;
}

@media (min-width: 860px) {
  .pf-nav-links { display: flex; }
}

.pf-nav-link {
  white-space: nowrap;
  padding: 0.35rem 0.75rem;
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 0.75rem;
  color: rgb(var(--color-zinc-500)) !important;
  text-decoration: none !important;
  transition: color 0.15s ease, background-color 0.15s ease;
}

.pf-nav-link:hover {
  color: rgb(var(--color-brand)) !important;
}

.pf-nav-link.is-active {
  color: rgb(var(--color-brand)) !important;
  background-color: rgb(var(--color-zinc-900));
}

.pf-nav-right {
  display: flex;
  align-items: stretch;
  flex-shrink: 0;
}

.pf-icon-cell {
  position: relative;
  display: inline-flex;
  width: 2.75rem;
  height: 2.75rem;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: none;
  border-left: 1px solid rgb(var(--color-zinc-800)) !important;
  background: transparent !important;
  color: rgb(var(--color-zinc-500)) !important;
  cursor: pointer;
  transition: color 0.15s ease;
}

.pf-icon-cell:hover,
.pf-icon-cell:focus-within {
  color: rgb(var(--color-brand)) !important;
}

.pf-lang-toggle {
  display: inline-flex;
  align-items: center;
  gap: 1px;
  padding: 0 0.5rem;
  border-left: 1px solid rgb(var(--color-zinc-800));
}

.pf-lang-option {
  min-width: 2rem;
  height: 1.6rem;
  padding: 0 0.4rem !important;
  border: 1px solid rgb(var(--color-zinc-800)) !important;
  background: transparent !important;
  color: rgb(var(--color-zinc-500)) !important;
  font-family: "JetBrains Mono", ui-monospace, monospace !important;
  font-size: 0.68rem !important;
  font-weight: 700;
  line-height: 1 !important;
  cursor: pointer;
  transition: color 0.15s ease, background-color 0.15s ease, border-color 0.15s ease;
}

.pf-lang-option:hover {
  color: rgb(var(--color-brand)) !important;
  border-color: rgb(var(--color-brand)) !important;
}

.pf-lang-option[aria-pressed="true"] {
  background: rgb(var(--color-brand)) !important;
  border-color: rgb(var(--color-brand)) !important;
  color: rgb(var(--color-bg)) !important;
  cursor: default;
}

.pf-svg {
  width: 1rem;
  height: 1rem;
}

.pf-theme-select {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  cursor: pointer;
  appearance: none;
  margin: 0 !important;
}

.pf-mobile-btn {
  display: inline-flex;
}

@media (min-width: 860px) {
  .pf-mobile-btn { display: none; }
}

.pf-mobile-menu {
  border-top: 1px solid rgb(var(--color-zinc-800));
  background-color: rgb(var(--color-bg));
}

.pf-mobile-link {
  display: block;
  padding: 0.65rem 1rem;
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 0.8125rem;
  color: rgb(var(--color-zinc-400)) !important;
  text-decoration: none !important;
  border-bottom: 1px solid rgb(var(--color-zinc-900));
}

.pf-mobile-link:hover,
.pf-mobile-link.is-active {
  color: rgb(var(--color-brand)) !important;
  background-color: rgb(var(--color-zinc-900));
}

.pf-admin-bar {
  border-top: 1px solid rgb(var(--color-zinc-800));
  background-color: rgb(var(--color-panelHeader));
}

.pf-admin-inner {
  max-width: 80rem;
  margin: 0 auto;
  padding: 0.35rem 0.75rem;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.85rem;
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 0.75rem;
}

.pf-admin-tag {
  color: rgb(var(--color-disk));
  font-weight: 600;
}

.pf-admin-inner a {
  color: rgb(var(--color-zinc-400)) !important;
  text-decoration: none !important;
}

.pf-admin-inner a:hover {
  color: rgb(var(--color-brand)) !important;
}

/* Main btop Panel Shell */
.pf-main-panel {
  width: min(56rem, calc(100% - 1.5rem));
  margin: 1.5rem auto 1.25rem auto;
  background-color: rgb(var(--color-panel));
  border: 1px solid rgb(var(--color-border));
  box-sizing: border-box;
  padding: 0 1.5rem 1.75rem 1.5rem;
  flex: 1 0 auto;
}

@media (max-width: 640px) {
  .pf-main-panel {
    width: calc(100% - 1rem);
    margin: 0.75rem auto;
    padding: 0 1rem 1.25rem 1rem;
  }
}

.pf-panel-header {
  margin: 0 -1.5rem 1.5rem -1.5rem;
  padding: 0.45rem 1rem;
  background-color: rgb(var(--color-panelHeader));
  border-bottom: 1px solid rgb(var(--color-border));
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 0.72rem;
  letter-spacing: 0.04em;
}

@media (max-width: 640px) {
  .pf-panel-header {
    margin: 0 -1rem 1.15rem -1rem;
    padding: 0.45rem 0.75rem;
  }
}

.pf-panel-title {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font-weight: 700;
  color: rgb(var(--color-zinc-200));
  text-transform: uppercase;
}

.pf-dot {
  width: 0.45rem;
  height: 0.45rem;
  display: inline-block;
}

.pf-dot-brand {
  background-color: rgb(var(--color-brand));
}

.pf-panel-sub {
  color: rgb(var(--color-zinc-500));
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pf-aux-panel {
  width: min(56rem, calc(100% - 1.5rem));
  margin: 0 auto 1.25rem auto !important;
  background-color: rgb(var(--color-panel));
  border: 1px solid rgb(var(--color-border));
  padding: 1rem 1.5rem;
  box-sizing: border-box;
}

/* Typography, Links, Feed Cards & Post Content */
main a {
  color: rgb(var(--color-brand));
  text-underline-offset: 0.2em;
}

main a:hover {
  color: rgb(var(--color-cpu));
}

main h1,
main h2,
main h3,
main h4 {
  color: rgb(var(--color-zinc-100));
  letter-spacing: -0.015em;
  line-height: 1.3;
}

main h1 a,
main h2 a {
  color: rgb(var(--color-zinc-100)) !important;
  text-decoration: none;
}

main h1 a:hover,
main h2 a:hover {
  color: rgb(var(--color-brand)) !important;
}

main .e-content {
  line-height: 1.75;
  color: rgb(var(--color-fg));
}

main .e-content h2 {
  margin-top: 2.2rem;
  padding-bottom: 0.35rem;
  border-bottom: 1px solid rgb(var(--color-border));
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 1.2rem;
}

main .e-content h2::before {
  content: "// ";
  color: rgb(var(--color-brand));
}

main .e-content h3 {
  margin-top: 1.6rem;
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 1.05rem;
}

hr {
  border: none;
  border-top: 1px solid rgb(var(--color-border));
  margin: 1.25rem 0;
}

/* Feed post cards on index pages */
main.h-feed article.h-entry {
  background-color: rgb(var(--color-zinc-950) / 0.55);
  border: 1px solid rgb(var(--color-border)) !important;
  padding: 1.1rem 1.25rem;
  margin-bottom: 1rem;
  transition: border-color 0.15s ease;
}

main.h-feed article.h-entry:hover {
  border-color: rgb(var(--color-brand) / 0.65) !important;
}

.post-meta,
.pv-meta {
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 0.78rem !important;
  color: rgb(var(--color-zinc-400));
}

.post-meta-row [rel="tag"] {
  display: inline-block;
  padding: 0.1rem 0.45rem;
  margin-right: 0.35rem;
  border: 1px solid rgb(var(--color-border));
  background-color: rgb(var(--color-panelHeader));
  color: rgb(var(--color-cpu)) !important;
  text-decoration: none;
  font-size: 0.72rem;
}

.post-meta-row [rel="tag"]:hover {
  border-color: rgb(var(--color-brand));
  color: rgb(var(--color-brand)) !important;
}

/* Code, Inline Code & Palette-Adaptive Chroma Highlighting */
code,
pre,
.monospace,
textarea.monospace {
  font-family: "JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace !important;
}

main :not(pre) > code {
  background-color: rgb(var(--color-panelHeader)) !important;
  color: rgb(var(--color-cpu)) !important;
  border: 1px solid rgb(var(--color-border));
  padding: 0.12em 0.4em;
  border-radius: 0;
  font-size: 0.875em;
}

mark {
  background-color: rgb(var(--color-disk) / 0.25) !important;
  color: rgb(var(--color-fg)) !important;
  padding: 0.05em 0.25em;
}

main pre,
pre.c-chroma {
  background-color: rgb(var(--color-zinc-950)) !important;
  color: rgb(var(--color-fg)) !important;
  border: 1px solid rgb(var(--color-border)) !important;
  border-radius: 0 !important;
  padding: 1rem 1.15rem !important;
  overflow-x: auto;
  line-height: 1.6;
  font-size: 0.86rem;
}

/* Map Chroma syntax classes to active phatpham.work palette tokens (works in ALL 14 dark+light themes) */
.c-chroma .c-c,
.c-chroma .c-ch,
.c-chroma .c-cm,
.c-chroma .c-c1,
.c-chroma .c-cs,
.c-chroma .c-cp,
.c-chroma .c-cpf {
  color: rgb(var(--color-dim)) !important;
  font-style: italic;
}
.c-chroma .c-k,
.c-chroma .c-kc,
.c-chroma .c-kd,
.c-chroma .c-kn,
.c-chroma .c-kp,
.c-chroma .c-kr,
.c-chroma .c-ow {
  color: rgb(var(--color-temp)) !important;
}
.c-chroma .c-kt,
.c-chroma .c-nc,
.c-chroma .c-nn,
.c-chroma .c-nb,
.c-chroma .c-bp {
  color: rgb(var(--color-cpu)) !important;
}
.c-chroma .c-nf,
.c-chroma .c-fm,
.c-chroma .c-na,
.c-chroma .c-nd,
.c-chroma .c-ne {
  color: rgb(var(--color-mem)) !important;
}
.c-chroma .c-s,
.c-chroma .c-sa,
.c-chroma .c-sb,
.c-chroma .c-sc,
.c-chroma .c-dl,
.c-chroma .c-sd,
.c-chroma .c-s2,
.c-chroma .c-se,
.c-chroma .c-sh,
.c-chroma .c-si,
.c-chroma .c-sx,
.c-chroma .c-sr,
.c-chroma .c-s1,
.c-chroma .c-ss {
  color: rgb(var(--color-disk)) !important;
}
.c-chroma .c-m,
.c-chroma .c-mb,
.c-chroma .c-mf,
.c-chroma .c-mh,
.c-chroma .c-mi,
.c-chroma .c-il,
.c-chroma .c-mo {
  color: rgb(var(--color-net)) !important;
}
.c-chroma .c-o,
.c-chroma .c-p,
.c-chroma .c-n,
.c-chroma .c-nx,
.c-chroma .c-nv {
  color: rgb(var(--color-fg)) !important;
}

/* Forms, Buttons, Tables & Blockquotes */
button,
.button,
input,
textarea,
select {
  background-color: rgb(var(--color-zinc-950));
  color: rgb(var(--color-fg));
  border: 1px solid rgb(var(--color-border));
  border-radius: 0;
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 0.85rem;
  padding: 0.45rem 0.8rem;
}

input[type="submit"],
button[type="submit"],
.actions .button {
  background-color: rgb(var(--color-panelHeader));
  cursor: pointer;
  transition: border-color 0.15s ease, color 0.15s ease;
}

input[type="submit"]:hover,
button:hover,
.button:hover {
  border-color: rgb(var(--color-brand));
  color: rgb(var(--color-brand));
}

button:focus-visible,
.button:focus-visible,
input:focus-visible,
textarea:focus-visible,
select:focus-visible {
  outline: 1px solid rgb(var(--color-brand)) !important;
  border-color: rgb(var(--color-brand));
}

blockquote {
  border-left: 3px solid rgb(var(--color-brand)) !important;
  background-color: rgb(var(--color-panelHeader) / 0.5);
  padding: 0.65rem 1rem !important;
  margin: 1.25rem 0;
  color: rgb(var(--color-zinc-300));
}

main table {
  display: table !important;
  width: 100%;
  border-collapse: collapse;
  margin: 1.25rem 0;
  white-space: normal;
}

main th {
  background-color: rgb(var(--color-panelHeader));
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 0.8rem;
}

main th,
main td {
  border: 1px solid rgb(var(--color-border)) !important;
  padding: 0.5rem 0.75rem !important;
}

/* btop Shortcut Footer (1:1 with phatpham.work) */
.pf-footer {
  width: 100%;
  margin-top: auto;
  border-top: 1px solid rgb(var(--color-zinc-800)) !important;
  background-color: rgb(var(--color-bg));
  padding: 0 !important;
}

.pf-footer-inner {
  max-width: 80rem;
  margin: 0 auto;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  border-left: 1px solid rgb(var(--color-zinc-800));
  border-right: 1px solid rgb(var(--color-zinc-800));
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 0.75rem;
  color: rgb(var(--color-zinc-500));
}

.pf-footer-copy {
  padding: 0.6rem 0.85rem;
}

.pf-footer-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
}

.pf-footer-actions a {
  padding: 0.6rem 0.85rem;
  border-left: 1px solid rgb(var(--color-zinc-800));
  color: rgb(var(--color-zinc-500)) !important;
  text-decoration: none !important;
  transition: color 0.15s ease;
}

.pf-footer-actions a:hover {
  color: rgb(var(--color-brand)) !important;
}
`
