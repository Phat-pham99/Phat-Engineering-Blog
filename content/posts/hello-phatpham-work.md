---
title: "Hello from phatpham.work/blog: Go + SQLite Engineering Blog"
blog: en
slug: hello-phatpham-work
section: posts
status: published
visibility: public
translationkey: hello-phatpham-work
tags:
  - golang
  - sqlite
  - architecture
summary: "How phatpham.work/blog integrates GoBlog + SQLite FTS5 behind Caddy while sharing the exact btop theme & 7-palette state with phatpham.work."
---

Welcome to **phatpham.work/blog**! This engineering blog lives alongside the React portfolio at `https://phatpham.work`, sharing the exact `btop` TUI aesthetic and `localStorage` theme/palette state (`portfolio-theme` + `portfolio-palette`), backed by **GoBlog** (Go) and a single **SQLite** (`db.sqlite` + FTS5) database.

## Same-Origin Architecture (`phatpham.work` + `/blog`)

```mermaid
flowchart LR
    Reader["Browser\nlocalStorage: portfolio-theme & palette"] -->|HTTPS 443| Edge["phatpham.work\n(Caddy / Cloudflare)"]
    Edge -->|"/ , /projects , /assets/*"| Portfolio["Portfolio SPA\n(React + Vite + Tailwind)"]
    Edge -->|"/blog* , /m/* , /micropub*"| GoBlog["GoBlog Engine\n(Go + portfoliotheme plugin)"]
    GoBlog --> SQLite[("SQLite + FTS5\ndata/db.sqlite")]
```

## Server-Side Highlighted Go Code

Code blocks are highlighted server-side using Chroma (zero client-side highlighting bundle) with a one-click copy button:

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"time"
)

func queryRecentPosts(ctx context.Context, db *sql.DB, limit int) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	rows, err := db.QueryContext(ctx, `
		SELECT path, published
		FROM posts
		WHERE status = 'published' AND visibility = 'public'
		ORDER BY published DESC
		LIMIT ?`, limit)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var path, published string
		if err := rows.Scan(&path, &published); err != nil {
			return err
		}
		log.Printf("%s (%s)", path, published)
	}
	return rows.Err()
}
```

## Mathematical Notation (KaTeX)

Inline equations like Little's Law $L = \lambda W$ render alongside display equations:

```math
P(X = k) = \frac{\lambda^k e^{-\lambda}}{k!}, \qquad \text{throughput}_{\max} = \frac{N}{R + Z}
```
