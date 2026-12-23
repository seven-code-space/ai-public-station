# AI公益站

「AI公益站」是一个面向 AI 中转服务的福利导航全栈应用。公开前台提供中英双语、站内搜索、自定义多标签分类筛选、网格 / 四列列表双视图切换、吸顶筛选导航栏、返回顶部、收藏、额度对比表、常见问题和选站指南；未匹配路由自动跳回首页；管理后台提供类型管理（支持多选标签重叠）、站点与 FAQ 编辑、访问和点击统计、数据导入导出及 SQLite 备份。

在线演示：[AI公益站](https://aistation.qd.je)

项目使用 Go 1.22+、Gin、SQLite（`modernc.org/sqlite`，纯 Go、无需 CGO）和 `html/template`。CSS 与原生 JavaScript 作为静态文件嵌入服务端程序，不需要 Node、NPM 或外部 CDN。首次启动空数据库时会写入演示数据；演示外链使用本站占位地址，正式上线前请在后台替换。

## 本地启动

需要 Go 1.22 或更高版本。第一次运行时 Go 可能需要获取项目模块依赖。

在 PowerShell 中设置启动配置并运行：

~~~powershell
$env:APP_ADDR = "127.0.0.1:8080"
$env:APP_ENV = "development"
$env:DATABASE_PATH = "./data/ai-public-station.db"
$env:SITE_URL = "http://127.0.0.1:8080"
$env:ADMIN_USERNAME = "admin"
$env:ADMIN_INITIAL_PASSWORD = "请替换为至少 12 位的随机密码"
$env:SESSION_SECRET = "请替换为至少 32 个字符的随机值"
$env:SESSION_SECURE = "false"
$env:VISITOR_HASH_SALT = "请替换为另一段随机值"
go run ./cmd/server
~~~

启动后打开 `http://127.0.0.1:8080/`，管理后台位于 `/admin/login`。初次登录使用上述管理员用户名和密码。生产环境必须更换密码、Session 密钥和 UV 哈希盐，并将 `SESSION_SECURE` 设为 `true`。程序也会从工作目录读取 `.env`；变量名可参考 [deploy/.env.example](deploy/.env.example)，实际 `.env` 不应提交到 Git。

## 检查与构建

~~~powershell
go test -mod=readonly ./...
go vet -mod=readonly ./...
go build -mod=readonly ./...
~~~

在 Windows 上交叉编译 Linux amd64 单文件：

~~~powershell
.\deploy\build-linux.ps1
~~~

脚本使用 `GOOS=linux`、`GOARCH=amd64` 和 `CGO_ENABLED=0`，产物为 `dist/ai-public-station`。也可以手动执行：

~~~powershell
$env:CGO_ENABLED = "0"
$env:GOOS = "linux"
$env:GOARCH = "amd64"
New-Item -ItemType Directory -Force dist | Out-Null
go build -trimpath -ldflags "-s -w" -o dist/ai-public-station ./cmd/server
~~~

## 部署到 1Panel（推荐）

1. 在本地执行 `.\deploy\build-linux.ps1`，将产物 `dist/ai-public-station` 上传到服务器 `/opt/ai-public-station/`，并赋予执行权限 `755`（`chmod +x`）。
2. 在 `/opt/ai-public-station/.env` 中参考 [deploy/.env.example](deploy/.env.example) 填入配置（`SITE_URL` 填你的域名、`SESSION_SECRET` 至少 32 位、`APP_ADDR=127.0.0.1:18080`；未启用 HTTPS 前 `SESSION_SECURE=false`，开启 HTTPS 后改为 `true`）。
3. 在 **1Panel → 工具箱 → 进程守护**（Supervisor）中初始化后添加守护进程：
   - **运行目录**：`/opt/ai-public-station`
   - **启动命令**：`/opt/ai-public-station/ai-public-station`
   - **启动用户**：确保与 `/opt/ai-public-station/data` 目录属主一致（避免 SQLite 只读报错）
4. 在 **1Panel → 网站** 中创建反向代理站点，将域名代理到 `http://127.0.0.1:18080`（注意不要与网站监听端口相同），在「HTTPS」中申请并绑定 SSL 证书即可。
5. 后续更新发版只需覆盖上传 `dist/ai-public-station` 并重启进程守护，`/opt/ai-public-station/data/` 中的数据会自动保留并兼容迁移。

## 部署到 Linux + Caddy

以下流程假定你已有一台 Linux amd64 虚拟机、已安装并运行 Caddy，且域名 `example.com` 的 DNS `A` 记录已指向该虚拟机公网 IP。应用只监听本机回环地址，公网仅开放 80/443。

1. 在本地运行交叉编译脚本，把 `dist/ai-public-station`、`deploy/ai-relay.service` 和 `deploy/Caddyfile.example` 传到虚拟机的部署工作目录。若专用账户尚未创建，在服务器执行：

   ~~~sh
   sudo useradd --system --user-group --home /opt/ai-public-station --shell /usr/sbin/nologin ai-public-station
   sudo install -d -o root -g ai-public-station -m 0750 /opt/ai-public-station
   sudo install -d -o ai-public-station -g ai-public-station -m 0750 /var/lib/ai-public-station
   sudo install -o root -g ai-public-station -m 0750 ai-public-station /opt/ai-public-station/ai-public-station
   ~~~

2. 创建配置目录，并在防火墙中放行 TCP 80 和 443 端口（用于 Caddy 自动申请与续签 Let's Encrypt HTTPS 证书）；不要开放应用的 8080 端口：

   ~~~sh
   sudo install -d -o root -g root -m 0755 /etc/ai-public-station
   ~~~

3. 将 [deploy/.env.example](deploy/.env.example) 复制到服务器的 `/etc/ai-public-station/.env`，设置管理员初始密码、至少 32 个字符的 `SESSION_SECRET`、独立的 `VISITOR_HASH_SALT`，确认 `DATABASE_PATH=/var/lib/ai-public-station/ai-public-station.db`、`SITE_URL=https://example.com`、`APP_ADDR=127.0.0.1:8080` 和 `SESSION_SECURE=true`。然后限制配置文件权限：

   ~~~sh
   sudo install -o root -g ai-public-station -m 0640 .env /etc/ai-public-station/.env
   ~~~

4. 将 [deploy/ai-relay.service](deploy/ai-relay.service) 安装为 systemd 服务并启动：

   ~~~sh
   sudo install -o root -g root -m 0644 deploy/ai-relay.service /etc/systemd/system/ai-relay.service
   sudo systemctl daemon-reload
   sudo systemctl enable --now ai-relay
   sudo systemctl status ai-relay
   ~~~

5. 将 [deploy/Caddyfile.example](deploy/Caddyfile.example) 配置安装到 Caddy 使用的 Caddyfile 中。该配置为 `example.com` 启用自动 HTTPS 证书、压缩和安全响应头，并反向代理到 `127.0.0.1:8080`。重载 Caddy 配置后等待证书自动签发完成。

6. 检查 `https://example.com/`、`/admin/login`、`/llms.txt`、`/sitemap.xml` 和 `/robots.txt`。首次登录后台后，把演示站点的目标 URL 和推广码换成实际信息。

不要把 `.env`、SQLite 数据库文件或备份提交到仓库。Caddy 配置路径和 systemd 用户路径可按实际服务器环境调整。

## 路由与运维

- `GET /`：公开导航首页，并按日记录非爬虫访问 PV/UV。
- `GET /go/:slug`：跳转到已上架站点并统计点击。
- `GET /llms.txt`、`GET /sitemap.xml`、`GET /robots.txt`：按后台站点设置和已上架数据生成。
- `/admin/login`：后台登录；类型管理、站点和 FAQ 管理、设置、JSON 导入导出与数据库备份位于登录后的管理界面。
- 未匹配路由：自动重定向回首页 `/`。
- 查看日志：`sudo journalctl -u ai-relay -f`；重启：`sudo systemctl restart ai-relay`。
