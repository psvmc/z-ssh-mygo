package terminal

import (
	"fmt"
	"net"
	"path"
	"regexp"
	"sort"
	"strings"
)

// NginxServerSiteLine 配置文件内单个站点（合并同名 server 块后）
type NginxServerSiteLine struct {
	Type        string   `json:"type"`
	ServerNames []string `json:"server_names"`
	Listen      []string `json:"listen"`
	Target      string   `json:"target"`
	Targets     []string `json:"targets"`
}

// NginxServerInfo 单个配置文件汇总信息
type NginxServerInfo struct {
	Type          string                `json:"type"`
	ServerNames   []string              `json:"server_names"`
	Listen        []string              `json:"listen"`
	Root          string                `json:"root,omitempty"`
	ProxyHost     string                `json:"proxy_host,omitempty"`
	ProxyPort     string                `json:"proxy_port,omitempty"`
	ProxyTarget   string                `json:"proxy_target,omitempty"`
	ProxyBackends []string              `json:"proxy_backends,omitempty"`
	Sites         []NginxServerSiteLine `json:"sites"`
	ConfigFile    string                `json:"config_file"`
}

// NginxServersResult Nginx 站点列表
type NginxServersResult struct {
	Servers []NginxServerInfo `json:"servers"`
}

var (
	nginxListenRe         = regexp.MustCompile(`(?i)^\s*listen\s+([^;]+);`)
	nginxServerNameRe     = regexp.MustCompile(`(?i)^\s*server_name\s+([^;]+);`)
	nginxRootRe           = regexp.MustCompile(`(?i)^\s*root\s+([^;]+);`)
	nginxAliasRe          = regexp.MustCompile(`(?i)^\s*alias\s+([^;]+);`)
	nginxProxyPassRe      = regexp.MustCompile(`(?i)^\s*proxy_pass\s+([^;]+);`)
	nginxLocationRe       = regexp.MustCompile(`(?i)^\s*location\s+([^{;]+)`)
	nginxInternalRe       = regexp.MustCompile(`(?i)^\s*internal\s*;`)
	nginxUpstreamRe       = regexp.MustCompile(`(?i)^\s*upstream\s+([^{;]+)`)
	nginxUpstreamServerRe = regexp.MustCompile(`(?i)^\s*server\s+([^;]+);`)
)

// ListNginxServers 扫描指定根目录下 Nginx server 块
func (m *Manager) ListNginxServers(sessionID, root string) (*NginxServersResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}

	root = NormalizeNginxConfRoot(root)
	prefix := detectNginxPrefix(runCommandOutput(sess, `nginx -V 2>&1`))

	dump := runCommandOutput(sess, "nginx -T 2>&1")
	upstreams := parseNginxUpstreamsFromDump(dump)
	servers := parseNginxServersFromDump(dump, root, prefix, upstreams)
	if len(servers) == 0 {
		if len(upstreams) == 0 {
			upstreams = scanNginxUpstreamsFromFiles(sess, root)
		}
		servers = scanNginxServersFromFiles(sess, root, prefix, upstreams)
	}

	if servers == nil {
		servers = []NginxServerInfo{}
	}

	servers = mergeNginxServers(servers)

	sort.SliceStable(servers, func(i, j int) bool {
		a := path.Base(servers[i].ConfigFile)
		b := path.Base(servers[j].ConfigFile)
		if a != b {
			return a < b
		}
		return servers[i].ConfigFile < servers[j].ConfigFile
	})

	return &NginxServersResult{Servers: servers}, nil
}

func primaryServerName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

func nginxServerMergeKey(info NginxServerInfo) string {
	names := append([]string(nil), info.ServerNames...)
	sort.Strings(names)
	return info.ConfigFile + "\x00" + strings.Join(names, ",")
}

func mergeNginxServers(servers []NginxServerInfo) []NginxServerInfo {
	if len(servers) == 0 {
		return servers
	}
	bySite := mergeNginxServerBlocksByName(servers)
	return mergeNginxServerBlocksByFile(bySite)
}

