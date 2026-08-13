# blog-comment-server

独立部署的博客评论后端服务，使用 Go + SQLite 实现，与 Astro 博客前端 [zhuyuqinlan-site](https://github.com/zhuyuqinlan/zhuyuqinlan-site) 配套使用。

[![GitHub](https://img.shields.io/badge/GitHub-zhuyuqinlan%2Fblog--comment--server-blue?logo=github)](https://github.com/zhuyuqinlan/blog-comment-server)

## 功能

- 游客评论（无需注册登录）
- 图形验证码（数学题）
- 楼中楼回复（两层结构：顶层评论 + 直属回复）
- 评论绑定文章（article_id = Astro posts 目录名）
- IP 限流（内存实现，无需 Redis）
- CORS 跨域支持
- 软删除评论（管理员 token 鉴权）

## 技术栈

| 组件 | 选型 |
|------|------|
| HTTP 路由 | `github.com/go-chi/chi/v5` |
| 数据库 | SQLite（`github.com/mattn/go-sqlite3`，WAL 模式） |
| 验证码 | 自绘 PNG（`golang.org/x/image`） |
| 日志 | 标准库 `log/slog` |

---

## 整体架构

```
浏览器
  │
  ▼
┌─────────────────────────────────────┐
│  zhuyuqinlan-site (Astro 5 前端)    │  ← GitHub Pages / Cloudflare Pages
│  静态编译，评论组件运行时动态拉取     │
│  Svelte 组件：CommentSection        │
│  API 封装：comment-api.ts           │
└──────────────┬──────────────────────┘
               │  fetch /api/comments, /api/captcha, POST /api/comments
               ▼
┌─────────────────────────────────────┐
│  blog-comment-server (Go 后端)      │  ← 任意 VPS / Cloudflare Workers
│  Chi 路由 + SQLite + 图形验证码     │
│  端口 :8080（可配置）               │
└─────────────────────────────────────┘
               │
               ▼
          data/blog.db (SQLite)
```

**数据流：**
1. 文章页面加载时，Svelte 组件异步调用 `GET /api/comments?article_id=xxx`
2. 用户打开评论表单时，自动获取图形验证码 `GET /api/captcha`
3. 用户提交评论时，带验证码 `POST /api/comments`
4. 提交成功后，评论树即时更新（前端增量刷新，无需重新加载）
5. 新建文章时，`new-post.js` 自动调用 `POST /api/articles` 注册文章

---

## API 设计

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/api/captcha` | 获取图形验证码（返回 id + base64 图片） |
| `GET` | `/api/comments?article_id=xxx` | 获取文章评论（树形结构） |
| `POST` | `/api/comments` | 发表评论（验证码 + IP 限流） |
| `POST` | `/api/articles` | 注册文章记录（幂等，`new-post.js` 调用） |
| `DELETE` | `/api/admin/comments/{id}?token=xxx` | 管理员删除评论 |
| `GET` | `/health` | 健康检查 |

**评论请求体示例：**
```json
{
  "article_id": "1786286980902",
  "parent_id": null,
  "name": "访客",
  "email": "visitor@example.com",
  "content": "评论内容",
  "website": "https://example.com",
  "captcha_id": "abc123",
  "captcha_code": "89"
}
```

**评论响应（树形）：**
```json
{
  "article_id": "1786286980902",
  "total": 5,
  "comments": [
    {
      "id": 1,
      "name": "访客",
      "email_md5": "xxx",
      "content": "顶层评论",
      "replies": [
        { "id": 3, "name": "另一个访客", "content": "楼中楼回复" }
      ]
    }
  ]
}
```

---

## 数据库设计

```sql
-- 文章表
CREATE TABLE articles (
    id         TEXT PRIMARY KEY,       -- 对应 Astro posts 目录名（毫秒时间戳）
    title      TEXT NOT NULL DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 评论表
CREATE TABLE comments (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    article_id TEXT NOT NULL,          -- 关联文章
    parent_id  INTEGER DEFAULT NULL,   -- 直接父评论（楼中楼）
    root_id    INTEGER DEFAULT NULL,   -- 顶层根评论（用于快速树组装）
    name       TEXT NOT NULL,
    email      TEXT NOT NULL DEFAULT '',
    email_md5  TEXT NOT NULL DEFAULT '',  -- Gravatar 头像（不存明文邮箱）
    content    TEXT NOT NULL,
    website    TEXT DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    is_deleted INTEGER DEFAULT 0       -- 软删除标记
);
```

**回复树逻辑：**
- 顶层评论：`parent_id = NULL`, `root_id = NULL`
- 对顶层评论的回复：`parent_id = 1`, `root_id = 1`
- 对回复的回复：`parent_id = 3`, `root_id = 1`（仍归到第 1 条评论下）

---

## 快速开始

```bash
# 1. 下载依赖
GOPROXY=https://goproxy.cn,direct go mod tidy

# 2. 本地运行（默认 :8080）
go run .

# 3. 测试
curl -s http://localhost:8080/health
# → {"status":"ok"}

curl -s http://localhost:8080/api/captcha
# → {"captcha_id":"...", "image":"data:image/png;base64,..."}
```

---

## 配置

`config.json`（可通过环境变量 `CONFIG_PATH` 指定其他路径）：

```json
{
  "port": 8080,
  "db_path": "./data/blog.db",
  "admin_token": "change-me-to-a-random-secret",
  "rate_limit": { "enabled": true, "per_minute": 3 },
  "captcha": { "length": 4, "expire_seconds": 300 },
  "cors": { "allowed_origins": ["*"] }
}
```

| 字段 | 说明 |
|------|------|
| `port` | 监听端口 |
| `db_path` | SQLite 数据库文件路径 |
| `admin_token` | 管理员删除评论的鉴权 token，**务必修改** |
| `rate_limit.per_minute` | 每个 IP 每分钟允许的评论次数 |
| `captcha.expire_seconds` | 验证码过期时间（秒） |
| `cors.allowed_origins` | 允许的跨域来源，`["*"]` 或具体域名 |

---

## 部署方案

### 方式一：VPS + Nginx 反向代理

推荐方式。VPS 上运行 Go 服务，Nginx 提供 HTTPS + 反向代理。

```bash
# 编译并部署
make build
sudo cp build/blog-comment-server /opt/blog-comment-server/
sudo cp config.json /opt/blog-comment-server/

# 安装 systemd 服务
sudo cp deploy/blog-comment.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now blog-comment
```

**Nginx 配置**（见 `deploy/nginx-blog-comment.conf`）：

```nginx
server {
    listen 443 ssl http2;
    server_name comment.zhuyuqinlan.top;

    ssl_certificate     /etc/letsencrypt/live/comment.zhuyuqinlan.top/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/comment.zhuyuqinlan.top/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        client_max_body_size 64k;
    }
}
```

部署完成后，将 `zhuyuqinlan-site/src/config.ts` 中的 `commentConfig.apiBase` 改为：
```ts
apiBase: "https://comment.zhuyuqinlan.top",
```

### 方式二：同源反向代理（避免 CORS）

在主站 Nginx 中将 `/comment-api/` 转发至后端，前端和后端同源，**无需 CORS**：

```nginx
server {
    server_name zhuyuqinlan.top;
    # ...主站配置...

    location /comment-api/ {
        proxy_pass http://127.0.0.1:8080/;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

此时 `commentConfig.apiBase` 改为：
```ts
apiBase: "/comment-api",
```

---

## 目录结构

```
blog-comment-server/
├── main.go              # 入口：路由注册、启动、优雅关闭
├── config/              # 配置加载与默认值
├── config.json          # 运行配置（git 跟踪示例，生产覆盖）
├── db/                  # SQLite 初始化 + Schema 迁移
├── model/               # 数据模型（Struct）
├── captcha/             # 图形验证码：生成 PNG + 内存存储 + 一次性校验
├── middleware/          # CORS + JSON Content-Type 中间件
├── service/             # 业务逻辑：评论树组装、IP 限流、文章注册
├── handler/             # HTTP 路由处理器
├── deploy/
│   ├── blog-comment.service   # systemd service 单元
│   └── nginx-blog-comment.conf # Nginx 反向代理配置示例
├── data/                # 运行时目录（SQLite 文件，git 忽略）
├── Makefile             # 构建/安装命令
└── go.mod / go.sum
```

---

## Makefile 命令

| 命令 | 说明 |
|------|------|
| `make build` | 编译为 `build/blog-comment-server` |
| `make run` | 编译并运行 |
| `make dev` | `go run .` 直接运行 |
| `make clean` | 清理 build 产物 |
| `make install` | 部署到 `/opt/blog-comment-server/` + systemd 自动启动 |
| `make test` | 运行测试 |

---

## 后续可扩展功能

- **评论审核**：加 `is_approved` 字段，审核通过后才展示
- **邮件通知**：评论/回复时向博主发邮件（SMTP），可配置
- **邮件通知给回复对象**：楼中楼回复时发给被@的人
- **GitHub OAuth 登录**：允许通过 GitHub 账号一键评论
- **点赞**：加 `likes` 字段，增加 `POST /api/comments/{id}/like` 接口
- **Markdown 渲染**：评论内容支持有限 Markdown 语法（加粗、链接、代码块）
- **敏感词过滤**：加关键词黑名单，在服务端或前端双重过滤
- **IP 黑名单**：将恶意 IP 写入黑名单，拒绝评论
- **评论导出**：管理员 JSON/CSV 导出所有评论
- **Docker 化**：加 Dockerfile + docker-compose
