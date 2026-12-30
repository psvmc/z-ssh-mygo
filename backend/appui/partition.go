package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"z-ssh-mygo/backend/internal/terminal"
)

type partitionNode = terminal.DiskPartitionNode

var partitionLabels = map[string]string{
	"create_partition": "创建分区", "grow_partition": "扩容分区", "grow_all": "扩容分区及文件系统",
	"mkfs": "创建文件系统", "mount": "挂载", "grow_filesystem": "扩容文件系统",
	"pvcreate": "创建物理卷", "setup_lvm": "一键创建 LVM", "pvresize": "扩容物理卷",
	"vgcreate": "创建卷组", "lvcreate": "创建逻辑卷", "vgextend": "扩展卷组(PV)", "grow_lvm": "扩容逻辑卷及文件系统",
}

func partitionActions(n partitionNode, lvm bool) []string {
	has := map[string]bool{}
	for _, child := range n.Children {
		has[child.Kind] = true
	}
	var actions []string
	switch n.Kind {
	case "disk":
		if has["partition"] {
			actions = []string{"grow_partition"}
		} else if len(n.Children) == 0 {
			actions = []string{"create_partition"}
		}
	case "partition":
		switch {
		case has["pv"]:
			return nil
		case has["filesystem"]:
			actions = []string{"grow_partition", "grow_all"}
		case lvm:
			actions = []string{"pvcreate", "setup_lvm", "mkfs"}
		default:
			actions = []string{"mkfs", "mount"}
		}
	case "filesystem":
		actions = []string{"grow_filesystem", "mount"}
	case "pv":
		if has["vg"] {
			actions = []string{"pvresize"}
		} else {
			actions = []string{"vgcreate"}
		}
	case "vg":
		actions = []string{"lvcreate", "vgextend"}
	case "lv":
		if has["filesystem"] {
			actions = []string{"grow_lvm", "grow_filesystem", "mount"}
		} else {
			actions = []string{"mkfs", "mount"}
		}
	}
	out := actions[:0]
	for _, action := range actions {
		if n.IsFull && (strings.HasPrefix(action, "grow_") || action == "pvresize") {
			continue
		}
		out = append(out, action)
	}
	return out
}

