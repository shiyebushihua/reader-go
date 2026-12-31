# Changelog

All notable changes to the Reader Go project will be documented in this file.

## [v0.0.44] - 2026-12-31

- Share active admin-imported book sources automatically with all reader accounts (including newly created users) across source listing, search, source switching, and chapter fetching, while keeping shared sources read-only for non-admin users and allowing personal overrides.
- Format reader and TOC chapter titles with a clean space between chapter numbers and chapter names (e.g. `第21章开启地狱之门` -> `第21章 开启地狱之门`) and align the top reader chapter indicator with the actual chapter heading instead of mismatched raw index numbers.

## [v0.0.43] - 2026-12-24

- Run incremental schema upgrades (`EnsureSchema`) automatically on startup even when `schema_migrations` is already at version `1`, fixing `Unknown column 'b.is_private'` when upgrading existing MySQL/SQLite databases from `<= v0.0.41`.

## [v0.0.42] - 2026-12-23

- Upgrade chapter caching to bounded concurrent worker pools on both backend (default 8 workers, configurable via `READER_CACHE_CONCURRENCY`, 4-worker prefetch, atomic disk writes, in-flight deduplication) and frontend (default 6 concurrent fetches with `?prefetch=0`, abort support, retry and per-chapter fault tolerance).
- Add bookshelf Privacy Space (隐私空间) protected by the user's account password (`GET/POST /api/v1/vault/*`, `books.is_private` auto-migration for MySQL/SQLite, server-side `VAULT_LOCKED` enforcement, offline cache leak prevention, and a discreet shelf entry icon).

## [v0.0.41] - 2026-12-14

- Stabilize tab navigation, preserve scroll positions across views, and keep book content visible during background loads.

## [v0.0.40] - 2026-12-14

- Add silent version update notification bell (desktop sidebar & mobile profile/bottom-nav red dot) backed by cached GitHub Release comparison (`GET /api/v1/system/update`).
- Refresh Chinese and English READMEs with multi-arch GHCR Docker deployment, mainland China mirror, SQLite quickstart, and versioned upgrade/rollback guides.

## [v0.0.39] - 2026-12-14

- Prevent blank frames and repeated fades when switching primary tabs.
- Keep shelf menu dots and their contrast backing together across themes.

## [v0.0.38] - 2026-12-14

- Redesign recent reading, preserve shelf filters and scroll position, and add density and browsing options.
- Apply system, manual or scheduled appearance before initial render. Improve reader controls, keyboard navigation, search and rankings.
- Preserve the reading anchor across repeated rotations and skip redundant chapter-end pages in slide and scroll modes.
- Precache versioned static resources on HTTPS or localhost for offline startup. Account-specific caches require re-downloading books cached before this version; signing out clears the current account's local books.

## [v0.0.37]

- Persist offline chapter data after IndexedDB commits and retry pending reading positions on reconnect. Conflicts require a choice before overwriting cloud progress.
- Restore text anchors across layout changes and prefetch up to two chapters according to network conditions.
- Reuse shelf data across navigation, show chapter and estimated book progress, and add mobile navigation, batch actions and cache management.
- Include chapter metadata in book responses, update SQLite reading timestamps and remove silent list truncation.
- Add browser regression tests and run frontend tests and Go vet during builds.

## [v0.0.31] - 2026-12-06

### 📱 Mobile Reader Header Restoration
- Restored the `离线已缓存` badge inside the mobile `.reader-floating-header` by increasing header height (`min-height: 68px`) and stacking book title, chapter title (with clean ellipsis), and the cached badge neatly in the center column without overlapping side controls.

---

## [v0.0.30] - 2026-12-06

### 📱 Mobile Reader Header Fix
- Fixed mobile `.reader-floating-header` title overflow and vertical cramping: increased mobile header height (`min-height: 58px`), constrained title & chapter text to `max-width: 100%` with clean ellipsis, and hid the duplicate `离线已缓存` pill in the mobile header bar so left/center/right controls stay cleanly separated.

---

## [v0.0.29] - 2026-12-06

### 🎨 UI & Transition Polish
- **Library Pagination Alignment**: Fixed asymmetric padding and baseline alignment in `.pagination-bar`, unifying height (`36px`) across page-size selector, prev/next buttons, and active page pill on both desktop and mobile.
- **Zero-Flash View Transitions**: Loaded saved reader theme synchronously before first paint (`ReaderView.vue`) and added smooth `viewReveal` / `readerFadeIn` entrance transitions (`180ms–200ms`, respecting `prefers-reduced-motion`).

---

## [v0.0.28] - 2026-12-06

