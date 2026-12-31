---
title: "Chào mừng đến phatpham.work/blog: Blog kỹ thuật Go + SQLite"
blog: vi
slug: hello-phatpham-work
section: posts
status: published
visibility: public
translationkey: hello-phatpham-work
tags:
  - golang
  - sqlite
  - kien-truc
summary: "Cách phatpham.work/blog kết hợp GoBlog, SQLite FTS5 và Caddy, đồng thời giữ nguyên giao diện cũng như lựa chọn theme của phatpham.work."
---

Đây là trang blog kỹ thuật tại **phatpham.work/blog**. Blog sử dụng **GoBlog** viết bằng **Go**, lưu dữ liệu trong một cơ sở dữ liệu **SQLite** với FTS5 để tìm kiếm toàn văn, và chạy phía sau **Caddy**.

Giao diện blog dùng chung thiết kế `btop`, các bảng màu, chế độ sáng/tối và khóa `localStorage` (`portfolio-theme`, `portfolio-palette`, `portfolio-lang`) với trang portfolio chính.

## Kiến trúc cùng tên miền

```mermaid
flowchart LR
    Reader["Trình duyệt\nportfolio-lang / theme / palette"] -->|HTTPS 443| Edge["phatpham.work\n(Caddy / Cloudflare)"]
    Edge -->|"/ và /assets/*"| Portfolio["Portfolio React + Vite"]
    Edge -->|"/blog/*"| GoBlog["GoBlog Engine\n(Go + SQLite FTS5)"]
    GoBlog --> DB[("data/db.sqlite\nBài viết, bản dịch, bình luận, lượt xem")]
```

## Nội dung dùng Markdown

Bài viết được viết bằng Markdown và YAML front matter. Ví dụ:

```yaml
---
blog: vi
section: posts
slug: hello-phatpham-work
translationkey: hello-phatpham-work
status: published
visibility: public
---
```

Các bản dịch của cùng một bài viết phải dùng chung `translationkey`. GoBlog dùng giá trị này để tạo liên kết `hreflang` giữa phiên bản tiếng Anh, tiếng Việt, tiếng Nhật và tiếng Phần Lan.

## Tìm kiếm và cấu trúc dữ liệu

GoBlog lưu nội dung Markdown trong bảng `posts`, thông tin như tiêu đề và thẻ trong `post_parameters`, còn hình ảnh trong `data/media/`. SQLite FTS5 tạo chỉ mục cho nội dung và giúp trang `/blog/vi/search` tìm kiếm nhanh.

```go
func supportedLanguages() []string {
	return []string{"en", "vi", "ja", "fi"}
}
```