func mergeNginxServerBlocksByName(servers []NginxServerInfo) []NginxServerInfo {
	if len(servers) <= 1 {
		return servers
	}

	groups := map[string][]NginxServerInfo{}
	var order []string
	for _, s := range servers {
		key := nginxServerMergeKey(s)
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], s)
	}

	merged := make([]NginxServerInfo, 0, len(order))
	for _, key := range order {
		items := groups[key]
		if len(items) == 1 {
			merged = append(merged, items[0])
			continue
		}
		merged = append(merged, mergeNginxServerGroup(items))
	}
	return merged
}

func mergeNginxServerBlocksByFile(servers []NginxServerInfo) []NginxServerInfo {
	if len(servers) == 0 {
		return servers
	}

	groups := map[string][]NginxServerInfo{}
	var order []string
	for _, s := range servers {
		file := s.ConfigFile
		if _, ok := groups[file]; !ok {
			order = append(order, file)
		}
		groups[file] = append(groups[file], s)
	}

	merged := make([]NginxServerInfo, 0, len(order))
	for _, file := range order {
		items := groups[file]
		if len(items) == 1 {
			merged = append(merged, finalizeNginxServerRecord(items[0]))
			continue
		}
		merged = append(merged, mergeNginxServerFileGroup(items))
	}
	return merged
}

func mergeNginxServerFileGroup(items []NginxServerInfo) NginxServerInfo {
	siteLines := make([]NginxServerSiteLine, 0, len(items))
	hasStatic := false
	hasProxy := false
	configFile := items[0].ConfigFile

	for _, item := range items {
		switch item.Type {
		case "static":
			hasStatic = true
		case "proxy":
			hasProxy = true
		case "all":
			hasStatic = true
			hasProxy = true
		}
		siteLines = append(siteLines, nginxServerToSiteLines(item)...)
	}

	sort.SliceStable(siteLines, func(i, j int) bool {
		a := primaryServerName(siteLines[i].ServerNames)
		b := primaryServerName(siteLines[j].ServerNames)
		if a != b {
			return a < b
		}
		return siteLines[i].Type < siteLines[j].Type
	})

	recordType := pickNginxFileType(hasStatic, hasProxy)
	return buildNginxServerRecord(configFile, recordType, siteLines)
}

func finalizeNginxServerRecord(item NginxServerInfo) NginxServerInfo {
	siteLines := nginxServerToSiteLines(item)
	recordType := nginxRecordTypeFromSiteLines(siteLines, item.Type)
	return buildNginxServerRecord(item.ConfigFile, recordType, siteLines)
}

func nginxRecordTypeFromSiteLines(siteLines []NginxServerSiteLine, fallback string) string {
	hasStatic, hasProxy := nginxSiteLinesFlags(siteLines)
	if hasStatic || hasProxy {
		return pickNginxFileType(hasStatic, hasProxy)
	}
	return fallback
}

func nginxSiteLinesFlags(siteLines []NginxServerSiteLine) (hasStatic, hasProxy bool) {
	for _, site := range siteLines {
		switch site.Type {
		case "static":
			hasStatic = true
		case "proxy":
			hasProxy = true
		}
	}
	return hasStatic, hasProxy
}

func buildNginxServerRecord(configFile, recordType string, sites []NginxServerSiteLine) NginxServerInfo {
	var allNames, allListens []string
	for _, site := range sites {
		allNames = append(allNames, site.ServerNames...)
		allListens = append(allListens, site.Listen...)
	}
	if sites == nil {
		sites = []NginxServerSiteLine{}
	}
	return NginxServerInfo{
		Type:        recordType,
		ServerNames: uniqueSorted(allNames),
		Listen:      sortNginxListenPorts(uniqueSorted(allListens)),
		Sites:       sites,
		ConfigFile:  configFile,
	}
}

