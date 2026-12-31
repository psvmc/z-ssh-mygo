# AGENTS.md

## 技术栈

- **后端**: Go 1.27.3+，SQLite（modernc.org/sqlite，纯 Go，无 CGO）
- **前端**: MyGo 原生 UI（`github.com/egoist/mygo/ui`），视图纯 Go，GPU 绘制，无 WebView / HTML / JS
- **模块名**: `z-ssh-mygo`
- **入口**: `backend/main.go`（`mygo.json` 中 `"main": "backend"`）

## 常用命令

```bash
go run ./backend                 # 启动应用
go test ./...                    # 全部测试（含无窗口视图测试）
go vet ./...                     # 静态检查
mygo build                       # 打包发布（自动处理图标与资源）
```

## 架构约定

- `backend/internal/api/` — 保留原项目所有 HTTP API 路由（`Register`）；新增后端能力仍在此注册
- `backend/internal/api/client.go` — 进程内客户端：通过 `httptest.NewRecorder()` 直接调用 `Register` 注册的路由，不启动网络监听
- `backend/internal/terminal/` — SSH 会话、PTY、SFTP、监控与文件操作；`native.go` 提供无 WebSocket 的 `NativeStream`
- `backend/appui/` — 原生 UI，信号驱动（视图只运行一次，状态保存在 `*ui.Signal` 中）
  - `app.go` — App 模型、标题栏、标签页、窗口控制
  - `style.go` — 主题（#22c55e 绿色主色）与通用样式/组件
  - `servers.go` — 服务器与分组管理
  - `term_screen.go` — 纯 Go ANSI 终端解析与 `ui.Painter` GPU 绘制
  - `terminal.go` / `file_dialogs.go` — 终端标签、SFTP 文件面板、文件操作对话框
  - `tools.go` — 声明式运维工具箱（覆盖全部 `/api/ssh/*` 工具接口）
  - `features.go` / `settings_dialogs.go` — 日志、状态、批量导入导出、快捷命令、设置与更新
- 从后台 goroutine 更新 UI 必须通过 `app.schedule(fn)`（主线程）执行

## 关键约束

- 不得引入 WebView、前端构建或任何 HTML/JS/Vue 代码
- SQLite 保持 `db.SetMaxOpenConns(1)` 单写入者模型
- 所有新视图须可在 `ui.NewTester` 下无窗口构建（`backend/appui/view_test.go`）

## 发版版本号

- 发版前检查自上次发布以来的全部变更。只要包含新增功能或已有功能的行为变更，就递增中间的次版本号，末位补丁号归零，例如 `1.17.3` → `1.18.0`。
- 仅修复问题或调整界面样式且无功能变更时，递增末位补丁号，例如 `1.17.3` → `1.17.4`。
- 保持 `mygo.json`、`backend/internal/version/version.go` 和 Git 发布标签的版本一致。
- 打标签前对照上个发布版本的代码差异，在 `docs/releases/vX.Y.Z.md` 编写并提交中文更新日志。按功能模块分组，尽量每条写一个用户可感知的变化，覆盖新增功能、行为调整、修复和界面变化。不要附加 Full Changelog 或版本比较链接。

## 完成后的自动重启

- 每次完成应用改动并通过测试和构建后，自动正常关闭本项目的旧版 ZLink，启动最新的 `dist/ZLink.exe`，确认主窗口响应。若旧版未运行，直接启动新版。若关闭时需要用户处理提示，保留窗口并说明情况，避免强制结束进程。
