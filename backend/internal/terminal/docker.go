package terminal

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

// DockerService 远程 Docker 服务/容器
type DockerService struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Image     string `json:"image"`
	Status    string `json:"status"`
	Ports     string `json:"ports"`
	Memory    string `json:"memory"`
	CreatedAt string `json:"created_at"`
	Kind      string `json:"kind"`
}

// DockerServiceMemory 远程 Docker 服务/容器内存占用
type DockerServiceMemory struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Memory string `json:"memory"`
}

// DockerImage 远程 Docker 镜像
type DockerImage struct {
	ID         string `json:"id"`
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	Size       string `json:"size"`
	CreatedAt  string `json:"created_at"`
	InUse      bool   `json:"in_use"`
}

// DockerComposeFile 远程 Docker Compose 配置文件
type DockerComposeFile struct {
	Path    string `json:"path"`
	Dir     string `json:"dir"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Total   int    `json:"total"`
	Running int    `json:"running"`
}

// DockerOverview 服务与镜像汇总
type DockerOverview struct {
	Services []DockerService `json:"services"`
	Images   []DockerImage   `json:"images"`
}

func runCommandCombined(sess *Session, cmd string) (string, error) {
	session, err := sess.Conn.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	out, err := session.CombinedOutput(cmd)
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text == "" {
			return "", err
		}
		return text, fmt.Errorf("%s", text)
	}
	return text, nil
}

func ensureDocker(sess *Session) error {
	_, err := runCommandCombined(sess, "docker version")
	if err != nil {
		return fmt.Errorf("未检测到 Docker 或当前用户无权限执行 docker 命令")
	}
	return nil
}

func isValidDockerRef(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '-', c == '_', c == '.':
		default:
			return false
		}
	}
	return true
}

func isValidDockerRepo(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '-', c == '_', c == '.', c == '/':
		default:
			return false
		}
	}
	return true
}

func normalizeComposeRoot(root string) string {
	root = strings.TrimSpace(root)
	if root == "" {
		return "/data/tools/docker-compose-root"
	}
	if !strings.HasPrefix(root, "/") {
		return "/data/tools/docker-compose-root"
	}
	if root != "/" {
		root = strings.TrimRight(root, "/")
	}
	return root
}

func isComposeFileName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.Contains(lower, "compose") &&
		(strings.HasSuffix(lower, ".yml") || strings.HasSuffix(lower, ".yaml"))
}

func splitRemoteFilePath(remotePath string) (dir, name string) {
	remotePath = strings.TrimRight(strings.TrimSpace(remotePath), "/")
	if remotePath == "" {
		return "/", ""
	}
	idx := strings.LastIndex(remotePath, "/")
	if idx < 0 {
		return ".", remotePath
	}
	if idx == 0 {
		return "/", remotePath[1:]
	}
	return remotePath[:idx], remotePath[idx+1:]
}

const (
	composeSearchMaxFiles    = 300
	composeSearchParallel    = 6
	composeSearchTimeoutSec  = 90
	composeCacheTTL          = 10 * time.Second
	composeFilterSymlinkLoop = `while IFS= read -r p; do cur="$p"; skip=0; while [ "$cur" != "/" ] && [ -n "$cur" ]; do if [ -L "$cur" ]; then skip=1; break; fi; next=$(dirname "$cur"); [ "$next" = "$cur" ] && break; cur="$next"; done; [ "$skip" -eq 0 ] && printf '%s\n' "$p"; done`
	// 使用 ps -aq / ps -q 统计容器数，兼容 compose v2 与 docker-compose 1.x（1.x 不支持 --format）
	composeStatusPerFileShell = `p="$1"; [ -z "$p" ] && exit 0; dir=$(dirname "$p"); name=$(basename "$p"); total=0; running=0; if cd "$dir" 2>/dev/null; then total=$({ docker compose -f "$name" ps -aq 2>/dev/null || docker-compose -f "$name" ps -aq 2>/dev/null; } | sed '/^$/d' | wc -l); running=$({ docker compose -f "$name" ps -q 2>/dev/null || docker-compose -f "$name" ps -q 2>/dev/null; } | sed '/^$/d' | wc -l); fi; printf '%s\t%s\t%s\n' "$p" "$total" "$running"`
)

// FindDockerComposeFiles 搜索远程目录下可用于 docker compose 的配置文件
func (m *Manager) FindDockerComposeFiles(sessionID, root string) ([]DockerComposeFile, error) {
	return m.FindDockerComposeFilesFresh(sessionID, root, false)
}

// FindDockerComposeFilesFresh 搜索 Compose 文件；fresh 为 true 时跳过短期缓存
func (m *Manager) FindDockerComposeFilesFresh(sessionID, root string, fresh bool) ([]DockerComposeFile, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	root = normalizeComposeRoot(root)

	cacheKey := sessionID + "|" + root
	if !fresh {
		if cached, ok := m.getComposeCache(cacheKey); ok {
			return cached, nil
		}
	}

	// 一次 SSH 执行完成 Docker 检测、根路径校验、find 搜索与容器标签汇总，避免多次往返
	out, err := runCommandCombined(sess, buildComposeSearchCommand(root))
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, err
	}

	result, err := parseComposeSearchResult(out)
	if err != nil {
		if strings.Contains(err.Error(), "根路径不存在或不可访问") {
			return nil, fmt.Errorf("根路径不存在或不可访问: %s", root)
		}
		return nil, err
	}

	files := result.files
	if len(result.unmatched) > 0 && result.resolvedRoot != "" {
		fallback := m.collectComposeStatusFallback(sess, result.resolvedRoot, result.unmatched, result.fileByPath)
		for i := range files {
			if fb, ok := fallback[files[i].Path]; ok {
				files[i].Total = fb.Total
				files[i].Running = fb.Running
				files[i].Status = composeStatusFromCounts(fb.Total, fb.Running)
			}
		}
	}

	m.setComposeCache(cacheKey, files)
	return files, nil
}

func buildComposeSearchCommand(root string) string {
	findCmd := fmt.Sprintf(
		`find -P "$resolved" -type f \( -iname '*compose*.yml' -o -iname '*compose*.yaml' \) -print 2>/dev/null | %s | sort -u | head -n %d | while IFS= read -r p; do printf '__ZLINK_FILE__\t%%s\n' "$p"; done`,
		composeFilterSymlinkLoop,
		composeSearchMaxFiles,
	)
	psCmd := `docker ps -a --format '{{.Label "com.docker.compose.project.config_files"}}\t{{.Label "com.docker.compose.project.working_dir"}}\t{{.State}}' 2>/dev/null | while IFS= read -r l; do [ -n "$l" ] && printf '__ZLINK_PS__\t%s\n' "$l"; done`
	script := fmt.Sprintf(`root=%s
if ! docker version >/dev/null 2>&1; then printf '__ZLINK_ERR__\tno_docker\n'; exit 0; fi
if [ ! -d "$root" ]; then printf '__ZLINK_ERR__\tno_root\n'; exit 0; fi
resolved=$(readlink -f "$root" 2>/dev/null || printf '%%s' "$root")
printf '__ZLINK_ROOT__\t%%s\n' "$resolved"
%s
%s`, shellQuote(root), findCmd, psCmd)
	wrapped := fmt.Sprintf(`sh -c %s`, shellQuote(script))
	return fmt.Sprintf(
		`(command -v timeout >/dev/null 2>&1 && timeout %d %s || %s)`,
		composeSearchTimeoutSec,
		wrapped,
		wrapped,
	)
}

type composePsRow struct {
	configFiles string
	workDir     string
	running     bool
}

type composeSearchParsed struct {
	resolvedRoot string
	files        []DockerComposeFile
	fileByPath   map[string]DockerComposeFile
	unmatched    []string
}

func parseComposeSearchResult(out string) (composeSearchParsed, error) {
	parsed := composeSearchParsed{
		fileByPath: make(map[string]DockerComposeFile),
	}
	foundPaths := make([]string, 0)
	rows := make([]composePsRow, 0)

	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "__ZLINK_ERR__\t"):
			code := strings.TrimSpace(strings.TrimPrefix(line, "__ZLINK_ERR__\t"))
			switch code {
			case "no_docker":
				return parsed, fmt.Errorf("未检测到 Docker 或当前用户无权限执行 docker 命令")
			case "no_root":
				return parsed, fmt.Errorf("根路径不存在或不可访问")
			default:
				return parsed, fmt.Errorf("Compose 搜索失败")
			}
		case strings.HasPrefix(line, "__ZLINK_ROOT__\t"):
			parsed.resolvedRoot = strings.TrimSpace(strings.TrimPrefix(line, "__ZLINK_ROOT__\t"))
		case strings.HasPrefix(line, "__ZLINK_FILE__\t"):
			p := strings.TrimSpace(strings.TrimPrefix(line, "__ZLINK_FILE__\t"))
			if p != "" {
				foundPaths = append(foundPaths, p)
			}
		case strings.HasPrefix(line, "__ZLINK_PS__\t"):
			payload := strings.TrimPrefix(line, "__ZLINK_PS__\t")
			parts := strings.Split(payload, "\t")
			if len(parts) < 3 {
				continue
			}
			rows = append(rows, composePsRow{
				configFiles: strings.TrimSpace(parts[0]),
				workDir:     strings.TrimSpace(parts[1]),
				running:     strings.EqualFold(strings.TrimSpace(parts[2]), "running"),
			})
		}
	}

	if parsed.resolvedRoot == "" {
		// 兜底：无 root 标记时仍按旧格式解析
		return parsed, fmt.Errorf("根路径不存在或不可访问")
	}

	configCounts := make(map[string]*composeCounts)
	dirCounts := make(map[string]*composeCounts)
	for _, row := range rows {
		if row.configFiles != "" {
			for _, cfg := range strings.Split(row.configFiles, ",") {
				cfg = normalizeComposeConfigPath(cfg)
				if cfg == "" {
					continue
				}
				agg := configCounts[cfg]
				if agg == nil {
					agg = &composeCounts{}
					configCounts[cfg] = agg
				}
				agg.total++
				if row.running {
					agg.running++
				}
			}
			continue
		}
		if row.workDir != "" {
			dir := normalizeComposeConfigPath(row.workDir)
			agg := dirCounts[dir]
			if agg == nil {
				agg = &composeCounts{}
				dirCounts[dir] = agg
			}
			agg.total++
			if row.running {
				agg.running++
			}
		}
	}

	// 同一目录存在多个 compose 文件时，仅有 working_dir 标签无法区分归属，走逐文件兜底
	dirFileCount := make(map[string]int)
	for _, p := range foundPaths {
		dirFileCount[pathDir(p)]++
	}

	seen := make(map[string]bool)
	for _, p := range foundPaths {
		if seen[p] {
			continue
		}
		seen[p] = true
		dir, name := splitRemoteFilePath(p)
		if !isComposeFileName(name) {
			continue
		}
		var total, running int
		matched := false
		if agg := configCounts[normalizeComposeConfigPath(p)]; agg != nil {
			total, running = agg.total, agg.running
			matched = true
		} else if agg := dirCounts[normalizeComposeConfigPath(dir)]; agg != nil && dirFileCount[dir] == 1 {
			total, running = agg.total, agg.running
			matched = true
		}
		entry := DockerComposeFile{
			Path:    p,
			Dir:     dir,
			Name:    name,
			Status:  composeStatusFromCounts(total, running),
			Total:   total,
			Running: running,
		}
		parsed.files = append(parsed.files, entry)
		parsed.fileByPath[p] = entry
		if !matched {
			parsed.unmatched = append(parsed.unmatched, p)
		}
	}

	sort.Slice(parsed.files, func(i, j int) bool {
		return parsed.files[i].Path < parsed.files[j].Path
	})
	return parsed, nil
}

type composeCounts struct {
	total   int
	running int
}

func normalizeComposeConfigPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.Trim(p, `"`)
	if p == "" {
		return ""
	}
	return path.Clean(p)
}

