package terminal

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// DockerMirrorInfo Docker 镜像源配置信息
type DockerMirrorInfo struct {
	DockerInstalled    bool     `json:"docker_installed"`
	ConfigPath         string   `json:"config_path"`
	ConfigExists       bool     `json:"config_exists"`
	ConfigReadable     bool     `json:"config_readable"`
	ConfigValid        bool     `json:"config_valid"`
	RegistryMirrors    []string `json:"registry_mirrors"`
	EffectiveMirrors   []string `json:"effective_mirrors"`
	InsecureRegistries []string `json:"insecure_registries"`
	SystemdMirrors     []string `json:"systemd_mirrors"`
	OtherKeys          []string `json:"other_keys"`
	RawConfig          string   `json:"raw_config"`
	CanSudo            bool     `json:"can_sudo"`
}

// DockerRestartReport Docker 重启前后容器恢复情况
type DockerRestartReport struct {
	SnapshotAvailable bool     `json:"snapshot_available"`
	DaemonReady       bool     `json:"daemon_ready"`
	PreviouslyRunning []string `json:"previously_running"`
	CurrentlyRunning  []string `json:"currently_running"`
	AlreadyRunning    []string `json:"already_running"`
	Restored          []string `json:"restored"`
	Failed            []string `json:"failed"`
}

type dockerContainerRef struct {
	ID   string
	Name string
}

func (c dockerContainerRef) Display() string {
	if c.Name != "" {
		return fmt.Sprintf("%s (%s)", c.Name, c.ID)
	}
	return c.ID
}