func partitionDialog(a *App, t *TerminalTab, panel ui.Element) {
	sid := t.SessionID
	mode := ui.NewSignal(0)
	nodes := ui.NewSignalFunc([]partitionNode{}, nil)
	status := ui.NewSignal("正在读取磁盘信息…")
	busy := ui.NewSignal(false)
	var selected partitionNode
	action := ui.NewSignal("")
	load := func() {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			var resp struct{ Tree []partitionNode }
			err := a.Client.Get(withQuery("/api/ssh/disk-partition/tree", map[string]string{"session_id": sid}), &resp)
			a.schedule(func() {
				busy.Set(false)
				nodes.Set(resp.Tree)
				if err != nil {
					status.Set(err.Error())
					return
				}
				status.Set("")
			})
		}()
	}
	toolDialogShell(panel, toolByID("disk-partition").Title, func() {
		dlgToolbar(func() {
			segmentedTabs(mode, []string{"标准分区", "LVM 分区"})
			ui.Text(func() string {
				if mode.Get() == 1 {
					return "磁盘 → 分区 → 物理卷 → 卷组 → 逻辑卷 → 文件系统"
				}
				return "磁盘 → 分区 → 文件系统"
			}).Style(subtleSt)
			ui.Spacer()
			dlgDefaultButton("刷新", load).Disabled(busy.Get)
		})
		ui.Text(status).Style(subtleSt)
		dlgTableWrap(func() {
			ui.Dynamic(func() {
				lvm := mode.Get() == 1
				var rows []partitionNode
				depth := map[string]int{}
				var walk func([]partitionNode, int)
				walk = func(list []partitionNode, level int) {
					for _, n := range list {
						if !lvm && (n.Kind == "pv" || n.Kind == "vg" || n.Kind == "lv") {
							continue
						}
						depth[n.ID] = level
						rows = append(rows, n)
						walk(n.Children, level+1)
					}
				}
				walk(nodes.Get(), 0)
				ui.Table(rows, func(n partitionNode) string { return n.ID }, []ui.TableColumn{{Title: "名称", MinWidth: 220}, {Title: "类型", Width: 100}, {Title: "路径", MinWidth: 160}, {Title: "大小", Width: 100}, {Title: "文件系统", Width: 105}, {Title: "挂载点", MinWidth: 110}, {Title: "操作", Width: 128}}, func(n partitionNode, col int) {
					switch col {
					case 0:
						ui.Text(n.Name).Style(s.Padding(0, 0, 0, float32(depth[n.ID]*16)))
					case 1:
						ui.Text(diskKindLabel(n.Kind))
					case 2:
						ui.Text(n.Path).Style(s.SingleLine(true)).Tooltip(n.Path)
					case 3:
						ui.Text(n.Size)
					case 4:
						ui.Text(n.FSType)
					case 5:
						ui.Text(n.MountPoint)
					case 6:
						actions := partitionActions(n, lvm)
						if len(actions) == 0 {
							ui.Text("—")
							return
						}
						actionMenu("操作", btnList, func(m *ui.Menu) {
							for _, key := range actions {
								m.Item(partitionLabels[key]).OnClick(func() { selected = n; action.Set(key) })
							}
						}).Disabled(busy.Get)
					}
				}).Label("磁盘分区列表")
			})
		})
		dialogForWithClose(action, func(key string, p ui.Element) {
			n := selected
			p.Style(s.Of(dialogSt, s.Width(540), s.MaxHeight(s.Percent(90))))
			ui.Row().Style(dialogHeaderSt).Children(func() { ui.Text(partitionLabels[key]).Style(titleSt) })
			fs := ui.NewSignal(n.FSType)
			if fs.Peek() == "" {
				fs = ui.NewSignal("ext4")
			}
			mount, vg, lv := ui.NewSignal(n.MountPoint), ui.NewSignal(n.VGName), ui.NewSignal(n.LVName)
			device := ui.NewSignal(n.Path)
			label, start, end := ui.NewSignal("gpt"), ui.NewSignal("0%"), ui.NewSignal("100%")
			ui.Column().Style(dialogBodySt).Children(func() {
				ui.Text(n.Name + " · " + n.Path + " · " + n.Size).Style(h2St)
				if key == "create_partition" {
					dlgSelect(label, []string{"gpt", "msdos"}, []string{"GPT", "MBR"}, 200)
					field("起始位置", start, "0%")
					field("结束位置", end, "100%")
				}
				if key == "vgextend" {
					field("物理卷路径", device, "/dev/...")
				}
				if key == "vgcreate" || key == "lvcreate" || key == "vgextend" || key == "setup_lvm" {
					field("卷组", vg, "卷组名称")
				}
				if key == "lvcreate" || key == "setup_lvm" {
					field("逻辑卷", lv, "逻辑卷名称")
				}
				if key == "mkfs" || key == "setup_lvm" {
					dlgSelect(fs, []string{"ext4", "xfs", "ext3", "ext2"}, nil, 210)
				}
				if key == "mount" || key == "setup_lvm" {
					field("挂载点", mount, "绝对路径")
				}
				ui.Text("磁盘操作可能导致数据丢失，请检查目标设备并确认已备份。").Style(s.TextColor(colDangerText))
				moduleActions(func() {
					dlgDefaultButton("取消", func() { action.Set("") })
					dlgPrimaryButton("执行", func() {
						body := map[string]string{"session_id": sid, "action": key, "device": device.Peek(), "parent_device": n.Parent, "part_number": n.PartNumber, "fs_type": fs.Peek(), "vg_name": vg.Peek(), "lv_name": lv.Peek(), "mount_point": mount.Peek(), "part_label": label.Peek(), "start": start.Peek(), "end": end.Peek()}
						if n.Kind == "disk" {
							body["parent_device"] = n.Path
						}
						confirmDialog(ui.NewSignal(true), "执行", partitionLabels[key]+" · "+device.Peek()+" · "+vg.Peek()+" "+lv.Peek()+" "+mount.Peek(), "确认执行", func() {
							if busy.Peek() || t.SessionID != sid {
								return
							}
							busy.Set(true)
							go func() {
								var resp struct{ Output, Message string }
								err := a.Client.Post("/api/ssh/disk-partition/action", body, &resp)
								a.schedule(func() {
									busy.Set(false)
									if err != nil {
										toastError(err)
										return
									}
									action.Set("")
									toast(resp.Message)
									load()
								})
							}()
						})
					}).Disabled(busy.Get)
				})
			})
		})
	}, nil)
	openLoad(load)
}
