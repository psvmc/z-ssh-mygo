package terminal

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
)

// NginxCertInfo 一张证书及其引用配置
type NginxCertInfo struct {
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	ExpireAt string   `json:"expire_at"`
	Expired  bool     `json:"expired"`
	Valid    bool     `json:"valid"`
	Domains  []string `json:"domains"`
	Error    string   `json:"error,omitempty"`
	Configs  []string `json:"configs"`
}

// NginxCertsResult 证书扫描结果
type NginxCertsResult struct {
	Certs         []NginxCertInfo `json:"certs"`
	NoCertConfigs []string        `json:"no_cert_configs"`
}

var (
	nginxConfFileRe = regexp.MustCompile(`(?i)^#\s*configuration\s+file\s+(.+?)\s*:?\s*$`)
	sslCertRe       = regexp.MustCompile(`(?i)^\s*ssl_certificate\s+([^;]+);`)
	endDateRe       = regexp.MustCompile(`(?i)notAfter=(.+)`)
	subjectCNRe     = regexp.MustCompile(`(?i)(?:^|[,/\s])CN\s*=\s*([^/,=\n]+)`)
	dnsNameRe       = regexp.MustCompile(`(?i)DNS:([^\s,]+)`)
	nginxServerRe   = regexp.MustCompile(`(?i)^\s*server\s*\{`)
)

const DefaultNginxConfRoot = "/etc/nginx/conf.d"

// ListNginxCerts 扫描指定根目录下 Nginx 配置中的 SSL 证书及引用关系
func (m *Manager) ListNginxCerts(sessionID, root string) (*NginxCertsResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}

	root = NormalizeNginxConfRoot(root)
	prefix := detectNginxPrefix(runCommandOutput(sess, `nginx -V 2>&1`))
	fileList := runCommandOutput(sess, fmt.Sprintf(
		`find %s -path %s -prune -o -type f \( -name '*.conf' -o -name 'nginx.conf' \) -print 2>/dev/null | head -n 500`,
		shellQuote(root),
		shellQuote(path.Join(root, "_bak")),
	))
	certConfigs, noCertConfigs := scanNginxCertsFromFiles(sess, fileList, prefix)

	result := &NginxCertsResult{
		Certs:         []NginxCertInfo{},
		NoCertConfigs: uniqueSorted(noCertConfigs),
	}

	if len(certConfigs) == 0 {
		return result, nil
	}

	paths := make([]string, 0, len(certConfigs))
	for p := range certConfigs {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	infoMap := fetchCertOpenSSLInfo(sess, paths)
	items := make([]NginxCertInfo, 0, len(paths))
	for _, p := range paths {
		configs := uniqueSorted(certConfigs[p])
		info := infoMap[p]
		info.Name = certDisplayName(p)
		info.Path = p
		info.Configs = configs
		if info.Domains == nil {
			info.Domains = []string{}
		}
		items = append(items, info)
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Expired != items[j].Expired {
			return items[i].Expired
		}
		if items[i].ExpireAt != items[j].ExpireAt {
			return items[i].ExpireAt < items[j].ExpireAt
		}
		return items[i].Name < items[j].Name
	})
	result.Certs = items
	return result, nil
}

// NormalizeNginxConfRoot 规范化配置根目录，空值时返回默认路径
func NormalizeNginxConfRoot(root string) string {
	root = strings.TrimSpace(root)
	if root == "" {
		return DefaultNginxConfRoot
	}
	root = path.Clean(root)
	if !strings.HasPrefix(root, "/") {
		root = "/" + root
	}
	if root == "." || root == "/" {
		return DefaultNginxConfRoot
	}
	return root
}

