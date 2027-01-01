# ZLink（MyGo 原生 UI 版）

从 `z-ssh-tools-wails` 完整迁移的 SSH / RDP 服务器管理工具。后端业务全部保留（SQLite、SSH/SFTP、批量操作、服务监控、Git 同步、更新检查等），前端完全替换为 **MyGo 原生 UI**：

- 视图全部用纯 Go 编写（`github.com/egoist/mygo/ui`），由 MyGo 在 GPU 上绘制（Windows Direct3D 11 / macOS Metal / Linux Vulkan）
- **没有 WebView、HTML、JavaScript、Vue 或前端构建步骤**
- 原生终端使用纯 Go ANSI 解析器 + `ui.Painter` 绘制，直连后端 SSH PTY
- 后端 API 通过进程内 `http.Handler` 调用，不监听端口、不启动 Web 服务

## 运行与构建

需要 Go 1.27.3 或更高版本。

```bash
go run ./backend                 # 启动应用
script/run-dev.sh                # 开发模式直接运行（macOS / Linux）
script/run-dev.ps1               # 开发模式直接运行（PowerShell）
script/run-dev.cmd               # 开发模式直接运行（Windows 命令提示符）
go vet ./...                     # 静态检查
go test ./...                    # 运行单元测试与无窗口视图测试
mygo build                       # 打包原生应用（Windows / macOS / Linux）
```

## 目录结构

- `backend/main.go` — 应用入口（数据库初始化、MyGo 事件循环）
- `backend/internal/` — 从原项目迁移的全部纯 Go 业务包（api、terminal、database、models、settings 等）
- `backend/internal/api/client.go` — 进程内 API 客户端，复用全部 `/api/*` 处理器
- `backend/internal/terminal/native.go` — SSH PTY 原生双向流（无 WebSocket）
- `backend/appui/` — MyGo 原生 UI：主框架、主题、服务器管理、终端屏幕、文件面板、运维工具箱、设置与日志
- `icons/` — 应用图标（供 `mygo build` 打包使用）

## 主要功能

- 服务器/分组管理、SSH 终端（含 SFTP 文件面板与 IME 输入）、RDP 启动；支持自动生成 SSH 密钥、连接粘贴/复制、SSH 主机指纹确认
- 终端输出按帧合并刷新，远程目录低频轮询同步，文件上传下载带进度任务列表
- 运维工具箱：系统信息、资源监控（含 CPU 分核）、进程/服务/端口、磁盘与分区、目录占用、内存诊断、网络诊断、日志分析、用户与定时任务、Shell 作业、命令历史、时间同步、Docker（容器/镜像/卷/网络/Compose/镜像源/标签筛选）、Nginx 站点与证书、防火墙
- 连接日志、状态监控、批量导入导出、快捷命令、服务状态配置、配置备份
- 偏好设置（主题、编辑器、下载目录）、Git 配置同步、应用内版本更新与安装包校验

## 数据目录

与原项目保持一致：默认位于用户配置目录，可通过环境变量 `ZLINK_DATA_DIR` 指定。
