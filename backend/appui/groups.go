package appui

import (
	"encoding/json"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"z-ssh-mygo/backend/internal/database"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// groupNode 左侧分组树的节点（分组或服务器）。
type groupNode struct {
	Key         string
	NodeType    string // group | server
	ID          int64
	Name        string
	ParentID    int64
	ServerCount int
	Server      ServerItem
	Children    []*groupNode
}

// buildGroupTree 按 parent_id 把扁平分组列表组装为多级树，根节点为「全部服务器」。
func buildGroupTree(groups []GroupItem, servers []ServerItem, showServers bool) []*groupNode {
	root := &groupNode{Key: "group:0", NodeType: "group", ID: 0, Name: "全部服务器"}
	byID := map[int64]*groupNode{}
	for _, g := range groups {
		n := &groupNode{Key: "group:" + strconv.FormatInt(g.ID, 10), NodeType: "group",
			ID: g.ID, Name: g.Name, ParentID: g.ParentID}
		byID[g.ID] = n
	}
	// 保持与后端返回顺序一致，子节点挂到父节点
	for _, g := range groups {
		n := byID[g.ID]
		if g.ParentID <= 0 || byID[g.ParentID] == nil {
			root.Children = append(root.Children, n)
		} else {
			p := byID[g.ParentID]
			p.Children = append(p.Children, n)
		}
	}
	// 数量统计：直接数量 + 子分组直接数量（与参考 updateServerCounts 一致）
	direct := map[int64]int{}
	for _, srv := range servers {
		if srv.GroupID > 0 {
			direct[srv.GroupID]++
		}
	}
	count := map[int64]int{}
	for id, c := range direct {
		count[id] = c
	}
	for _, g := range groups {
		if g.ParentID > 0 {
			count[g.ParentID] += direct[g.ID]
		}
	}
	var visit func(n *groupNode)
	visit = func(n *groupNode) {
		if n.ID == 0 {
			n.ServerCount = len(servers)
		} else {
			n.ServerCount = count[n.ID]
		}
		if showServers && n.ID > 0 {
			var serverNodes []*groupNode
			for _, srv := range servers {
				if srv.GroupID == n.ID {
					serverNodes = append(serverNodes, &groupNode{
						Key:      "server:" + strconv.FormatInt(srv.ID, 10),
						NodeType: "server",
						ID:       srv.ID,
						Name:     srv.Name,
						Server:   srv,
					})
				}
			}
			sort.SliceStable(serverNodes, func(i, j int) bool {
				return strings.ToLower(serverNodes[i].Name) < strings.ToLower(serverNodes[j].Name)
			})
			n.Children = append(n.Children, serverNodes...)
		}
		for _, c := range n.Children {
			if c.NodeType == "group" {
				visit(c)
			}
		}
	}
	visit(root)
	return []*groupNode{root}
}

// groupOrderMap 按分组树 DFS 顺序为分组分配排序权重（与参考 buildGroupOrderMap 一致）。
func groupOrderMap(tree []*groupNode) map[int64]int {
	order := map[int64]int{}
	idx := 0
	var visit func(n *groupNode)
	visit = func(n *groupNode) {
		if n.NodeType != "group" {
			return
		}
		if n.ID > 0 {
			order[n.ID] = idx
			idx++
		}
		for _, c := range n.Children {
			if c.NodeType == "group" {
				visit(c)
			}
		}
	}
	for _, n := range tree {
		visit(n)
	}
	return order
}

// sortServersByGroupTree 先按分组树顺序，再按名称排序。
func sortServersByGroupTree(list []ServerItem, tree []*groupNode) []ServerItem {
	out := make([]ServerItem, len(list))
	copy(out, list)
	order := groupOrderMap(tree)
	zh := collate.New(language.Chinese)
	sort.SliceStable(out, func(i, j int) bool {
		oi, oki := order[out[i].GroupID]
		if !oki {
			oi = 1 << 30
		}
		oj, okj := order[out[j].GroupID]
		if !okj {
			oj = 1 << 30
		}
		if oi != oj {
			return oi < oj
		}
		return zh.CompareString(out[i].Name, out[j].Name) < 0
	})
	return out
}

// groupTreeView 渲染左侧多级分组树（el-tree 样式：34 高节点、6 圆角、缩进按层级）。
// 容器左右内边距保持一致，避免分组列表相对外层侧栏左右间距不均。
func groupTreeView(a *App) {
	ui.ScrollView().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Padding(8, 12, 12, 12))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(1))).Children(func() {
			for _, root := range a.groupTreeSnapshot() {
				groupNodeView(a, root, 0)
			}
		})
	})
}

