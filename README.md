# Reader Go

English | [简体中文](README_ZH.md)

A modern, high-performance, self-hosted web reading service built with Go + Vue 3 + TypeScript. Pre-built multi-architecture Docker images (`linux/amd64`, `linux/arm64`) embed the compiled frontend into a single Go binary—no Node.js or JVM runtime is required in production.

---

## Appearance and offline reading

The app follows the system by default. Toggle the palette on the sign-in page or shelf, set a schedule in your profile, or choose a separate reader theme. For offline startup, open the app online over HTTPS or localhost in a browser with Service Worker support and finish downloading the book from its details page. Since v0.0.38, offline books are account-specific: download older caches again. Signing out or session expiry clears local books, not server copies.

## Key Features

### 1. Immersive Modern Reading Experience
- **Fine-Grained Typography**: Multiple curated reading themes (Day, Sepia, Soft Green, Night Dark), font family selection, stepless font-size scaling, and line-height/margin tuning.
- **Dual Reading Modes**: Horizontal paginated slide mode (optimized for mobile touch ergonomics) and continuous vertical scroll mode.
- **Pure Frontend Speech Synthesizer (TTS)**: Built-in browser-native Web Speech API reader with voice selection, rate and pitch controls, auto-advancing reading loop, and background playback controls without external paid API costs.
- **Content Purification & Formatting**: Integrated text purification rule engine and paragraph normalizer supporting regular expression cleaning to filter out ads, watermarks, and noisy text.
- **Simplified / Traditional Chinese Conversion**: Seamless on-the-fly Chinese script conversion (Original / Simplified / Traditional).
- **Automatic Chapter Sub-page Pagination**: When a chapter spans multiple sub-pages, the engine automatically traverses and merges all parts into a coherent single-chapter read.
- **Dual-Tier High-Speed Caching**: Local server-side filesystem chapter caching (`cache/books/...`) combined with client browser-native IndexedDB offline caching.
- **One-Click Source Switching**: Instantly swap book sources with reading progress preserved and live source update status.

### 2. High-Performance Source Rule Engine
- **Universal Rule Parsers**: Complete support for CSS selectors, XPath 1.0, JSONPath queries, and multi-stage regex cleaning pipelines.
- **Isolated JavaScript Sandbox**: Built-in isolated JS runtime for complex dynamic calculations, decryptors, and custom extraction logic.
- **Smart Protocol Adaptation**: Native handling for GET/POST requests, custom headers, and automatic GBK/UTF-8 encoding detection.
- **Per-User Isolated Sources**: Each user maintains their own independent source rules with JSON batch import/export capabilities.
- **Streaming Search (SSE)**: Server-Sent Events stream live search results concurrently across multiple sources, displaying the first findings in milliseconds.

### 3. Smooth & Instant UI Transitions
- **Zero Blank Screen Flash on Bookshelf**: Module-level memory caching and silent background refresh render the bookshelf immediately upon exit from the reader without skeleton flashing.
- **Persistent Search View**: KeepAlive state preservation across navigation keeps search keywords, active filters, and scroll position intact.
- **Mobile-First Aesthetic**: Modern, responsive layout across phones, tablets, and wide desktop displays.

### 4. Robust Security & Administration
- **Bootstrap Token Onboarding**: No public registration and no default credentials; initial administrator setup requires an explicit setup token.
- **Discreet Admin Console**: Authenticated administrators tap the version badge 5 times consecutively to reveal management tools; all endpoints strictly enforce server-side authorization.
- **Audit Logging & Health Probes**: Comprehensive operational audit trail and `/health/live` / `/health/ready` Kubernetes-style probes.
- **Silent Update Notification Bell**: Periodically checks GitHub Releases (6-hour in-memory cache) and shows a subtle red dot on the notification bell only when a newer version is available; completely silent otherwise (disable via `READER_UPDATE_CHECK=false`).

### 5. Dual Database Persistence Support
- **External MySQL 8.0+**: Robust transactional engine designed for multi-user production environments.
- **Embedded SQLite**: Single-file, zero-configuration local database for personal deployments.

---

## Deployment Guide

Official multi-architecture images (`linux/amd64` and `linux/arm64`) are published to GitHub Container Registry (GHCR):

