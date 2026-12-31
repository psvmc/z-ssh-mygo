package appui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/terminal"
)

type partitionNode = terminal.DiskPartitionNode

var partitionLabels = map[string]string{
	"create_partition": "创建分区", "grow_partition": "扩容分区", "grow_all": "扩容分区及文件系统",
	"mkfs": "创建文件系统", "mount": "挂载", "grow_filesystem": "扩容文件系统",
	"lvextend": "扩容逻辑卷", "pvcreate": "创建物理卷", "setup_lvm": "一键创建 LVM", "pvresize": "扩容物理卷",
	"vgcreate": "创建卷组", "lvcreate": "创建逻辑卷", "vgextend": "扩展卷组(PV)", "grow_lvm": "扩容逻辑卷及文件系统",
}

func partitionActions(n partitionNode, lvm bool) []string {
	var keys []string
	fs := strings.ToLower(n.FSType)
	mounted := n.Mounted || n.MountPoint != ""
	growFS := fs == "ext4" || fs == "ext3" || fs == "ext2" || fs == "xfs" && mounted
	switch n.Kind {
	case "disk":
		if len(n.Children) == 0 && fs == "" && !mounted {
			keys = append(keys, "create_partition")
		}
	case "partition":
		if n.Parent != "" && n.PartNumber != "" && !n.IsFull {
			keys = append(keys, "grow_partition")
			if growFS {
				keys = append(keys, "grow_all")
			}
		}
		if len(n.Children) == 0 && fs == "" && !mounted {
			keys = append(keys, "mkfs")
			if lvm {
				keys = append(keys, "pvcreate", "setup_lvm")
			}
		}
	case "pv":
		if n.VGName == "" && len(n.Children) == 0 {
			keys = append(keys, "vgcreate")
		} else {
			keys = append(keys, "pvresize")
		}
	case "vg":
		keys = append(keys, "lvcreate", "vgextend")
	case "lv":
		if !n.IsFull {
			keys = append(keys, "lvextend")
			if growFS {
				keys = append(keys, "grow_lvm")
			}
		}
		if fs == "" && !mounted && len(n.Children) == 0 {
			keys = append(keys, "mkfs")
		}
	}
	if n.Kind == "filesystem" || n.Kind == "partition" || n.Kind == "lv" || n.Kind == "disk" {
		if growFS {
			keys = append(keys, "grow_filesystem")
		}
		if !mounted && fs != "" && fs != "lvm2_member" && fs != "swap" && !strings.HasSuffix(fs, "_member") && !strings.HasPrefix(fs, "crypto_") {
			keys = append(keys, "mount")
		}
	}
	return keys
}

type partitionRequest = terminal.DiskPartitionActionRequest

