package appui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"z-ssh-mygo/backend/internal/terminal"
)

// diskManageDialog 合并磁盘查看与磁盘分区：顶部三标签共享同一份磁盘树数据。
func diskManageDialog(a *App, t *TerminalTab, panel ui.Element) {
	sid := t.SessionID
	tab := ui.NewSignal(0)
	items := ui.NewSignalFunc([]partitionNode{}, nil)
	loading := ui.NewSignal(true)
	failure := ui.NewSignal("")
	closed := false
	ui.OnCleanup(func() { closed = true })
	loadSeq := 0
	load := func() {
		if closed {
			return
		}
		loadSeq++
		gen := loadSeq
		loading.Set(true)
		failure.Set("")
		go func() {
			var resp struct{ Tree []partitionNode }
			err := a.Client.Get(withQuery("/api/ssh/disk-partition/tree", map[string]string{"session_id": sid}), &resp)
			a.schedule(func() {
				if closed || gen != loadSeq {
					return
				}
				loading.Set(false)
				if t.SessionID != sid {
					failure.Set("连接已变更，请重新打开磁盘管理")
					return
				}
				if err != nil {
					failure.Set(err.Error())
					return
				}
				items.Set(resp.Tree)
			})
		}()
	}
	action := ui.NewSignal("")
	actionStatus := ui.NewSignal("")
	actionBusy := ui.NewSignal(false)
	result := ui.NewSignal("")
	var selected partitionNode
	choose := func(n partitionNode, key string) { selected = n; action.Set(key) }
	var output string
	current := func() bool { return !closed && t.SessionID == sid }
	submit := func(req partitionRequest) {
		if actionBusy.Peek() {
			return
		}
		if !current() {
			toast("连接已变更，请重新打开窗口")
			return
		}
		actionBusy.Set(true)
		action.Set("")
		actionStatus.Set("正在执行" + partitionLabels[req.Action] + "…")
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
				actionBusy.Set(false)
				actionStatus.Set("")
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
	dialogFrameSwitchTool(panel, toolByID("disk-manage").Title, tab, []string{"磁盘总览", "标准分区", "LVM 分区"}, func() {
		ui.Dynamic(func() {
			switch tab.Get() {
			case 0:
				diskViewContent(items, loading, failure, load)
			default:
				lvm := tab.Get() == 2
				dlgToolbar(func() {
					ui.Text(func() string {
						if lvm {
							return "物理卷 → 卷组 → 逻辑卷 → 文件系统"
						}
						return "磁盘 → 分区 → 文件系统"
					}()).Style(h2St)
					ui.Spacer()
					dlgDefaultButton("刷新", load).Disabled(func() bool { return loading.Get() || actionBusy.Get() })
				})
				ui.Dynamic(func() {
					if msg := failure.Get(); msg != "" {
						dlgEmpty(msg)
						return
					}
					if msg := actionStatus.Get(); msg != "" {
						dlgEmpty(msg)
						return
					}
					if loading.Get() && len(items.Get()) == 0 {
						dlgEmpty("正在读取磁盘信息…")
						return
					}
					partitionTable(items.Get(), lvm, choose)
				})
			}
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

type diskRow struct {
	node                      partitionNode
	key                       string
	depth                     int
	branch, folded, continues bool
	guides                    []bool
}

func diskLVM(n partitionNode) string {
	switch n.Kind {
	case "pv":
		if n.VGName == "" {
			return "未加入卷组"
		}
		return "VG · " + n.VGName
	case "vg":
		return fmt.Sprintf("%d PV · %d LV", n.PVCount, n.LVCount)
	case "lv":
		if n.VGName != "" {
			return n.VGName + "/" + n.LVName
		}
	}
	for _, c := range n.Children {
		if c.Kind == "pv" {
			return diskLVM(c)
		}
	}
	return ""
}

// 用完整分支区分跨物理卷的同名卷组。筛选时自动展开匹配项的上级。
func diskRows(nodes []partitionNode, filter, query string, folded map[string]bool) []diskRow {
	query = strings.ToLower(strings.TrimSpace(query))
	var rows []diskRow
	var walk func([]partitionNode, string, int, bool)
	walk = func(list []partitionNode, parent string, depth int, ancestorMatch bool) {
		for _, n := range list {
			key := parent + "|" + n.Kind + ":" + n.Path
			found := ancestorMatch || query == "" || strings.Contains(strings.ToLower(strings.Join([]string{n.Name, n.Path, n.FSType, n.MountPoint, n.VGName, n.LVName, diskKindLabel(n.Kind), diskLVM(n)}, " ")), query)
			matches := filter == "" || filter == n.Kind || filter == "lvm" && (n.Kind == "lv" || n.Kind == "pv" || n.Kind == "vg") || filter == "mounted" && n.Mounted || filter == "unmounted" && !n.Mounted && (n.Kind == "disk" || n.Kind == "partition" || n.Kind == "lv")
			pos := len(rows)
			rows = append(rows, diskRow{node: n, key: key, depth: depth})
			walk(n.Children, key, depth+1, found)
			if len(rows) == pos+1 && !(matches && found) {
				rows = rows[:pos]
				continue
			}
			if len(rows) > pos+1 {
				rows[pos].branch = true
				if folded[key] {
					rows[pos].folded = true
					rows = rows[:pos+1]
				}
			}
		}
	}
	walk(nodes, "", 0, false)
	return rows
}

func diskViewContent(items *ui.Signal[[]partitionNode], loading *ui.Signal[bool], failure *ui.Signal[string], load func()) {
	var selected partitionNode
	detail := ui.NewSignal(false)
	show := func(v partitionNode) { selected = v; detail.Set(true) }
	filter, keyword := ui.NewSignal(""), ui.NewSignal("")
	folded := ui.NewSignalFunc(map[string]bool{}, nil)
	dlgToolbar(func() {
		dlgSelect(filter, []string{"", "disk", "partition", "lvm", "lv", "mounted", "unmounted"}, []string{"全部设备", "磁盘", "分区", "LVM", "逻辑卷", "已挂载", "未挂载"}, 116)
		dlgSearchInput(keyword, "搜索设备、卷组、逻辑卷或挂载点", 0)
		ui.Dynamic(func() {
			if len(folded.Get()) > 0 {
				dlgDefaultButton("全部展开", func() { folded.Set(map[string]bool{}) })
				return
			}
			dlgDefaultButton("全部折叠", func() {
				next := map[string]bool{}
				for _, r := range diskRows(items.Peek(), filter.Peek(), keyword.Peek(), nil) {
					if r.depth == 0 && r.branch {
						next[r.key] = true
					}
				}
				folded.Set(next)
			})
		})
		dlgDefaultButton("刷新", load).Disabled(loading.Get)
	})
	lastFilter, lastQuery := "", ""
	toggle := func(r diskRow) {
		next := map[string]bool{}
		for k, v := range folded.Peek() {
			next[k] = v
		}
		if r.folded {
			delete(next, r.key)
		} else {
			next[r.key] = true
		}
		folded.Set(next)
	}
	dlgTableWrap(func() {
		diskLine(nil, nil, nil)
		ui.ScrollView().Label("磁盘查看列表").Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
			ui.Dynamic(func() {
				if loading.Get() {
					dlgEmpty("正在读取磁盘信息…")
					return
				}
				if msg := failure.Get(); msg != "" {
					dlgEmpty(msg)
					return
				}
				f, q := filter.Get(), keyword.Get()
				if f != lastFilter || q != lastQuery {
					lastFilter, lastQuery = f, q
					folded.Set(map[string]bool{})
				}
				rows := diskRows(items.Get(), f, q, folded.Get())
				if len(rows) == 0 {
					dlgEmpty("未找到匹配的设备")
					return
				}
				// 从后向前标记当前分支是否还有同级节点，筛选、折叠后重新连接树线。
				nextDepth := map[int]bool{}
				for i := len(rows) - 1; i >= 0; i-- {
					d := rows[i].depth
					rows[i].continues = nextDepth[d]
					nextDepth[d] = true
					delete(nextDepth, d+1)
				}
				var guides []bool
				for i := range rows {
					r := &rows[i]
					guides = append(guides[:r.depth], r.continues)
					r.guides = append([]bool(nil), guides[1:]...)
					diskLine(r, toggle, show)
				}
			})
		})
	})

	modalDialog(detail, "详情", 540, func() {
		d := selected
		ui.Text(d.Name + " · " + diskKindLabel(d.Kind)).Style(titleSt)
		if u := d.Usage; u != nil {
			ui.Text(fmt.Sprintf("文件系统容量 %s    已用 %s    可用 %s    使用率 %.0f%%", formatUpdateBytes(u.SizeMB<<20), formatUpdateBytes(u.UsedMB<<20), formatUpdateBytes(u.AvailMB<<20), u.UsagePercent)).Style(subtleSt)
			diskUsageBar(u.UsagePercent)
		}
		for _, pair := range [][2]string{{"设备路径", d.Path}, {"容量", d.Size}, {"上级设备", d.Parent}, {"文件系统", d.FSType}, {"挂载点", d.MountPoint}, {"挂载来源", d.MountFrom}, {"挂载参数", d.MountOpts}, {"卷组", d.VGName}, {"逻辑卷", d.LVName}} {
			if pair[1] == "" || pair[1] == "-" {
				continue
			}
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Start))).Children(func() {
				ui.Text(pair[0]).Style(s.Of(subtleSt, s.Width(80), s.Shrink(0)))
				ui.Text(pair[1]).Style(s.Of(s.Grow(1), s.MinWidth(0), s.TextColor(colText), s.FontSize(13)))
			})
		}
		if d.Mounted && d.MountPoint != "" {
			moduleActions(func() { toolCopy("复制挂载点", d.MountPoint) })
		}
	}, nil)
}

// 表头和设备行共用列宽。名称和路径分列，避免层级缩进挤占路径空间。
func diskLine(r *diskRow, toggle func(diskRow), show func(partitionNode)) {
	bg, height := colSurface, float32(42)
	rowStyle := dialogRowStyle
	var n partitionNode
	if r == nil {
		bg, height = colSidebar, 34
		rowStyle = dialogHeaderDivider
	} else {
		n = r.node
		if n.Kind == "disk" {
			bg, height = colMuted, 46
		}
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(height), s.Shrink(0), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.Background(bg), rowStyle)).Children(func() {
		cell := func(title string, width, grow float32, body func()) {
			ui.Row().Style(s.Of(s.Width(width), s.Grow(grow), s.MinWidth(0), s.Height(s.Fill), s.Align(s.Center), s.Gap(5), s.Overflow(s.Clip))).Children(func() {
				if r == nil {
					ui.Text(title).Style(s.Of(subtleSt, s.FontWeight(s.Semibold), s.SingleLine(true)))
					return
				}
				body()
			})
		}
		cell("设备层级", 166, 2.7, func() {
			for i, more := range r.guides {
				last := i == len(r.guides)-1
				ui.Box().Style(s.Of(s.Width(12), s.Height(s.Fill), s.Shrink(0))).Children(func() {
					if more || last {
						h := height
						if !more {
							h = height / 2
						}
						ui.Box().Style(s.Of(s.Position(s.Absolute), s.Left(10), s.Top(0), s.Width(1), s.Height(h), s.Background(colBorder)))
					}
					if last {
						ui.Box().Style(s.Of(s.Position(s.Absolute), s.Left(10), s.Top(height/2), s.Width(8), s.Height(1), s.Background(colBorder)))
					}
				})
			}
			if r.branch {
				svg, label := iconChevronDownSVG, "折叠"+n.Name
				if r.folded {
					svg, label = iconChevronRightSVG, "展开"+n.Name
				}
				diskGlyph(label, svg, func() { toggle(*r) })
			} else {
				ui.Box().Style(s.Width(21))
			}
			glyph, fg := "grid", colTextMuted
			switch n.Kind {
			case "disk":
				glyph, fg = "coin", colInfoText
			case "pv":
				glyph, fg = "box", colPurpleText
			case "vg":
				glyph, fg = "folder-open", colPurpleText
			case "lv":
				glyph, fg = "link", colPurpleText
			case "filesystem":
				glyph, fg = "document", buttonColors[btnSuccess].text
			}
			icon(glyph, 16, fg).Style(s.Shrink(0))
			ui.Text(n.Name).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.FontWeight(s.Semibold), s.SingleLine(true), s.MinWidth(0), s.Cursor(s.CursorPointer))).Tooltip(n.Name).OnClick(func() { show(n) })
		})
		cell("类型", 58, 0, func() { ui.Text(diskKindLabel(n.Kind)).Style(subtleSt) })
		cell("设备路径", 118, 1.85, func() { toolCell(n.Path) })
		cell("容量 / 使用率", 92, 0, func() {
			u := n.Usage
			if u == nil {
				toolCell(n.Size)
				return
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Tooltip(fmt.Sprintf("已用 %s · 可用 %s", formatUpdateBytes(u.UsedMB<<20), formatUpdateBytes(u.AvailMB<<20))).Children(func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
					if n.Size != "" {
						toolCell(n.Size)
					}
					ui.Spacer()
					ui.Textf("%.0f%%", u.UsagePercent).Style(subtleSt)
				})
				diskUsageBar(u.UsagePercent)
			})
		})
		cell("文件系统 / 挂载", 114, 1.55, func() {
			if n.Mounted {
				ui.Column().Style(s.Of(s.MinWidth(0), s.Gap(1))).Children(func() {
					ui.Text(n.MountPoint).Style(s.Of(s.SingleLine(true), s.FontSize(13), s.TextColor(buttonColors[btnSuccess].text), s.FontWeight(s.Semibold))).Tooltip(n.MountPoint)
					ui.Text(n.FSType).Style(subtleSt)
				})
			} else {
				ui.Column().Style(s.Of(s.MinWidth(0), s.Gap(1))).Children(func() {
					toolCell(n.FSType)
					if n.FSType != "" && n.FSType != "LVM2_member" {
						ui.Text("未挂载").Style(subtleSt)
					}
				})
			}
		})
		cell("LVM 信息", 100, 1.45, func() {
			if v := diskLVM(n); v != "" {
				ui.Text(v).Style(s.Of(s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.TextColor(colPurpleText))).Tooltip(v)
			} else {
				toolCell("")
			}
		})
		cell("操作", 58, 0, func() {
			diskGlyph("详情", iconInfoSVG, func() { show(n) })
			diskGlyph("复制路径", iconCopySVG, func() { ui.Current().WriteClipboard(n.Path); toast("已复制") })
		})
	})
}

func diskUsageBar(percent float64) {
	color := colAccent
	if percent >= 90 {
		color = colDangerText
	} else if percent >= 80 {
		color = colWarningText
	}
	ui.ProgressBar(func() float64 { return min(1, max(0, percent/100)) }).Style(s.Of(s.Width(s.Fill), s.Height(5), s.Radius(3), s.Background(colBorder), s.TextColor(color)))
}

func diskGlyph(label string, svg *ui.SVG, click func()) {
	ui.ButtonBase().Label(label).Tooltip(label).Style(s.Of(s.Width(21), s.Height(26), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(colOverlaySubtle)))).OnClick(click).Children(func() {
		ui.Icon(svg).Style(s.Of(s.Width(16), s.Height(16), s.FontSize(16), s.TextColor(colTextMuted)))
	})
}
