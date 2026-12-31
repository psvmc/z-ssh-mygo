package terminal

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

const diskPartitionAuxScript = `echo __PVS__
pvs --noheadings --separator '|' -o pv_name,vg_name,pv_size 2>/dev/null
echo __VGS__
vgs --noheadings --separator '|' -o vg_name,pv_count,lv_count,vg_size 2>/dev/null
echo __LVS__
lvs --noheadings --separator '|' -o lv_path,vg_name,lv_name,lv_size 2>/dev/null`

type DiskPartitionNode struct {
	Usage      *DiskStats          `json:"usage,omitempty"`
	ID         string              `json:"id"`
	Kind       string              `json:"kind"`
	Name       string              `json:"name"`
	Path       string              `json:"path"`
	Size       string              `json:"size"`
	FSType     string              `json:"fs_type,omitempty"`
	MountPoint string              `json:"mount_point,omitempty"`
	Mounted    bool                `json:"mounted,omitempty"`
	MountOpts  string              `json:"mount_opts,omitempty"`
	MountFrom  string              `json:"mount_from,omitempty"`
	PVCount    int                 `json:"pv_count,omitempty"`
	LVCount    int                 `json:"lv_count,omitempty"`
	Parent     string              `json:"parent,omitempty"`
	PartNumber string              `json:"part_number,omitempty"`
	VGName     string              `json:"vg_name,omitempty"`
	LVName     string              `json:"lv_name,omitempty"`
	IsFull     bool                `json:"is_full,omitempty"`
	Children   []DiskPartitionNode `json:"children,omitempty"`
}

type pvInfo struct {
	vgName string
	size   string
}

type vgInfo struct {
	pvCount int
	lvCount int
	size    string
}

type lvInfo struct {
	path   string
	vgName string
	lvName string
	size   string
}

type lvmHierarchy struct {
	pvs     map[string]pvInfo
	vgs     map[string]vgInfo
	lvs     map[string]lvInfo
	lvsByVG map[string][]lvInfo
}