// BackupNginxConfig 将配置文件移动到配置根目录下的 _bak 文件夹
func (m *Manager) BackupNginxConfig(sessionID, root, remotePath string) (string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}

	root = NormalizeNginxConfRoot(root)
	remotePath = normalizeRemotePath(remotePath)
	if remotePath == "" || remotePath == "/" {
		return "", fmt.Errorf("无效的配置文件路径")
	}

	rootPrefix := root + "/"
	if remotePath != root && !strings.HasPrefix(remotePath, rootPrefix) {
		return "", fmt.Errorf("只能删除配置根目录下的文件")
	}

	bakDir := path.Join(root, "_bak")
	bakPrefix := bakDir + "/"
	if remotePath == bakDir || strings.HasPrefix(remotePath, bakPrefix) {
		return "", fmt.Errorf("备份目录中的文件不能再次删除")
	}

	info, err := sess.SFTP.Stat(remotePath)
	if err != nil {
		return "", fmt.Errorf("配置文件不存在: %s", remotePath)
	}
	if info.IsDir() {
		return "", fmt.Errorf("不支持删除目录")
	}

	baseName := path.Base(remotePath)
	dest := path.Join(bakDir, baseName)
	if _, err := sess.SFTP.Stat(dest); err == nil {
		ext := path.Ext(baseName)
		stem := strings.TrimSuffix(baseName, ext)
		dest = path.Join(bakDir, fmt.Sprintf("%s_%d%s", stem, time.Now().Unix(), ext))
	}

	cmd := fmt.Sprintf(
		"mkdir -p %s && mv %s %s",
		shellQuote(bakDir),
		shellQuote(remotePath),
		shellQuote(dest),
	)
	if err := sess.runCommand(cmd); err != nil {
		return "", fmt.Errorf("移动到备份目录失败: %w", err)
	}
	return dest, nil
}

// TestNginxConfig 执行 nginx -t 检验配置
func (m *Manager) TestNginxConfig(sessionID string) (ok bool, output string, err error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return false, "", err
	}
	out, runErr := runCommandCombined(sess, "nginx -t")
	if out == "" && runErr != nil {
		return false, "", fmt.Errorf("执行 nginx -t 失败: %w", runErr)
	}
	if runErr != nil {
		return false, out, nil
	}
	return true, out, nil
}

// RestartNginx 先检测配置，通过后重启 nginx 服务
func (m *Manager) RestartNginx(sessionID string) (string, error) {
	ok, testOut, err := m.TestNginxConfig(sessionID)
	if err != nil {
		return "", err
	}
	if !ok {
		msg := strings.TrimSpace(testOut)
		if msg == "" {
			msg = "配置检测未通过"
		}
		return testOut, fmt.Errorf("配置检测未通过，已取消重启:\n%s", msg)
	}

	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}

	commands := []string{
		"systemctl restart nginx",
		"service nginx restart",
		"nginx -s reload",
	}
	var lastErr error
	var lastOut string
	for _, cmd := range commands {
		out, runErr := runCommandCombined(sess, cmd)
		lastOut = out
		if runErr == nil {
			parts := []string{}
			if strings.TrimSpace(testOut) != "" {
				parts = append(parts, strings.TrimSpace(testOut))
			}
			if strings.TrimSpace(out) != "" {
				parts = append(parts, strings.TrimSpace(out))
			}
			parts = append(parts, "Nginx 已重启")
			return strings.Join(parts, "\n"), nil
		}
		lastErr = runErr
	}
	if strings.TrimSpace(lastOut) != "" {
		return lastOut, fmt.Errorf("%s", lastOut)
	}
	if lastErr != nil {
		return "", fmt.Errorf("重启 Nginx 失败: %w", lastErr)
	}
	return "", fmt.Errorf("重启 Nginx 失败")
}

func detectNginxPrefix(nginxV string) string {
	for _, part := range strings.Fields(nginxV) {
		if strings.HasPrefix(part, "--prefix=") {
			return strings.TrimPrefix(part, "--prefix=")
		}
		if strings.HasPrefix(part, "prefix=") {
			return strings.TrimPrefix(part, "prefix=")
		}
	}
	return "/etc/nginx"
}

type nginxFileMeta struct {
	hasSSL    bool
	hasServer bool
}

// parseNginxCertScan 解析 nginx -T 输出，返回证书引用与未配置证书的站点配置
func parseNginxCertScan(dump, prefix string) (map[string][]string, []string) {
	certConfigs := map[string][]string{}
	if strings.TrimSpace(dump) == "" {
		return certConfigs, nil
	}

	fileMeta := map[string]*nginxFileMeta{}
	currentFile := ""
	for _, line := range strings.Split(dump, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := nginxConfFileRe.FindStringSubmatch(line); len(m) == 2 {
			currentFile = strings.TrimSpace(m[1])
			if currentFile != "" && fileMeta[currentFile] == nil {
				fileMeta[currentFile] = &nginxFileMeta{}
			}
			continue
		}
		if currentFile == "" {
			continue
		}
		meta := fileMeta[currentFile]
		if meta == nil {
			meta = &nginxFileMeta{}
			fileMeta[currentFile] = meta
		}
		if nginxServerRe.MatchString(line) {
			meta.hasServer = true
		}
		certPath := extractSSLCertificatePath(line)
		if certPath == "" {
			continue
		}
		certPath = resolveNginxPath(certPath, prefix)
		meta.hasSSL = true
		certConfigs[certPath] = append(certConfigs[certPath], currentFile)
	}

	var noCert []string
	for file, meta := range fileMeta {
		if meta != nil && meta.hasServer && !meta.hasSSL {
			noCert = append(noCert, file)
		}
	}
	return certConfigs, noCert
}

