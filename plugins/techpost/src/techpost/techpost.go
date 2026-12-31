// Package techpost adds KaTeX math, Mermaid diagrams, and copy-code buttons to GoBlog.
package techpost

import (
	"fmt"
	"html"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"go.goblog.app/app/pkgs/bufferpool"
	"go.goblog.app/app/pkgs/htmlbuilder"
	"go.goblog.app/app/pkgs/plugintypes"
)

type plugin struct {
	app plugintypes.App
}

// GetPlugin returns the techpost plugin interfaces for GoBlog's iXGo loader.
func GetPlugin() (
	plugintypes.SetApp,
	plugintypes.AssetInitializer,
	plugintypes.UI2,
	plugintypes.UIFilter,
) {
	p := &plugin{}
	return p, p, p, p
}

func (p *plugin) SetApp(app plugintypes.App) {
	p.app = app
}

func (p *plugin) InitAssets() {
	if p.app == nil {
		return
	}
	if err := p.app.CompileAsset("techpost.css", strings.NewReader(techpostCSS)); err != nil {
		fmt.Println("techpost: failed to compile css:", err.Error())
		return
	}
	if err := p.app.CompileAsset("techpost.js", strings.NewReader(techpostJS)); err != nil {
		fmt.Println("techpost: failed to compile js:", err.Error())
	}
}

// ShouldRender restricts HTML parsing to single-post pages and the live web editor.
func (p *plugin) ShouldRender(rc plugintypes.RenderContext) bool {
	if rc == nil {
		return false
	}
	if rc.GetPost() != nil {
		return true
	}
	if epc, ok := rc.(plugintypes.EditorPageContext); ok && epc.IsEditorPage() {
		return true
	}
	return strings.HasSuffix(rc.GetPath(), "/editor")
}

type fencedBlock struct {
	lang string
	code string
}

// extractSpecialFences finds ```mermaid, ```math, and ```latex blocks in raw post Markdown.
// Chroma v3 highlights mermaid/tex into spans without preserving class="language-mermaid",
// so matching against raw Markdown guarantees lossless diagram and display-math blocks.
func extractSpecialFences(markdown string) []fencedBlock {
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	var out []fencedBlock
	inFence := false
	fenceMarker := ""
	fenceLang := ""
	var buf []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inFence {
			if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
				markerChar := trimmed[0]
				i := 0
				for i < len(trimmed) && trimmed[i] == markerChar {
					i++
				}
				if i >= 3 {
					info := strings.ToLower(strings.TrimSpace(trimmed[i:]))
					if fields := strings.Fields(info); len(fields) > 0 {
						info = fields[0]
					}
					inFence = true
					fenceMarker = trimmed[:i]
					fenceLang = info
					buf = buf[:0]
				}
			}
			continue
		}

		if strings.HasPrefix(trimmed, fenceMarker) && strings.Trim(trimmed, string(fenceMarker[0])) == "" {
			if fenceLang == "mermaid" || fenceLang == "math" || fenceLang == "latex" || fenceLang == "katex" {
				out = append(out, fencedBlock{
					lang: fenceLang,
					code: strings.TrimSpace(strings.Join(buf, "\n")),
				})
			}
			inFence = false
			fenceMarker = ""
			fenceLang = ""
			buf = nil
			continue
		}
		buf = append(buf, line)
	}
	return out
}

func (p *plugin) RenderWithDocument(rc plugintypes.RenderContext, doc *goquery.Document) {
	if p.app == nil || p.app.AssetHash("techpost.css") == "" || p.app.AssetHash("techpost.js") == "" {
		return
	}

	if post := rc.GetPost(); post != nil {
		specials := extractSpecialFences(post.GetContent())
		if len(specials) > 0 {
			used := make([]bool, len(specials))
			doc.Find("main pre").Each(func(_ int, sel *goquery.Selection) {
				txt := strings.TrimSpace(strings.ReplaceAll(sel.Text(), "\r\n", "\n"))
				for i, sp := range specials {
					if used[i] || txt != sp.code {
						continue
					}
					used[i] = true
					if sp.lang == "mermaid" {
						sel.ReplaceWithHtml(`<pre class="mermaid">` + html.EscapeString(sp.code) + `</pre>`)
					} else {
						sel.ReplaceWithHtml(`<div class="math-display">$$` + "\n" + html.EscapeString(sp.code) + "\n" + `$$</div>`)
					}
					break
				}
			})
		}
	}

	bufCSS, bufJS := bufferpool.Get(), bufferpool.Get()
	defer bufferpool.Put(bufCSS, bufJS)

	hbCSS := htmlbuilder.NewHTMLBuilder(bufCSS)
	hbCSS.WriteElementOpen("link", "rel", "stylesheet", "href", p.app.AssetPath("techpost.css"))
	doc.Find("head").AppendHtml(bufCSS.String())

	hbJS := htmlbuilder.NewHTMLBuilder(bufJS)
	hbJS.WriteElementOpen("script", "src", p.app.AssetPath("techpost.js"), "integrity", p.app.AssetHash("techpost.js"), "defer", "")
	hbJS.WriteElementClose("script")
	doc.Find("main").AppendHtml(bufJS.String())
}

