package appui

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// firewallRule 防火墙规则。
type firewallRule struct {
	Num         int    `json:"num"`
	Chain       string `json:"chain"`
	Target      string `json:"target"`
	Protocol    string `json:"protocol"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Port        string `json:"port"`
	Extra       string `json:"extra"`
}

var firewallTables = []string{"filter", "nat", "mangle"}
var firewallChains = []string{"INPUT", "OUTPUT", "FORWARD"}

func firewallManageDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]firewallRule{}, nil)
	loading := ui.NewSignal(true)
	tableSel := ui.NewSignal("filter")
	chainSel := ui.NewSignal("all")
	keyword := ui.NewSignal("")
	pending := ui.NewSignal[*firewallRule](nil)
	addOpen := ui.NewSignal(false)
	loadError := ui.NewSignal("")
	var request int
	ui.OnCleanup(func() { request++ })
	load := func() {
		table := tableSel.Peek()
		request++
		id := request
		loading.Set(true)
		loadError.Set("")
		go func() {
			var resp struct{ Rules []firewallRule }
			err := app.Client.Post("/api/ssh/iptables-list", map[string]any{"session_id": sessionID, "table": table}, &resp)
			app.schedule(func() {
				if id != request || t.SessionID != sessionID {
					return
				}
				loading.Set(false)
				if err != nil {
					items.Set(nil)
					loadError.Set(err.Error())
					return
				}
				items.Set(resp.Rules)
			})
		}()
	}
	ui.Watch(tableSel.Get, func(_, _ string) { chainSel.Set("all"); load() })
	toolDialogShell(panel, toolByID("firewall").Title, func() {
		firewallToolbar(tableSel, chainSel, keyword, load, func() { addOpen.Set(true) })
		ui.Dynamic(func() {
			if loading.Get() {
				dlgEmpty("正在读取防火墙规则…")
				return
			}
			if err := loadError.Get(); err != "" {
				ui.Column().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12))).Children(func() {
					icon("warning", 24, colWarningText)
					ui.Text(err).Style(s.Of(subtleSt, s.MaxWidth(s.Percent(85))))
					dlgDefaultButton("重试", load)
				})
				return
			}
			firewallList(items.Get(), chainSel.Get(), keyword.Get(), func(v firewallRule) {
				pending.Set(&v)
			})
		})
		ui.Dynamic(func() {
			v := pending.Get()
			if v == nil {
				return
			}
			table := tableSel.Peek()
			ask := ui.NewSignal(true)
			ui.Watch(ask.Get, func(active, _ bool) {
				if !active {
					pending.Set(nil)
				}
			})
			confirmDialog(ask, "删除", fmt.Sprintf("确定删除 %s 表中 %s 链的第 %d 条规则（%s）吗？", table, v.Chain, v.Num, v.Target), "删除", func() {
				go func() {
					err := app.Client.Post("/api/ssh/iptables-delete", map[string]any{
						"session_id": sessionID, "table": table,
						"chain": v.Chain, "rule_num": v.Num,
					}, nil)
					app.postError(err)
					if err == nil {
						app.schedule(func() {
							toast("已删除")
							load()
						})
					}
				}()
			})
		})
		firewallForm(addOpen, tableSel, func(payload map[string]any) {
			payload["session_id"] = sessionID
			go func() {
				err := app.Client.Post("/api/ssh/iptables-add", payload, nil)
				app.schedule(func() {
					if err != nil {
						toastError(err)
						return
					}
					addOpen.Set(false)
					toast("已添加")
					load()
				})
			}()
		})
	}, nil)
}

func firewallToolbar(table, chain, keyword *ui.Signal[string], refresh, add func()) {
	dlgToolbar(func() {
		ui.Text("规则表").Style(labelSt)
		dlgSelect(table, firewallTables, firewallTables, 102)
		ui.Text("链").Style(labelSt)
		dlgSelect(chain, []string{"all", "INPUT", "OUTPUT", "FORWARD"}, []string{"全部链", "INPUT", "OUTPUT", "FORWARD"}, 118)
		dlgSearchInput(keyword, "搜索地址、端口、协议或目标", 0)
		dlgDefaultButton("刷新", refresh)
		dlgPrimaryButton("添加规则", add)
	})
}

func firewallList(list []firewallRule, chain, keyword string, remove func(firewallRule)) {
	q := strings.ToLower(strings.TrimSpace(keyword))
	shown := make([]firewallRule, 0, len(list))
	accept, deny := 0, 0
	for _, it := range list {
		if chain != "all" && it.Chain != chain {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(strings.Join([]string{it.Chain, it.Target, it.Protocol, it.Source, it.Destination, it.Port, it.Extra}, " ")), q) {
			continue
		}
		shown = append(shown, it)
		switch it.Target {
		case "ACCEPT":
			accept++
		case "DROP", "REJECT":
			deny++
		}
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Shrink(0))).Children(func() {
		ui.Text("规则列表").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText)))
		ui.Text(fmt.Sprintf("显示 %d / %d 条", len(shown), len(list))).Style(subtleSt)
		ui.Spacer()
		dlgTag(fmt.Sprintf("允许 %d", accept), buttonColors[btnSuccess].text, colAccentSoft)
		dlgTag(fmt.Sprintf("丢弃或拒绝 %d", deny), colDangerText, colDangerSoft)
		dlgTag(fmt.Sprintf("其他 %d", len(shown)-accept-deny), colTextMuted, colMuted)
	})
	dlgTableWrap(func() {
		if len(list) == 0 {
			dlgEmpty("当前规则表暂无规则")
			return
		}
		if len(shown) == 0 {
			dlgEmpty("没有匹配的规则，请调整筛选条件")
			return
		}
		cols := []ui.TableColumn{
			{Title: "序号", Width: 56, Align: s.Center},
			{Title: "链", Width: 102},
			{Title: "目标", Width: 100, Align: s.Center},
			{Title: "协议", Width: 68, Align: s.Center},
			{Title: "源地址", MinWidth: 116},
			{Title: "目标地址", MinWidth: 116},
			{Title: "端口", Width: 106},
			{Title: "操作", Width: 80, Align: s.Center},
		}
		ui.Table(shown, func(v firewallRule) string { return v.Chain + "|" + strconv.Itoa(v.Num) }, cols, func(v firewallRule, col int) {
			cell := func(value string) {
				if value == "" {
					ui.Text("—").Style(subtleSt)
					return
				}
				ui.Text(value).Style(s.Of(s.FontSize(12), s.TextColor(colText), s.SingleLine(true), s.MinWidth(0))).Tooltip(value)
			}
			switch col {
			case 0:
				ui.Text(strconv.Itoa(v.Num)).Style(subtleSt)
			case 1:
				cell(v.Chain)
			case 2:
				switch v.Target {
				case "ACCEPT":
					dlgTag(v.Target, buttonColors[btnSuccess].text, colAccentSoft)
				case "DROP", "REJECT":
					dlgTag(v.Target, colDangerText, colDangerSoft)
				default:
					cell(v.Target)
				}
			case 3:
				cell(strings.ToUpper(v.Protocol))
			case 4:
				cell(v.Source)
			case 5:
				cell(v.Destination)
			case 6:
				cell(v.Port)
			case 7:
				listButton("删除", btnDanger, func() { remove(v) })
			}
		}).RowHeight(40).Label("防火墙规则")
	})
}

func firewallForm(open *ui.Signal[bool], table *ui.Signal[string], submit func(map[string]any)) {
	newTable := ui.NewSignal("filter")
	ui.Watch(open.Get, func(active, _ bool) {
		if active {
			newTable.Set(table.Peek())
		}
	})
	newChain := ui.NewSignal("INPUT")
	newTarget := ui.NewSignal("ACCEPT")
	newProtocol := ui.NewSignal("tcp")
	newSource := ui.NewSignal("")
	newPort := ui.NewSignal("")
	modalDialog(open, "添加规则", 560, func() {
		pair := func(left, right string, first, second func()) {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(16))).Children(func() {
				field := func(label string, content func()) {
					ui.Column().Style(s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(6))).Children(func() {
						ui.Text(label).Style(labelSt)
						content()
					})
				}
				field(left, first)
				field(right, second)
			})
		}
		pair("规则表", "链", func() { dlgSelect(newTable, firewallTables, firewallTables, 0) }, func() { dlgSelect(newChain, firewallChains, firewallChains, 0) })
		pair("目标", "协议", func() { options := []string{"ACCEPT", "DROP", "REJECT"}; dlgSelect(newTarget, options, options, 0) }, func() { options := []string{"tcp", "udp", "icmp", "all"}; dlgSelect(newProtocol, options, options, 0) })
		pair("源地址", "端口", func() { ui.TextInput(newSource).Placeholder("IP 地址或 CIDR").Style(inputSt) }, func() { ui.TextInput(newPort).Placeholder("如 80 或 8000:9000").Style(inputSt) })
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Radius(7), s.Background(colWarningSoft), s.Align(s.Center))).Children(func() {
			icon("warning", 15, buttonColors[btnWarning].text)
			ui.Text("修改前请核对规则，避免中断当前 SSH 连接。").Style(s.Of(s.FontSize(12), s.TextColor(buttonColors[btnWarning].text)))
		})
	}, func() {
		dlgDefaultButton("取消", func() { open.Set(false) })
		dlgPrimaryButton("添加", func() {
			submit(map[string]any{"table": newTable.Peek(), "chain": newChain.Peek(), "target": newTarget.Peek(), "protocol": newProtocol.Peek(), "source": newSource.Peek(), "port": newPort.Peek()})
		})
	})
}
