package terminal

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type DiskInfo struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Type       string `json:"type"`
	Size       string `json:"size"`
	Mounted    bool   `json:"mounted"`
	MountPoint string `json:"mount_point"`
	FSType     string `json:"fs_type"`
	MountOpts  string `json:"mount_opts"`
	MountFrom  string `json:"mount_from"`
	IsLVM      bool   `json:"is_lvm"`
	VGName     string `json:"vg_name,omitempty"`
	LVName     string `json:"lv_name,omitempty"`
	Parent     string `json:"parent,omitempty"`
}

type lsblkRoot struct {
	BlockDevices []lsblkNode `json:"blockdevices"`
}

type lsblkNode struct {
	Name        string        `json:"name"`
	Path        string        `json:"path"`
	Kname       string        `json:"kname"`
	Type        string        `json:"type"`
	Size        interface{}   `json:"size"`
	Mountpoint  interface{}   `json:"mountpoint"`
	Mountpoints []interface{} `json:"mountpoints"`
	Fstype      interface{}   `json:"fstype"`
	Pkname      string        `json:"pkname"`
	Children    []lsblkNode   `json:"children"`
}

func (m *Manager) ListDisks(sessionID string) ([]DiskInfo, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	nodes, err := fetchLsblkNodes(sess)
	if err != nil {
		return nil, err
	}

	aux := fetchDiskAuxData(sess)
	mountMap := parseFindmntOutput(aux.mount)
	fstabMap := parseFstabPaths(aux.fstab)
	lvmMap := parseLVSOutput(aux.lvm)

	var items []DiskInfo
	for _, node := range nodes {
		flattenLsblkNode(node, "", &items, mountMap, fstabMap, lvmMap)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].Path < items[j].Path
	})
	if items == nil {
		items = []DiskInfo{}
	}
	return items, nil
}

func flattenLsblkNode(node lsblkNode, parent string, items *[]DiskInfo, mountMap map[string]mountEntry, fstabMap map[string]bool, lvmMap map[string]lvmEntry) {
	info := diskInfoFromLsblk(node, parent, mountMap, fstabMap, lvmMap)
	*items = append(*items, info)
	for _, child := range node.Children {
		flattenLsblkNode(child, node.Name, items, mountMap, fstabMap, lvmMap)
	}
}

type mountEntry struct {
	target  string
	fsType  string
	options string
}

type lvmEntry struct {
	vgName string
	lvName string
}

func diskInfoFromLsblk(node lsblkNode, parent string, mountMap map[string]mountEntry, fstabMap map[string]bool, lvmMap map[string]lvmEntry) DiskInfo {
	path := strings.TrimSpace(node.Path)
	if path == "" {
		kname := strings.TrimSpace(node.Kname)
		if kname == "" {
			kname = node.Name
		}
		if kname != "" {
			path = "/dev/" + kname
		}
	}
	mountPoint := stringifyLsblkField(node.Mountpoint)
	if mountPoint == "" && len(node.Mountpoints) > 0 {
		mountPoint = stringifyLsblkField(node.Mountpoints)
	}
	fsType := stringifyLsblkField(node.Fstype)

	info := DiskInfo{
		Name:       node.Name,
		Path:       path,
		Type:       strings.TrimSpace(node.Type),
		Size:       formatLsblkSize(node.Size),
		MountPoint: mountPoint,
		FSType:     fsType,
		Parent:     parent,
	}

	if mountPoint != "" {
		info.Mounted = true
	}

	if me, ok := lookupMountEntry(mountMap, path, mountPoint); ok {
		if info.MountPoint == "" {
			info.MountPoint = me.target
		}
		if me.target != "" {
			info.Mounted = true
		}
		if info.FSType == "" {
			info.FSType = me.fsType
		}
		info.MountOpts = me.options
	}

	info.IsLVM = strings.EqualFold(info.Type, "lvm") ||
		strings.HasPrefix(path, "/dev/mapper/") ||
		strings.HasPrefix(path, "/dev/dm-")

	if lv, ok := lvmMap[path]; ok {
		info.IsLVM = true
		info.VGName = lv.vgName
		info.LVName = lv.lvName
	} else if info.IsLVM && strings.HasPrefix(path, "/dev/mapper/") {
		base := strings.TrimPrefix(path, "/dev/mapper/")
		if idx := strings.LastIndex(base, "-"); idx > 0 {
			info.VGName = base[:idx]
			info.LVName = base[idx+1:]
		}
	}

	info.MountFrom = resolveMountFrom(info, path, info.MountPoint, fstabMap)
	return info
}