func nginxServerToSiteLine(item NginxServerInfo) NginxServerSiteLine {
	lines := nginxServerToSiteLines(item)
	if len(lines) == 0 {
		return NginxServerSiteLine{
			Type:        item.Type,
			ServerNames: uniqueSorted(append([]string(nil), item.ServerNames...)),
			Listen:      sortNginxListenPorts(uniqueSorted(append([]string(nil), item.Listen...))),
			Target:      "-",
		}
	}
	return lines[0]
}

func nginxServerToSiteLines(item NginxServerInfo) []NginxServerSiteLine {
	names := uniqueSorted(append([]string(nil), item.ServerNames...))
	listen := sortNginxListenPorts(uniqueSorted(append([]string(nil), item.Listen...)))

	makeLine := func(siteType string, targets []string) NginxServerSiteLine {
		target := "-"
		if len(targets) > 0 {
			target = strings.Join(targets, ", ")
		}
		return NginxServerSiteLine{
			Type:        siteType,
			ServerNames: names,
			Listen:      listen,
			Target:      target,
			Targets:     targets,
		}
	}

	switch item.Type {
	case "all":
		var lines []NginxServerSiteLine
		if item.Root != "" {
			lines = append(lines, makeLine("static", []string{item.Root}))
		}
		if proxyTargets := nginxServerProxyTargets(item); len(proxyTargets) > 0 {
			lines = append(lines, makeLine("proxy", proxyTargets))
		}
		if len(lines) == 0 {
			return []NginxServerSiteLine{makeLine("other", nil)}
		}
		return lines
	default:
		targets := nginxServerTargets(item)
		return []NginxServerSiteLine{makeLine(item.Type, targets)}
	}
}

func nginxServerProxyTargets(item NginxServerInfo) []string {
	if len(item.ProxyBackends) > 0 {
		return uniqueSorted(append([]string(nil), item.ProxyBackends...))
	}
	if item.ProxyTarget != "" {
		return []string{item.ProxyTarget}
	}
	return nil
}

func nginxServerTargets(item NginxServerInfo) []string {
	switch item.Type {
	case "static":
		if item.Root != "" {
			return []string{item.Root}
		}
	case "proxy":
		return nginxServerProxyTargets(item)
	case "all":
		var targets []string
		if item.Root != "" {
			targets = append(targets, item.Root)
		}
		targets = append(targets, nginxServerProxyTargets(item)...)
		return uniqueSorted(targets)
	}
	return nil
}

func nginxServerTargetLabel(item NginxServerInfo) string {
	switch item.Type {
	case "static":
		return item.Root
	case "proxy", "all":
		if len(item.ProxyBackends) > 0 {
			return strings.Join(item.ProxyBackends, ", ")
		}
		return item.ProxyTarget
	default:
		return ""
	}
}

func pickNginxFileType(hasStatic, hasProxy bool) string {
	if hasStatic && hasProxy {
		return "all"
	}
	if hasProxy {
		return "proxy"
	}
	if hasStatic {
		return "static"
	}
	return "other"
}

func mergeNginxServerGroup(items []NginxServerInfo) NginxServerInfo {
	var listens, names, backends []string
	var root, proxyTarget, proxyHost, proxyPort, configFile string
	bestType := "other"

	for _, item := range items {
		configFile = item.ConfigFile
		listens = append(listens, item.Listen...)
		names = append(names, item.ServerNames...)
		bestType = pickMergedNginxType(bestType, item.Type)
		if item.Root != "" {
			root = item.Root
		}
		if item.ProxyTarget != "" {
			proxyTarget = item.ProxyTarget
			proxyHost = item.ProxyHost
			proxyPort = item.ProxyPort
		}
		backends = append(backends, item.ProxyBackends...)
	}

	backends = uniqueSorted(backends)
	if len(backends) > 0 {
		proxyTarget = strings.Join(backends, ", ")
	}

	return NginxServerInfo{
		Type:          bestType,
		ServerNames:   uniqueSorted(names),
		Listen:        sortNginxListenPorts(uniqueSorted(listens)),
		Root:          root,
		ProxyHost:     proxyHost,
		ProxyPort:     proxyPort,
		ProxyTarget:   proxyTarget,
		ProxyBackends: backends,
		ConfigFile:    configFile,
	}
}