func pathDir(p string) string {
	dir, _ := splitRemoteFilePath(p)
	return dir
}

// collectComposeStatusFallback 对标签无法匹配的 Compose 文件，按文件并发查询状态
func (m *Manager) collectComposeStatusFallback(sess *Session, root string, unmatched []string, fileByPath map[string]DockerComposeFile) map[string]DockerComposeFile {
	result := make(map[string]DockerComposeFile)
	if len(unmatched) == 0 {
		return result
	}
	fullPaths := make([]string, 0, len(unmatched))
	for _, p := range unmatched {
		fullPaths = append(fullPaths, p)
	}
	quoted := make([]string, 0, len(fullPaths))
	for _, p := range fullPaths {
		quoted = append(quoted, shellQuote(p))
	}
	inner := fmt.Sprintf(
		`printf '%%s\n' %s | xargs -P %d -I{} sh -c %s _ {} | sort -u`,
		strings.Join(quoted, " "),
		composeSearchParallel,
		shellQuote(composeStatusPerFileShell),
	)
	out, err := runCommandCombined(sess, fmt.Sprintf(
		`(command -v timeout >/dev/null 2>&1 && timeout %d sh -c %s || sh -c %s)`,
		composeSearchTimeoutSec,
		shellQuote(inner),
		shellQuote(inner),
	))
	if err != nil && strings.TrimSpace(out) == "" {
		return result
	}
	for _, entry := range parseComposeSearchOutput(out) {
		base := fileByPath[entry.Path]
		entry.Dir = base.Dir
		entry.Name = base.Name
		result[entry.Path] = entry
	}
	return result
}

