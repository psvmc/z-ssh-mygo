package terminal

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
)

const maxReplaceContentBytes = 10 * 1024 * 1024
const maxReplacePreviewChars = 8000

func shellQuote(p string) string {
	return "'" + strings.ReplaceAll(p, "'", "'\"'\"'") + "'"
}

func validateRemoteName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return fmt.Errorf("名称不能为空")
	}
	if strings.Contains(name, "/") || strings.Contains(name, "\x00") {
		return fmt.Errorf("名称不能包含 /")
	}
	return nil
}

func (s *Session) runCommand(cmd string) error {
	session, err := s.Conn.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	return session.Run(cmd)
}

func copyDestPath(srcPath string, isDir bool) string {
	dir := path.Dir(srcPath)
	base := path.Base(srcPath)
	if isDir {
		return path.Join(dir, base+"_new")
	}
	ext := path.Ext(base)
	if ext != "" {
		stem := strings.TrimSuffix(base, ext)
		return path.Join(dir, stem+"_new"+ext)
	}
	return path.Join(dir, base+"_new")
}

// CopyRemotePath 在同目录复制文件/文件夹，目标名称为原名 + _new
func (m *Manager) CopyRemotePath(sessionID, remotePath string) (string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}

	remotePath = normalizeRemotePath(remotePath)
	info, err := sess.SFTP.Stat(remotePath)
	if err != nil {
		return "", fmt.Errorf("路径不存在: %s", remotePath)
	}

	dest := copyDestPath(remotePath, info.IsDir())
	if _, err := sess.SFTP.Stat(dest); err == nil {
		return "", fmt.Errorf("目标已存在: %s", dest)
	}

	var cmd string
	if info.IsDir() {
		cmd = fmt.Sprintf("cp -r %s %s", shellQuote(remotePath), shellQuote(dest))
	} else {
		cmd = fmt.Sprintf("cp %s %s", shellQuote(remotePath), shellQuote(dest))
	}
	if err := sess.runCommand(cmd); err != nil {
		return "", fmt.Errorf("复制失败: %w", err)
	}
	return dest, nil
}

// ClearRemoteDirContents 清空远程目录下的所有非隐藏项（rm -rf ./*）
func (m *Manager) ClearRemoteDirContents(sessionID, remoteDir string) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}

	remoteDir = normalizeRemotePath(remoteDir)
	if remoteDir == "" || remoteDir == "/" {
		return fmt.Errorf("不能清空根目录")
	}
	if _, err := sess.SFTP.Stat(remoteDir); err != nil {
		return fmt.Errorf("目录不存在: %s", remoteDir)
	}

	cmd := fmt.Sprintf("cd %s && rm -rf ./*", shellQuote(remoteDir))
	if err := sess.runCommand(cmd); err != nil {
		return fmt.Errorf("清空目录失败: %w", err)
	}
	return nil
}

// BatchDeleteResult 批量删除结果
type BatchDeleteResult struct {
	Deleted int      `json:"deleted"`
	Failed  int      `json:"failed"`
	Errors  []string `json:"errors,omitempty"`
}

// BatchMigrateResult 批量迁移（复制/移动）结果
type BatchMigrateResult struct {
	Done   int      `json:"done"`
	Failed int      `json:"failed"`
	Errors []string `json:"errors,omitempty"`
}

// BatchReplaceResult 批量替换结果
type BatchReplaceResult struct {
	Done    int      `json:"done"`
	Skipped int      `json:"skipped"`
	Failed  int      `json:"failed"`
	Errors  []string `json:"errors,omitempty"`
}

// ReplacePair 单组替换规则
type ReplacePair struct {
	Search  string `json:"search"`
	Replace string `json:"replace"`
}