func pickMergedNginxType(a, b string) string {
	return pickNginxFileType(nginxTypeHasStatic(a) || nginxTypeHasStatic(b), nginxTypeHasProxy(a) || nginxTypeHasProxy(b))
}

func nginxTypeHasStatic(t string) bool {
	return t == "static" || t == "all"
}

func nginxTypeHasProxy(t string) bool {
	return t == "proxy" || t == "all"
}

func sortNginxListenPorts(listens []string) []string {
	if len(listens) <= 1 {
		return listens
	}
	type listenItem struct {
		sortKey int
		value   string
	}
	items := make([]listenItem, 0, len(listens))
	for _, listen := range listens {
		items = append(items, listenItem{
			sortKey: nginxListenSortKey(listen),
			value:   listen,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].sortKey != items[j].sortKey {
			return items[i].sortKey < items[j].sortKey
		}
		return items[i].value < items[j].value
	})
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.value)
	}
	return out
}

func nginxListenSortKey(listen string) int {
	fields := strings.Fields(strings.TrimSpace(listen))
	if len(fields) == 0 {
		return 99999
	}
	port := fields[0]
	if idx := strings.Index(port, ":"); idx >= 0 {
		port = port[idx+1:]
	}
	switch port {
	case "http":
		return 80
	case "https":
		return 443
	}
	var n int
	fmt.Sscanf(port, "%d", &n)
	if n > 0 {
		return n
	}
	return 99999
}

func isNginxFileUnderRoot(filePath, root string) bool {
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		return false
	}
	root = NormalizeNginxConfRoot(root)
	if filePath == root {
		return true
	}
	prefix := root + "/"
	return strings.HasPrefix(filePath, prefix)
}

func parseNginxServersFromDump(dump, root, prefix string, upstreams map[string][]string) []NginxServerInfo {
	if strings.TrimSpace(dump) == "" {
		return nil
	}

	var servers []NginxServerInfo
	currentFile := ""
	inServer := false
	var serverLines []string
	braceDepth := 0

	for _, line := range strings.Split(dump, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := nginxConfFileRe.FindStringSubmatch(line); len(m) == 2 {
			currentFile = strings.TrimSpace(m[1])
			continue
		}
		if !isNginxFileUnderRoot(currentFile, root) {
			continue
		}

		trimmed := stripNginxComment(line)
		if !inServer {
			if nginxServerRe.MatchString(trimmed) && strings.Contains(trimmed, "{") {
				inServer = true
				serverLines = []string{trimmed}
				braceDepth = countNetBraces(trimmed)
				if braceDepth <= 0 {
					servers = append(servers, buildNginxServerInfo(strings.Join(serverLines, "\n"), currentFile, prefix, upstreams))
					inServer = false
					serverLines = nil
				}
			}
			continue
		}

		serverLines = append(serverLines, trimmed)
		braceDepth += countNetBraces(trimmed)
		if braceDepth <= 0 {
			servers = append(servers, buildNginxServerInfo(strings.Join(serverLines, "\n"), currentFile, prefix, upstreams))
			inServer = false
			serverLines = nil
			braceDepth = 0
		}
	}
	return servers
}