func partitionDialog(a *App, t *TerminalTab, panel ui.Element) {
	sid := t.SessionID
	mode := ui.NewSignal(0)
	nodes := ui.NewSignalFunc([]partitionNode{}, nil)
	status := ui.NewSignal("正在读取磁盘信息…")
	busy := ui.NewSignal(false)
	closed := false
	ui.OnCleanup(func() { closed = true })
	current := func() bool { return !closed && t.SessionID == sid }
	load := func() {
		if busy.Peek() || closed {
			return
		}
		if !current() {
			status.Set("连接已变更，请重新打开窗口")
			return
		}
		busy.Set(true)
		status.Set("正在读取磁盘信息…")
		go func() {
			var resp struct{ Tree []partitionNode }
			err := a.Client.Get(withQuery("/api/ssh/disk-partition/tree", map[string]string{"session_id": sid}), &resp)
			a.schedule(func() {
				if closed {
					return
				}
				busy.Set(false)
				if !current() {
					status.Set("连接已变更，请重新打开窗口")
					return
				}
				if err != nil {
					status.Set(err.Error())
					return
				}
				nodes.Set(resp.Tree)
				status.Set("")
			})
		}()
	}
	action := ui.NewSignal("")
	var selected partitionNode
	choose := func(n partitionNode, key string) { selected = n; action.Set(key) }
	result := ui.NewSignal("")
	var output string
	submit := func(req partitionRequest) {
		if busy.Peek() {
			return
		}
		if !current() {
			toast("连接已变更，请重新打开窗口")
			return
		}
		busy.Set(true)
		action.Set("")
		status.Set("正在执行" + partitionLabels[req.Action] + "…")
		go func() {
			var resp struct{ Output, Message string }
			body := struct {
				SessionID string `json:"session_id"`
				terminal.DiskPartitionActionRequest
			}{sid, req}
			err := a.Client.Post("/api/ssh/disk-partition/action", body, &resp)
			a.schedule(func() {
				if closed {
					return
				}
				busy.Set(false)
				if err != nil {
					output = err.Error()
					result.Set("操作失败")
				} else {
					output = strings.TrimSpace(resp.Output)
					if output == "" {
						output = resp.Message
					}
					result.Set("操作成功")
				}
				load()
			})
		}()
	}
	dialogFrameSwitchTool(panel, toolByID("disk-partition").Title, mode, []string{"标准分区", "LVM 分区"}, func() {
		dlgToolbar(func() {
			ui.Text(func() string {
				if mode.Get() == 1 {
					return "物理卷 → 卷组 → 逻辑卷 → 文件系统"
				}
				return "磁盘 → 分区 → 文件系统"
			}).Style(h2St)
			ui.Spacer()
			dlgDefaultButton("刷新", load).Disabled(busy.Get)
		})
		ui.Dynamic(func() {
			if msg := status.Get(); msg != "" {
				dlgEmpty(msg)
				return
			}
			partitionTable(nodes.Get(), mode.Get() == 1, choose)
		})
		dialogForWithClose(action, func(key string, p ui.Element) {
			if key == "details" {
				diskDetails(p, selected)
				return
			}
			partitionForm(p, selected, key, func() { action.Set("") }, submit)
		})
		dialogForWithClose(result, func(title string, p ui.Element) {
			p.Style(s.Of(dialogSt, s.Width(580), s.MaxHeight(s.Percent(80))))
			ui.Row().Style(dialogHeaderSt).Children(func() { ui.Text(title).Style(titleSt) })
			ui.Column().Style(dialogBodySt).Children(func() {
				ui.Text(output).Style(s.Of(s.Width(s.Fill), s.TextColor(colText)))
				moduleActions(func() { toolCopy("复制结果", output) })
			})
		})
	}, nil)
	openLoad(load)
}

var partitionGlyphs = func() map[string]ui.MenuIcon {
	icons := make(map[string]ui.MenuIcon)
	for _, group := range []struct {
		glyph *ui.SVG
		keys  []string
	}{
		{iconPlusSVG, []string{"create_partition", "vgcreate", "lvcreate"}},
		{iconTrendSVG, []string{"grow_partition", "grow_filesystem", "grow_all", "pvresize", "lvextend", "grow_lvm", "vgextend"}},
		{iconFolderOpenSVG, []string{"mount"}},
		{iconWarningSVG, []string{"mkfs", "pvcreate", "setup_lvm"}},
	} {
		if glyph, err := mygo.NewMenuIconSVG(group.glyph, true); err == nil {
			for _, k := range group.keys {
				icons[k] = glyph
			}
		}
	}
	return icons
}()

func partitionMenu(m *ui.Menu, keys []string, choose func(string)) {
	m.Style(s.MinWidth(196))
	m.ItemStyle(s.MinHeight(32), s.Padding(5, 10))
	// 常规操作排在前面，需改写磁盘结构的操作单独提示。
	var warnings []string
	for _, k := range keys {
		switch k {
		case "mkfs", "pvcreate", "setup_lvm":
			warnings = append(warnings, k)
		default:
			m.Item(partitionLabels[k]).Icon(partitionGlyphs[k]).OnClick(func() { choose(k) })
		}
	}
	if len(warnings) > 0 && len(warnings) < len(keys) {
		m.Separator()
	}
	for _, k := range warnings {
		m.Item(partitionLabels[k]).Icon(partitionGlyphs[k]).Danger().OnClick(func() { choose(k) })
	}
}