// groupTreeSnapshot 构建当前分组树快照（用于视图中一次性渲染完整层级）。
// 使用 Get 以便外层 ui.Dynamic 追踪数据变化并重建树。
func (a *App) groupTreeSnapshot() []*groupNode {
	groups := a.Groups.Get()
	servers := a.Servers.Get()
	showServers := a.Settings.Get().ShowGroupServers
	return buildGroupTree(groups, servers, showServers)
}

// groupNodeView 递归渲染分组节点。
func groupNodeView(a *App, n *groupNode, depth int) {
	if n.NodeType == "server" {
		groupServerRow(a, n.Server, depth)
		return
	}
	indent := float32(depth * 16)
	if n.ID == 0 {
		// 根节点不显示折叠箭头，仅保留 8px 左侧间隙。
		indent += 8
	}
	collapsed := ui.NewSignal(false)
	isSelected := func() bool { return a.GroupFilter.Get() == n.ID }
	row := ui.Row().Style(s.Of(s.Height(36), s.Padding(0, 8, 0, indent), s.Radius(7), s.Gap(6), s.Align(s.Center),
		s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
			if isSelected() {
				return s.Background(colAccentSoft)
			}
			return s.Of(s.Background(s.Transparent), s.Hover(s.Background(colSidebarHover)))
		}))).PopoverMenu(func(m *ui.Menu) {
		styleMenu(m)
		if n.ID == 0 {
			return
		}
		m.Item("编辑").OnClick(func() { a.openGroupDialog(n.ID) })
		m.Item("删除").Danger().OnClick(func() { a.deleteGroup(n.ID) })
	}).OnClick(func() { a.selectGroup(n.ID) }).Children(func() {
		if depth > 1 {
			ui.Box().Style(s.Of(s.Position(s.Absolute), s.Left(indent-7), s.Top(0), s.Bottom(0), s.Width(1), s.Background(colBorder)))
		}
		ui.Box().Style(s.Of(s.Position(s.Absolute), s.Left(0), s.Top(9), s.Bottom(9), s.Width(3), s.Radius(2), s.Background(colAccent))).Hidden(func() bool { return !isSelected() })
		slot := s.Of(s.Width(18), s.Height(22), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center))
		// 根节点「全部服务器」固定展开，不显示展开/折叠图标，也不可折叠；
		// 同时不保留图标占位，避免文件夹图标左侧出现多余留空。
		if n.ID != 0 {
			if len(n.Children) > 0 {
				action := func() string {
					if collapsed.Get() {
						return "展开" + n.Name
					}
					return "折叠" + n.Name
				}
				ui.ButtonBase().Label(action).Tooltip(action).Style(s.Of(slot, s.Radius(5),
					s.Cursor(s.CursorPointer), s.Hover(s.Background(colOverlaySubtle)))).
					OnClick(func() { collapsed.Set(!collapsed.Peek()) }).Children(func() {
					ui.Icon(func() *ui.SVG {
						if collapsed.Get() {
							return iconChevronRightSVG
						}
						return iconChevronDownSVG
					}).Style(s.Of(s.Width(16), s.Height(16), s.FontSize(16), s.TextColor(colTextMuted)))
				})
			} else {
				ui.Box().Style(slot)
			}
		}
		ui.Icon(func() *ui.SVG { return svgByName("folder") }).Style(s.Of(s.Width(14), s.Height(14), s.FontSize(14),
			s.Dynamic(func() s.Attr {
				if isSelected() {
					return s.TextColor(colAccent)
				}
				return s.TextColor(colTextMuted)
			})))
		ui.Text(n.Name).Style(s.Of(s.FontSize(13), s.SingleLine(true), s.Grow(1), s.MinWidth(0),
			s.Dynamic(func() s.Attr {
				if isSelected() {
					return s.Of(s.TextColor(colAccentHover), s.FontWeight(s.Semibold))
				}
				return s.TextColor(colText)
			})))
		ui.Box().Style(s.Of(s.MinWidth(23), s.Height(18), s.Shrink(0), s.Padding(0, 6),
			s.Radius(9), s.Align(s.Center), s.Justify(s.Center), s.Dynamic(func() s.Attr {
				if isSelected() {
					return s.Background(colAccentSoft)
				}
				return s.Background(colMuted)
			}))).Children(func() {
			ui.Text(strconv.Itoa(n.ServerCount)).Style(s.Of(s.FontSize(11), s.FontWeight(s.Semibold),
				s.NoWrap(true), s.Dynamic(func() s.Attr {
					if isSelected() {
						return s.TextColor(drawerGreen)
					}
					return s.TextColor(colTextMuted)
				})))
		})
	})
	if n.ID != 0 && a.GroupFilter.Peek() == n.ID {
		row.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
	}
	if len(n.Children) > 0 {
		ui.Show(func() bool { return !collapsed.Get() }, func() {
			for _, c := range n.Children {
				groupNodeView(a, c, depth+1)
			}
		})
	}
}