func parseComposeSearchOutput(out string) []DockerComposeFile {
	files := make([]DockerComposeFile, 0)
	seen := make(map[string]bool)
	for _, line := range strings.Split(out, "\n") {
		entry, ok := parseComposeSearchLine(line)
		if !ok || seen[entry.Path] {
			continue
		}
		seen[entry.Path] = true
		files = append(files, entry)
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].Path < files[j].Path
	})
	return files
}

func parseComposeSearchLine(line string) (DockerComposeFile, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return DockerComposeFile{}, false
	}
	parts := strings.Split(line, "\t")
	if len(parts) < 3 {
		return DockerComposeFile{}, false
	}
	path := strings.TrimSpace(parts[0])
	dir, name := splitRemoteFilePath(path)
	if path == "" || !isComposeFileName(name) {
		return DockerComposeFile{}, false
	}
	total := parsePositiveInt(parts[1])
	running := parsePositiveInt(parts[2])
	return DockerComposeFile{
		Path:    path,
		Dir:     dir,
		Name:    name,
		Status:  composeStatusFromCounts(total, running),
		Total:   total,
		Running: running,
	}, true
}

func composeStatusFromCounts(total, running int) string {
	switch {
	case total == 0:
		return "down"
	case running == 0:
		return "stopped"
	case running >= total:
		return "up"
	default:
		return "partial"
	}
}