const techpostCSS = `
.tp-code-wrap {
  position: relative;
}
.tp-copy-btn {
  position: absolute;
  top: 0.45rem;
  right: 0.45rem;
  z-index: 2;
  padding: 0.2rem 0.55rem;
  font-family: "JetBrains Mono", ui-monospace, monospace;
  font-size: 0.7rem;
  line-height: 1.3;
  border-radius: 0;
  border: 1px solid rgb(var(--color-border, 63 63 70));
  background: rgb(var(--color-panelHeader, 26 26 26));
  color: rgb(var(--color-fg, 224 224 224));
  cursor: pointer;
  opacity: 0;
  transition: opacity 0.15s ease, color 0.15s ease, border-color 0.15s ease;
}
.tp-copy-btn:hover {
  border-color: rgb(var(--color-brand, 19 206 102));
  color: rgb(var(--color-brand, 19 206 102));
}
.tp-code-wrap:hover .tp-copy-btn,
.tp-copy-btn:focus {
  opacity: 1;
}
pre.mermaid {
  background: transparent !important;
  border: 1px dashed rgb(var(--color-border, 63 63 70)) !important;
  text-align: center;
  padding: 1rem 0.5rem !important;
}
.math-display {
  overflow-x: auto;
  padding: 0.5rem 0;
}
`