func groupServerRow(a *App, srv ServerItem, depth int) {
	indent := float32(4 + depth*16)
	ui.Row().Style(s.Of(s.Height(30), s.Padding(0, 6, 0, indent), s.Radius(6), s.Gap(6), s.Align(s.Center),
		s.Cursor(s.CursorPointer), s.Background(s.Transparent))).
		PopoverMenu(func(m *ui.Menu) {
			styleMenu(m)
			m.Item("打开").OnClick(func() { a.connectRow(srv) })
			m.Item("编辑").OnClick(func() { a.openServerDialog(srv.ID) })
			m.Item("删除").Danger().OnClick(func() { a.deleteServer(srv.ID) })
		}).OnPointer(func(e ui.PointerEvent) {
		if e.Kind == ui.PointerPress && e.Button == 0 && e.Clicks == 2 {
			a.connectRow(srv)
		}
	}).Children(func() {
		ui.Icon(func() *ui.SVG { return svgByName("connection") }).Style(s.Of(s.Width(13), s.Height(13),
			s.FontSize(13), s.TextColor(colTextMuted)))
		ui.Text(srv.Name).Style(s.Of(s.FontSize(13), s.SingleLine(true), s.TextColor(colText)))
	})
}

type layoutPrefs struct {
	Shortcuts         serverShortcuts
	FavoriteTools     []string `json:",omitempty"`
	DockerLabelFilter string   `json:",omitempty"`
	Width             float32
	GroupID           int64
	GroupPath         []string `json:",omitempty"`
}

func groupPath(groups []GroupItem, id int64) []string {
	var path []string
	for id > 0 {
		if len(path) >= len(groups) {
			return nil
		}
		found := false
		for _, g := range groups {
			if g.ID == id {
				path = append(path, g.Name)
				id = g.ParentID
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	}
	slices.Reverse(path)
	return path
}

func (a *App) selectGroup(id int64) {
	a.GroupFilter.Set(id)
	a.selectedGroupPath = groupPath(a.Groups.Peek(), id)
	a.saveLayout()
}

func (a *App) applyGroups(list []GroupItem) {
	a.Groups.Set(list)
	id := a.GroupFilter.Peek()
	if id == 0 {
		return
	}
	current := groupPath(list, id)
	if len(current) > 0 && slices.Equal(current, a.selectedGroupPath) {
		return
	}
	// 同步或导入可重建编号。按完整层级匹配，避免同名子分组串选。
	if len(a.selectedGroupPath) > 0 {
		var match int64
		for _, g := range list {
			if g.Name == a.selectedGroupPath[len(a.selectedGroupPath)-1] && slices.Equal(groupPath(list, g.ID), a.selectedGroupPath) {
				if match != 0 {
					a.selectGroup(0)
					return
				}
				match = g.ID
			}
		}
		a.selectGroup(match)
		return
	}
	if len(current) > 0 {
		a.selectGroup(id)
		return
	}
	a.selectGroup(0)
}

func (a *App) saveLayout() {
	data, _ := json.Marshal(layoutPrefs{
		Shortcuts: a.shortcuts.Peek(), Width: a.Sidebar.Peek(), GroupID: a.GroupFilter.Peek(),
		GroupPath: a.selectedGroupPath, FavoriteTools: a.favoriteTools.Peek(),
		DockerLabelFilter: a.dockerLabelFilter,
	})
	if err := os.WriteFile(filepath.Join(database.DataDir(), "mygo-layout.json"), data, 0600); err != nil {
		toastError(err)
	}
}
func resizeHandle(width *ui.Signal[float32], lo, hi, sign float32, done func()) {
	var start, x float32
	var held bool
	ui.Box().Style(s.Of(s.Width(5), s.Height(s.Fill), s.Margin(0, -2), s.Cursor(s.CursorResizeEW))).Tooltip("拖拽调整宽度").OnPointer(func(e ui.PointerEvent) {
		switch e.Kind {
		case ui.PointerPress:
			held = e.Button == 0
			start = width.Peek()
			x = e.Window.X
		case ui.PointerMove:
			if held {
				width.Set(max(lo, min(hi, start+sign*(e.Window.X-x))))
			}
		case ui.PointerRelease, ui.PointerCancel:
			if held && done != nil {
				done()
			}
			held = false
		}
	})
}