// ReplacePreviewItem 批量替换预览项
type ReplacePreviewItem struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Changed   bool   `json:"changed"`
	Before    string `json:"before,omitempty"`
	After     string `json:"after,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	Error     string `json:"error,omitempty"`
}

func normalizeReplacePairs(replacements []ReplacePair, search, replace string) ([]ReplacePair, error) {
	pairs := replacements
	if len(pairs) == 0 && strings.TrimSpace(search) != "" {
		pairs = []ReplacePair{{Search: search, Replace: replace}}
	}
	if len(pairs) == 0 {
		return nil, fmt.Errorf("请至少添加一组替换规则")
	}
	out := make([]ReplacePair, 0, len(pairs))
	for _, p := range pairs {
		oldStr := strings.TrimSpace(p.Search)
		if oldStr == "" {
			continue
		}
		out = append(out, ReplacePair{Search: oldStr, Replace: p.Replace})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("原字符串不能为空")
	}
	return out, nil
}

func applyFilenameReplacements(name string, pairs []ReplacePair) string {
	for _, p := range pairs {
		name = strings.ReplaceAll(name, p.Search, p.Replace)
	}
	return name
}

func applyContentReplacements(content []byte, pairs []ReplacePair) []byte {
	result := content
	for _, p := range pairs {
		result = bytes.ReplaceAll(result, []byte(p.Search), []byte(p.Replace))
	}
	return result
}

func contentHasAnyMatch(content []byte, pairs []ReplacePair) bool {
	for _, p := range pairs {
		if bytes.Contains(content, []byte(p.Search)) {
			return true
		}
	}
	return false
}

func filenameHasAnyMatch(name string, pairs []ReplacePair) bool {
	for _, p := range pairs {
		if strings.Contains(name, p.Search) {
			return true
		}
	}
	return false
}

func truncatePreviewText(s string) (string, bool) {
	if len(s) <= maxReplacePreviewChars {
		return s, false
	}
	return s[:maxReplacePreviewChars], true
}

func isRemoteSubPath(parent, child string) bool {
	parent = normalizeRemotePath(parent)
	child = normalizeRemotePath(child)
	if parent == child {
		return true
	}
	if parent == "/" {
		return strings.HasPrefix(child, "/")
	}
	return strings.HasPrefix(child, parent+"/")
}

// MigrateRemotePaths 将多个远程路径复制或移动到目标目录
func (m *Manager) MigrateRemotePaths(sessionID string, paths []string, destDir, mode string) (BatchMigrateResult, error) {
	result := BatchMigrateResult{}
	mode = strings.TrimSpace(strings.ToLower(mode))
	if mode != "copy" && mode != "move" {
		return result, fmt.Errorf("迁移方式须为 copy 或 move")
	}

	sess, err := m.getSession(sessionID)
	if err != nil {
		return result, err
	}

	destDir = normalizeRemotePath(destDir)
	if destDir == "" {
		return result, fmt.Errorf("目标目录不能为空")
	}
	destInfo, err := sess.SFTP.Stat(destDir)
	if err != nil {
		return result, fmt.Errorf("目标目录不存在: %s", destDir)
	}
	if !destInfo.IsDir() {
		return result, fmt.Errorf("目标须为目录: %s", destDir)
	}

	destQuoted := shellQuote(destDir)
	for _, raw := range paths {
		src := normalizeRemotePath(strings.TrimSpace(raw))
		if src == "" {
			continue
		}
		info, err := sess.SFTP.Stat(src)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("%s: 路径不存在", src))
			continue
		}
		if isRemoteSubPath(src, destDir) {
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("%s: 不能迁移到自身或其子目录内", src))
			continue
		}
		destPath := path.Join(destDir, path.Base(src))
		if normalizeRemotePath(destPath) == src {
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("%s: 源与目标相同", src))
			continue
		}
		if err := removeRemotePathForOverwrite(sess, destPath); err != nil {
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("%s: 覆盖 %s 失败: %v", src, destPath, err))
			continue
		}

		var cmd string
		srcQuoted := shellQuote(src)
		if mode == "copy" {
			if info.IsDir() {
				cmd = fmt.Sprintf("cp -rf %s %s", srcQuoted, destQuoted)
			} else {
				cmd = fmt.Sprintf("cp -f %s %s", srcQuoted, destQuoted)
			}
		} else {
			cmd = fmt.Sprintf("mv -f %s %s", srcQuoted, destQuoted)
		}
		if err := sess.runCommand(cmd); err != nil {
			result.Failed++
			verb := "复制"
			if mode == "move" {
				verb = "移动"
			}
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %s失败: %v", src, verb, err))
			continue
		}
		result.Done++
	}
	return result, nil
}

// DeleteRemotePaths 批量删除远程路径（逐项执行，汇总成功/失败）
func (m *Manager) DeleteRemotePaths(sessionID string, paths []string) BatchDeleteResult {
	result := BatchDeleteResult{}
	sorted := append([]string(nil), paths...)
	sort.Slice(sorted, func(i, j int) bool {
		return strings.Count(normalizeRemotePath(sorted[i]), "/") > strings.Count(normalizeRemotePath(sorted[j]), "/")
	})
	for _, p := range sorted {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if err := m.DeleteRemotePath(sessionID, p); err != nil {
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", p, err))
		} else {
			result.Deleted++
		}
	}
	return result
}

func isRemotePathMissing(err error) bool {
	if err == nil {
		return false
	}
	if os.IsNotExist(err) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "file does not exist") ||
		strings.Contains(msg, "no such file") ||
		strings.Contains(msg, "does not exist")
}

func remotePathExists(sess *Session, remotePath string) bool {
	_, err := sess.SFTP.Lstat(remotePath)
	return err == nil
}

// DeleteRemotePath 通过 shell 命令删除远程文件或目录
func (m *Manager) DeleteRemotePath(sessionID, remotePath string) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}

	remotePath = normalizeRemotePath(remotePath)
	info, err := sess.SFTP.Lstat(remotePath)
	if err != nil {
		if isRemotePathMissing(err) {
			return nil
		}
		return fmt.Errorf("路径不存在: %s", remotePath)
	}

	if info.Mode()&os.ModeSymlink != 0 {
		if err := sess.SFTP.Remove(remotePath); err != nil {
			cmd := fmt.Sprintf("rm -f %s", shellQuote(remotePath))
			if err := sess.runCommand(cmd); err != nil && remotePathExists(sess, remotePath) {
				return fmt.Errorf("删除失败: %w", err)
			}
		}
		return nil
	}

	cmd := buildDeleteRemoteCommand(remotePath, info)
	if err := sess.runCommand(cmd); err != nil && remotePathExists(sess, remotePath) {
		return fmt.Errorf("删除失败: %w", err)
	}
	return nil
}

func buildDeleteRemoteCommand(remotePath string, info os.FileInfo) string {
	if info.IsDir() {
		return fmt.Sprintf("rm -rf %s", shellQuote(remotePath))
	}
	return fmt.Sprintf("rm -f %s", shellQuote(remotePath))
}

// removeRemotePathForOverwrite 删除目标路径以便迁移时可覆盖同名项；路径不存在时无操作。
func removeRemotePathForOverwrite(sess *Session, remotePath string) error {
	info, err := sess.SFTP.Lstat(remotePath)
	if err != nil {
		if isRemotePathMissing(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if err := sess.SFTP.Remove(remotePath); err != nil {
			cmd := fmt.Sprintf("rm -f %s", shellQuote(remotePath))
			if err := sess.runCommand(cmd); err != nil && remotePathExists(sess, remotePath) {
				return err
			}
		}
		return nil
	}
	cmd := buildDeleteRemoteCommand(remotePath, info)
	if err := sess.runCommand(cmd); err != nil && remotePathExists(sess, remotePath) {
		return err
	}
	return nil
}

// CreateRemoteDir 在当前远程目录新建文件夹
func (m *Manager) CreateRemoteDir(sessionID, remoteDir, name string) (string, error) {
	if err := validateRemoteName(name); err != nil {
		return "", err
	}
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	remoteDir = normalizeRemotePath(remoteDir)
	if remoteDir == "" || remoteDir == "." {
		remoteDir = sess.getRemoteWD()
	}
	full := path.Join(remoteDir, strings.TrimSpace(name))
	if _, err := sess.SFTP.Stat(full); err == nil {
		return "", fmt.Errorf("已存在: %s", full)
	}
	cmd := fmt.Sprintf("mkdir -p %s", shellQuote(full))
	if err := sess.runCommand(cmd); err != nil {
		return "", fmt.Errorf("创建文件夹失败: %w", err)
	}
	return full, nil
}

// ChmodRemotePath 修改远程文件/目录权限
func (m *Manager) ChmodRemotePath(sessionID, remotePath, mode string) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}

	remotePath = normalizeRemotePath(remotePath)
	if _, err := sess.SFTP.Stat(remotePath); err != nil {
		return fmt.Errorf("路径不存在: %s", remotePath)
	}

	cmd := fmt.Sprintf("chmod %s %s", shellQuote(mode), shellQuote(remotePath))
	if err := sess.runCommand(cmd); err != nil {
		return fmt.Errorf("修改权限失败: %w", err)
	}
	return nil
}

// CreateRemoteFile 在当前远程目录新建空文件
func (m *Manager) CreateRemoteFile(sessionID, remoteDir, name string) (string, error) {
	if err := validateRemoteName(name); err != nil {
		return "", err
	}
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	remoteDir = normalizeRemotePath(remoteDir)
	if remoteDir == "" || remoteDir == "." {
		remoteDir = sess.getRemoteWD()
	}
	full := path.Join(remoteDir, strings.TrimSpace(name))
	if _, err := sess.SFTP.Stat(full); err == nil {
		return "", fmt.Errorf("已存在: %s", full)
	}
	cmd := fmt.Sprintf("touch %s", shellQuote(full))
	if err := sess.runCommand(cmd); err != nil {
		return "", fmt.Errorf("创建文件失败: %w", err)
	}
	return full, nil
}

// CreateRemoteSymlink 在当前远程目录创建指向目标路径的软连接
func (m *Manager) CreateRemoteSymlink(sessionID, remoteDir, name, target string) (string, error) {
	if err := validateRemoteName(name); err != nil {
		return "", err
	}
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	remoteDir = normalizeRemotePath(remoteDir)
	if remoteDir == "" || remoteDir == "." {
		remoteDir = sess.getRemoteWD()
	}
	target = normalizeRemotePath(target)
	if _, err := sess.SFTP.Stat(target); err != nil {
		return "", fmt.Errorf("指向路径不存在: %s", target)
	}
	full := path.Join(remoteDir, strings.TrimSpace(name))
	if info, err := sess.SFTP.Lstat(full); err == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			return "", fmt.Errorf("已存在且不是软连接: %s", full)
		}
		if err := sess.runCommand(fmt.Sprintf("rm -f %s", shellQuote(full))); err != nil {
			return "", fmt.Errorf("覆盖旧软连接失败: %w", err)
		}
	}
	cmd := fmt.Sprintf("ln -s %s %s", shellQuote(target), shellQuote(full))
	if err := sess.runCommand(cmd); err != nil {
		return "", fmt.Errorf("创建软连接失败: %w", err)
	}
	return full, nil
}

// PreviewReplaceRemotePaths 预览批量替换结果（不写入远程）
func (m *Manager) PreviewReplaceRemotePaths(sessionID string, paths []string, mode string, replacements []ReplacePair, search, replace string) ([]ReplacePreviewItem, error) {
	mode = strings.TrimSpace(strings.ToLower(mode))
	if mode != "filename" && mode != "content" {
		return nil, fmt.Errorf("替换方式须为 filename 或 content")
	}
	pairs, err := normalizeReplacePairs(replacements, search, replace)
	if err != nil {
		return nil, err
	}

	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}

	items := make([]ReplacePreviewItem, 0, len(paths))
	for _, raw := range paths {
		remotePath := normalizeRemotePath(strings.TrimSpace(raw))
		if remotePath == "" {
			continue
		}
		item := ReplacePreviewItem{
			Path: remotePath,
			Name: path.Base(remotePath),
		}

		info, err := sess.SFTP.Stat(remotePath)
		if err != nil {
			item.Error = "路径不存在"
			items = append(items, item)
			continue
		}

		switch mode {
		case "filename":
			oldName := path.Base(remotePath)
			item.Name = oldName
			if !filenameHasAnyMatch(oldName, pairs) {
				items = append(items, item)
				continue
			}
			newName := applyFilenameReplacements(oldName, pairs)
			if newName == oldName {
				items = append(items, item)
				continue
			}
			if err := validateRemoteName(newName); err != nil {
				item.Error = err.Error()
				items = append(items, item)
				continue
			}
			newPath := path.Join(path.Dir(remotePath), newName)
			if _, err := sess.SFTP.Stat(newPath); err == nil {
				item.Error = fmt.Sprintf("目标已存在: %s", newName)
				items = append(items, item)
				continue
			}
			item.Changed = true
			item.Before = oldName
			item.After = newName

		case "content":
			if info.IsDir() {
				item.Error = "文件夹不支持内容替换"
				items = append(items, item)
				continue
			}
			if info.Size() > maxReplaceContentBytes {
				item.Error = fmt.Sprintf("文件过大（超过 %d MB）", maxReplaceContentBytes/(1024*1024))
				items = append(items, item)
				continue
			}
			src, err := sess.SFTP.Open(remotePath)
			if err != nil {
				item.Error = "打开文件失败"
				items = append(items, item)
				continue
			}
			content, err := io.ReadAll(io.LimitReader(src, maxReplaceContentBytes+1))
			src.Close()
			if err != nil {
				item.Error = "读取文件失败"
				items = append(items, item)
				continue
			}
			item.Before, item.Truncated = truncatePreviewText(string(content))
			if !contentHasAnyMatch(content, pairs) {
				item.After = item.Before
				items = append(items, item)
				continue
			}
			newContent := applyContentReplacements(content, pairs)
			item.Changed = true
			after, afterTruncated := truncatePreviewText(string(newContent))
			item.After = after
			if afterTruncated {
				item.Truncated = true
			}
		}
		items = append(items, item)
	}
	return items, nil
}

// ReplaceRemotePaths 批量替换远程文件名或文件内容
func (m *Manager) ReplaceRemotePaths(sessionID string, paths []string, mode string, replacements []ReplacePair, search, replace string) (BatchReplaceResult, error) {
	result := BatchReplaceResult{}
	mode = strings.TrimSpace(strings.ToLower(mode))
	if mode != "filename" && mode != "content" {
		return result, fmt.Errorf("替换方式须为 filename 或 content")
	}
	pairs, err := normalizeReplacePairs(replacements, search, replace)
	if err != nil {
		return result, err
	}

	sess, err := m.getSession(sessionID)
	if err != nil {
		return result, err
	}

	for _, raw := range paths {
		remotePath := normalizeRemotePath(strings.TrimSpace(raw))
		if remotePath == "" {
			continue
		}
		info, err := sess.SFTP.Stat(remotePath)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, fmt.Sprintf("%s: 路径不存在", remotePath))
			continue
		}

		switch mode {
		case "filename":
			oldName := path.Base(remotePath)
			if !filenameHasAnyMatch(oldName, pairs) {
				result.Skipped++
				continue
			}
			newName := applyFilenameReplacements(oldName, pairs)
			if newName == oldName {
				result.Skipped++
				continue
			}
			if err := validateRemoteName(newName); err != nil {
				result.Failed++
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", remotePath, err))
				continue
			}
			if _, err := m.RenameRemotePath(sessionID, remotePath, newName); err != nil {
				result.Failed++
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", remotePath, err))
				continue
			}
			result.Done++

		case "content":
			if info.IsDir() {
				result.Skipped++
				continue
			}
			if info.Size() > maxReplaceContentBytes {
				result.Failed++
				result.Errors = append(result.Errors, fmt.Sprintf("%s: 文件过大（超过 %d MB）", remotePath, maxReplaceContentBytes/(1024*1024)))
				continue
			}
			src, err := sess.SFTP.Open(remotePath)
			if err != nil {
				result.Failed++
				result.Errors = append(result.Errors, fmt.Sprintf("%s: 打开文件失败: %v", remotePath, err))
				continue
			}
			content, err := io.ReadAll(io.LimitReader(src, maxReplaceContentBytes+1))
			src.Close()
			if err != nil {
				result.Failed++
				result.Errors = append(result.Errors, fmt.Sprintf("%s: 读取文件失败: %v", remotePath, err))
				continue
			}
			if !contentHasAnyMatch(content, pairs) {
				result.Skipped++
				continue
			}
			newContent := applyContentReplacements(content, pairs)
			dst, err := sess.SFTP.OpenFile(remotePath, os.O_WRONLY|os.O_TRUNC)
			if err != nil {
				result.Failed++
				result.Errors = append(result.Errors, fmt.Sprintf("%s: 写入文件失败: %v", remotePath, err))
				continue
			}
			_, err = dst.Write(newContent)
			dst.Close()
			if err != nil {
				result.Failed++
				result.Errors = append(result.Errors, fmt.Sprintf("%s: 写入文件失败: %v", remotePath, err))
				continue
			}
			result.Done++
		}
	}
	return result, nil
}

// RenameRemotePath 重命名远程文件或目录（同目录下修改名称）
func (m *Manager) RenameRemotePath(sessionID, remotePath, newName string) (string, error) {
	if err := validateRemoteName(newName); err != nil {
		return "", err
	}
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}

	remotePath = normalizeRemotePath(remotePath)
	if _, err := sess.SFTP.Stat(remotePath); err != nil {
		return "", fmt.Errorf("路径不存在: %s", remotePath)
	}

	newName = strings.TrimSpace(newName)
	oldName := path.Base(remotePath)
	if newName == oldName {
		return remotePath, nil
	}

	dir := path.Dir(remotePath)
	newPath := path.Join(dir, newName)
	if _, err := sess.SFTP.Stat(newPath); err == nil {
		return "", fmt.Errorf("已存在: %s", newPath)
	}

	cmd := fmt.Sprintf("mv %s %s", shellQuote(remotePath), shellQuote(newPath))
	if err := sess.runCommand(cmd); err != nil {
		return "", fmt.Errorf("重命名失败: %w", err)
	}
	sess.relocateRemoteWDAfterRename(remotePath, newPath)
	return newPath, nil
}

func relocateRemoteWD(wd, oldPath, newPath string) string {
	wd = normalizeRemotePath(wd)
	oldPath = normalizeRemotePath(oldPath)
	newPath = normalizeRemotePath(newPath)
	if wd == oldPath {
		return newPath
	}
	prefix := oldPath + "/"
	if strings.HasPrefix(wd, prefix) {
		return normalizeRemotePath(newPath + wd[len(oldPath):])
	}
	return wd
}

func (s *Session) relocateRemoteWDAfterRename(oldPath, newPath string) {
	next := relocateRemoteWD(s.getRemoteWD(), oldPath, newPath)
	if next != s.getRemoteWD() {
		s.setRemoteWD(next)
	}
}

// ResolveListDirAfterRename 计算重命名后应刷新的目录路径。
// dirQuery 为前端当前浏览目录；若位于被重命名路径自身或其子路径下，则映射到新路径。
func ResolveListDirAfterRename(oldPath, newPath, dirQuery string) string {
	oldPath = normalizeRemotePath(strings.TrimSpace(oldPath))
	newPath = normalizeRemotePath(strings.TrimSpace(newPath))
	rawDir := strings.TrimSpace(dirQuery)
	if rawDir == "" {
		dirQuery = path.Dir(oldPath)
		if dirQuery == "" || dirQuery == "." {
			dirQuery = "/"
		} else {
			dirQuery = normalizeRemotePath(dirQuery)
		}
	} else {
		dirQuery = normalizeRemotePath(rawDir)
	}

	if dirQuery == oldPath {
		return newPath
	}
	prefix := oldPath + "/"
	if strings.HasPrefix(dirQuery, prefix) {
		return normalizeRemotePath(newPath + dirQuery[len(oldPath):])
	}
	return dirQuery
}
