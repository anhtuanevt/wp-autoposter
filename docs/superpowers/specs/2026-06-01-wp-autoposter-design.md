# WP Autoposter — Design Spec

**Date:** 2026-06-01  
**Stack:** Go 1.22 · robfig/cron · SQLite (mattn/go-sqlite3) · chi router · HTMX + Tailwind CDN  
**Deploy:** Local hoặc VPS (single binary)

---

## 1. Project Structure

```
wp-autoposter/
├── main.go
├── config/config.go
├── db/db.go
├── models/
│   ├── site.go
│   ├── post.go
│   └── history.go
├── scheduler/scheduler.go
├── wordpress/
│   ├── client.go
│   ├── media.go
│   └── post.go
├── parser/parser.go
├── web/
│   ├── handlers.go
│   └── templates/
│       ├── layout.html
│       ├── sites.html
│       ├── queue.html
│       ├── history.html
│       └── logs.html
├── config.yaml
└── data/wp-autoposter.db
```

---

## 2. Markdown Frontmatter Format

```yaml
---
title: "Tiêu đề bài"
site: my-blog
status: publish
scheduled: 2026-06-05 09:00   # để trống = queue tự động
categories: [AI, Marketing]
tags: [chatgpt, tips]
slug: ""                       # để trống = auto từ title

cta:
  text: "Dùng thử →"
  url: "https://example.com"
  style: button                # button | text

featured_image: ./images/cover.png
---
```

**Image rules:**
- `./path` → upload lên WP Media Library → replace bằng WP URL
- `https://...` → giữ nguyên
- `featured_image` → set thumbnail

**CTA** được append cuối content dưới dạng HTML block.

---

## 3. Web UI — 4 màn hình

| Route | Chức năng |
|-------|-----------|
| `/sites` | Danh sách WP sites + ping status |
| `/queue` | Queue bài chờ đăng, add/cancel/retry |
| `/history` | Bài đã post thành công + link WP |
| `/logs` | Live log stream qua SSE |

---

## 4. config.yaml

```yaml
server:
  port: 8080

queue:
  interval_minutes: 120

sites:
  - key: my-blog
    name: "Blog Chính"
    url: https://myblog.com
    username: bruce
    app_password: xxxx-xxxx-xxxx
```

---

## 5. Scheduler Logic

- Tick mỗi 1 phút
- Lấy jobs `status=pending AND scheduled_at <= now()`
- Flow: parse .md → upload ảnh → replace paths → append CTA → POST WP API
- OK → `status=done` + lưu WP URL
- Lỗi → `status=failed` + lưu error (retry thủ công qua UI)

**Hai chế độ:**
- Specific time: `scheduled` trong frontmatter
- Queue auto: không có `scheduled` → tính = giờ bài trước + `interval_minutes`

---

## 6. WP Authentication

Application Passwords (WP 5.6+) — không cần plugin.  
API endpoint: `POST /wp-json/wp/v2/posts`  
Media: `POST /wp-json/wp/v2/media`