func scanNginxServersFromFiles(sess *Session, root, prefix string, upstreams map[string][]string) []NginxServerInfo {
	fileList := runCommandOutput(sess, fmt.Sprintf(
		`find %s -path %s -prune -o -type f \( -name '*.conf' -o -name 'nginx.conf' \) -print 2>/dev/null | head -n 500`,
		shellQuote(root),
		shellQuote(path.Join(root, "_bak")),
	))

	files := strings.Split(fileList, "\n")
	var cleaned []string
	for _, f := range files {
		f = strings.TrimSpace(f)
		if f != "" {
			cleaned = append(cleaned, f)
		}
	}
	if len(cleaned) == 0 {
		return nil
	}

	var servers []NginxServerInfo
	for _, filePath := range cleaned {
		content := runCommandOutput(sess, fmt.Sprintf(`cat %s 2>/dev/null || true`, shellQuote(filePath)))
		if strings.TrimSpace(content) == "" {
			continue
		}
		for _, block := range splitNginxServerBlocks(content) {
			servers = append(servers, buildNginxServerInfo(block, filePath, prefix, upstreams))
		}
	}
	return servers
}

func splitNginxServerBlocks(content string) []string {
	var blocks []string
	inServer := false
	var lines []string
	braceDepth := 0

	for _, line := range strings.Split(content, "\n") {
		trimmed := stripNginxComment(line)
		if !inServer {
			if nginxServerRe.MatchString(trimmed) && strings.Contains(trimmed, "{") {
				inServer = true
				lines = []string{trimmed}
				braceDepth = countNetBraces(trimmed)
				if braceDepth <= 0 {
					blocks = append(blocks, strings.Join(lines, "\n"))
					inServer = false
					lines = nil
				}
			}
			continue
		}
		lines = append(lines, trimmed)
		braceDepth += countNetBraces(trimmed)
		if braceDepth <= 0 {
			blocks = append(blocks, strings.Join(lines, "\n"))
			inServer = false
			lines = nil
		}
	}
	return blocks
}

func buildNginxServerInfo(block, configFile, prefix string, upstreams map[string][]string) NginxServerInfo {
	info := NginxServerInfo{
		Type:       "other",
		ConfigFile: configFile,
	}

	depth := 0
	curLoc := ""
	locProxy := map[string]string{}
	locRoot := map[string]string{}
	locInternal := map[string]bool{}
	rootAtServer := ""

	for _, line := range strings.Split(block, "\n") {
		trimmed := stripNginxComment(line)
		if trimmed == "" {
			continue
		}
		open := strings.Count(trimmed, "{")
		close := strings.Count(trimmed, "}")

		if depth == 1 {
			if m := nginxListenRe.FindStringSubmatch(trimmed); len(m) == 2 {
				info.Listen = append(info.Listen, cleanNginxDirectiveValue(m[1]))
			}
			if m := nginxServerNameRe.FindStringSubmatch(trimmed); len(m) == 2 {
				info.ServerNames = append(info.ServerNames, splitNginxServerNames(m[1])...)
			}
			if m := nginxRootRe.FindStringSubmatch(trimmed); len(m) == 2 {
				rootAtServer = resolveNginxPath(cleanNginxDirectiveValue(m[1]), prefix)
			}
			if m := nginxLocationRe.FindStringSubmatch(trimmed); len(m) == 2 {
				curLoc = strings.TrimSpace(m[1])
			}
		} else if depth >= 2 && curLoc != "" {
			if nginxInternalRe.MatchString(trimmed) {
				locInternal[curLoc] = true
			}
			if m := nginxProxyPassRe.FindStringSubmatch(trimmed); len(m) == 2 {
				locProxy[curLoc] = cleanNginxDirectiveValue(m[1])
			}
			if m := nginxRootRe.FindStringSubmatch(trimmed); len(m) == 2 {
				if !shouldIgnoreNginxLocationRoot(curLoc, locInternal) {
					locRoot[curLoc] = resolveNginxPath(cleanNginxDirectiveValue(m[1]), prefix)
				}
			}
			if m := nginxAliasRe.FindStringSubmatch(trimmed); len(m) == 2 {
				if !shouldIgnoreNginxLocationRoot(curLoc, locInternal) {
					locRoot[curLoc] = resolveNginxPath(cleanNginxDirectiveValue(m[1]), prefix)
				}
			}
		}

		depth += open - close
		if depth <= 1 {
			curLoc = ""
		}
	}

	if proxyBackends := collectNginxProxyTargets(locProxy, upstreams); len(proxyBackends) > 0 {
		info.ProxyBackends = proxyBackends
		info.ProxyTarget = strings.Join(proxyBackends, ", ")
		if loc := pickNginxProxyPassLocation(locProxy); loc != "" {
			host, port, _ := parseNginxProxyTarget(locProxy[loc])
			info.ProxyHost = host
			info.ProxyPort = port
		}
	}
	if root := pickNginxRoot(rootAtServer, locRoot); root != "" {
		info.Root = root
	}

	switch {
	case info.Root != "" && len(info.ProxyBackends) > 0:
		info.Type = "all"
	case len(info.ProxyBackends) > 0:
		info.Type = "proxy"
	case info.Root != "":
		info.Type = "static"
	}

	info.Listen = sortNginxListenPorts(uniqueSorted(info.Listen))
	info.ServerNames = uniqueSorted(info.ServerNames)
	if len(info.ServerNames) == 0 {
		info.ServerNames = []string{"_"}
	}
	return info
}

