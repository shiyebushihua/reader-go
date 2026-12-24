# 阅间 · Reader Go

[English](README.md) | 简体中文

基于 Go + Vue 3 + TypeScript 开发的现代自托管在线阅读服务，提供官方多架构 Docker 镜像（`linux/amd64`、`linux/arm64`），前端编译后嵌入单一 Go 二进制程序中，运行时无任何 JVM 或 Node.js 依赖，开箱即用，轻量高效。

### 外观与离线阅读

- 默认跟随系统明暗。书架和登录页可一键切换，「我的」支持定时切换；阅读偏好中可单独设置阅读纸张。
- 首次联网时通过 HTTPS 或 localhost 打开应用，在书籍详情选择「离线全书」并等待缓存完成。离线启动依赖浏览器支持 Service Worker 和本机存储。
- 自 v0.0.38 起缓存按账号隔离，旧版未标记归属的缓存需重新下载。退出登录或会话过期会清理当前账号的本机书籍缓存，不会删除服务端书籍。

### 本地验收（Windows）

使用 Go 1.24、Node.js 20.19+，在项目根目录运行 `./build.ps1`，执行前端测试、类型检查、生产构建、Go vet 和 Go 测试，并生成 `dist/reader.exe`。随后进入 `web`，运行 `npx playwright install chromium` 和 `npm run test:e2e`。已安装 Chrome 时可用 `$env:READER_BROWSER='chrome'` 代替下载 Chromium。每个用例自动启动独立的本地服务，使用随机端口、临时 SQLite 和测试 TXT，结束后清理。

离线阅读适用于已打开的应用及已缓存的章节，不支持断网冷启动。待同步进度保存在当前浏览器，清理正文缓存不会删除它；清除站点数据前请先联网完成同步。全书进度按章节等权估算。

---

## 核心功能特性

### 1. 现代化沉浸式阅读体验
- **精细排版定制**：提供多套精选阅读主题（日间亮白、雅致羊皮纸、柔和绿意、深邃夜间等），支持字体库切换、字号无级缩放、行高与页面边距精细微调。
- **双模翻页交互**：支持左右平铺滑动翻页（适配移动端单手操作）与上下无缝滚动阅读。
- **纯前端语音朗读 (TTS)**：基于浏览器 Web Speech API 原生实现，支持系统语音库自由选择、语速/语调动态调节、自动连续朗读与后台播放控制，无需额外付费接口。
- **正文净化排版**：内置文本净化规则引擎与段落格式化算法，支持自定义正则表达式实时过滤干扰广告与乱序冗余文本。
- **简繁体中文自由转换**：支持原文、简体、繁体无缝转换，满足不同阅读习惯。
- **章节自动分页补全**：当章节正文存在多页分页时，后台引擎自动探测并完整拼接所有子页，呈现连贯的一体化阅读内容。
- **双级高速缓存体系**：服务端磁盘章节缓存（`cache/books/...`）与客户端浏览器原生 IndexedDB 离线缓存相结合，断网亦可畅读。
- **一键快捷换源**：在阅读界面随时呼出换源抽屉，毫秒级检测多源更新状态，保留阅读进度无感切换。

### 2. 高性能规则解析引擎
- **多语法全能解析**：全面支持 CSS 复合选择器、XPath 1.0 路径匹配、JSONPath 提取以及多段正则表达式清洗管道。
- **嵌入式 JavaScript 脚本沙箱**：内置安全隔离的 JavaScript 执行环境，原生支持自定义脚本计算、加解密逻辑与复杂动态内容提取。
- **编码与网络自适应**：原生支持 GET / POST 请求、自定义 Headers、GBK / UTF-8 等字符编码自动探测与转换。
- **多用户独立书源管理**：每位用户拥有专属的书源列表空间，支持本地/网络 JSON 规则一键批量导入、启用禁用与独立维护。
- **SSE 流式并发搜书**：基于 Server-Sent Events 实现异步并行多源检索，首批结果即时推送，告别长时间空白等待。

### 3. 极速平稳的前端交互
- **零白屏书架即时渲染**：采用模块级内存缓存策略与静默后台更新机制，从阅读器或详情页返回书架时 0 延迟呈现，彻底消除白屏与骨架屏闪烁。
- **搜索状态持久保持**：引入组件状态持久化保持机制，在书架、搜索与管理面板之间自由切换，保留搜索词、筛选条件与当前浏览位置。
- **移动端优先设计**：遵循现代移动交互规范，界面清爽自然，无多余装饰，适配从智能手机、平板到桌面宽屏的全设备视口。

### 4. 企业级安全与用户体系
- **首登引导安全机制**：无公开对外注册接口，无任何预置弱口令，首次启动需通过安全引导令牌（Setup Token）初始化管理员账号。
- **隐蔽管理入口**：登录管理员账号后连续点击左上角版本徽标 5 次唤出管理后台；后端接口层层校验，权限隔离严密。
- **操作审计与运维监控**：内置详尽的系统操作审计日志、服务就绪与探活健康检查接口（`/health/live`、`/health/ready`）。
- **静默版本更新提示**：服务端定时（每 6 小时缓存一次）比对 GitHub Release 最新版本；平时完全静默，仅在有新版本时在铃铛通知图标处显示小红点，点击可查看更新说明与升级命令（可通过 `READER_UPDATE_CHECK=false` 关闭）。

### 5. 双数据库引擎持久化支持
- **生产级 MySQL 8.0+**：适用于多并发、多用户的云端部署环境，提供完整的事务与严格数据一致性。
- **内置本地 SQLite**：无需配置或安装独立数据库服务，单文件开箱即用，极简运维。

---

