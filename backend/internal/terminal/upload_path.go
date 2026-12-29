package terminal

import (
	"path"
	"strings"
)

// normalizeUploadRelativePath 当 remoteDir 末尾目录名与 relativePath 首段相同时去掉重复前缀，
// 避免在已打开的同名目录内上传整个文件夹时出现 Foo/Foo/... 路径。
func normalizeUploadRelativePath(remoteDir, relativePath string) string {
	rel := strings.TrimSpace(relativePath)
	rel = strings.ReplaceAll(rel, "\\", "/")
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return ""
	}

	remoteDir = normalizeRemotePath(remoteDir)
	remoteBase := path.Base(remoteDir)
	if remoteBase == "" || remoteBase == "." || remoteBase == "/" {
		return rel
	}

	parts := strings.Split(rel, "/")
	if len(parts) >= 2 && parts[0] == remoteBase {
		return strings.Join(parts[1:], "/")
	}
	return rel
}