var (
	devPathPattern    = regexp.MustCompile(`^/dev/[a-zA-Z0-9._-]+(/[a-zA-Z0-9._-]+)?$`)
	namePattern       = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9._-]*$`)
	mountPointPattern = regexp.MustCompile(`^/[a-zA-Z0-9/_.-]*$`)
	lvSizePattern     = regexp.MustCompile(`^(?:\d+(?:\.\d+)?[bBkKmMgGtTpPeE]?|\d+%(?:FREE|VG|PVS|ORIGIN))$`)
)

func (m *Manager) GetDiskPartitionTree(sessionID string) ([]DiskPartitionNode, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	nodes, err := fetchLsblkNodes(sess)
	if err != nil {
		return nil, err
	}
	lvm := fetchLVMHierarchy(sess)

	// 获取挂载信息
	aux := fetchDiskAuxData(sess)
	mountMap := parseFindmntOutput(aux.mount)
	// LVM 工具使用 /dev/vg/lv，lsblk 和 findmnt 常用 dm-N 或 mapper 别名。
	// 未挂载的卷也要保留文件系统信息，不能把它当成空卷。
	indexLVFilesystems(nodes, lvm, mountMap)

	var result []DiskPartitionNode
	for _, node := range nodes {
		typ := strings.ToLower(strings.TrimSpace(node.Type))
		if typ != "disk" {
			continue
		}
		result = append(result, buildDiskPartitionNode(node, lvm, mountMap))
	}
	if result == nil {
		result = []DiskPartitionNode{}
	}
	fillTreeMountDetails(result, mountMap, parseFstabPaths(aux.fstab))
	attachDiskUsage(result, getDiskStats(sess))
	return result, nil
}

func attachDiskUsage(nodes []DiskPartitionNode, stats []DiskStats) {
	byMount := make(map[string]*DiskStats)
	for i := range stats {
		if stats[i].SizeMB > 0 {
			byMount[stats[i].MountedOn] = &stats[i]
		}
	}
	var visit func([]DiskPartitionNode)
	visit = func(list []DiskPartitionNode) {
		for i := range list {
			n := &list[i]
			if n.Mounted && n.MountPoint != "" {
				n.Usage = byMount[n.MountPoint]
			}
			visit(n.Children)
		}
	}
	visit(nodes)
}

func fillTreeMountDetails(nodes []DiskPartitionNode, mounts map[string]mountEntry, fstab map[string]bool) {
	for i := range nodes {
		n := &nodes[i]
		if n.Mounted {
			me, _ := lookupMountEntry(mounts, n.Path, n.MountPoint)
			n.MountOpts = me.options
			n.MountFrom = resolveMountFrom(DiskInfo{Mounted: true, MountOpts: me.options}, n.Path, n.MountPoint, fstab)
		}
		fillTreeMountDetails(n.Children, mounts, fstab)
	}
}

func indexLVFilesystems(nodes []lsblkNode, lvm lvmHierarchy, mounts map[string]mountEntry) {
	for _, n := range nodes {
		if n.Type == "lvm" {
			info := diskInfoFromLsblk(n, "", mounts, nil, nil)
			vg, lv := parseDeviceMapperName("/dev/mapper/" + n.Name)
			if vg != "" && lv != "" {
				if vol, ok := lvm.lvs["/dev/"+vg+"/"+lv]; ok && (info.FSType != "" || info.MountPoint != "") {
					me := mounts[vol.path]
					if info.MountPoint != "" {
						me.target = info.MountPoint
					}
					if info.FSType != "" {
						me.fsType = info.FSType
					}
					if info.MountOpts != "" && info.MountOpts != "-" {
						me.options = info.MountOpts
					}
					mounts[vol.path] = me
				}
			}
		}
		indexLVFilesystems(n.Children, lvm, mounts)
	}
}

func fetchLVMHierarchy(sess *Session) lvmHierarchy {
	out := runRemoteShellOnce(sess, diskPartitionAuxScript)
	h := lvmHierarchy{
		pvs:     map[string]pvInfo{},
		vgs:     map[string]vgInfo{},
		lvs:     map[string]lvInfo{},
		lvsByVG: map[string][]lvInfo{},
	}
	current := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch line {
		case "__PVS__":
			current = "pvs"
			continue
		case "__VGS__":
			current = "vgs"
			continue
		case "__LVS__":
			current = "lvs"
			continue
		}
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		switch current {
		case "pvs":
			if len(parts) < 2 {
				continue
			}
			path := normalizeDevPath(parts[0])
			size := ""
			if len(parts) > 2 {
				size = strings.TrimSpace(parts[2])
			}
			h.pvs[path] = pvInfo{vgName: strings.TrimSpace(parts[1]), size: size}
		case "vgs":
			if len(parts) < 4 {
				continue
			}
			name := strings.TrimSpace(parts[0])
			info := vgInfo{size: strings.TrimSpace(parts[3])}
			fmt.Sscanf(strings.TrimSpace(parts[1]), "%d", &info.pvCount)
			fmt.Sscanf(strings.TrimSpace(parts[2]), "%d", &info.lvCount)
			h.vgs[name] = info
		case "lvs":
			if len(parts) < 3 {
				continue
			}
			lv := lvInfo{
				path:   normalizeDevPath(parts[0]),
				vgName: strings.TrimSpace(parts[1]),
				lvName: strings.TrimSpace(parts[2]),
			}
			if len(parts) > 3 {
				lv.size = strings.TrimSpace(parts[3])
			}
			h.lvs[lv.path] = lv
			h.lvsByVG[lv.vgName] = append(h.lvsByVG[lv.vgName], lv)
		}
	}
	return h
}

func parseLVMSize(s string) int64 {
	s = strings.TrimLeft(strings.TrimSpace(strings.ToLower(s)), "<>")
	if s == "" {
		return 0
	}
	var multiplier int64 = 1
	switch {
	case strings.HasSuffix(s, "k"):
		s = strings.TrimSuffix(s, "k")
		multiplier = 1024
	case strings.HasSuffix(s, "m"):
		s = strings.TrimSuffix(s, "m")
		multiplier = 1024 * 1024
	case strings.HasSuffix(s, "g"):
		s = strings.TrimSuffix(s, "g")
		multiplier = 1024 * 1024 * 1024
	case strings.HasSuffix(s, "t"):
		s = strings.TrimSuffix(s, "t")
		multiplier = 1024 * 1024 * 1024 * 1024
	case strings.HasSuffix(s, "p"):
		s = strings.TrimSuffix(s, "p")
		multiplier = 1024 * 1024 * 1024 * 1024 * 1024
	}
	var val float64
	fmt.Sscanf(s, "%f", &val)
	return int64(val * float64(multiplier))
}

func normalizeDevPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "/dev/") {
		return p
	}
	return "/dev/" + strings.TrimPrefix(p, "/dev/")
}

func buildDiskPartitionNode(node lsblkNode, lvm lvmHierarchy, mountMap map[string]mountEntry) DiskPartitionNode {
	path := lsblkNodePath(node)
	info := diskInfoFromLsblk(node, "", mountMap, nil, nil)
	diskBytes := sizeBytesFromInterface(node.Size)
	totalPartBytes := int64(0)
	for _, child := range node.Children {
		if strings.ToLower(strings.TrimSpace(child.Type)) == "part" {
			totalPartBytes += sizeBytesFromInterface(child.Size)
		}
	}
	isFull := diskBytes > 0 && totalPartBytes >= diskBytes
	item := DiskPartitionNode{
		ID:         "disk-" + node.Name,
		Kind:       "disk",
		Name:       node.Name,
		Path:       path,
		Size:       formatLsblkSize(node.Size),
		IsFull:     isFull,
		FSType:     info.FSType,
		MountPoint: info.MountPoint,
		Mounted:    info.Mounted,
	}
	if pv, ok := lvm.pvs[path]; ok || strings.EqualFold(info.FSType, "LVM2_member") {
		item.Children = append(item.Children, buildPVBranch(path, pv, lvm, mountMap))
	} else if info.FSType != "" {
		item.Children = append(item.Children, filesystemNode(path, info.FSType, info.MountPoint))
	}
	for _, child := range node.Children {
		if child.Type == "lvm" && lvm.pvs[path].vgName != "" {
			continue
		}
		item.Children = append(item.Children, buildChildPartitionNode(child, diskBytes, lvm, mountMap))
	}
	return item
}

func buildChildPartitionNode(node lsblkNode, parentBytes int64, lvm lvmHierarchy, mountMap map[string]mountEntry) DiskPartitionNode {
	typ := strings.ToLower(strings.TrimSpace(node.Type))
	path := lsblkNodePath(node)
	switch typ {
	case "part":
		return buildPartitionNode(node, parentBytes, lvm, mountMap)
	case "lvm":
		return buildLVNode(node, lvm, mountMap)
	default:
		fsType := stringifyLsblkField(node.Fstype)
		mountPoint := stringifyLsblkField(node.Mountpoint)
		if me, ok := lookupMountEntry(mountMap, path, mountPoint); ok {
			if mountPoint == "" {
				mountPoint = me.target
			}
			if fsType == "" {
				fsType = me.fsType
			}
		}
		return DiskPartitionNode{
			ID:         typ + "-" + node.Name,
			Kind:       typ,
			Name:       node.Name,
			Path:       path,
			Size:       formatLsblkSize(node.Size),
			FSType:     fsType,
			MountPoint: mountPoint,
			Mounted:    mountPoint != "",
		}
	}
}

func buildPartitionNode(node lsblkNode, parentBytes int64, lvm lvmHierarchy, mountMap map[string]mountEntry) DiskPartitionNode {
	path := lsblkNodePath(node)
	info := diskInfoFromLsblk(node, "", mountMap, nil, nil)
	fsType, mountPoint := info.FSType, info.MountPoint
	partBytes := sizeBytesFromInterface(node.Size)
	isFull := parentBytes > 0 && partBytes > 0 && partBytes >= parentBytes
	item := DiskPartitionNode{
		ID:         "part-" + node.Name,
		Kind:       "partition",
		Name:       node.Name,
		Path:       path,
		Size:       formatLsblkSize(node.Size),
		FSType:     fsType,
		MountPoint: mountPoint,
		Mounted:    mountPoint != "",
		Parent:     partitionParentDisk(node),
		PartNumber: partitionNumber(node.Name),
		IsFull:     isFull,
	}

	if pv, ok := lvm.pvs[path]; ok || strings.EqualFold(fsType, "LVM2_member") {
		item.Children = append(item.Children, buildPVBranch(path, pv, lvm, mountMap))
	} else if fsType != "" && !strings.EqualFold(fsType, "LVM2_member") {
		fsNode := filesystemNode(path, fsType, mountPoint)
		fsNode.IsFull = item.IsFull
		item.Children = append(item.Children, fsNode)
	}

	for _, child := range node.Children {
		if strings.EqualFold(child.Type, "lvm") && lvm.pvs[path].vgName != "" {
			continue
		}
		item.Children = append(item.Children, buildChildPartitionNode(child, partBytes, lvm, mountMap))
	}
	return item
}

func buildPVBranch(path string, pv pvInfo, lvm lvmHierarchy, mountMap map[string]mountEntry) DiskPartitionNode {
	vgName := pv.vgName
	pvNode := DiskPartitionNode{
		ID:     "pv-" + strings.TrimPrefix(path, "/dev/"),
		Kind:   "pv",
		Name:   strings.TrimPrefix(path, "/dev/"),
		Path:   path,
		Size:   pv.size,
		VGName: vgName,
	}
	if vgName == "" {
		return pvNode
	}
	vg := lvm.vgs[vgName]
	vgBytes := parseLVMSize(vg.size)
	vgNode := DiskPartitionNode{
		ID:      "vg-" + vgName,
		Kind:    "vg",
		PVCount: vg.pvCount,
		LVCount: vg.lvCount,
		Name:    vgName,
		Path:    "/dev/" + vgName,
		Size:    vg.size,
		VGName:  vgName,
	}
	for _, lv := range lvm.lvsByVG[vgName] {
		vgNode.Children = append(vgNode.Children, buildLVFromLVM(lv, mountMap, vgBytes))
	}
	pvNode.Children = append(pvNode.Children, vgNode)
	return pvNode
}

func buildLVNode(node lsblkNode, lvm lvmHierarchy, mountMap map[string]mountEntry) DiskPartitionNode {
	path := lsblkNodePath(node)
	if lv, ok := lvm.lvs[path]; ok {
		vg := lvm.vgs[lv.vgName]
		return buildLVFromLVM(lv, mountMap, parseLVMSize(vg.size))
	}
	fsType := stringifyLsblkField(node.Fstype)
	mountPoint := stringifyLsblkField(node.Mountpoint)
	// 从挂载表中查找信息
	if me, ok := lookupMountEntry(mountMap, path, mountPoint); ok {
		if mountPoint == "" {
			mountPoint = me.target
		}
		if fsType == "" {
			fsType = me.fsType
		}
	}
	vgName, lvName := parseDeviceMapperName(path)
	if vgName == "" {
		vgName, lvName = parseDeviceMapperName("/dev/mapper/" + node.Name)
	}
	item := DiskPartitionNode{
		ID:         "lv-" + node.Name,
		Kind:       "lv",
		Name:       node.Name,
		Path:       path,
		Size:       formatLsblkSize(node.Size),
		FSType:     fsType,
		MountPoint: mountPoint,
		Mounted:    mountPoint != "",
		VGName:     vgName,
		LVName:     lvName,
	}
	if item.FSType != "" {
		fsNode := filesystemNode(path, item.FSType, item.MountPoint)
		fsNode.IsFull = item.IsFull
		item.Children = append(item.Children, fsNode)
	}
	return item
}

// parseDeviceMapperName 解析 /dev/mapper/<vg>-<lv>，按 device-mapper 规范处理 -- 转义：
// vg/lv 名中的 "-" 会被编码为 "--"，分隔符为单独的 "-"。
func parseDeviceMapperName(path string) (string, string) {
	base := strings.TrimPrefix(path, "/dev/mapper/")
	if base == path || base == "" {
		return "", ""
	}
	const placeholder = "\x00"
	masked := strings.ReplaceAll(base, "--", placeholder)
	idx := strings.Index(masked, "-")
	if idx < 0 {
		return "", ""
	}
	vg := strings.ReplaceAll(masked[:idx], placeholder, "-")
	lv := strings.ReplaceAll(masked[idx+1:], placeholder, "-")
	return vg, lv
}

func buildLVFromLVM(lv lvInfo, mountMap map[string]mountEntry, vgBytes int64) DiskPartitionNode {
	fsType := ""
	mountPoint := ""
	if me, ok := lookupMountEntry(mountMap, lv.path, ""); ok {
		mountPoint = me.target
		fsType = me.fsType
	}
	lvBytes := parseLVMSize(lv.size)
	isFull := vgBytes > 0 && lvBytes > 0 && lvBytes >= vgBytes
	item := DiskPartitionNode{
		ID:         "lv-" + lv.vgName + "-" + lv.lvName,
		Kind:       "lv",
		Name:       lv.lvName,
		Path:       lv.path,
		Size:       lv.size,
		VGName:     lv.vgName,
		LVName:     lv.lvName,
		FSType:     fsType,
		MountPoint: mountPoint,
		Mounted:    mountPoint != "",
		IsFull:     isFull,
	}
	if item.FSType != "" {
		fsNode := filesystemNode(lv.path, item.FSType, item.MountPoint)
		fsNode.IsFull = item.IsFull
		item.Children = append(item.Children, fsNode)
	}
	return item
}

func lsblkNodePath(node lsblkNode) string {
	path := strings.TrimSpace(node.Path)
	if path != "" {
		return path
	}
	name := strings.TrimSpace(node.Kname)
	if name == "" {
		name = node.Name
	}
	if name == "" {
		return ""
	}
	return "/dev/" + name
}

func filesystemNode(path, fsType, mountPoint string) DiskPartitionNode {
	return DiskPartitionNode{
		ID:         "fs-" + strings.TrimPrefix(path, "/dev/"),
		Kind:       "filesystem",
		Name:       fsType,
		Path:       path,
		FSType:     fsType,
		MountPoint: mountPoint,
		Mounted:    mountPoint != "",
	}
}

func partitionParentDisk(node lsblkNode) string {
	if pk := strings.TrimSpace(node.Pkname); pk != "" {
		return normalizeDevPath(pk)
	}
	return parentDiskFromPartName(node.Name)
}

func parentDiskFromPartName(partName string) string {
	if idx := strings.LastIndex(partName, "p"); idx > 0 {
		suffix := partName[idx+1:]
		if isAllDigits(suffix) {
			return "/dev/" + partName[:idx]
		}
	}
	i := len(partName)
	for i > 0 && partName[i-1] >= '0' && partName[i-1] <= '9' {
		i--
	}
	if i <= 0 {
		return ""
	}
	return "/dev/" + partName[:i]
}

func partitionNumber(partName string) string {
	if idx := strings.LastIndex(partName, "p"); idx > 0 {
		suffix := partName[idx+1:]
		if isAllDigits(suffix) {
			return suffix
		}
	}
	i := len(partName)
	for i > 0 && partName[i-1] >= '0' && partName[i-1] <= '9' {
		i--
	}
	if i >= len(partName) {
		return ""
	}
	return partName[i:]
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

type DiskPartitionActionRequest struct {
	Action       string `json:"action"`
	Device       string `json:"device"`
	ParentDevice string `json:"parent_device"`
	PartNumber   string `json:"part_number"`
	VGName       string `json:"vg_name"`
	LVName       string `json:"lv_name"`
	FSType       string `json:"fs_type"`
	MountPoint   string `json:"mount_point"`
	PartLabel    string `json:"part_label"`
	Start        string `json:"start"`
	End          string `json:"end"`
}

func (m *Manager) ExecuteDiskPartitionAction(sessionID string, req DiskPartitionActionRequest) (string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	cmd, err := buildDiskPartitionCommand(req)
	if err != nil {
		return "", err
	}
	out, runErr := runCommandCombined(sess, remoteShell(cmd))
	output := strings.TrimSpace(out)
	if runErr != nil {
		if output == "" {
			return "", fmt.Errorf("执行失败: %v", runErr)
		}
		return output, fmt.Errorf("执行失败: %v", runErr)
	}
	return output, nil
}

func buildDiskPartitionCommand(req DiskPartitionActionRequest) (string, error) {
	cmd, err := diskActionCommand(req)
	if err != nil {
		return "", err
	}
	// 读取列表和确认之间设备可能已经变更。初始化前再次检查，无法探测时停止。
	switch strings.TrimSpace(req.Action) {
	case "create_partition", "mkfs", "pvcreate", "setup_lvm":
		dev := shellQuote(strings.TrimSpace(req.Device))
		check := `DEV=` + dev + `