func parsePositiveInt(s string) int {
	n := 0
	for _, c := range strings.TrimSpace(s) {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// ControlDockerCompose 控制远程 docker compose 项目
func (m *Manager) ControlDockerCompose(sessionID, composePath, action string) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}
	if err := ensureDocker(sess); err != nil {
		return err
	}

	dir, name := splitRemoteFilePath(composePath)
	if dir == "" || name == "" || !strings.HasPrefix(composePath, "/") || !isComposeFileName(name) {
		return fmt.Errorf("无效的 Compose 文件路径")
	}

	var composeAction string
	switch action {
	case "up":
		composeAction = "up -d"
	case "down":
		composeAction = "down"
	case "start":
		composeAction = "start"
	case "stop":
		composeAction = "stop"
	default:
		return fmt.Errorf("不支持的 Compose 操作: %s", action)
	}

	cmd := fmt.Sprintf(
		`cd %s && (docker compose -f %s %s || docker-compose -f %s %s)`,
		shellQuote(dir),
		shellQuote(name),
		composeAction,
		shellQuote(name),
		composeAction,
	)
	_, err = runCommandCombined(sess, cmd)
	return err
}

// ControlDockerService 启动、停止、重启或删除远程 Docker 容器/Swarm 服务
func (m *Manager) ControlDockerService(sessionID, id, name, kind, action string, replicas int) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}
	if err := ensureDocker(sess); err != nil {
		return err
	}

	var cmd string
	switch kind {
	case "container":
		if !isValidDockerRef(id) {
			return fmt.Errorf("无效的容器 ID")
		}
		switch action {
		case "start":
			cmd = fmt.Sprintf("docker start %s", id)
		case "stop":
			cmd = fmt.Sprintf("docker stop %s", id)
		case "restart":
			cmd = fmt.Sprintf("docker restart %s", id)
		case "delete":
			cmd = fmt.Sprintf("docker rm %s", id)
		default:
			return fmt.Errorf("不支持的操作: %s", action)
		}
	case "swarm":
		if !isValidDockerRef(id) {
			return fmt.Errorf("无效的服务 ID")
		}
		switch action {
		case "stop":
			cmd = fmt.Sprintf("docker service scale %s=0", id)
		case "start":
			if replicas < 1 {
				replicas = 1
			}
			cmd = fmt.Sprintf("docker service scale %s=%d", id, replicas)
		case "restart":
			cmd = fmt.Sprintf("docker service update --force %s", id)
		default:
			return fmt.Errorf("不支持的操作: %s", action)
		}
	default:
		return fmt.Errorf("未知的 Docker 类型")
	}

	_, err = runCommandCombined(sess, cmd)
	return err
}