func stripNginxComment(line string) string {
	line = strings.TrimRight(line, "\r")
	inQuote := byte(0)
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if inQuote != 0 {
			if ch == inQuote {
				inQuote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			inQuote = ch
			continue
		}
		if ch == '#' {
			return strings.TrimSpace(line[:i])
		}
	}
	return strings.TrimSpace(line)
}

func countNetBraces(line string) int {
	return strings.Count(line, "{") - strings.Count(line, "}")
}

func cleanNginxDirectiveValue(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, `"'`)
	if idx := strings.Index(raw, "#"); idx >= 0 {
		raw = strings.TrimSpace(raw[:idx])
	}
	return raw
}

func splitNginxServerNames(raw string) []string {
	raw = cleanNginxDirectiveValue(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Fields(raw)
	var names []string
	for _, p := range parts {
		p = strings.Trim(p, ";")
		if p != "" && p != ";" {
			names = append(names, p)
		}
	}
	return names
}

func pickNginxProxyPass(locProxy map[string]string) string {
	loc := pickNginxProxyPassLocation(locProxy)
	if loc == "" {
		return ""
	}
	return locProxy[loc]
}

func pickNginxProxyPassLocation(locProxy map[string]string) string {
	if len(locProxy) == 0 {
		return ""
	}
	priority := []string{"/", "= /", "^~ /"}
	for _, loc := range priority {
		if _, ok := locProxy[loc]; ok {
			return loc
		}
	}
	locs := make([]string, 0, len(locProxy))
	for loc := range locProxy {
		locs = append(locs, loc)
	}
	sort.Strings(locs)
	for _, loc := range locs {
		if strings.HasPrefix(loc, "/") && !strings.Contains(loc, "~") {
			return loc
		}
	}
	return locs[0]
}

func collectNginxProxyTargets(locProxy map[string]string, upstreams map[string][]string) []string {
	if len(locProxy) == 0 {
		return nil
	}
	locs := make([]string, 0, len(locProxy))
	for loc := range locProxy {
		locs = append(locs, loc)
	}
	sort.Strings(locs)

	var targets []string
	for _, loc := range locs {
		var tmp NginxServerInfo
		applyNginxProxyTarget(&tmp, locProxy[loc], upstreams)
		if len(tmp.ProxyBackends) > 0 {
			targets = append(targets, tmp.ProxyBackends...)
			continue
		}
		if tmp.ProxyTarget != "" {
			targets = append(targets, tmp.ProxyTarget)
		}
	}
	return uniqueSorted(targets)
}

func pickNginxRoot(rootAtServer string, locRoot map[string]string) string {
	if rootAtServer != "" {
		return rootAtServer
	}
	if v, ok := locRoot["/"]; ok {
		return v
	}
	if v, ok := locRoot["= /"]; ok {
		return v
	}
	locs := make([]string, 0, len(locRoot))
	for loc := range locRoot {
		locs = append(locs, loc)
	}
	sort.Strings(locs)
	for _, loc := range locs {
		if isNginxRegexLocation(loc) {
			continue
		}
		return locRoot[loc]
	}
	return ""
}

func isNginxRegexLocation(loc string) bool {
	loc = strings.TrimSpace(loc)
	return strings.HasPrefix(loc, "~")
}

func shouldIgnoreNginxLocationRoot(loc string, locInternal map[string]bool) bool {
	if locInternal[loc] {
		return true
	}
	return isNginxErrorPageLocation(loc)
}

func isNginxErrorPageLocation(loc string) bool {
	loc = strings.TrimSpace(loc)
	if !strings.HasPrefix(loc, "=") {
		return false
	}
	pathPart := strings.TrimSpace(strings.TrimPrefix(loc, "="))
	pathPart = strings.Trim(pathPart, `"'`)
	if pathPart == "" {
		return false
	}
	base := strings.ToLower(path.Base(pathPart))
	switch base {
	case "404.html", "403.html", "405.html", "500.html", "502.html", "503.html", "504.html", "50x.html":
		return true
	}
	return strings.HasPrefix(base, "50") && strings.HasSuffix(base, ".html")
}

func applyNginxProxyTarget(info *NginxServerInfo, proxyRaw string, upstreams map[string][]string) {
	if name := extractNginxUpstreamName(proxyRaw); name != "" {
		if backs, ok := upstreams[name]; ok && len(backs) > 0 {
			info.ProxyBackends = uniqueSorted(backs)
			info.ProxyTarget = strings.Join(info.ProxyBackends, ", ")
			return
		}
	}
	host, port, target := parseNginxProxyTarget(proxyRaw)
	info.ProxyHost = host
	info.ProxyPort = port
	info.ProxyTarget = target
}

func extractNginxUpstreamName(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, `"'`)
	if raw == "" || strings.Contains(raw, "$") {
		return ""
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "unix:") {
		return ""
	}

	hostPart := raw
	if idx := strings.Index(raw, "://"); idx >= 0 {
		hostPart = raw[idx+3:]
	}
	if idx := strings.Index(hostPart, "/"); idx >= 0 {
		hostPart = hostPart[:idx]
	}
	hostPart = strings.TrimSpace(hostPart)
	if hostPart == "" {
		return ""
	}
	if strings.HasPrefix(hostPart, "[") {
		return ""
	}
	if isNginxHostLiteral(hostPart) {
		return ""
	}
	return hostPart
}