[ -b "$DEV" ] && [ -r "$DEV" ] || { echo "设备不可用" >&2; exit 1; }
STATE=$(lsblk -nr -o TYPE,MOUNTPOINT "$DEV") || exit 1
case "${STATE% }" in
  disk|part|lvm) ;;
  *) echo "设备已挂载或有下级设备，已取消" >&2; exit 1 ;;
esac
`
		if strings.TrimSpace(req.Action) != "create_partition" {
			check += `blkid -p "$DEV" >/dev/null 2>&1; [ "$?" -eq 2 ] || { echo "设备已有签名或无法安全检测" >&2; exit 1; }
`
		}
		cmd = check + cmd
	}
	return cmd, nil
}

func diskActionCommand(req DiskPartitionActionRequest) (string, error) {
	action := strings.TrimSpace(req.Action)
	switch action {
	case "create_partition":
		return buildCreatePartitionCommand(req)
	case "grow_partition":
		return buildGrowPartitionCommand(req)
	case "grow_filesystem":
		return buildGrowFilesystemCommand(req)
	case "grow_all":
		return buildGrowAllCommand(req)
	case "mkfs":
		return buildMkfsCommand(req)
	case "mount":
		return buildMountCommand(req)
	case "pvcreate":
		return buildPVCreateCommand(req)
	case "pvresize":
		return buildPVResizeCommand(req)
	case "vgcreate":
		return buildVGCreateCommand(req)
	case "vgextend":
		return buildVGExtendCommand(req)
	case "lvcreate":
		return buildLVCreateCommand(req)
	case "lvextend":
		return buildLVExtendCommand(req)
	case "grow_lvm":
		return buildGrowLVMCommand(req)
	case "setup_lvm":
		return buildSetupLVMCommand(req)
	default:
		return "", fmt.Errorf("不支持的操作: %s", action)
	}
}

// Validate 在弹出确认框之前按执行端相同的规则校验参数，不连接服务器。
func (req DiskPartitionActionRequest) Validate() error {
	_, err := buildDiskPartitionCommand(req)
	return err
}

func buildCreatePartitionCommand(req DiskPartitionActionRequest) (string, error) {
	device := strings.TrimSpace(req.Device)
	if !devPathPattern.MatchString(device) {
		return "", fmt.Errorf("无效磁盘路径")
	}
	label := strings.TrimSpace(req.PartLabel)
	if label == "" {
		label = "gpt"
	}
	if label != "gpt" && label != "msdos" {
		return "", fmt.Errorf("分区表类型仅支持 gpt 或 msdos")
	}
	start := strings.TrimSpace(req.Start)
	end := strings.TrimSpace(req.End)
	if start == "" {
		start = "0%"
	}
	if end == "" {
		end = "100%"
	}
	// 仅在磁盘没有可识别分区表时才执行 mklabel，避免对已有分区表的磁盘造成数据丢失。
	return fmt.Sprintf(`DISK=%s