func partitionTable(nodes []partitionNode, lvm bool, choose func(partitionNode, string)) {
	type entry struct {
		node  partitionNode
		depth int
	}
	var rows []entry
	var walk func([]partitionNode, int)
	walk = func(list []partitionNode, depth int) {
		for _, n := range list {
			if !lvm && (n.Kind == "pv" || n.Kind == "vg" || n.Kind == "lv") {
				continue
			}
			rows = append(rows, entry{n, depth})
			walk(n.Children, depth+1)
		}
	}
	walk(nodes, 0)
	dlgTableWrap(func() {
		if len(rows) == 0 {
			dlgEmpty("未找到磁盘设备")
			return
		}
		cols := []ui.TableColumn{
			{Title: "设备 / 路径", MinWidth: 148}, {Title: "类型", Width: 92, Align: s.Center},
			{Title: "容量", Width: 86}, {Title: "文件系统", Width: 108}, {Title: "挂载点", MinWidth: 148}, {Title: "管理", Width: 146, Align: s.Center},
		}
		// 多个物理卷可指向同一卷组，以树中位置区分重复节点。
		indices := make([]int, len(rows))
		for i := range rows {
			indices[i] = i
		}
		dialogTable(indices, func(i int) int { return i }, cols, func(i, col int) {
			row := rows[i]
			n := row.node
			switch col {
			case 0:
				ui.Column().Style(s.Of(s.Width(s.Fill), s.MinWidth(0), s.Gap(3), s.Padding(0, 0, 0, float32(row.depth*12)))).Children(func() {
					toolCell(n.Name)
					ui.Text(n.Path).Style(s.Of(subtleSt, s.Width(s.Fill), s.MinWidth(0), s.SingleLine(true))).Tooltip(n.Path)
				})
			case 1:
				fg, bg := colTextMuted, colMuted
				switch n.Kind {
				case "disk":
					fg, bg = colInfoText, colInfoSoft
				case "pv", "vg", "lv":
					fg, bg = colPurpleText, colPurpleSoft
				case "filesystem":
					fg, bg = buttonColors[btnSuccess].text, colAccentSoft
				}
				dlgTag(diskKindLabel(n.Kind), fg, bg)
			case 2:
				toolCell(n.Size)
			case 3:
				toolCell(n.FSType)
			case 4:
				toolCell(n.MountPoint)
			case 5:
				ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center))).Children(func() {
					listButton("详情", btnInfo, func() { choose(n, "details") })
					keys := partitionActions(n, lvm)
					if len(keys) > 0 {
						actionMenu("操作", btnList, func(m *ui.Menu) {
							partitionMenu(m, keys, func(key string) { choose(n, key) })
						}).Style(s.Padding(0, 8))
					}
				})
			}
		}).RowHeight(52).Select(ui.NewSignal(-1)).OnActivate(func(i int) { choose(rows[i].node, "details") }).Label("磁盘设备列表")
	})
}

func diskDetails(p ui.Element, n partitionNode) {
	p.Style(s.Of(dialogSt, s.Width(480), s.MaxHeight(s.Percent(85))))
	ui.Row().Style(dialogHeaderSt).Children(func() { ui.Text("详情").Style(titleSt) })
	ui.Column().Style(dialogBodySt).Children(func() {
		for _, pair := range [][2]string{{"名称", n.Name}, {"类型", diskKindLabel(n.Kind)}, {"设备路径", n.Path}, {"容量", n.Size}, {"所属磁盘", n.Parent}, {"分区号", n.PartNumber}, {"文件系统", n.FSType}, {"挂载点", n.MountPoint}, {"卷组", n.VGName}, {"逻辑卷", n.LVName}} {
			if pair[1] == "" {
				continue
			}
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
				ui.Text(pair[0]).Style(s.Of(subtleSt, s.Width(80)))
				toolCell(pair[1])
			})
		}
		moduleActions(func() { toolCopy("复制路径", n.Path) })
	})
}