// 兼容旧测试名
func parseNginxSSLCertificates(dump, prefix string) map[string][]string {
	certs, _ := parseNginxCertScan(dump, prefix)
	return certs
}

func scanNginxCertsFromFiles(sess *Session, fileList, prefix string) (map[string][]string, []string) {
	certConfigs := map[string][]string{}
	files := strings.Split(fileList, "\n")
	var cleaned []string
	for _, f := range files {
		f = strings.TrimSpace(f)
		if f != "" {
			cleaned = append(cleaned, f)
		}
	}
	if len(cleaned) == 0 {
		return certConfigs, nil
	}

	serverFiles := map[string]struct{}{}
	sslFiles := map[string]struct{}{}

	const batchSize = 40
	for i := 0; i < len(cleaned); i += batchSize {
		end := i + batchSize
		if end > len(cleaned) {
			end = len(cleaned)
		}
		batch := cleaned[i:end]
		quoted := make([]string, len(batch))
		for j, f := range batch {
			quoted[j] = shellQuote(f)
		}
		joined := strings.Join(quoted, " ")

		serverOut := runCommandOutput(sess, fmt.Sprintf(
			`grep -l -E '^\s*server\s*\{' %s 2>/dev/null || true`,
			joined,
		))
		for _, line := range strings.Split(serverOut, "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				serverFiles[line] = struct{}{}
			}
		}

		out := runCommandOutput(sess, fmt.Sprintf(
			`grep -H -E '^\s*ssl_certificate\s+' %s 2>/dev/null || true`,
			joined,
		))
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			idx := strings.Index(line, ":")
			if idx <= 0 {
				continue
			}
			filePath := line[:idx]
			certPath := extractSSLCertificatePath(line[idx+1:])
			if certPath == "" {
				continue
			}
			certPath = resolveNginxPath(certPath, prefix)
			sslFiles[filePath] = struct{}{}
			certConfigs[certPath] = append(certConfigs[certPath], filePath)
		}
	}

	var noCert []string
	for f := range serverFiles {
		if _, ok := sslFiles[f]; !ok {
			noCert = append(noCert, f)
		}
	}
	return certConfigs, noCert
}

func extractSSLCertificatePath(line string) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return ""
	}
	// 排除 ssl_certificate_key / ssl_trusted_certificate
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "ssl_certificate_key") || strings.HasPrefix(lower, "ssl_trusted_certificate") {
		return ""
	}
	m := sslCertRe.FindStringSubmatch(trimmed)
	if len(m) != 2 {
		return ""
	}
	raw := strings.TrimSpace(m[1])
	raw = strings.Trim(raw, `"'`)
	if raw == "" || strings.Contains(raw, "$") {
		return ""
	}
	return raw
}

func resolveNginxPath(p, prefix string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return p
	}
	if strings.HasPrefix(p, "/") {
		return path.Clean(p)
	}
	if prefix == "" {
		prefix = "/etc/nginx"
	}
	return path.Clean(path.Join(prefix, p))
}

func certDisplayName(certPath string) string {
	parts := strings.Split(path.Clean(certPath), "/")
	for i, part := range parts {
		if part == "live" && i+1 < len(parts) && parts[i+1] != "" {
			return parts[i+1]
		}
	}
	base := path.Base(certPath)
	ext := path.Ext(base)
	if ext != "" {
		return strings.TrimSuffix(base, ext)
	}
	return base
}

