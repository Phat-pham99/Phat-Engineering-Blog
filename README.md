# phatpham.work/blog — Go + SQLite Engineering Blog

Self-hosted engineering blog mounted at **https://phatpham.work/blog**, seamlessly integrated with the parent `btop`-inspired portfolio at **https://phatpham.work** (`Phat-pham99/Phat-pham99.github.io`).

Powered by **[GoBlog](https://github.com/jlelse/GoBlog)** (Go + SQLite + FTS5) behind **Caddy 2**, extended with three runtime Go plugins (`iXGo`) and a pure-Go two-way Markdown sync CLI.

## Seamless Visual & Theme Persistence with `https://phatpham.work`

Because both `/` (Portfolio) and `/blog` (GoBlog) are served on the **same origin** (`https://phatpham.work`), `plugins/portfoliotheme` shares the **exact same `localStorage` keys and CSS token system** as the React portfolio:

- **`localStorage['portfolio-theme']`**: `'dark'` | `'light'` (with zero-FOUC synchronous `<head>` bootstrap + `prefers-color-scheme` fallback)
- **`localStorage['portfolio-palette']`**: All **7 exact palettes** (`btop`, `monokai`, `gruvbox`, `ayu`, `github`, `green`, `pink`) × Dark & Light (**14 combinations**)
- **Cross-tab live sync**: Switching theme or palette on `phatpham.work` immediately updates `/blog` (including Chroma code blocks and Mermaid diagrams) and vice-versa via `storage` events
- **Shared language preference**: The `EN | VI` toggle writes `localStorage['portfolio-lang']` and opens the matching translation; English is `/blog`, Vietnamese is `/blog/vi`
- **1:1 `btop` TUI chrome**: Sticky `phat@phatpham.work:/blog█` prompt header, `Inter` + `JetBrains Mono` typography, `btop` panel headers (`// POST / ARTICLE`, `// SEARCH / SQLITE FTS5`), and `[p] portfolio · [r] rss · [s] source · [t] top` shortcut footer

## Internationalization

GoBlog is configured as English and Vietnamese blogs in one SQLite database. Translated posts share a `translationkey`, which produces reciprocal `hreflang` links and lets the navbar `EN | VI` toggle open the exact translated article.

```text
/blog        English (default, x-default)
/blog/vi     Tiếng Việt
```

See [I18N.md](I18N.md) for the route map, front matter format, toggle behavior, authoring workflow, SEO output, and existing-database upgrade notes.

## Architecture

```mermaid
flowchart LR
    Visitor["Browser\nShared localStorage\n(portfolio-theme / palette)"] -->|HTTPS 443| Edge["Caddy 2 / Cloudflare\nphatpham.work"]
    Edge -->|"/ , /about , /projects , /assets/*"| Portfolio["React + Vite Portfolio\n(GitHub Pages or /srv/portfolio)"]
    Edge -->|"/blog* , /m/* , /login , /micropub*"| GoBlog["GoBlog Container\n(Go + SQLite FTS5)"]
    GoBlog --> DB[("data/db.sqlite\nPosts, FTS5, Comments, Views")]
    GoBlog --> Plugins["Runtime Go Plugins\n• portfoliotheme (btop UI + 7 palettes)\n• techpost (KaTeX, Mermaid, Copy)\n• pageviews (SQLite Analytics)"]
```

## Repository Layout

- `docker-compose.yml` — Production stack (`goblog` + `caddy`) for `phatpham.work` + `/blog`
- `docker-compose.local.yml` — Local preview stack (`http://localhost:8080/blog`)
- `Caddyfile` — Routes `@goblog` (`/blog*`, media `/m/*`, SHA-256 assets, Micropub/Auth) to `goblog:8080` and all other paths to the React portfolio SPA
- `config/config.yml` — Production GoBlog config (`blogs.en.path: /blog`)
- `config/config.local.yml` — Local preview config (`http://localhost:8080/blog`, with `/` → `/blog` redirect)
- `plugins/portfoliotheme/` — Unifies header, footer, `btop` panels, Chroma syntax colors, and 7-palette `dark`/`light` state with `phatpham.work`
- `plugins/techpost/` — Adds **KaTeX math**, theme-reactive **Mermaid diagrams**, and **Copy** code buttons
- `plugins/pageviews/` — Privacy-friendly **SQLite pageview counter** + `/blog/x/analytics` dashboard
- `tools/blogsync/` — Pure-Go CLI (stdlib only) for IndieAuth PKCE login + two-way Markdown & image sync
- `scripts/sync-portfolio.sh` — Pulls the built static site from `Phat-pham99/Phat-pham99.github.io` into `./portfolio-dist`
- `scripts/backup-sqlite.sh` — Online SQLite `.backup` + media snapshot rotation

---

## 1. Preview Locally (`http://localhost:8080/blog`)

1. Start GoBlog locally:
   ```bash
   make local-up
   ```
2. Set your admin password (if not set yet):
   ```bash
   docker exec -it phat-goblog-local GoBlog --config ./config/config.local.yml setup --username phat --password "CHANGE_ME_STRONG_PASSWORD"
   docker restart phat-goblog-local
   ```
3. Open `http://localhost:8080/blog` (try the palette switcher icon in the top-right navbar!):
   - Login: `http://localhost:8080/login`
   - Live Web Editor: `http://localhost:8080/blog/editor`
   - Settings (Passkeys, TOTP, Menus): `http://localhost:8080/blog/settings`
   - Comments Admin: `http://localhost:8080/blog/comment`
   - SQLite View Analytics: `http://localhost:8080/blog/x/analytics`
4. Authorize `blogsync` and push `content/posts/`:
   ```bash
   make auth BLOG_URL=http://localhost:8080
   make sync BLOG_URL=http://localhost:8080
   ```

---

## 2. Production Deployment (`https://phatpham.work/blog`)

You can integrate `/blog` under `https://phatpham.work` in **two ways** (both keep `/` and `/blog` on the exact same origin so `localStorage` theme/palette persistence works natively):

### Option A (Recommended) — Single VPS with Caddy Serving Both `/` and `/blog`

1. Point `phatpham.work` (`A`/`AAAA`) and `www.phatpham.work` (`CNAME`) to your Linux VPS IP.
2. On your VPS:
   ```bash
   git clone <your-blog-repo-url> /opt/phat-blog
   cd /opt/phat-blog
   cp .env.example .env

   # Pull the built React portfolio from Phat-pham99/Phat-pham99.github.io into ./portfolio-dist
   make pull-portfolio

   # Launch Caddy + GoBlog
   make prod-up

   # Initialize admin credentials + TOTP 2FA
   docker exec -it phat-goblog GoBlog --config ./config/config.yml setup --username phat --password "YOUR_STRONG_PASSWORD" --totp
   docker compose restart goblog
   ```
   *(Whenever you push updates to your portfolio repo, re-run `make pull-portfolio` or trigger it via a GitHub Actions webhook/SSH step.)*

### Option B — Keep `/` on GitHub Pages + Route `/blog` via Cloudflare Origin Rules

Since `phatpham.work` already uses Cloudflare DNS, you can keep GitHub Pages serving `/` untouched and route only GoBlog paths to your VPS:

1. Keep `phatpham.work` (`@`) pointing to GitHub Pages IPs (`185.199.108.153`–`111.153`, **Proxied / Orange Cloud**).
2. Add an `A` record `blog-origin.phatpham.work` → `<YOUR_VPS_IPV4>` (**Proxied / Orange Cloud**, SSL/TLS mode: **Full (Strict)**).
3. In **Cloudflare Dashboard → Rules → Origin Rules**, create a rule **`Route GoBlog to VPS`**:
   - **Expression**:
     ```txt
     (http.request.uri.path eq "/blog") or
     (starts_with(http.request.uri.path, "/blog/")) or
     (starts_with(http.request.uri.path, "/blog.")) or
     (starts_with(http.request.uri.path, "/m/")) or
     (starts_with(http.request.uri.path, "/s/")) or
     (starts_with(http.request.uri.path, "/-")) or
     (starts_with(http.request.uri.path, "/captcha/")) or
     (starts_with(http.request.uri.path, "/profile.")) or
     (starts_with(http.request.uri.path, "/webauthn/")) or
     (starts_with(http.request.uri.path, "/oauth/")) or
     (http.request.uri.path eq "/.well-known/oauth-authorization-server") or
     (starts_with(http.request.uri.path, "/micropub")) or
     (starts_with(http.request.uri.path, "/webmention")) or
     (starts_with(http.request.uri.path, "/notifications")) or
     (http.request.uri.path in {"/login" "/logout" "/reload" "/ping"}) or
     (http.request.uri.path matches "^/[0-9a-f]{64}\\.(css|js|xml)$")
     ```
   - **Destination → Host Header**: Preserve (`phatpham.work`)
   - **Destination → DNS Record**: Override to `blog-origin.phatpham.work`

### Linking the Parent Portfolio (`Phat-pham99.github.io`) to `/blog`

In your portfolio repo (`Phat-pham99/Phat-pham99.github.io`), you can now add a native `<a href="/blog">Blog</a>` link in the top navbar and replace the `"blog / under construction"` hero card with a direct link to `/blog` — theme & palette selections carry over automatically!

---

## 3. Authoring Workflows (Web UI + Local Markdown Sync)

### Workflow A — Web Dashboard (`/blog/editor`)
Log in at `https://phatpham.work/login` (supports Passkeys / WebAuthn + TOTP) and open `https://phatpham.work/blog/editor`.

### Workflow B — Local VS Code / Git Markdown (`tools/blogsync`)
1. Authenticate once:
   ```bash
   make auth BLOG_URL=https://phatpham.work
   # Headless terminal option:
   cd tools/blogsync && go run . auth --url https://phatpham.work --manual
   ```
2. Sync local posts (and relative images) in `content/posts/`:
   ```bash
   make sync BLOG_URL=https://phatpham.work
   ```
3. Pull a web-edited post back into local Markdown:
   ```bash
   cd tools/blogsync && go run . pull --url https://phatpham.work https://phatpham.work/blog/posts/hello-phatpham-work ../../content/posts/hello-phatpham-work.md
   ```

---

## 4. Backups, Off-Site Copies & Annual VPS Migration

### What is backed up

```text
backups/phat-blog-YYYYMMDDTHHMMSSZ/
├── db.sqlite              # consistent SQLite online snapshot (posts, settings, drafts, comments, FTS5, analytics)
├── db.sql                 # GoBlog's latest hourly SQL dump
├── media.tar.gz           # all uploaded images/files from data/media/
├── profileImage           # uploaded profile image (when present)
├── posts-markdown.tar.gz  # portable Markdown export (when production GoBlog is running)
├── manifest.txt           # timestamp, hostname, git revision, SQLite integrity result
└── SHA256SUMS             # checksum of every backup artifact
```

Create a complete backup without taking the blog offline:

```bash
cd /opt/phat-blog
make backup
```

The script uses SQLite's `.backup` API, runs `PRAGMA quick_check`, and retains the latest 14 snapshots. It is safe while GoBlog is serving readers. Schedule it daily:

```bash
crontab -e
# Run daily at 03:15 UTC, keeping the latest 14 snapshots
15 3 * * * cd /opt/phat-blog && /bin/bash ./scripts/backup-sqlite.sh /opt/phat-blog/backups >> /var/log/phat-blog-backup.log 2>&1
```

Keep at least one copy off the VPS, for example an encrypted object-storage bucket or another server:

```bash
LATEST="$(find /opt/phat-blog/backups -mindepth 1 -maxdepth 1 -type d -name 'phat-blog-*' | sort | tail -n 1)"
rsync -aH "$LATEST" backup-user@backup.example.net:/srv/phat-blog-backups/
```

Do not move only the raw `db.sqlite` while GoBlog is running. Always use the generated snapshot; WAL files (`db.sqlite-wal` and `db.sqlite-shm`) are not required in the backup or restore.

### Move to a new VPS

1. On the old VPS, prevent new admin edits, run the final backup, and stop GoBlog:

   ```bash
   cd /opt/phat-blog
   docker compose stop goblog
   make backup
   LATEST="$(find /opt/phat-blog/backups -mindepth 1 -maxdepth 1 -type d -name 'phat-blog-*' | sort | tail -n 1)"
   ```

2. On the new VPS, install Docker, Git, Make, SQLite3, open `22`, `80/tcp`, `443/tcp`, and `443/udp`, then clone the repository and pull the portfolio build:

   ```bash
   git clone <your-blog-repo-url> /opt/phat-blog
   cd /opt/phat-blog
   cp .env.example .env
   make pull-portfolio
   mkdir -p data
   ```

3. Copy the final backup directory from the old VPS to `/tmp/phat-blog-restore` on the new VPS, verify it, and restore the data:

   ```bash
   cd /tmp/phat-blog-restore
   sha256sum -c SHA256SUMS
   sqlite3 db.sqlite 'PRAGMA quick_check;'

   install -m 0600 db.sqlite /opt/phat-blog/data/db.sqlite
   tar -xzf media.tar.gz -C /opt/phat-blog/data
   test -f profileImage && install -m 0600 profileImage /opt/phat-blog/data/profileImage || true
   cp db.sql /opt/phat-blog/data/db.sql
   ```

4. Start the stack on the new VPS, update the DNS `A` record for `phatpham.work` to the new IP, and verify:

   ```bash
   cd /opt/phat-blog
   make prod-up
   docker exec phat-goblog GoBlog --config ./config/config.yml healthcheck
   curl -fsSI https://phatpham.work/blog
   ```

5. Caddy obtains fresh TLS certificates automatically. Its named volumes (`caddy_data` and `caddy_config`) do not need migration unless you specifically want to retain ACME state. Keep the old VPS online but unavailable for public traffic until the new server has been tested; then retire it.

For a lower-risk annual move, reduce the DNS TTL to 300 seconds several hours before migration and switch it only after the backup has been restored and the new GoBlog healthcheck passes.
