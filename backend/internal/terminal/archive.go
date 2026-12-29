package terminal

import (
	"fmt"
	"path"
	"strings"
)

type archiveKind int

const (
	archiveNone archiveKind = iota
	archiveTarGz
	archiveTarBz2
	archiveTarXz
	archiveTar
	archiveZip
	archiveGzip
	archiveBzip2
	archiveXz
)

func detectArchiveKind(name string) archiveKind {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return archiveTarGz
	case strings.HasSuffix(lower, ".tar.bz2"), strings.HasSuffix(lower, ".tbz2"):
		return archiveTarBz2
	case strings.HasSuffix(lower, ".tar.xz"), strings.HasSuffix(lower, ".txz"):
		return archiveTarXz
	case strings.HasSuffix(lower, ".tar"):
		return archiveTar
	case strings.HasSuffix(lower, ".zip"):
		return archiveZip
	case strings.HasSuffix(lower, ".gz"):
		return archiveGzip
	case strings.HasSuffix(lower, ".bz2"):
		return archiveBzip2
	case strings.HasSuffix(lower, ".xz"):
		return archiveXz
	default:
		return archiveNone
	}
}

// IsArchiveName 判断文件名是否为可解压的压缩包
func IsArchiveName(name string) bool {
	return detectArchiveKind(name) != archiveNone
}

func normalizeCompressFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "zip":
		return "zip"
	default:
		return "tar.gz"
	}
}

func compressDestPath(srcPath, format string) string {
	dir := path.Dir(srcPath)
	base := path.Base(srcPath)
	if format == "zip" {
		return path.Join(dir, base+".zip")
	}
	return path.Join(dir, base+".tar.gz")
}

func buildCompressCommand(srcPath, destPath, format string) string {
	parent := path.Dir(srcPath)
	base := path.Base(srcPath)
	parentQ := shellQuote(parent)
	baseQ := shellQuote(base)
	destQ := shellQuote(destPath)
	if format == "zip" {
		destNameQ := shellQuote(path.Base(destPath))
		return fmt.Sprintf("(cd %s && zip -r %s %s)", parentQ, destNameQ, baseQ)
	}
	return fmt.Sprintf("tar -czf %s -C %s %s", destQ, parentQ, baseQ)
}

func buildExtractCommand(archivePath string, kind archiveKind) (string, error) {
	parent := path.Dir(archivePath)
	fileQ := shellQuote(archivePath)
	parentQ := shellQuote(parent)
	switch kind {
	case archiveTarGz:
		return fmt.Sprintf("tar -xzf %s -C %s", fileQ, parentQ), nil
	case archiveTarBz2:
		return fmt.Sprintf("tar -xjf %s -C %s", fileQ, parentQ), nil
	case archiveTarXz:
		return fmt.Sprintf("tar -xJf %s -C %s", fileQ, parentQ), nil
	case archiveTar:
		return fmt.Sprintf("tar -xf %s -C %s", fileQ, parentQ), nil
	case archiveZip:
		return fmt.Sprintf("unzip -o %s -d %s", fileQ, parentQ), nil
	case archiveGzip:
		return fmt.Sprintf("gunzip -kf %s", fileQ), nil
	case archiveBzip2:
		return fmt.Sprintf("bunzip2 -kf %s", fileQ), nil
	case archiveXz:
		return fmt.Sprintf("unxz -kf %s", fileQ), nil
	default:
		return "", fmt.Errorf("不支持的压缩格式: %s", path.Base(archivePath))
	}
}

// CompressRemotePath 将远程文件/目录压缩到同级目录
func (m *Manager) CompressRemotePath(sessionID, remotePath, format string) (string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}

	remotePath = normalizeRemotePath(remotePath)
	if _, err := sess.SFTP.Stat(remotePath); err != nil {
		return "", fmt.Errorf("路径不存在: %s", remotePath)
	}

	format = normalizeCompressFormat(format)
	dest := compressDestPath(remotePath, format)
	if _, err := sess.SFTP.Stat(dest); err == nil {
		return "", fmt.Errorf("目标已存在: %s", dest)
	}

	cmd := buildCompressCommand(remotePath, dest, format)
	if err := sess.runCommand(cmd); err != nil {
		return "", fmt.Errorf("压缩失败: %w", err)
	}
	return dest, nil
}

// ExtractRemoteArchive 解压远程压缩包到同级目录
func (m *Manager) ExtractRemoteArchive(sessionID, remotePath string) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}

	remotePath = normalizeRemotePath(remotePath)
	info, err := sess.SFTP.Stat(remotePath)
	if err != nil {
		return fmt.Errorf("路径不存在: %s", remotePath)
	}
	if info.IsDir() {
		return fmt.Errorf("请选择压缩文件: %s", remotePath)
	}

	kind := detectArchiveKind(path.Base(remotePath))
	cmd, err := buildExtractCommand(remotePath, kind)
	if err != nil {
		return err
	}
	if err := sess.runCommand(cmd); err != nil {
		return fmt.Errorf("解压失败: %w", err)
	}
	return nil
}