LABEL=%s
START=%s
END=%s
CUR_LABEL=$(parted -s "$DISK" print 2>/dev/null | awk -F': ' '/Partition Table/{print $2; exit}')
if [ -z "$CUR_LABEL" ] || [ "$CUR_LABEL" = "unknown" ]; then
  blkid -p "$DISK" >/dev/null 2>&1; [ "$?" -eq 2 ] || { echo "设备已有签名或无法安全检测" >&2; exit 1; }
  parted -s "$DISK" mklabel "$LABEL" || exit 1
elif [ "$CUR_LABEL" != "gpt" ] && [ "$CUR_LABEL" != "msdos" ]; then
  echo "不支持的分区表，已取消" >&2; exit 1
fi
parted -s "$DISK" mkpart primary "$START" "$END" || exit 1
partprobe "$DISK" 2>/dev/null || true`,
		shellQuote(device), shellQuote(label), shellQuote(start), shellQuote(end),
	), nil
}

func buildMkfsCommand(req DiskPartitionActionRequest) (string, error) {
	device := strings.TrimSpace(req.Device)
	if !devPathPattern.MatchString(device) {
		return "", fmt.Errorf("无效设备路径")
	}
	fsType := strings.ToLower(strings.TrimSpace(req.FSType))
	if fsType == "" {
		fsType = "ext4"
	}
	switch fsType {
	case "ext4", "xfs", "ext3", "ext2":
	default:
		return "", fmt.Errorf("不支持的文件系统: %s", fsType)
	}
	if fsType == "xfs" {
		return fmt.Sprintf("mkfs.xfs %s", shellQuote(device)), nil
	}
	return fmt.Sprintf("mkfs.%s %s", fsType, shellQuote(device)), nil
}

func buildMountCommand(req DiskPartitionActionRequest) (string, error) {
	device := strings.TrimSpace(req.Device)
	mountPoint := strings.TrimSpace(req.MountPoint)
	if !devPathPattern.MatchString(device) {
		return "", fmt.Errorf("无效设备路径")
	}
	if !mountPointPattern.MatchString(mountPoint) || path.Clean(mountPoint) == "/" || strings.Contains(mountPoint, "/../") || strings.HasSuffix(mountPoint, "/..") {
		return "", fmt.Errorf("无效挂载点")
	}
	return fmt.Sprintf(`MP=%s && mkdir -p "$MP" && command -v mountpoint >/dev/null && ! mountpoint -q "$MP" && mount %s "$MP"`, shellQuote(mountPoint), shellQuote(device)), nil
}

func buildPVCreateCommand(req DiskPartitionActionRequest) (string, error) {
	device := strings.TrimSpace(req.Device)
	if !devPathPattern.MatchString(device) {
		return "", fmt.Errorf("无效分区路径")
	}
	return fmt.Sprintf("pvcreate -y %s", shellQuote(device)), nil
}

func buildVGCreateCommand(req DiskPartitionActionRequest) (string, error) {
	device := strings.TrimSpace(req.Device)
	vgName := strings.TrimSpace(req.VGName)
	if !devPathPattern.MatchString(device) {
		return "", fmt.Errorf("无效 PV 路径")
	}
	if !namePattern.MatchString(vgName) {
		return "", fmt.Errorf("无效卷组名")
	}
	return fmt.Sprintf("vgcreate %s %s", shellQuote(vgName), shellQuote(device)), nil
}

func buildVGExtendCommand(req DiskPartitionActionRequest) (string, error) {
	device := strings.TrimSpace(req.Device)
	vgName := strings.TrimSpace(req.VGName)
	if !devPathPattern.MatchString(device) {
		return "", fmt.Errorf("无效 PV 路径")
	}
	if !namePattern.MatchString(vgName) {
		return "", fmt.Errorf("无效卷组名")
	}
	return fmt.Sprintf(`DEV=%s
