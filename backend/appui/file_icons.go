package appui

import (
	"path"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type fileSymbol struct {
	glyph *ui.SVG
	color s.Color
	label string
}

func filePage(mark string) *ui.SVG {
	return parseIcon(`<path d="M6 2h8l5.5 5.5V20a2 2 0 0 1-2 2h-11a2 2 0 0 1-2-2V4A2 2 0 0 1 6 2Z" fill="currentColor" fill-opacity=".09"/><path d="M14 2v6h5"/>` + mark)
}

var (
	remoteFolder    = fileSymbol{parseIcon(`<path d="M2 7V5a2 2 0 0 1 2-2h6l2.3 3H20a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2Z" fill="#e69520" stroke="none"/><path d="M2 9h20v9a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2Z" fill="#fbbf43" stroke="none"/><path d="M3 9h18" stroke="#ffdf91" stroke-width="1.2"/>`), colWarningText, "文件夹"}
	remoteConfig    = fileSymbol{filePage(`<path d="M8 12h8m-8 5h8m-6-6v2m4 3v2"/>`), s.LightDark(s.Hex("#5264c9"), s.Hex("#a6b1dc")), "配置文件"}
	remoteLog       = fileSymbol{filePage(`<path d="M8 11h6m-6 4h8m-8 3h5"/>`), s.LightDark(s.Hex("#2675be"), s.Hex("#91beda")), "日志文件"}
	remoteCode      = fileSymbol{filePage(`<path d="m10 12-2.5 3 2.5 3m4-6 2.5 3-2.5 3"/>`), colPurpleText, "源代码"}
	remoteArchive   = fileSymbol{filePage(`<path d="M9 4h1m1 3h1m-3 3h1m1 3h1"/><rect x="9" y="16" width="4" height="3" rx=".8"/>`), colWarningText, "压缩包"}
	remoteShell     = fileSymbol{parseIcon(`<rect x="2" y="4" width="20" height="16" rx="3" fill="currentColor" fill-opacity=".1"/><path d="m6 9 3 3-3 3m6 0h5"/>`), drawerGreen, "脚本"}
	remoteImage     = fileSymbol{parseIcon(`<rect x="2" y="3" width="20" height="18" rx="3"/><circle cx="8" cy="9" r="2"/><path d="m3 18 5-5 3 3 5-6 6 7"/>`), s.LightDark(s.Hex("#0d9488"), s.Hex("#82c5bb")), "图片"}
	remoteCert      = fileSymbol{iconKeySVG, colWarningText, "证书或密钥"}
	remoteDB        = fileSymbol{iconCoinSVG, colInfoText, "数据库"}
	remoteDoc       = fileSymbol{filePage(`<path d="M8 12h8m-8 4h8m-8 4h5"/>`), colTextMuted, "文件"}
	remotePDF       = fileSymbol{filePage(`<path d="M9 18v-7h4a2 2 0 0 1 0 4H9"/>`), colDangerText, "PDF 文档"}
	remoteDocker    = fileSymbol{toolDetails["docker"].symbol, colInfoText, "Docker 配置"}
	remoteMedia     = fileSymbol{filePage(`<path d="m10 11 6 4-6 4Z"/>`), colPurpleText, "音视频"}
	remoteSheet     = fileSymbol{filePage(`<path d="M8 11h8v7H8Zm0 3h8m-5-3v7"/>`), drawerGreen, "表格"}
	remoteLinkBadge = parseIcon(`<path d="M4 19V8h15m-7-6 7 6-7 7" stroke-width="3.5"/>`)
)

func remoteSymbol(f FileItem) fileSymbol {
	if f.IsDir {
		return remoteFolder
	}
	name := strings.ToLower(f.Name)
	if f.IsSymlink && path.Ext(name) == "" && f.LinkTarget != "" {
		name = strings.ToLower(path.Base(f.LinkTarget))
	}
	switch path.Ext(name) {
	case ".zip", ".gz", ".tgz", ".tar", ".bz2", ".7z", ".rar", ".xz", ".zst", ".jar", ".war", ".deb", ".rpm":
		return remoteArchive
	case ".pem", ".key", ".crt", ".cer", ".pub", ".p12", ".pfx":
		return remoteCert
	case ".sql", ".sqlite", ".sqlite3", ".db":
		return remoteDB
	case ".sh", ".bash", ".zsh", ".fish", ".bat", ".cmd", ".ps1":
		return remoteShell
	case ".png", ".gif", ".jpg", ".jpeg", ".webp", ".bmp", ".svg", ".ico", ".avif":
		return remoteImage
	case ".pdf":
		return remotePDF
	case ".mp4", ".mp3", ".mkv", ".avi", ".mov", ".wav", ".flac":
		return remoteMedia
	case ".csv", ".xlsx", ".xls", ".tsv":
		return remoteSheet
	}
	switch {
	case name == "dockerfile", strings.HasPrefix(name, "dockerfile."), name == "docker-compose.yml", name == "docker-compose.yaml", name == "compose.yml", name == "compose.yaml":
		return remoteDocker
	case name == ".env", strings.HasPrefix(name, ".env."), name == ".gitconfig", name == ".gitignore", name == "hosts", name == "config":
		return remoteConfig
	case name == "id_rsa", name == "id_ed25519", name == "authorized_keys", name == "known_hosts":
		return remoteCert
	case name == "messages", name == "syslog", strings.Contains(name, ".log."), strings.HasSuffix(name, ".log"):
		return remoteLog
	case name == ".bashrc", name == ".zshrc", name == ".profile":
		return remoteShell
	}
	switch path.Ext(name) {
	case ".ini", ".yaml", ".yml", ".json", ".xml", ".cfg", ".conf", ".config", ".toml", ".properties", ".cnf", ".service", ".env":
		return remoteConfig
	case ".go", ".py", ".js", ".ts", ".java", ".php", ".c", ".h", ".cpp", ".rs", ".lua", ".rb", ".css", ".html", ".vue", ".jsx", ".tsx", ".kt":
		return remoteCode
	}
	return remoteDoc
}

func remoteFileIcon(f FileItem) {
	symbol := remoteSymbol(f)
	tip := symbol.label
	if f.IsSymlink {
		tip += " · 软链接"
		if f.LinkTarget != "" {
			tip += " → " + f.LinkTarget
		}
	}
	ui.Box().Style(s.Of(s.Width(20), s.Height(20), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center))).Tooltip(tip).Children(func() {
		drawerGlyph(symbol.glyph, 18, symbol.color)
		if f.IsSymlink {
			ui.Box().Style(s.Of(s.Position(s.Absolute), s.Left(-1), s.Bottom(-1), s.Width(11), s.Height(11), s.Radius(3), s.Background(colSurface), s.Align(s.Center), s.Justify(s.Center))).Children(func() { drawerGlyph(remoteLinkBadge, 11, colInfoText) })
		}
	})
}