### 🐛 Fixes & Compatibility
- **SQLite Full Compatibility**: Fixed `POST /api/v1/setup` (`GET_LOCK` + single-connection deadlock) and removed unsupported `FOR UPDATE` clauses in SQLite mode (`putProgress`, `updateUser`, `refreshBook`, `changeBookSource`).
- **Import & Routing Fixes**: Fixed local `.txt`/`.epub` upload filename regex, `#/password` overlapping 404 view, `#/search?q=...` query routing & prefill, `BookView` change-source endpoint (`POST /change-source`), and local book source badge (`本地导入`).
- **Offline Test Stability**: Gated live external network test `TestLiveSearch41nr` behind `READER_LIVE_TESTS=1`.

### ⚡ Performance & Reading Experience
- **Faster Book Opening**: Instant IndexedDB hydration for `ReaderView` and `BookView`, cache-first chapter loading with 2-chapter prefetch, and non-blocking secondary metadata requests.
- **Fast Search & Streaming Change Source**: Added lightweight `GET /api/v1/sources?brief=1` (omitting heavy `rule` JSON), enabled immediate search without waiting for source list load, and upgraded Change Source in both Reader and Book Detail to SSE streaming with prominent current-source labeling.
- **Better Diagnostics & Memory**: Improved backend error classification (SQLite duplicates, timeouts, busy DB, per-source SSE failure reasons), switched `getCachedChapterIds` from `getAll()` to `getAllKeys()`, pre-compiled purify regexes, fixed `fullscreenchange` listener leak, and expanded Simplified↔Traditional Chinese dictionary.

### 🎨 UI & Mobile Polish
- Refined external login/setup screen with atmospheric hero, elevated card, and password/token visibility toggles.
- Polished desktop & mobile layouts: single-row scrollable mobile nav, compact mobile book cards & toolbar, framed Book Detail chapter grid, compact Continue Reading card, uniform Reader header icons, TOC cached pill fix, and list view card framing.

---

## [v0.0.26] - 2026-11-01

### 🚀 Mobile Source Management Refinement
- **Mobile-First Card Overhaul**: Re-architected book source cards into a 3-tier adaptive structure (title/toggle, URL/date meta, bottom action row), eliminating cramped horizontal layouts on mobile.
- **UI Noise Elimination**: Purged redundant text placeholders, AI-filler subtitles, and repetitive pill badges across the source management interface.
- **Action Button Optimization**: Shortened bulky action button labels to concise, responsive mobile actions (e.g. `清理失效`, `合并重复`, `测试`, `导出`, `导入书源`).

---

## [v0.0.25] - 2026-11-01

### 🚀 Highlights
- **Smooth View Transitions & Instant Shelf**: Implemented module-level caching and background revalidation for the bookshelf view. Returning from reader or detail views renders immediately with zero layout shifts and zero skeleton flashes.
- **Search View Persistence**: Wrapped search in KeepAlive component caching, preventing loss of keywords, search results, and filter selections when toggling between tabs.
- **Automatic Chapter Sub-page Pagination**: Engine automatically fetches, merges, and presents all subsequent sub-pages of multi-page chapters in a unified view.
- **Reading Content Purification**: Added intelligent HTML formatting and regular expression purification rule pipeline to filter ads, noisy markers, and layout disruptions.
- **Dual-Engine Persistence**: Added support for embedded SQLite alongside external MySQL 8.0+, enabling one-click lightweight standalone deployment.
- **Rule Parser Evolution**: Fully expanded rule engine with CSS selectors, XPath 1.0, JSONPath (via GJSON), and safe isolated JavaScript sandbox execution.
- **Speech Synthesizer (TTS)**: Built-in Web Speech API audio reader supporting custom voices, speed/pitch modulation, and auto-scrolling synchronization.
- **Chinese Script Conversion**: Instant client-side Simplified / Traditional Chinese text conversion.
- **Server Chapter Disk Cache**: Dual-tier caching with local server chapter storage (`cache/books/...`) and browser IndexedDB offline storage.
- **Modern UI/UX Overhaul**: Completely modernized user interface with responsive mobile layout, custom fonts, customizable reading themes, and clear visual hierarchy.

---

## [v0.0.16] - 2026-11-01
- Expanded rule parsing capabilities with bracket index, negative index, exclusion index, and multi-line regex clean pipelines.
- Enhanced stability for mobile navigation transitions.

## [v0.0.13] - 2026-11-01
- Expanded table-of-contents pagination limit to 200 pages.
- Improved catalog resolution on large volumes.

## [v0.0.12] - 2026-11-01
- Comprehensive UI/UX redesign with modern visual themes.
- Replaced native browser confirmation dialogs with accessible modal components.

## [v0.0.10] - 2026-10-31
- Added full POST search rule support.
- Expanded concurrent search source limits.

## [v0.0.9] - 2026-10-30
- Multi-architecture container builds (amd64 / arm64).
- Added multi-user book source isolation.