- **Official image**: `ghcr.io/shiyebushihua/reader-go:latest` (pinning an explicit version such as `:0.0.39` is recommended for production)
- **China mainland mirror**: `ghcr.1ms.run/shiyebushihua/reader-go:latest` (or `:0.0.39`)
- **All releases**: [GitHub Releases](https://github.com/shiyebushihua/reader-go/releases) · [GHCR Packages](https://github.com/shiyebushihua/reader-go/pkgs/container/reader-go)

> Generate a random `READER_SETUP_TOKEN` (at least 24 characters) before first launch, e.g. `openssl rand -hex 24`.

### Option 1: Quick Start with Single Container (Built-in SQLite)

Zero external database required—ideal for personal hosting:

```bash
docker run -d \
  --name reader-go \
  --restart unless-stopped \
  --init \
  --cap-drop=ALL \
  --security-opt=no-new-privileges:true \
  --memory=512m \
  --log-driver json-file --log-opt max-size=10m --log-opt max-file=3 \
  -p 8081:8080 \
  -v $(pwd)/reader-data:/data \
  -e READER_DB_DRIVER=sqlite \
  -e READER_PUBLIC_URL=http://your-server-ip:8081 \
  -e READER_COOKIE_SECURE=false \
  -e READER_SETUP_TOKEN=replace_with_at_least_24_char_random_token \
  ghcr.io/shiyebushihua/reader-go:latest
```

> Behind an HTTPS reverse proxy, set `READER_PUBLIC_URL=https://reader.example.com` and `READER_COOKIE_SECURE=true`.

### Option 2: Docker Compose (Recommended for Production)

1. **`compose.yaml`**:
```yaml
services:
  reader:
    # Pin a release tag for predictable upgrades and rollbacks (or swap ghcr.io for ghcr.1ms.run in mainland China)
    image: ghcr.io/shiyebushihua/reader-go:0.0.43
    container_name: reader-go
    restart: unless-stopped
    init: true
    cap_drop:
      - ALL
    security_opt:
      - no-new-privileges:true
    mem_limit: 512m
    logging:
      driver: json-file
      options:
        max-size: "10m"
        max-file: "3"
    ports:
      - "8081:8080"
    environment:
      READER_HTTP_ADDR: ":8080"
      READER_DATA_DIR: "/data"
      READER_PUBLIC_URL: "https://reader.example.com"
      READER_COOKIE_SECURE: "true"
      READER_SETUP_TOKEN: "your_random_bootstrap_token_minimum_24_chars"
      # Embedded SQLite (uncomment below and remove MySQL vars if you prefer zero-DB setup):
      # READER_DB_DRIVER: "sqlite"
      # External MySQL 8.0+:
      READER_DB_DRIVER: "mysql"
      READER_DB_HOST: "127.0.0.1"
      READER_DB_PORT: "3306"
      READER_DB_NAME: "reader"
      READER_DB_USER: "reader"
      READER_DB_PASSWORD: "your_mysql_password"
    volumes:
      - ./data:/data
```

2. **Pull and start**:
```bash
docker compose pull
docker compose up -d
```

3. **Bootstrap setup**:
Open the home page in a browser, enter your `READER_SETUP_TOKEN`, and create the initial administrator account.

### Upgrading & Rollback

- **Upgrade**: Bump the version tag in `compose.yaml` (e.g. `0.0.40`) and run:
  ```bash
  docker compose pull && docker compose up -d
  ```
- **Rollback**: Switch the tag back to the previous version (e.g. `0.0.39`) and run `docker compose up -d`. All books and progress live in `/data` and your database.

---

## Configuration Reference

| Environment Variable | Default | Required | Description |
| :--- | :--- | :---: | :--- |
| `READER_HTTP_ADDR` | `:8080` | No | Listening address and port |
| `READER_DATA_DIR` | `/data` | No | Persistent directory for book content and cache |
| `READER_PUBLIC_URL` | — | **Yes** | Public browser origin for CSRF and Origin validation |
| `READER_COOKIE_SECURE` | `true` | No | Enforces secure HTTPS cookies |
| `READER_SETUP_TOKEN` | — | First run | Initial administrator bootstrap token (>= 24 chars) |
| `READER_DB_DRIVER` | `mysql` | No | Database driver: `mysql` or `sqlite` |
| `READER_DB_HOST` | `127.0.0.1` | If MySQL | MySQL host |
| `READER_DB_PORT` | `3306` | No | MySQL port |
| `READER_DB_NAME` | — | If MySQL | MySQL database name |
| `READER_DB_USER` | — | If MySQL | MySQL username |
| `READER_DB_PASSWORD` | — | If MySQL | MySQL password |
| `READER_UPDATE_CHECK` | `true` | No | Enable background version update check (`false` for air-gapped environments) |
| `READER_UPDATE_REPO` | `shiyebushihua/reader-go` | No | GitHub repository (`owner/repo`) queried for latest releases |
| `READER_CACHE_CONCURRENCY` | `8` | No | Concurrent worker count for server-side batch chapter caching (`1`–`16`) |

---

## License

Licensed under **GPL-3.0-or-later**; see [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