func stringifyLsblkField(v interface{}) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case []interface{}:
		if len(x) == 0 {
			return ""
		}
		return stringifyLsblkField(x[0])
	default:
		return strings.TrimSpace(fmt.Sprint(x))
	}
}

func formatLsblkSize(v interface{}) string {
	switch x := v.(type) {
	case nil:
		return "-"
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return "-"
		}
		return s
	case float64:
		return formatBytes(int64(x))
	case json.Number:
		n, _ := x.Int64()
		return formatBytes(n)
	default:
		return fmt.Sprint(x)
	}
}

func sizeBytesFromInterface(v interface{}) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case json.Number:
		n, _ := x.Int64()
		return n
	case string:
		return parseHumanSize(x)
	}
	return 0
}

func parseHumanSize(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "-" {
		return 0
	}
	lower := strings.ToLower(s)
	var multiplier int64 = 1
	// strip trailing 'b' if preceded by a unit letter (e.g. "gib" -> "gi", "gb" -> "g")
	if strings.HasSuffix(lower, "ib") {
		lower = lower[:len(lower)-2]
	} else if strings.HasSuffix(lower, "b") && len(lower) > 1 {
		beforeLast := lower[len(lower)-2]
		if beforeLast < '0' || beforeLast > '9' {
			lower = lower[:len(lower)-1]
		}
	}
	switch {
	case strings.HasSuffix(lower, "k"):
		lower = strings.TrimSuffix(lower, "k")
		multiplier = 1024
	case strings.HasSuffix(lower, "m"):
		lower = strings.TrimSuffix(lower, "m")
		multiplier = 1024 * 1024
	case strings.HasSuffix(lower, "g"):
		lower = strings.TrimSuffix(lower, "g")
		multiplier = 1024 * 1024 * 1024
	case strings.HasSuffix(lower, "t"):
		lower = strings.TrimSuffix(lower, "t")
		multiplier = 1024 * 1024 * 1024 * 1024
	case strings.HasSuffix(lower, "p"):
		lower = strings.TrimSuffix(lower, "p")
		multiplier = 1024 * 1024 * 1024 * 1024 * 1024
	case strings.HasSuffix(lower, "e"):
		lower = strings.TrimSuffix(lower, "e")
		multiplier = 1024 * 1024 * 1024 * 1024 * 1024 * 1024
	}
	var val float64
	fmt.Sscanf(lower, "%f", &val)
	return int64(val * float64(multiplier))
}

func formatBytes(n int64) string {
	if n <= 0 {
		return "-"
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	div, exp := int64(unit), 0
	for cur := n / unit; cur >= unit; cur /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func parseFindmntOutput(out string) map[string]mountEntry {
	result := map[string]mountEntry{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		source := fields[0]
		target := fields[1]
		fsType := fields[2]
		opts := ""
		if len(fields) > 3 {
			opts = strings.Join(fields[3:], " ")
		}
		result[source] = mountEntry{target: target, fsType: fsType, options: opts}
		result[target] = mountEntry{target: target, fsType: fsType, options: opts}
	}
	return result
}

func lookupMountEntry(m map[string]mountEntry, path, mountPoint string) (mountEntry, bool) {
	if me, ok := m[path]; ok {
		return me, true
	}
	if mountPoint != "" {
		if me, ok := m[mountPoint]; ok {
			return me, true
		}
	}
	return mountEntry{}, false
}

func parseFstabPaths(out string) map[string]bool {
	result := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			parts = strings.Fields(line)
		}
		if len(parts) >= 2 {
			result[strings.TrimSpace(parts[0])] = true
			result[strings.TrimSpace(parts[1])] = true
		}
	}
	return result
}

func parseLVSOutput(out string) map[string]lvmEntry {
	result := map[string]lvmEntry{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) < 3 {
			continue
		}
		path := strings.TrimSpace(parts[0])
		result[path] = lvmEntry{
			vgName: strings.TrimSpace(parts[1]),
			lvName: strings.TrimSpace(parts[2]),
		}
	}
	return result
}

func resolveMountFrom(info DiskInfo, path, mountPoint string, fstabMap map[string]bool) string {
	if !info.Mounted && mountPoint == "" {
		return "-"
	}
	if fstabMap[path] || fstabMap[mountPoint] || fstabMap[info.MountPoint] {
		return "fstab"
	}
	if strings.Contains(info.MountOpts, "autofs") {
		return "autofs"
	}
	return "临时挂载"
}

func remoteShell(cmd string) string {
	cmd = strings.ReplaceAll(cmd, `'`, `'"'"'`)
	return "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C sh -c '" + cmd + "'"
}