func isNginxHostLiteral(hostPart string) bool {
	if ip := net.ParseIP(strings.Trim(hostPart, "[]")); ip != nil {
		return true
	}
	if _, _, err := net.SplitHostPort(hostPart); err == nil {
		return true
	}
	if strings.Count(hostPart, ":") == 1 {
		parts := strings.SplitN(hostPart, ":", 2)
		if net.ParseIP(parts[0]) != nil && parts[1] != "" {
			return true
		}
	}
	return false
}

func parseNginxUpstreamsFromDump(dump string) map[string][]string {
	if strings.TrimSpace(dump) == "" {
		return nil
	}
	result := map[string][]string{}
	for _, block := range splitNginxUpstreamBlocks(dump) {
		name, servers := parseNginxUpstreamBlock(block)
		if name == "" || len(servers) == 0 {
			continue
		}
		result[name] = uniqueSorted(append(result[name], servers...))
	}
	return result
}

func scanNginxUpstreamsFromFiles(sess *Session, root string) map[string][]string {
	fileList := runCommandOutput(sess, fmt.Sprintf(
		`find %s -path %s -prune -o -type f \( -name '*.conf' -o -name 'nginx.conf' \) -print 2>/dev/null | head -n 500`,
		shellQuote(root),
		shellQuote(path.Join(root, "_bak")),
	))
	result := map[string][]string{}
	for _, filePath := range strings.Split(fileList, "\n") {
		filePath = strings.TrimSpace(filePath)
		if filePath == "" {
			continue
		}
		content := runCommandOutput(sess, fmt.Sprintf(`cat %s 2>/dev/null || true`, shellQuote(filePath)))
		for _, block := range splitNginxUpstreamBlocks(content) {
			name, servers := parseNginxUpstreamBlock(block)
			if name == "" || len(servers) == 0 {
				continue
			}
			result[name] = uniqueSorted(append(result[name], servers...))
		}
	}
	return result
}