VG=%s
PV_INFO=$(pvs --noheadings -o vg_name "$DEV") || exit 1
CUR_VG=$(printf '%%s' "$PV_INFO" | tr -d ' ')
if [ -z "$CUR_VG" ]; then
  vgextend "$VG" "$DEV" || exit 1
elif [ "$CUR_VG" != "$VG" ]; then
  echo "$DEV 已属于其它卷组 $CUR_VG" >&2
  exit 1
else
  echo "$DEV 已在卷组 $VG 中"
  exit 0
fi`, shellQuote(device), shellQuote(vgName)), nil
}

func buildLVCreateCommand(req DiskPartitionActionRequest) (string, error) {
	vgName := strings.TrimSpace(req.VGName)
	lvName := strings.TrimSpace(req.LVName)
	if !namePattern.MatchString(vgName) || !namePattern.MatchString(lvName) {
		return "", fmt.Errorf("无效卷组名或逻辑卷名")
	}
	size := strings.TrimSpace(req.End)
	if size == "" || size == "100%FREE" {
		return fmt.Sprintf("lvcreate -y -n %s -l 100%%FREE %s", shellQuote(lvName), shellQuote(vgName)), nil
	}
	if !lvSizePattern.MatchString(size) {
		return "", fmt.Errorf("无效逻辑卷大小: %s", size)
	}
	if strings.HasSuffix(size, "FREE") || strings.HasSuffix(size, "VG") ||
		strings.HasSuffix(size, "PVS") || strings.HasSuffix(size, "ORIGIN") {
		return fmt.Sprintf("lvcreate -y -n %s -l %s %s", shellQuote(lvName), shellQuote(size), shellQuote(vgName)), nil
	}
	return fmt.Sprintf("lvcreate -y -n %s -L %s %s", shellQuote(lvName), shellQuote(size), shellQuote(vgName)), nil
}

func buildGrowPartitionCommand(req DiskPartitionActionRequest) (string, error) {
	disk := strings.TrimSpace(req.ParentDevice)
	partNum := strings.TrimSpace(req.PartNumber)
	device := strings.TrimSpace(req.Device)

	if disk == "" && device != "" {
		disk = parentDiskFromPartName(strings.TrimPrefix(device, "/dev/"))
	}
	if partNum == "" && device != "" && device != disk {
		partNum = partitionNumber(strings.TrimPrefix(device, "/dev/"))
	}
	if disk == "" {
		if !devPathPattern.MatchString(device) {
			return "", fmt.Errorf("无效磁盘路径")
		}
		disk = device
	}
	if !devPathPattern.MatchString(disk) {
		return "", fmt.Errorf("无效磁盘路径")
	}

	if partNum != "" && !isAllDigits(partNum) {
		return "", fmt.Errorf("无效分区号")
	}
	if partNum == "" {
		return fmt.Sprintf(`DISK=%s