func loginShell(cmd string) string {
	cmd = strings.ReplaceAll(cmd, `'`, `'"'"'`)
	return "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C bash -lc '" + cmd + "'"
}

func runRemoteShellOnce(sess *Session, cmd string) string {
	out, _ := runCommandCombined(sess, remoteShell(cmd))
	return strings.TrimSpace(out)
}

func runRemoteOutput(sess *Session, cmd string) string {
	if out := runRemoteShellOnce(sess, cmd); out != "" {
		return out
	}
	if out, _ := runCommandCombined(sess, loginShell(cmd)); strings.TrimSpace(out) != "" {
		return strings.TrimSpace(out)
	}
	out, _ := runCommandCombined(sess, cmd)
	return strings.TrimSpace(out)
}

const (
	lsblkFetchScript = `LSBLK=$(command -v lsblk 2>/dev/null || which lsblk 2>/dev/null); LSBLK=${LSBLK:-lsblk}; "$LSBLK" -J -o NAME,KNAME,TYPE,SIZE,MOUNTPOINT,FSTYPE,PKNAME 2>/dev/null || "$LSBLK" -J 2>/dev/null || "$LSBLK" -a -J 2>/dev/null || "$LSBLK" -P -o NAME,KNAME,TYPE,SIZE,MOUNTPOINT,FSTYPE,PKNAME 2>/dev/null || "$LSBLK" -l -n -o NAME,TYPE,SIZE,MOUNTPOINT,FSTYPE,PKNAME 2>/dev/null`

	diskAuxScript = `echo __MNT__
findmnt -rn -o SOURCE,TARGET,FSTYPE,OPTIONS 2>/dev/null
echo __FSTAB__
grep -v '^\s*#' /etc/fstab 2>/dev/null | awk 'NF>=2 {print $1"\t"$2}'
echo __LVS__
lvs --noheadings --separator '|' -o lv_path,vg_name,lv_name 2>/dev/null`
)

type diskAuxData struct {
	mount string
	fstab string
	lvm   string
}

func fetchDiskAuxData(sess *Session) diskAuxData {
	return parseDiskAuxOutput(runRemoteShellOnce(sess, diskAuxScript))
}

func parseDiskAuxOutput(out string) diskAuxData {
	var data diskAuxData
	current := ""
	for _, line := range strings.Split(out, "\n") {
		switch strings.TrimSpace(line) {
		case "__MNT__":
			current = "mount"
			continue
		case "__FSTAB__":
			current = "fstab"
			continue
		case "__LVS__":
			current = "lvm"
			continue
		}
		switch current {
		case "mount":
			data.mount += line + "\n"
		case "fstab":
			data.fstab += line + "\n"
		case "lvm":
			data.lvm += line + "\n"
		}
	}
	data.mount = strings.TrimSpace(data.mount)
	data.fstab = strings.TrimSpace(data.fstab)
	data.lvm = strings.TrimSpace(data.lvm)
	return data
}

func fetchLsblkNodes(sess *Session) ([]lsblkNode, error) {
	out := runRemoteShellOnce(sess, lsblkFetchScript)
	if nodes, err := parseLsblkAny(out); err == nil {
		return nodes, nil
	}

	out = runRemoteOutput(sess, lsblkFetchScript)
	if nodes, err := parseLsblkAny(out); err == nil {
		return nodes, nil
	}

	if out == "" {
		out = runRemoteShellOnce(sess, `command -v lsblk 2>/dev/null || which lsblk 2>/dev/null`)
		if out != "" {
			out = "lsblk 路径: " + strings.Fields(out)[0]
		} else {
			out = "未找到 lsblk 命令"
		}
	}
	return nil, fmt.Errorf("lsblk 不可用: %s", trimHint(out, 300))
}

func parseLsblkAny(out string) ([]lsblkNode, error) {
	if nodes, err := parseLsblkJSON(out); err == nil && len(nodes) > 0 {
		return nodes, nil
	}
	if nodes := parseLsblkPlain(out); len(nodes) > 0 {
		return reparentFlatLsblkNodes(nodes), nil
	}
	if nodes := parseLsblkList(out); len(nodes) > 0 {
		return reparentFlatLsblkNodes(nodes), nil
	}
	return nil, fmt.Errorf("无法解析 lsblk 输出")
}