func dockerLabelsCommand(id, kind string) (string, error) {
	if !isValidDockerRef(id) || strings.HasPrefix(id, "-") {
		return "", fmt.Errorf("无效的 Docker ID")
	}
	switch kind {
	case "container":
		return "docker container inspect --format '{{json .Config.Labels}}' " + shellQuote(id), nil
	case "swarm":
		return "docker service inspect --format '{{json .Spec.TaskTemplate.ContainerSpec.Labels}}' " + shellQuote(id), nil
	default:
		return "", fmt.Errorf("未知的 Docker 类型")
	}
}

// DockerLabels 只读取容器标签，不传输完整的 inspect 配置。
func (m *Manager) DockerLabels(sid, id, kind string) (map[string]string, error) {
	cmd, err := dockerLabelsCommand(id, kind)
	if err != nil {
		return nil, err
	}
	sess, err := m.getSession(sid)
	if err != nil {
		return nil, err
	}
	out, err := runCommandCombined(sess, cmd)
	if err != nil {
		return nil, err
	}
	var labels map[string]string
	if err := json.Unmarshal([]byte(out), &labels); err != nil {
		return nil, fmt.Errorf("无法解析 Docker 标签: %w", err)
	}
	if labels == nil {
		labels = map[string]string{}
	}
	return labels, nil
}

// GetDockerServiceLogs 返回远程 Docker 容器或 Swarm 服务的最近日志
func (m *Manager) GetDockerServiceLogs(sessionID, id, kind string, tail int) (string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	if err := ensureDocker(sess); err != nil {
		return "", err
	}
	if !isValidDockerRef(id) {
		return "", fmt.Errorf("无效的 Docker ID")
	}
	if tail <= 0 {
		tail = 500
	}
	if tail > 2000 {
		tail = 2000
	}

	var cmd string
	switch kind {
	case "container":
		cmd = fmt.Sprintf("docker logs --tail %d %s 2>&1", tail, id)
	case "swarm":
		cmd = fmt.Sprintf("docker service logs --tail %d %s 2>&1", tail, id)
	default:
		return "", fmt.Errorf("未知的 Docker 类型")
	}
	out, err := runCommandCombined(sess, cmd)
	if err != nil && strings.TrimSpace(out) == "" {
		return "", err
	}
	return out, nil
}

// DockerPruneResult 镜像清理结果
type DockerPruneResult struct {
	Message string `json:"message"`
	Output  string `json:"output"`
}

// PruneDockerImages 按选项清理远程未使用镜像与构建缓存
func (m *Manager) PruneDockerImages(sessionID string, unusedTags, buildCache bool) (*DockerPruneResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	if err := ensureDocker(sess); err != nil {
		return nil, err
	}

	var outputs []string

	imageCmd := "docker image prune -f"
	if unusedTags {
		imageCmd = "docker image prune -a -f"
	}
	out, err := runCommandCombined(sess, imageCmd)
	if err != nil {
		return nil, fmt.Errorf("清理镜像失败: %v", err)
	}
	if out != "" {
		outputs = append(outputs, out)
	}

	if buildCache {
		cacheOut, cacheErr := runCommandCombined(sess,
			`docker builder prune -af 2>/dev/null || docker builder prune -f 2>/dev/null`)
		if cacheErr != nil {
			return nil, fmt.Errorf("清理构建缓存失败: %v", cacheErr)
		}
		if cacheOut != "" {
			outputs = append(outputs, cacheOut)
		}
	}

	result := &DockerPruneResult{
		Message: "镜像清理完成",
		Output:  strings.Join(outputs, "\n"),
	}
	return result, nil
}