PARTNUM=$(lsblk -ln -o NAME,TYPE "$DISK" | awk '$2=="part"{n=$1} END{if(n!=""){sub(/^.*[^0-9]/,"",n); print n}}')
if [ -z "$PARTNUM" ]; then
  echo "未找到可扩容分区" >&2
  exit 1
fi
if command -v growpart >/dev/null 2>&1; then
  growpart "$DISK" "$PARTNUM" || exit 1
else
  parted -s "$DISK" resizepart "$PARTNUM" 100%% || exit 1
fi
partprobe "$DISK" 2>/dev/null || true`, shellQuote(disk)), nil
	}

	return fmt.Sprintf(
		`if command -v growpart >/dev/null 2>&1; then growpart %s %s; else parted -s %s resizepart %s 100%%; fi || exit 1
partprobe %s 2>/dev/null || true`,
		shellQuote(disk), shellQuote(partNum),
		shellQuote(disk), shellQuote(partNum), shellQuote(disk),
	), nil
}

func buildGrowFilesystemCommand(req DiskPartitionActionRequest) (string, error) {
	device := strings.TrimSpace(req.Device)
	if !devPathPattern.MatchString(device) {
		return "", fmt.Errorf("无效设备路径")
	}
	fsType := strings.ToLower(strings.TrimSpace(req.FSType))
	return fmt.Sprintf(`DEV=%s