// reparentFlatLsblkNodes 将扁平的 lsblk 节点列表按 PKNAME / 名称推断重建父子层级。
// JSON 输出本身是嵌套的，仅在 -P / -l 等扁平输出回退时调用。
func reparentFlatLsblkNodes(flat []lsblkNode) []lsblkNode {
	if len(flat) == 0 {
		return flat
	}
	// 复制一份避免共享底层切片
	nodes := make([]lsblkNode, len(flat))
	copy(nodes, flat)
	idx := make(map[string]int, len(nodes))
	for i := range nodes {
		// 清理上一次解析可能残留的 children
		nodes[i].Children = nil
		if name := nodes[i].Name; name != "" {
			idx[name] = i
		}
	}
	roots := make([]int, 0, len(nodes))
	isChild := make([]bool, len(nodes))
	for i := range nodes {
		parent := strings.TrimSpace(nodes[i].Pkname)
		if parent == "" {
			parent = parentNameFromChildName(nodes[i].Name)
		}
		if parent == "" || parent == nodes[i].Name {
			continue
		}
		if pIdx, ok := idx[parent]; ok {
			nodes[pIdx].Children = append(nodes[pIdx].Children, nodes[i])
			isChild[i] = true
		}
	}
	for i := range nodes {
		if !isChild[i] {
			roots = append(roots, i)
		}
	}
	result := make([]lsblkNode, 0, len(roots))
	for _, i := range roots {
		result = append(result, nodes[i])
	}
	return result
}

// parentNameFromChildName 在 PKNAME 缺失时按命名约定推断父磁盘名（如 sda1 -> sda、nvme0n1p2 -> nvme0n1）。
func parentNameFromChildName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if idx := strings.LastIndex(name, "p"); idx > 0 {
		suffix := name[idx+1:]
		if suffix != "" && isAllDigits(suffix) {
			return name[:idx]
		}
	}
	i := len(name)
	for i > 0 && name[i-1] >= '0' && name[i-1] <= '9' {
		i--
	}
	if i == len(name) || i == 0 {
		return ""
	}
	return name[:i]
}

func parseLsblkJSON(out string) ([]lsblkNode, error) {
	jsonStr := extractJSONObject(out)
	if jsonStr == "" {
		return nil, fmt.Errorf("未找到 JSON")
	}
	var root lsblkRoot
	if err := json.Unmarshal([]byte(jsonStr), &root); err != nil {
		return nil, err
	}
	if len(root.BlockDevices) == 0 {
		return nil, fmt.Errorf("blockdevices 为空")
	}
	return root.BlockDevices, nil
}

func extractJSONObject(out string) string {
	out = strings.TrimSpace(out)
	start := strings.Index(out, "{")
	if start < 0 {
		return ""
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(out); i++ {
		ch := out[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return out[start : i+1]
			}
		}
	}
	return ""
}

func parseLsblkPlain(out string) []lsblkNode {
	var nodes []lsblkNode
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := parseLsblkKeyValues(line)
		name := fields["NAME"]
		if name == "" {
			continue
		}
		nodes = append(nodes, lsblkNode{
			Name:       name,
			Kname:      fields["KNAME"],
			Path:       fields["PATH"],
			Type:       fields["TYPE"],
			Size:       fields["SIZE"],
			Mountpoint: fields["MOUNTPOINT"],
			Fstype:     fields["FSTYPE"],
			Pkname:     fields["PKNAME"],
		})
	}
	return nodes
}

func parseLsblkList(out string) []lsblkNode {
	var nodes []lsblkNode
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		node := lsblkNode{
			Name:  fields[0],
			Kname: fields[0],
			Type:  fields[1],
			Size:  fields[2],
		}
		switch len(fields) {
		case 4:
			if strings.HasPrefix(fields[3], "/") {
				node.Mountpoint = fields[3]
			} else {
				node.Fstype = fields[3]
			}
		case 5:
			node.Mountpoint = fields[3]
			node.Fstype = fields[4]
		case 6:
			node.Mountpoint = fields[3]
			node.Fstype = fields[4]
			node.Pkname = fields[5]
		}
		nodes = append(nodes, node)
	}
	return nodes
}

func parseLsblkKeyValues(line string) map[string]string {
	result := map[string]string{}
	for line != "" {
		eq := strings.Index(line, "=")
		if eq <= 0 {
			break
		}
		key := strings.TrimSpace(line[:eq])
		line = strings.TrimSpace(line[eq+1:])
		if line == "" || line[0] != '"' {
			break
		}
		line = line[1:]
		end := strings.Index(line, `"`)
		if end < 0 {
			result[key] = line
			break
		}
		result[key] = line[:end]
		line = strings.TrimSpace(line[end+1:])
	}
	return result
}

func trimHint(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func isLikelyLsblkJSON(out string) bool {
	return extractJSONObject(out) != "" && strings.Contains(strings.ToLower(out), "blockdevices")
}