const techpostJS = `
(function () {
  var KATEX_CSS = 'https://cdn.jsdelivr.net/npm/katex@0.16.21/dist/katex.min.css';
  var KATEX_JS = 'https://cdn.jsdelivr.net/npm/katex@0.16.21/dist/katex.min.js';
  var KATEX_AUTORENDER = 'https://cdn.jsdelivr.net/npm/katex@0.16.21/dist/contrib/auto-render.min.js';
  var MERMAID_JS = 'https://cdn.jsdelivr.net/npm/mermaid@11/dist/mermaid.min.js';

  var MERMAID_PREFIXES = [
    'graph ', 'graph\n', 'flowchart ', 'flowchart\n',
    'sequenceDiagram', 'classDiagram', 'stateDiagram',
    'erDiagram', 'gantt', 'pie', 'gitGraph', 'mindmap',
    'timeline', 'quadrantChart', 'C4Context', 'architecture-beta'
  ];

  var loadingScripts = {};
  function loadScript(src) {
    if (loadingScripts[src]) return loadingScripts[src];
    loadingScripts[src] = new Promise(function (resolve, reject) {
      var s = document.createElement('script');
      s.src = src;
      s.defer = true;
      s.onload = resolve;
      s.onerror = reject;
      document.head.appendChild(s);
    });
    return loadingScripts[src];
  }

  function ensureStylesheet(href) {
    if (document.querySelector('link[href="' + href + '"]')) return;
    var link = document.createElement('link');
    link.rel = 'stylesheet';
    link.href = href;
    document.head.appendChild(link);
  }

  function looksLikeMermaid(text) {
    var trimmed = text.trim();
    for (var i = 0; i < MERMAID_PREFIXES.length; i++) {
      if (trimmed.indexOf(MERMAID_PREFIXES[i]) === 0) return true;
    }
    return false;
  }

  function upgradeMermaidBlocks(root) {
    var blocks = root.querySelectorAll('pre > code.language-mermaid');
    blocks.forEach(function (code) {
      var pre = code.parentElement;
      var m = document.createElement('pre');
      m.className = 'mermaid';
      m.textContent = code.textContent;
      pre.replaceWith(m);
    });

    // Editor live preview fallback when Chroma highlights mermaid without language-mermaid
    if (window.location.pathname.indexOf('/editor') !== -1) {
      root.querySelectorAll('pre:not(.mermaid)').forEach(function (pre) {
        var txt = pre.textContent || '';
        if (looksLikeMermaid(txt)) {
          var m = document.createElement('pre');
          m.className = 'mermaid';
          m.textContent = txt.trim();
          pre.replaceWith(m);
        }
      });
    }
  }

  function attachCopyButtons(root) {
    root.querySelectorAll('pre:not(.mermaid)').forEach(function (pre) {
      if (pre.parentElement && pre.parentElement.classList.contains('tp-code-wrap')) return;
      var code = pre.querySelector('code');
      if (!code) return;

      var wrap = document.createElement('div');
      wrap.className = 'tp-code-wrap';
      pre.parentNode.insertBefore(wrap, pre);
      wrap.appendChild(pre);

      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'tp-copy-btn';
      btn.textContent = 'Copy';
      btn.addEventListener('click', function () {
        var raw = code.innerText || code.textContent || '';
        navigator.clipboard.writeText(raw).then(function () {
          btn.textContent = 'Copied!';
          setTimeout(function () { btn.textContent = 'Copy'; }, 1600);
        });
      });
      wrap.appendChild(btn);
    });
  }

  function isDarkTheme() {
    var dt = document.documentElement.dataset.theme;
    if (dt === 'dark') return true;
    if (dt === 'light') return false;
    return !!(window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
  }

  function renderMermaidIfNeeded(root, forceReset) {
    upgradeMermaidBlocks(root);
    var allNodes = root.querySelectorAll('pre.mermaid');
    if (!allNodes.length) return;

    allNodes.forEach(function (node) {
      if (!node.getAttribute('data-mermaid-src')) {
        node.setAttribute('data-mermaid-src', node.textContent || '');
      } else if (forceReset) {
        node.removeAttribute('data-processed');
        node.textContent = node.getAttribute('data-mermaid-src');
      }
    });

    var nodes = root.querySelectorAll('pre.mermaid:not([data-processed])');
    if (!nodes.length) return;

    loadScript(MERMAID_JS).then(function () {
      window.mermaid.initialize({
        startOnLoad: false,
        theme: isDarkTheme() ? 'dark' : 'default',
        securityLevel: 'strict'
      });
      window.mermaid.run({ nodes: nodes });
    }).catch(function () {});
  }

  function hasMathMarkers(root) {
    if (root.querySelector('.math-display')) return true;
    var text = root.textContent || '';
    return text.indexOf('$') !== -1 || text.indexOf('\\(') !== -1 || text.indexOf('\\[') !== -1;
  }

  function renderMathIfNeeded(root) {
    if (!hasMathMarkers(root)) return;
    ensureStylesheet(KATEX_CSS);
    loadScript(KATEX_JS)
      .then(function () { return loadScript(KATEX_AUTORENDER); })
      .then(function () {
        if (typeof window.renderMathInElement !== 'function') return;
        window.renderMathInElement(root, {
          delimiters: [
            { left: '$$', right: '$$', display: true },
            { left: '\\[', right: '\\]', display: true },
            { left: '$', right: '$', display: false },
            { left: '\\(', right: '\\)', display: false }
          ],
          ignoredTags: ['script', 'noscript', 'style', 'textarea', 'pre', 'code'],
          throwOnError: false
        });
      }).catch(function () {});
  }

  function enhance(root) {
    if (!root) return;
    renderMermaidIfNeeded(root, false);
    attachCopyButtons(root);
    renderMathIfNeeded(root);
  }

  var mainEl = document.querySelector('main') || document.body;
  enhance(mainEl);

  window.addEventListener('portfoliotheme:change', function () {
    renderMermaidIfNeeded(mainEl, true);
  });

  // Re-run enhancements inside GoBlog's WebSocket live editor preview
  ['post-preview', 'update-preview', 'preview'].forEach(function (id) {
    var preview = document.getElementById(id);
    if (preview && typeof MutationObserver !== 'undefined') {
      var timer = null;
      var obs = new MutationObserver(function () {
        clearTimeout(timer);
        timer = setTimeout(function () { enhance(preview); }, 220);
      });
      obs.observe(preview, { childList: true, subtree: true });
    }
  });
})();
`