func fetchCertOpenSSLInfo(sess *Session, paths []string) map[string]NginxCertInfo {
	result := make(map[string]NginxCertInfo, len(paths))
	if len(paths) == 0 {
		return result
	}

	var b strings.Builder
	b.WriteString("set +e\n")
	for _, p := range paths {
		qp := shellQuote(p)
		b.WriteString("printf '%s\\n' '===CERT_START==='\n")
		b.WriteString("printf '%s\\n' " + qp + "\n")
		b.WriteString(fmt.Sprintf(`
if [ ! -f %s ] && [ ! -L %s ]; then
  echo "STATUS=missing"
else
  end_line=$(openssl x509 -in %s -noout -enddate 2>/dev/null)
  sub_line=$(openssl x509 -in %s -noout -subject 2>/dev/null)
  san_line=$(openssl x509 -in %s -noout -ext subjectAltName 2>/dev/null)
  if [ -z "$end_line" ]; then
    echo "STATUS=invalid"
  else
    echo "$end_line"
    echo "$sub_line"
    echo "$san_line"
    if openssl x509 -in %s -noout -checkend 0 >/dev/null 2>&1; then
      echo "STATUS=ok"
    else
      echo "STATUS=expired"
    fi
  fi
fi
`, qp, qp, qp, qp, qp, qp))
	}
	b.WriteString("true\n")

	out := runCommandOutput(sess, b.String())
	blocks := strings.Split(out, "===CERT_START===")
	for _, block := range blocks {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		nl := strings.IndexByte(block, '\n')
		var certPath, body string
		if nl < 0 {
			certPath = strings.TrimSpace(block)
			body = ""
		} else {
			certPath = strings.TrimSpace(block[:nl])
			body = block[nl+1:]
		}
		if certPath == "" {
			continue
		}
		result[certPath] = parseOpenSSLCertBlock(body)
	}

	// 补全未解析到的路径
	for _, p := range paths {
		if _, ok := result[p]; !ok {
			result[p] = NginxCertInfo{
				Valid:   false,
				Expired: true,
				Error:   "无法读取证书信息",
				Domains: []string{},
			}
		}
	}
	return result
}

func parseOpenSSLCertBlock(body string) NginxCertInfo {
	info := NginxCertInfo{
		Domains: []string{},
		Valid:   false,
		Expired: true,
	}
	status := ""
	var domainSet = map[string]struct{}{}

	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "STATUS=") {
			status = strings.TrimPrefix(line, "STATUS=")
			continue
		}
		if m := endDateRe.FindStringSubmatch(line); len(m) == 2 {
			info.ExpireAt = formatCertExpireAt(strings.TrimSpace(m[1]))
			continue
		}
		if strings.Contains(strings.ToLower(line), "subject=") || strings.HasPrefix(strings.ToLower(line), "subject:") {
			if m := subjectCNRe.FindStringSubmatch(line); len(m) == 2 {
				cn := strings.TrimSpace(m[1])
				if cn != "" {
					domainSet[cn] = struct{}{}
				}
			}
			continue
		}
		for _, m := range dnsNameRe.FindAllStringSubmatch(line, -1) {
			if len(m) == 2 {
				d := strings.TrimSpace(m[1])
				if d != "" {
					domainSet[d] = struct{}{}
				}
			}
		}
	}

	for d := range domainSet {
		info.Domains = append(info.Domains, d)
	}
	sort.Strings(info.Domains)

	switch status {
	case "ok":
		info.Valid = true
		info.Expired = false
	case "expired":
		info.Valid = false
		info.Expired = true
	case "missing":
		info.Valid = false
		info.Expired = true
		info.Error = "证书文件不存在"
	case "invalid":
		info.Valid = false
		info.Expired = true
		info.Error = "无法解析证书"
	default:
		// 无 STATUS 时用到期时间兜底（避免误判为有效）
		if info.ExpireAt != "" {
			if t, err := time.ParseInLocation("2006-01-02 15:04:05", info.ExpireAt, time.Local); err == nil {
				info.Expired = time.Now().After(t)
				info.Valid = !info.Expired
			} else {
				info.Valid = false
				info.Expired = true
				info.Error = "无法判断证书有效期"
			}
		} else {
			info.Valid = false
			info.Expired = true
			info.Error = "无法读取证书信息"
		}
	}
	return info
}

func formatCertExpireAt(raw string) string {
	raw = strings.TrimSpace(raw)
	layouts := []string{
		"Jan 2 15:04:05 2006 MST",
		"Jan 02 15:04:05 2006 MST",
		time.RFC3339,
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.Local().Format("2006-01-02 15:04:05")
		}
	}
	return raw
}

func uniqueSorted(items []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}