var (
	dockerMirrorURLRe    = regexp.MustCompile(`^https?://[A-Za-z0-9._~:\[\]-]+(/[A-Za-z0-9._~/-]*)?$`)
	dockerContainerRefRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
	dockerImageRefRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*(:[A-Za-z0-9._-]+)?$`)
)

const dockerDaemonConfigPath = "/etc/docker/daemon.json"

// GetDockerMirrorInfo 查看远程 Docker 当前生效镜像源与 daemon.json 配置
func (m *Manager) GetDockerMirrorInfo(sessionID string) (*DockerMirrorInfo, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	return readDockerMirrorInfo(sess), nil
}

func readDockerMirrorInfo(sess *Session) *DockerMirrorInfo {
	info := &DockerMirrorInfo{
		ConfigPath:         dockerDaemonConfigPath,
		RegistryMirrors:    []string{},
		EffectiveMirrors:   []string{},
		InsecureRegistries: []string{},
		SystemdMirrors:     []string{},
		OtherKeys:          []string{},
		ConfigValid:        true,
	}
	_, dockerErr := runCommandCombined(sess, "docker version")
	info.DockerInstalled = dockerErr == nil

	raw, exists, readable := readDockerDaemonConfig(sess)
	info.ConfigExists = exists
	info.ConfigReadable = readable
	info.RawConfig = raw
	if readable && strings.TrimSpace(raw) != "" {
		mirrors, insecure, otherKeys, ok := parseDockerDaemonConfig(raw)
		info.ConfigValid = ok
		if ok {
			info.RegistryMirrors = mirrors
			info.InsecureRegistries = insecure
			info.OtherKeys = otherKeys
		}
	}

	if info.DockerInstalled {
		info.EffectiveMirrors = readDockerEffectiveMirrors(sess)
	}
	info.SystemdMirrors = parseSystemdMirrorFlags(runCommandOutput(sess, `grep -h -- '--registry-mirror' /etc/systemd/system/docker.service.d/*.conf /etc/systemd/system/docker.service 2>/dev/null`))
	_, canSudoErr := sess.RunCommand("sudo -n true")
	info.CanSudo = canSudoErr == nil
	return info
}

func readDockerDaemonConfig(sess *Session) (raw string, exists bool, readable bool) {
	if out := runCommandOutput(sess, "cat "+shellQuote(dockerDaemonConfigPath)+" 2>/dev/null"); out != "" {
		return out, true, true
	}
	existsOut := runCommandOutput(sess, "test -f "+shellQuote(dockerDaemonConfigPath)+" && echo yes")
	exists = strings.TrimSpace(existsOut) == "yes"
	if !exists {
		return "", false, true
	}
	if sess.getSudoPassword() != "" {
		if out, err := runElevated(sess, "cat "+shellQuote(dockerDaemonConfigPath)); err == nil {
			return strings.TrimSpace(out), true, true
		}
	} else if out, err := sess.RunCommand("sudo -n -p '' cat " + shellQuote(dockerDaemonConfigPath)); err == nil {
		return strings.TrimSpace(out), true, true
	}
	return "", true, false
}

// parseDockerDaemonConfig 解析 daemon.json，返回 registry-mirrors、insecure-registries 与其他保留键名
func parseDockerDaemonConfig(raw string) (mirrors, insecure, otherKeys []string, valid bool) {
	mirrors, insecure, otherKeys = []string{}, []string{}, []string{}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return mirrors, insecure, otherKeys, false
	}
	for key := range doc {
		switch key {
		case "registry-mirrors":
			m, err := decodeStringSlice(doc[key])
			if err != nil {
				return mirrors, insecure, otherKeys, false
			}
			mirrors = m
		case "insecure-registries":
			m, err := decodeStringSlice(doc[key])
			if err != nil {
				return mirrors, insecure, otherKeys, false
			}
			insecure = m
		default:
			otherKeys = append(otherKeys, key)
		}
	}
	sort.Strings(otherKeys)
	return mirrors, insecure, otherKeys, true
}

func decodeStringSlice(raw json.RawMessage) ([]string, error) {
	var items []string
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []string{}
	}
	return items, nil
}

// readDockerEffectiveMirrors 优先通过 docker info 的 JSON 输出读取生效镜像源，失败时回退文本解析
func readDockerEffectiveMirrors(sess *Session) []string {
	out := runCommandOutput(sess, `docker info --format '{{json .RegistryConfig.Mirrors}}' 2>/dev/null`)
	if out != "" {
		var mirrors []string
		if err := json.Unmarshal([]byte(out), &mirrors); err == nil {
			if mirrors == nil {
				mirrors = []string{}
			}
			return mirrors
		}
	}
	return parseDockerInfoMirrors(runCommandOutput(sess, "docker info 2>/dev/null"))
}

// parseDockerInfoMirrors 解析 docker info 输出中的 Registry Mirrors 段落
func parseDockerInfoMirrors(out string) []string {
	mirrors := []string{}
	lines := strings.Split(out, "\n")
	inSection := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !inSection {
			if strings.HasPrefix(trimmed, "Registry Mirrors:") {
				inSection = true
				rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "Registry Mirrors:"))
				if isDockerMirrorURL(rest) {
					mirrors = append(mirrors, rest)
				}
			}
			continue
		}
		if trimmed == "" || !isDockerMirrorURL(trimmed) {
			break
		}
		mirrors = append(mirrors, trimmed)
	}
	return mirrors
}

func isDockerMirrorURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func parseSystemdMirrorFlags(out string) []string {
	mirrors := []string{}
	seen := map[string]bool{}
	add := func(v string) {
		v = strings.Trim(v, `"'`)
		if v != "" && !seen[v] {
			seen[v] = true
			mirrors = append(mirrors, v)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		for i := 0; i < len(fields); i++ {
			token := strings.Trim(fields[i], `"'`)
			if token == "--registry-mirror" && i+1 < len(fields) {
				add(fields[i+1])
				i++
				continue
			}
			if strings.HasPrefix(token, "--registry-mirror=") {
				add(strings.TrimPrefix(token, "--registry-mirror="))
			}
		}
	}
	return mirrors
}

// ValidateDockerMirrors lets the native editor check addresses before saving.
func ValidateDockerMirrors(input []string) error {
	_, err := normalizeDockerMirrors(input)
	return err
}

func normalizeDockerMirrors(input []string) ([]string, error) {
	mirrors := []string{}
	seen := map[string]bool{}
	for _, raw := range input {
		m := strings.TrimSpace(raw)
		if m == "" || seen[m] {
			continue
		}
		if len(m) > 256 || !dockerMirrorURLRe.MatchString(m) {
			return nil, fmt.Errorf("镜像源地址无效: %s（需以 http:// 或 https:// 开头）", m)
		}
		seen[m] = true
		mirrors = append(mirrors, m)
	}
	if len(mirrors) > 10 {
		return nil, fmt.Errorf("镜像源地址最多 10 个")
	}
	return mirrors, nil
}

// buildDockerDaemonJSON 合并现有 daemon.json，更新 registry-mirrors 并保留其他字段
func buildDockerDaemonJSON(existingRaw string, mirrors []string) (string, error) {
	doc := map[string]interface{}{}
	if strings.TrimSpace(existingRaw) != "" {
		if err := json.Unmarshal([]byte(existingRaw), &doc); err != nil {
			return "", fmt.Errorf("现有 daemon.json 不是合法 JSON，请先手动修复: %v", err)
		}
	}
	if len(mirrors) == 0 {
		delete(doc, "registry-mirrors")
	} else {
		doc["registry-mirrors"] = mirrors
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return string(out) + "\n", nil
}

// SetDockerMirrors 更新远程 Docker 镜像源（写入 /etc/docker/daemon.json），可选重启 Docker
// 重启前会记录运行中的容器，重启后自动拉起未能自行恢复的容器
func (m *Manager) SetDockerMirrors(sessionID string, mirrors []string, restartDocker bool) (string, *DockerRestartReport, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", nil, err
	}
	normalized, err := normalizeDockerMirrors(mirrors)
	if err != nil {
		return "", nil, err
	}

	existingRaw := ""
	if raw, exists, readable := readDockerDaemonConfig(sess); readable {
		if exists {
			existingRaw = raw
		}
	} else {
		// 文件存在但当前无法读取：通过 sudo 读取以保留其他配置
		if out, err := runElevated(sess, "cat "+shellQuote(dockerDaemonConfigPath)); err == nil {
			existingRaw = strings.TrimSpace(out)
		} else {
			return "", nil, fmt.Errorf("无法读取现有 %s，为避免覆盖配置已取消: %w", dockerDaemonConfigPath, err)
		}
	}

	content, err := buildDockerDaemonJSON(existingRaw, normalized)
	if err != nil {
		return "", nil, err
	}

	if _, err := runElevated(sess, "mkdir -p /etc/docker"); err != nil {
		return "", nil, fmt.Errorf("创建 /etc/docker 目录失败: %w", err)
	}
	// 备份现有配置
	backupPath := fmt.Sprintf("%s.zlink.bak.%s", dockerDaemonConfigPath, time.Now().Format("20060102150405"))
	_, _ = runElevated(sess, fmt.Sprintf("test -f %s && cp -a %s %s", shellQuote(dockerDaemonConfigPath), shellQuote(dockerDaemonConfigPath), shellQuote(backupPath)))

	tmpPath, err := uploadTempRemoteFile(sess, []byte(content))
	if err != nil {
		return "", nil, fmt.Errorf("上传配置失败: %w", err)
	}
	defer func() {
		_ = sess.SFTP.Remove(tmpPath)
	}()
	if _, err := runElevated(sess, fmt.Sprintf("install -m 644 -o root -g root %s %s", shellQuote(tmpPath), shellQuote(dockerDaemonConfigPath))); err != nil {
		return "", nil, fmt.Errorf("写入 daemon.json 失败: %w", err)
	}

	if !restartDocker {
		return "镜像源配置已保存，重启 Docker 后生效", nil, nil
	}
	report, err := restartDockerAndRestoreContainers(sess)
	if err != nil {
		return "", report, fmt.Errorf("配置已保存，但重启 Docker 失败: %w", err)
	}
	return buildDockerRestartMessage(report), report, nil
}

// restartDockerAndRestoreContainers 记录重启前运行中的容器，重启 Docker 后把未自动恢复的容器重新启动
func restartDockerAndRestoreContainers(sess *Session) (*DockerRestartReport, error) {
	report := &DockerRestartReport{
		PreviouslyRunning: []string{},
		CurrentlyRunning:  []string{},
		AlreadyRunning:    []string{},
		Restored:          []string{},
		Failed:            []string{},
	}

	before, err := listDockerRunningContainers(sess)
	if err == nil {
		report.SnapshotAvailable = true
		for _, c := range before {
			report.PreviouslyRunning = append(report.PreviouslyRunning, c.Display())
		}
	} else {
		before = nil
	}

	if _, err := runElevated(sess, "systemctl restart docker 2>/dev/null || service docker restart"); err != nil {
		return report, err
	}
	if !waitForDockerReady(sess, 30*time.Second) {
		// 守护进程未就绪，无法确认/恢复容器，将重启前的容器列入失败项提示人工处理
		for _, c := range before {
			report.Failed = append(report.Failed, c.Display())
		}
		return report, nil
	}
	report.DaemonReady = true

	// 给 restart 策略容器留出自启时间，避免误判为未恢复
	time.Sleep(1500 * time.Millisecond)

	after, _ := listDockerRunningContainers(sess)
	already, pending := splitRunningContainers(before, after)
	for _, c := range already {
		report.AlreadyRunning = append(report.AlreadyRunning, c.Display())
	}
	for _, c := range pending {
		if _, err := runElevated(sess, "docker start "+shellQuote(c.ID)); err != nil {
			// docker start 报错时再确认一次，容器可能已被 restart 策略异步拉起
			if waitForDockerContainerRunning(sess, c.ID, 4*time.Second) {
				report.AlreadyRunning = append(report.AlreadyRunning, c.Display())
				continue
			}
			report.Failed = append(report.Failed, c.Display())
			continue
		}
		report.Restored = append(report.Restored, c.Display())
	}

	if final, err := listDockerRunningContainers(sess); err == nil {
		for _, c := range final {
			report.CurrentlyRunning = append(report.CurrentlyRunning, c.Display())
		}
	}
	return report, nil
}

// splitRunningContainers 将重启前的运行容器拆分为已自动恢复运行与仍需拉起两部分
func splitRunningContainers(before, after []dockerContainerRef) (already, pending []dockerContainerRef) {
	running := make(map[string]bool, len(after))
	for _, c := range after {
		running[c.ID] = true
	}
	for _, c := range before {
		if running[c.ID] {
			already = append(already, c)
		} else {
			pending = append(pending, c)
		}
	}
	return already, pending
}

func isDockerContainerRunning(sess *Session, id string) bool {
	out, err := runElevated(sess, "docker inspect --format '{{.State.Running}}' "+shellQuote(id))
	return err == nil && strings.TrimSpace(out) == "true"
}

func waitForDockerContainerRunning(sess *Session, id string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if isDockerContainerRunning(sess, id) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func listDockerRunningContainers(sess *Session) ([]dockerContainerRef, error) {
	out, err := runElevated(sess, `docker ps --format '{{.ID}}|{{.Names}}'`)
	if err != nil {
		return nil, err
	}
	var refs []dockerContainerRef
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 2)
		id := strings.TrimSpace(parts[0])
		if !dockerContainerRefRe.MatchString(id) {
			continue
		}
		name := ""
		if len(parts) == 2 {
			name = strings.TrimSpace(parts[1])
		}
		refs = append(refs, dockerContainerRef{ID: id, Name: name})
	}
	return refs, nil
}

func waitForDockerReady(sess *Session, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if _, err := runElevated(sess, "docker info >/dev/null 2>&1"); err == nil {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(600 * time.Millisecond)
	}
}

func buildDockerRestartMessage(r *DockerRestartReport) string {
	msg := "镜像源配置已保存并已重启 Docker 生效"
	if r == nil || !r.SnapshotAvailable {
		return msg + "（未能获取重启前运行容器列表，请手动确认容器状态）"
	}
	if !r.DaemonReady {
		return msg + "，但 Docker 守护进程未在预期时间内就绪，请检查 Docker 服务状态"
	}
	if len(r.PreviouslyRunning) == 0 {
		return msg + "，重启前无运行中的容器"
	}
	msg += fmt.Sprintf("，重启前运行中的容器 %d 个", len(r.PreviouslyRunning))
	if len(r.Restored) > 0 {
		msg += fmt.Sprintf("，已自动拉起 %d 个", len(r.Restored))
	}
	if len(r.Failed) > 0 {
		msg += fmt.Sprintf("，拉起失败 %d 个: %s", len(r.Failed), strings.Join(r.Failed, "、"))
	} else if len(r.Restored) == 0 {
		msg += "，均已随 Docker 自动恢复"
	}
	return msg
}

// DockerPullTestResult 直接执行 docker pull 的测试结果
type DockerPullTestResult struct {
	Image      string `json:"image"`
	OK         bool   `json:"ok"`
	DurationMS int64  `json:"duration_ms"`
	Message    string `json:"message"`
}

// TestDockerPull 直接使用远程当前生效的镜像源执行 docker pull，成功即视为测试通过
func (m *Manager) TestDockerPull(sessionID, image string) (*DockerPullTestResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	imageRef, err := normalizeMirrorTestImage(image)
	if err != nil {
		return nil, err
	}
	elapsed, ok, msg, err := execDockerPullWithCleanup(sess, imageRef, "拉取成功")
	if err != nil {
		return nil, err
	}
	return &DockerPullTestResult{
		Image: imageRef, OK: ok, DurationMS: elapsed, Message: msg,
	}, nil
}

// execDockerPullWithCleanup 执行 docker pull（60 秒超时），成功后清理测试镜像
func execDockerPullWithCleanup(sess *Session, pullRef, successMsg string) (elapsed int64, ok bool, message string, err error) {
	start := time.Now()
	out, pullErr := runElevated(sess, "timeout 60 docker pull "+shellQuote(pullRef)+" 2>&1")
	if pullErr != nil && strings.Contains(strings.ToLower(out), "timeout: not found") {
		out, pullErr = runElevated(sess, "docker pull "+shellQuote(pullRef)+" 2>&1")
	}
	elapsed = time.Since(start).Milliseconds()
	if pullErr != nil && IsSudoPasswordRequired(pullErr) {
		return 0, false, "", pullErr
	}
	if pullErr != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = pullErr.Error()
		}
		if elapsed >= 59000 && strings.Contains(strings.ToLower(msg), "timed out") {
			msg = "拉取超时（60 秒）"
		}
		return elapsed, false, truncateDockerMessage(msg), nil
	}
	// 清理测试镜像，避免在远端残留
	_, _ = runElevated(sess, "docker rmi "+shellQuote(pullRef)+" >/dev/null 2>&1")
	return elapsed, true, successMsg, nil
}

// normalizeMirrorTestImage 校验测试镜像并补全 library/ 前缀与 :latest 标签
func normalizeMirrorTestImage(image string) (string, error) {
	image = strings.TrimSpace(image)
	if image == "" {
		image = "hello-world:latest"
	}
	if len(image) > 200 || strings.Contains(image, "..") || strings.Contains(image, "//") || !dockerImageRefRe.MatchString(image) {
		return "", fmt.Errorf("测试镜像名称无效: %s", image)
	}
	// 去掉末尾标签后判断仓库路径
	repo := image
	if idx := strings.LastIndex(image, ":"); idx > strings.LastIndex(image, "/") {
		repo = image[:idx]
	}
	if !strings.Contains(repo, "/") {
		image = "library/" + image
	}
	if !strings.Contains(image[strings.LastIndex(image, "/")+1:], ":") {
		image += ":latest"
	}
	return image, nil
}

// DockerMirrorPullResult 单个镜像源实际拉取测试结果
type DockerMirrorPullResult struct {
	Mirror     string `json:"mirror"`
	PullImage  string `json:"pull_image"`
	OK         bool   `json:"ok"`
	DurationMS int64  `json:"duration_ms"`
	Message    string `json:"message"`
}

// TestDockerMirrorPull 通过指定镜像源地址拼接拉取地址执行真实的 docker pull（成功自动清理）。
// 不修改 daemon.json、不重启 Docker。
func (m *Manager) TestDockerMirrorPull(sessionID, mirror, image string) (*DockerMirrorPullResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	pullImage, normalizedMirror, err := buildMirrorPullImage(mirror, image)
	if err != nil {
		return nil, err
	}
	elapsed, ok, msg, err := execDockerPullWithCleanup(sess, pullImage, "拉取成功，已自动清理测试镜像")
	if err != nil {
		return nil, err
	}
	return &DockerMirrorPullResult{
		Mirror: normalizedMirror, PullImage: pullImage, OK: ok, DurationMS: elapsed, Message: msg,
	}, nil
}

func buildMirrorPullImage(mirror, image string) (pullImage, normalizedMirror string, err error) {
	m := strings.TrimRight(strings.TrimSpace(mirror), "/")
	if m == "" || len(m) > 256 || !dockerMirrorURLRe.MatchString(m) {
		return "", "", fmt.Errorf("镜像源地址无效: %s（需以 http:// 或 https:// 开头）", strings.TrimSpace(mirror))
	}
	imageRef, err := normalizeMirrorTestImage(image)
	if err != nil {
		return "", "", err
	}
	hostPath := strings.TrimPrefix(strings.TrimPrefix(m, "https://"), "http://")
	return hostPath + "/" + imageRef, m, nil
}

func truncateDockerMessage(msg string) string {
	msg = strings.Join(strings.Fields(msg), " ")
	runes := []rune(msg)
	if len(runes) > 240 {
		return string(runes[:240]) + "..."
	}
	return msg
}