## 快速上手与镜像部署

官方预构建镜像托管在 GitHub Container Registry（GHCR），同时支持 **`linux/amd64`**（常规 x86 服务器）与 **`linux/arm64`**（ARM 服务器 / 树莓派 / Apple Silicon）：

- **官方镜像地址**：`ghcr.io/shiyebushihua/reader-go:latest`（生产环境推荐锁定具体版本号，如 `:0.0.39`）
- **国内镜像加速地址**：`ghcr.1ms.run/shiyebushihua/reader-go:latest`（或 `:0.0.39`）
- **全部版本列表**：[GitHub Releases](https://github.com/shiyebushihua/reader-go/releases) · [GHCR Packages](https://github.com/shiyebushihua/reader-go/pkgs/container/reader-go)

> 首次启动前请先生成至少 24 位的随机初始化令牌（`READER_SETUP_TOKEN`），例如：`openssl rand -hex 24`。

### 方式一：单容器极速部署（内置 SQLite，零数据库配置）

适合个人单机部署，无需额外部署 MySQL：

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
  -e READER_PUBLIC_URL=http://你的服务器IP或域名:8081 \
  -e READER_COOKIE_SECURE=false \
  -e READER_SETUP_TOKEN=请替换为至少24位随机字符串 \
  ghcr.io/shiyebushihua/reader-go:latest
```

> - 若部署在 HTTPS 反向代理后，请将 `READER_PUBLIC_URL` 改为 `https://你的域名`，并将 `READER_COOKIE_SECURE` 设为 `true`。
> - 国内服务器如直连 `ghcr.io` 较慢，将镜像地址替换为 `ghcr.1ms.run/shiyebushihua/reader-go:latest` 即可。

### 方式二：Docker Compose 部署（推荐生产使用）

1. **新建 `compose.yaml` 文件**：
```yaml
services:
  reader:
    # 推荐锁定具体版本号便于升级与回滚；国内服务器可将 ghcr.io 替换为 ghcr.1ms.run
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
      # 方案 A：使用内置 SQLite（零依赖，默认取消下面一行注释并注释下方 MySQL 项）
      # READER_DB_DRIVER: "sqlite"
      # 方案 B：使用外部 MySQL 8.0+
      READER_DB_DRIVER: "mysql"
      READER_DB_HOST: "127.0.0.1"
      READER_DB_PORT: "3306"
      READER_DB_NAME: "reader"
      READER_DB_USER: "reader"
      READER_DB_PASSWORD: "your_mysql_password"
    volumes:
      - ./data:/data
```

2. **拉取镜像并启动**：
```bash
docker compose pull
docker compose up -d
```

3. **初始化管理员**：
首次启动后访问首页，页面会引导输入 `READER_SETUP_TOKEN` 完成首任管理员账号创建。

### 版本升级与回滚

- **Docker Compose 升级**：将 `compose.yaml` 中的镜像版本号改为目标版本（如 `0.0.40`），然后执行：
  ```bash
  docker compose pull && docker compose up -d
  ```
- **一键回滚**：只需将镜像标签改回旧版本号（如 `0.0.39`）再执行 `docker compose up -d` 即可。数据目录 `/data` 与数据库保持持久化，升级和回滚不会丢失书籍与阅读进度。

---

### 方式三：从源码本地运行

本地只需 Go 1.24+ 与 Node.js 22：
```bash
# 1. 编译前端
cd web
npm install
npm run build
cd ..

# 2. 拷贝前端静态资源
mkdir -p cmd/reader/static
cp -r web/dist/* cmd/reader/static/

# 3. 运行服务
go run ./cmd/reader
```

---

## 环境变量配置速查

| 环境变量 | 默认值 | 必填 | 说明 |
| :--- | :--- | :---: | :--- |
| `READER_HTTP_ADDR` | `:8080` | 否 | 服务监听地址 |
| `READER_DATA_DIR` | `/data` | 否 | 数据持久化存储目录（缓存、TXT/EPUB 文件） |
| `READER_PUBLIC_URL` | — | **是** | 外部完整访问地址（用于 CSRF 与安全 Origin 校验） |
| `READER_COOKIE_SECURE` | `true` | 否 | 是否启用 Secure Cookie（HTTPS 环境设为 true） |
| `READER_SETUP_TOKEN` | — | 首次 | 首次运行初始化引导 Token（至少 24 位字符） |
| `READER_DB_DRIVER` | `mysql` | 否 | 数据库驱动类型：`mysql` 或 `sqlite` |
| `READER_DB_HOST` | `127.0.0.1`| MySQL 时必填 | MySQL 主机地址 |
| `READER_DB_PORT` | `3306` | 否 | MySQL 端口 |
| `READER_DB_NAME` | — | MySQL 时必填 | MySQL 数据库名称 |
| `READER_DB_USER` | — | MySQL 时必填 | MySQL 用户名 |
| `READER_DB_PASSWORD` | — | MySQL 时必填 | MySQL 密码 |
| `READER_UPDATE_CHECK` | `true` | 否 | 是否启用后台静默版本检查（离线/内网部署可设为 `false`） |
| `READER_UPDATE_REPO` | `shiyebushihua/reader-go` | 否 | 版本检查对应的 GitHub 仓库（`owner/repo`） |
| `READER_CACHE_CONCURRENCY` | `8` | 否 | 服务端批量缓存章节并发线程数（默认 `8`，范围 `1`–`16`） |

---

## 开源协议

本项目基于 **GPL-3.0-or-later** 协议开源，详见 [LICENSE](LICENSE) 与 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。用户需自行合法管理并提供书源，本项目不内置任何侵权内容或第三方规则。