// RemoveDockerImage 删除未使用的远程 Docker 镜像
func (m *Manager) RemoveDockerImage(sessionID, id, repository, tag string) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}
	if err := ensureDocker(sess); err != nil {
		return err
	}
	if !isValidDockerRef(id) {
		return fmt.Errorf("无效的镜像 ID")
	}
	if repository != "" && !isValidDockerRepo(repository) {
		return fmt.Errorf("无效的镜像仓库名")
	}
	if tag != "" && tag != "<none>" && !isValidDockerRef(tag) {
		return fmt.Errorf("无效的镜像标签")
	}

	used := collectUsedImageRefs(sess)
	if isDockerImageInUse(used, id, repository, tag) {
		return fmt.Errorf("镜像正在使用中，无法删除")
	}

	_, err = runCommandCombined(sess, fmt.Sprintf("docker rmi %s", id))
	return err
}

const (
	dockerServiceListCmd = `docker service ls --format '{{.ID}}\t{{.Name}}\t{{.Image}}\t{{.Replicas}}\t{{.Ports}}' 2>/dev/null`
	dockerPsListCmd      = `docker ps -a --format '{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}\t{{.CreatedAt}}'`
	dockerImagesListCmd  = `docker images --format '{{.ID}}\t{{.Repository}}\t{{.Tag}}\t{{.Size}}\t{{.CreatedAt}}'`
	dockerInspectImgCmd  = `docker ps -aq 2>/dev/null | xargs -r docker inspect -f '{{.Image}}' 2>/dev/null`
)

// GetDockerOverview 查询远程 Docker 服务与镜像。
// 将相互独立的远端命令并发执行，并复用已获取的 ps / service ls 结果标记镜像占用，
// 避免串行多次 SSH 往返和重复查询。
func (m *Manager) GetDockerOverview(sessionID string) (*DockerOverview, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	if err := ensureDocker(sess); err != nil {
		return nil, err
	}

	var swarmOut, psOut, imagesOut, inspectOut string
	var wg sync.WaitGroup
	fetch := func(dst *string, cmd string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			*dst, _ = runCommandCombined(sess, cmd)
		}()
	}
	fetch(&swarmOut, dockerServiceListCmd)
	fetch(&psOut, dockerPsListCmd)
	fetch(&imagesOut, dockerImagesListCmd)
	fetch(&inspectOut, dockerInspectImgCmd)
	wg.Wait()

	used := make(map[string]bool)
	for _, line := range strings.Split(psOut, "\n") {
		if fields := strings.Split(line, "\t"); len(fields) > 2 {
			markDockerUsedImageRef(used, fields[2])
		}
	}
	for _, line := range strings.Split(swarmOut, "\n") {
		if fields := strings.Split(line, "\t"); len(fields) > 2 {
			markDockerUsedImageRef(used, fields[2])
		}
	}
	for _, line := range strings.Split(inspectOut, "\n") {
		markDockerUsedImageRef(used, line)
	}

	return &DockerOverview{
		Services: parseDockerServices(swarmOut, psOut),
		Images:   parseDockerImages(imagesOut, used),
	}, nil
}

func listDockerServices(sess *Session) []DockerService {
	swarmOut, _ := runCommandCombined(sess, dockerServiceListCmd)
	containerOut, _ := runCommandCombined(sess, dockerPsListCmd)
	return parseDockerServices(swarmOut, containerOut)
}