func splitNginxUpstreamBlocks(content string) []string {
	var blocks []string
	inUpstream := false
	var lines []string
	braceDepth := 0

	for _, line := range strings.Split(content, "\n") {
		trimmed := stripNginxComment(line)
		if !inUpstream {
			if nginxUpstreamRe.MatchString(trimmed) && strings.Contains(trimmed, "{") {
				inUpstream = true
				lines = []string{trimmed}
				braceDepth = countNetBraces(trimmed)
				if braceDepth <= 0 {
					blocks = append(blocks, strings.Join(lines, "\n"))
					inUpstream = false
					lines = nil
				}
			}
			continue
		}
		lines = append(lines, trimmed)
		braceDepth += countNetBraces(trimmed)
		if braceDepth <= 0 {
			blocks = append(blocks, strings.Join(lines, "\n"))
			inUpstream = false
			lines = nil
		}
	}
	return blocks
}

func parseNginxUpstreamBlock(block string) (string, []string) {
	lines := strings.Split(block, "\n")
	if len(lines) == 0 {
		return "", nil
	}
	first := stripNginxComment(lines[0])
	m := nginxUpstreamRe.FindStringSubmatch(first)
	if len(m) != 2 {
		return "", nil
	}
	name := strings.TrimSpace(m[1])
	if name == "" {
		return "", nil
	}

	var servers []string
	for _, line := range lines[1:] {
		trimmed := stripNginxComment(line)
		if m := nginxUpstreamServerRe.FindStringSubmatch(trimmed); len(m) == 2 {
			if target := parseNginxUpstreamServerTarget(m[1]); target != "" {
				servers = append(servers, target)
			}
		}
	}
	return name, servers
}

func parseNginxUpstreamServerTarget(raw string) string {
	raw = cleanNginxDirectiveValue(raw)
	if raw == "" || strings.EqualFold(raw, "down") {
		return ""
	}
	parts := strings.Fields(raw)
	if len(parts) == 0 {
		return ""
	}
	target := parts[0]
	if strings.HasPrefix(strings.ToLower(target), "unix:") {
		return target
	}
	if isNginxHostLiteral(target) {
		return target
	}
	return target
}

func parseNginxProxyTarget(raw string) (host, port, display string) {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, `"'`)
	if raw == "" || strings.Contains(raw, "$") {
		return "", "", raw
	}
	if strings.HasPrefix(strings.ToLower(raw), "unix:") {
		return "", "", raw
	}

	u := raw
	if idx := strings.Index(u, "://"); idx >= 0 {
		u = u[idx+3:]
	}
	if idx := strings.Index(u, "/"); idx >= 0 {
		u = u[:idx]
	}
	u = strings.TrimSpace(u)
	if u == "" {
		return "", "", raw
	}

	if strings.HasPrefix(u, "[") {
		if idx := strings.Index(u, "]:"); idx >= 0 {
			host = u[:idx+1]
			port = u[idx+2:]
			return host, port, net.JoinHostPort(host, port)
		}
	}

	if h, p, err := net.SplitHostPort(u); err == nil {
		return h, p, net.JoinHostPort(h, p)
	}
	if strings.Count(u, ":") == 1 {
		parts := strings.SplitN(u, ":", 2)
		return parts[0], parts[1], u
	}
	return u, "", u
}