func partitionForm(p ui.Element, n partitionNode, key string, cancel func(), submit func(partitionRequest)) {
	title := partitionLabels[key]
	p.Style(s.Of(dialogSt, s.Width(540), s.MaxHeight(s.Percent(90))))
	ui.Row().Style(dialogHeaderSt).Children(func() { ui.Text(title).Style(titleSt) })
	device, vg, lv := ui.NewSignal(n.Path), ui.NewSignal(n.VGName), ui.NewSignal("")
	mount := ui.NewSignal("")
	fs := ui.NewSignal(n.FSType)
	if key == "mkfs" || key == "setup_lvm" {
		fs = ui.NewSignal("ext4")
	}
	if key == "vgextend" {
		device = ui.NewSignal("")
	}
	label, start, end := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	switch key {
	case "create_partition":
		label = ui.NewSignal("gpt")
		start = ui.NewSignal("0%")
		end = ui.NewSignal("100%")
	case "lvcreate", "lvextend", "grow_lvm":
		end = ui.NewSignal("100%FREE")
	}
	ui.Column().Style(dialogBodySt).Children(func() {
		ui.Text(n.Name + " · " + n.Path + " · " + n.Size).Style(h2St)
		switch key {
		case "create_partition":
			formRow("分区表", func() { dlgSelect(label, []string{"gpt", "msdos"}, []string{"GPT", "MBR"}, 0) })
			field("起始位置", start, "0%")
			field("结束位置", end, "100%")
		case "vgextend":
			field("未加入卷组的物理卷路径", device, "例如 /dev/vdb1")
		case "vgcreate", "setup_lvm":
			field("卷组名称", vg, "例如 data_vg")
		}
		if key == "lvcreate" || key == "setup_lvm" {
			field("逻辑卷名称", lv, "例如 data_lv")
		}
		if key == "lvcreate" || key == "lvextend" || key == "grow_lvm" {
			field("目标容量", end, "例如 20G 或 100%FREE")
			ui.Text("100%FREE 表示使用卷组全部剩余空间").Style(subtleSt)
		}
		if key == "mkfs" || key == "setup_lvm" {
			formRow("文件系统", func() { dlgSelect(fs, []string{"ext4", "xfs", "ext3", "ext2"}, nil, 0) })
		}
		if key == "mount" || key == "setup_lvm" {
			hint := "挂载点"
			if key == "setup_lvm" {
				hint = "挂载点（可选，留空不挂载）"
			}
			field(hint, mount, "例如 /data")
			ui.Text("仅本次挂载，不修改 /etc/fstab").Style(subtleSt)
		}
		ui.Text("操作会修改远程磁盘，请核对设备并确保已备份数据。").Style(s.Of(s.Width(s.Fill), s.FontSize(13), s.TextColor(colDangerText)))
	})
	confirm := ui.NewSignal(false)
	var req partitionRequest
	formFooter(func() {
		dlgDefaultButton("取消", cancel)
		dlgPrimaryButton("下一步", func() {
			req = partitionRequest{Action: key, Device: strings.TrimSpace(device.Peek()), ParentDevice: n.Parent, PartNumber: n.PartNumber, FSType: fs.Peek(), VGName: strings.TrimSpace(vg.Peek()), LVName: strings.TrimSpace(lv.Peek()), MountPoint: strings.TrimSpace(mount.Peek()), PartLabel: label.Peek(), Start: strings.TrimSpace(start.Peek()), End: strings.TrimSpace(end.Peek())}
			if (key == "create_partition" && (req.Start == "" || req.End == "")) || ((key == "lvcreate" || key == "lvextend" || key == "grow_lvm") && req.End == "") {
				toast("请填写完整的容量或分区范围")
				return
			}
			if err := req.Validate(); err != nil {
				toastError(err)
				return
			}
			confirm.Set(true)
		})
	})
	modalDialog(confirm, "确认"+title, 480, func() {
		ui.Text(req.Device).Style(titleSt)
		for _, pair := range [][2]string{{"所属磁盘", req.ParentDevice}, {"分区号", req.PartNumber}, {"分区表", req.PartLabel}, {"起始位置", req.Start}, {"结束位置 / 容量", req.End}, {"卷组", req.VGName}, {"逻辑卷", req.LVName}, {"文件系统", req.FSType}, {"挂载点", req.MountPoint}} {
			if pair[1] != "" {
				ui.Text(fmt.Sprintf("%s　%s", pair[0], pair[1])).Style(labelSt)
			}
		}
		if key == "setup_lvm" {
			ui.Text("将创建物理卷、卷组及逻辑卷，使用全部剩余空间并格式化新卷。").Style(s.Of(s.Width(s.Fill), s.TextColor(colDangerText)))
		}
		ui.Text("请确认目标设备正确，操作可能导致数据丢失。").Style(s.TextColor(colDangerText))
	}, func() {
		dlgDefaultButton("返回修改", func() { confirm.Set(false) })
		dlgDangerButton("确认执行", func() { confirm.Set(false); submit(req) })
	})
}