func parseDockerServices(swarmOut, containerOut string) []DockerService {
	var services []DockerService

	for _, line := range strings.Split(swarmOut, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 4 {
			continue
		}
		ports := ""
		if len(fields) > 4 {
			ports = fields[4]
		}
		services = append(services, DockerService{
			ID:     fields[0],
			Name:   fields[1],
			Image:  fields[2],
			Status: fields[3],
			Ports:  ports,
			Memory: "-",
			Kind:   "swarm",
		})
	}

	for _, line := range strings.Split(containerOut, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 4 {
			continue
		}
		svc := DockerService{
			ID:     fields[0],
			Name:   fields[1],
			Image:  fields[2],
			Status: fields[3],
			Memory: "-",
			Kind:   "container",
		}
		if len(fields) > 4 {
			svc.Ports = fields[4]
		}
		if len(fields) > 5 {
			svc.CreatedAt = fields[5]
		}
		services = append(services, svc)
	}

	if services == nil {
		return []DockerService{}
	}
	return services
}

// GetDockerServiceMemoryStats 返回 Docker 服务/容器内存占用。该操作会调用 docker stats，单独请求避免阻塞列表加载。
func (m *Manager) GetDockerServiceMemoryStats(sessionID string) ([]DockerServiceMemory, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}

	var memStats dockerMemoryStats
	var swarmOut, containerOut string
	var wg sync.WaitGroup
	fetch := func(run func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			run()
		}()
	}
	fetch(func() { memStats = collectDockerMemoryStats(sess) })
	fetch(func() {
		swarmOut, _ = runCommandCombined(sess,
			`docker service ls --format '{{.ID}}\t{{.Name}}' 2>/dev/null`)
	})
	fetch(func() {
		containerOut, _ = runCommandCombined(sess,
			`docker ps -a --format '{{.ID}}\t{{.Names}}'`)
	})
	wg.Wait()

	items := make([]DockerServiceMemory, 0)
	for _, line := range strings.Split(swarmOut, "\n") {
		fields := strings.Split(strings.TrimSpace(line), "\t")
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimSpace(fields[1])
		items = append(items, DockerServiceMemory{
			ID:     strings.TrimSpace(fields[0]),
			Name:   name,
			Kind:   "swarm",
			Memory: formatDockerMemory(memStats.serviceBytes[name]),
		})
	}

	for _, line := range strings.Split(containerOut, "\n") {
		fields := strings.Split(strings.TrimSpace(line), "\t")
		if len(fields) < 2 {
			continue
		}
		id := strings.TrimSpace(fields[0])
		name := strings.TrimSpace(fields[1])
		items = append(items, DockerServiceMemory{
			ID:     id,
			Name:   name,
			Kind:   "container",
			Memory: memStats.containerMemory(id, name),
		})
	}
	if items == nil {
		return []DockerServiceMemory{}, nil
	}
	return items, nil
}

type dockerMemoryStats struct {
	byID         map[string]string
	byName       map[string]string
	serviceBytes map[string]int64
}

func (s dockerMemoryStats) containerMemory(id, name string) string {
	if v := s.byID[id]; v != "" {
		return v
	}
	for key, v := range s.byID {
		if strings.HasPrefix(key, id) || strings.HasPrefix(id, key) {
			return v
		}
	}
	if v := s.byName[name]; v != "" {
		return v
	}
	return "-"
}

func collectDockerMemoryStats(sess *Session) dockerMemoryStats {
	stats := dockerMemoryStats{
		byID:         make(map[string]string),
		byName:       make(map[string]string),
		serviceBytes: make(map[string]int64),
	}
	// docker stats 在容器较多或守护进程繁忙时可能耗时较久，设置 15 秒超时避免一直阻塞
	out, err := runCommandCombined(sess,
		`if command -v timeout >/dev/null 2>&1; then timeout 15 docker stats --no-stream --format '{{.Container}}\t{{.Name}}\t{{.MemUsage}}' 2>/dev/null; else docker stats --no-stream --format '{{.Container}}\t{{.Name}}\t{{.MemUsage}}' 2>/dev/null; fi`)
	if err != nil && strings.TrimSpace(out) == "" {
		return stats
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Split(strings.TrimSpace(line), "\t")
		if len(fields) < 3 {
			continue
		}
		id := strings.TrimSpace(fields[0])
		name := strings.TrimSpace(fields[1])
		memUsage := strings.TrimSpace(fields[2])
		usedText := strings.TrimSpace(strings.Split(memUsage, "/")[0])
		if id != "" {
			stats.byID[id] = usedText
		}
		if name != "" {
			stats.byName[name] = usedText
		}
		if serviceName := swarmServiceNameFromTask(name); serviceName != "" {
			stats.serviceBytes[serviceName] += parseDockerMemoryBytes(usedText)
		}
	}
	return stats
}