FS=%s
if [ -z "$FS" ]; then FS=$(blkid -s TYPE -o value "$DEV" 2>/dev/null); fi
case "$FS" in
  xfs)
    MP=$(findmnt -n -o TARGET "$DEV" 2>/dev/null)
    if [ -z "$MP" ]; then echo "xfs 需已挂载才能扩容" >&2; exit 1; fi
    xfs_growfs "$MP"
    ;;
  ext4|ext3|ext2)
    resize2fs "$DEV"
    ;;
  *)
    echo "不支持扩容的文件系统: $FS" >&2
    exit 1
    ;;
esac`, shellQuote(device), shellQuote(fsType)), nil
}

func buildGrowAllCommand(req DiskPartitionActionRequest) (string, error) {
	growPart, err := buildGrowPartitionCommand(req)
	if err != nil {
		return "", err
	}
	growFS, err := buildGrowFilesystemCommand(req)
	if err != nil {
		return "", err
	}
	return growPart + " && " + growFS, nil
}

func buildPVResizeCommand(req DiskPartitionActionRequest) (string, error) {
	device := strings.TrimSpace(req.Device)
	if !devPathPattern.MatchString(device) {
		return "", fmt.Errorf("无效 PV 路径")
	}
	return fmt.Sprintf("pvresize %s", shellQuote(device)), nil
}

func buildLVExtendCommand(req DiskPartitionActionRequest) (string, error) {
	device := strings.TrimSpace(req.Device)
	if !devPathPattern.MatchString(device) {
		return "", fmt.Errorf("无效逻辑卷路径")
	}
	size := strings.TrimSpace(req.End)
	if size == "" || size == "100%FREE" {
		return fmt.Sprintf("lvextend -l +100%%FREE %s", shellQuote(device)), nil
	}
	if !lvSizePattern.MatchString(size) {
		return "", fmt.Errorf("无效逻辑卷大小: %s", size)
	}
	if strings.HasSuffix(size, "FREE") || strings.HasSuffix(size, "VG") ||
		strings.HasSuffix(size, "PVS") || strings.HasSuffix(size, "ORIGIN") {
		return fmt.Sprintf("lvextend -l %s %s", shellQuote(size), shellQuote(device)), nil
	}
	return fmt.Sprintf("lvextend -L %s %s", shellQuote(size), shellQuote(device)), nil
}

func buildGrowLVMCommand(req DiskPartitionActionRequest) (string, error) {
	extend, err := buildLVExtendCommand(req)
	if err != nil {
		return "", err
	}
	growFS, err := buildGrowFilesystemCommand(req)
	if err != nil {
		return "", err
	}
	return extend + " && " + growFS, nil
}

func buildSetupLVMCommand(req DiskPartitionActionRequest) (string, error) {
	device := strings.TrimSpace(req.Device)
	vgName := strings.TrimSpace(req.VGName)
	lvName := strings.TrimSpace(req.LVName)
	if !devPathPattern.MatchString(device) {
		return "", fmt.Errorf("无效分区路径")
	}
	if !namePattern.MatchString(vgName) || !namePattern.MatchString(lvName) {
		return "", fmt.Errorf("无效卷组名或逻辑卷名")
	}
	cmd := fmt.Sprintf(
		"pvcreate -y %s && vgcreate %s %s && lvcreate -y -n %s -l 100%%FREE %s",
		shellQuote(device), shellQuote(vgName), shellQuote(device),
		shellQuote(lvName), shellQuote(vgName),
	)
	fsType := strings.ToLower(strings.TrimSpace(req.FSType))
	if fsType == "" {
		return cmd, nil
	}
	lvPath := "/dev/" + vgName + "/" + lvName
	mkfs, err := buildMkfsCommand(DiskPartitionActionRequest{Device: lvPath, FSType: fsType})
	if err != nil {
		return "", err
	}
	cmd += " && " + mkfs
	if strings.TrimSpace(req.MountPoint) != "" {
		mount, err := buildMountCommand(DiskPartitionActionRequest{Device: lvPath, MountPoint: req.MountPoint})
		if err != nil {
			return "", err
		}
		cmd += " && " + mount
	}
	return cmd, nil
}