func swarmServiceNameFromTask(name string) string {
	parts := strings.Split(strings.TrimSpace(name), ".")
	if len(parts) < 3 {
		return ""
	}
	if parsePositiveInt(parts[1]) <= 0 {
		return ""
	}
	return parts[0]
}

func parseDockerMemoryBytes(value string) int64 {
	fields := strings.Fields(strings.TrimSpace(value))
	if len(fields) == 0 {
		return 0
	}
	numText := fields[0]
	unit := ""
	if len(fields) > 1 {
		unit = fields[1]
	} else {
		for i, r := range numText {
			if (r < '0' || r > '9') && r != '.' {
				unit = numText[i:]
				numText = numText[:i]
				break
			}
		}
	}
	var n float64
	if _, err := fmt.Sscanf(numText, "%f", &n); err != nil {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "b", "byte", "bytes", "":
		return int64(n)
	case "kb", "kib":
		return int64(n * 1024)
	case "mb", "mib":
		return int64(n * 1024 * 1024)
	case "gb", "gib":
		return int64(n * 1024 * 1024 * 1024)
	case "tb", "tib":
		return int64(n * 1024 * 1024 * 1024 * 1024)
	default:
		return 0
	}
}

func formatDockerMemory(bytes int64) string {
	if bytes <= 0 {
		return "-"
	}
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	value := float64(bytes)
	for _, suffix := range []string{"KB", "MB", "GB", "TB"} {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%.1f %s", value, suffix)
		}
	}
	return fmt.Sprintf("%.1f PB", value/unit)
}

func markDockerUsedImageRef(used map[string]bool, ref string) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return
	}
	used[ref] = true
	if strings.HasPrefix(ref, "sha256:") {
		hash := strings.TrimPrefix(ref, "sha256:")
		if len(hash) >= 12 {
			used[hash[:12]] = true
		}
	}
}

func collectUsedImageRefs(sess *Session) map[string]bool {
	used := make(map[string]bool)
	var containerImages, swarmImages, imageIDs string
	var wg sync.WaitGroup
	fetch := func(dst *string, cmd string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			*dst, _ = runCommandCombined(sess, cmd)
		}()
	}
	fetch(&containerImages, `docker ps -a --format '{{.Image}}'`)
	fetch(&swarmImages, `docker service ls --format '{{.Image}}' 2>/dev/null`)
	fetch(&imageIDs, dockerInspectImgCmd)
	wg.Wait()

	for _, line := range strings.Split(containerImages+"\n"+swarmImages+"\n"+imageIDs, "\n") {
		markDockerUsedImageRef(used, line)
	}
	return used
}

func isDockerImageInUse(used map[string]bool, id, repository, tag string) bool {
	if used[id] {
		return true
	}
	if repository != "" && tag != "" && tag != "<none>" {
		if used[repository+":"+tag] {
			return true
		}
	}
	if repository != "" && tag == "<none>" {
		if used[repository] {
			return true
		}
	}
	return false
}

func listDockerImages(sess *Session) []DockerImage {
	used := collectUsedImageRefs(sess)
	out, _ := runCommandCombined(sess, dockerImagesListCmd)
	return parseDockerImages(out, used)
}

func parseDockerImages(out string, used map[string]bool) []DockerImage {
	var images []DockerImage
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 4 {
			continue
		}
		img := DockerImage{
			ID:         fields[0],
			Repository: fields[1],
			Tag:        fields[2],
			Size:       fields[3],
			InUse:      isDockerImageInUse(used, fields[0], fields[1], fields[2]),
		}
		if len(fields) > 4 {
			img.CreatedAt = fields[4]
		}
		images = append(images, img)
	}
	if images == nil {
		return []DockerImage{}
	}
	return images
}
