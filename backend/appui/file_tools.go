package appui

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"z-ssh-mygo/backend/internal/terminal"
)

// modeSwitchRow 复刻 .file-migrate-mode：左侧标签、右侧分段切换、底部边框。
func modeSwitchRow(label string, sel *ui.Signal[int], labels []string, bordered bool) {
	st := s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16), s.Shrink(0))
	if bordered {
		st = s.Of(st, s.Padding(0, 0, 12, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))
	}
	ui.Row().Style(st).Children(func() {
		ui.Text(label).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
		segmentedTabs(sel, labels)
	})
}

// footerHintRow 复刻 .cross-migrate-footer：左侧提示文字 + 右侧按钮组。
func footerHintRow(hint string, buttons func()) {
	ui.Text(hint).Style(s.Of(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(colTextMuted)))
	buttons()
}

// confirmSummary 复刻参考项目确认摘要：数量说明 + 前 8 项名称。
func confirmSummary(prefix string, items []FileItem) string {
	fileCount, dirCount := 0, 0
	for _, f := range items {
		if f.IsDir {
			dirCount++
		} else {
			fileCount++
		}
	}
	out := fmt.Sprintf("%s %d 项？", prefix, len(items))
	switch {
	case fileCount > 0 && dirCount > 0:
		out += fmt.Sprintf("\n包含 %d 个文件、%d 个文件夹。", fileCount, dirCount)
	case dirCount > 0:
		out += fmt.Sprintf("\n包含 %d 个文件夹。", dirCount)
	}
	names := make([]string, 0, 8)
	for i, f := range items {
		if i >= 8 {
			break
		}
		names = append(names, f.Name)
	}
	if len(names) > 0 {
		suffix := ""
		if len(items) > 8 {
			suffix = "…"
		}
		out += "\n" + strings.Join(names, "、") + suffix
	}
	return out
}

// ---------------------------------------------------------------------------
// 本地迁移（复刻 FileMigrateDialog.vue）
// ---------------------------------------------------------------------------

func fileMigrateDialog(app *App, t *TerminalTab, panel ui.Element) {
	sid := ui.NewSignal(t.SessionID)
	mode := ui.NewSignal(0) // 0 复制 / 1 移动
	start := t.listedDir
	if start == "" {
		start = t.Path.Peek()
	}
	source := newRemoteBrowser(app, sid, "源目录", false, false)
	target := newRemoteBrowser(app, sid, "目标目录", true, true)
	target.allowNew = true
	previewOpen := ui.NewSignal(false)

	toolDialogShell(panel, t, "本地迁移", func() {
		modeSwitchRow("迁移方式", mode, []string{"复制", "移动"}, true)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12), s.Align(s.Stretch))).Children(func() {
			source.view()
			target.view()
		})
		openLoad(func() {
			source.load(start)
			target.load(start)
		})
	}, func() {
		footerHintRow("根据所选内容生成 cp/mv 命令并在左侧终端执行；目标目录中同名项会先 rm -rf 再复制或移动。", func() {
			dlgDefaultButton("取消", func() { t.dialogOpen.Set("") })
			dlgDefaultButton("命令预览", func() { previewOpen.Set(true) })
			dlgPrimaryButton("在终端执行", func() {
				build := func() (migrateCommand, error) {
					m := "copy"
					if mode.Peek() == 1 {
						m = "move"
					}
					return buildLocalMigrateCommands(source.checkedItems(), target.path.Peek(), m)
				}
				cmd, err := build()
				if err != nil {
					toast(err.Error())
					return
				}
				verb := "复制"
				if mode.Peek() == 1 {
					verb = "移动"
				}
				msg := fmt.Sprintf("确定在终端执行 %d 条%s命令到「%s」？", len(cmd.Lines), verb, target.path.Peek())
				if len(cmd.Skipped) > 0 {
					msg += fmt.Sprintf("\n另有 %d 项无法生成命令，将不会执行。", len(cmd.Skipped))
				}
				msg += "\n可先点「命令预览」查看完整 shell 命令。"
				confirmDialog(ui.NewSignal(true), "确认"+verb, msg, "在终端执行", func() {
					t.runTerminalCommand(app, cmd.Command, true)
				})
			}).Disabled(func() bool {
				m := "copy"
				if mode.Peek() == 1 {
					m = "move"
				}
				cmd, err := buildLocalMigrateCommands(source.checkedItems(), target.path.Peek(), m)
				return err != nil || len(cmd.Lines) == 0
			})
		})
	})

	// 命令预览子窗（复刻 .file-migrate-command-preview-dialog）
	ui.Dialog(previewOpen, func(p ui.Element) {
		p.Style(s.Of(toolDialogPanelStyle(), s.Width(s.Percent(80)), s.MaxWidth(s.Percent(80)), s.Height(0)))
		ui.Row().Style(dialogHeaderSt).Children(func() { ui.Text("命令预览").Style(titleSt) })
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(10))).Children(func() {
			m := "copy"
			if mode.Peek() == 1 {
				m = "move"
			}
			cmd, err := buildLocalMigrateCommands(source.checkedItems(), target.path.Peek(), m)
			if len(cmd.Skipped) > 0 {
				ui.Text(fmt.Sprintf("%d 项无法纳入命令（执行时将跳过）：", len(cmd.Skipped))).
					Style(s.Of(s.FontSize(12), s.TextColor(colWarningText)))
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
					for _, v := range cmd.Skipped {
						ui.Text("• " + v.Path + "：" + v.Reason).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
					}
				})
			}
			text := cmd.Command
			if text == "" {
				if err != nil {
					text = err.Error()
				} else {
					text = "请选择源项与目标目录以生成命令"
				}
			}
			commandPreviewBox(text)
		})
		ui.Row().Style(dialogFooterSt).Children(func() {
			dlgDefaultButton("复制命令", func() {
				if cmd := previewCommand(mode.Peek(), source, target); cmd != "" {
					ui.Current().WriteClipboard(cmd)
					toast("命令已复制")
				}
			}).Disabled(func() bool { return previewCommand(mode.Peek(), source, target) == "" })
			dlgPrimaryButton("关闭", func() { previewOpen.Set(false) })
		})
	})
}

func previewCommand(modeIdx int, source, target *remoteBrowser) string {
	m := "copy"
	if modeIdx == 1 {
		m = "move"
	}
	cmd, err := buildLocalMigrateCommands(source.checkedItems(), target.path.Peek(), m)
	if err != nil {
		return ""
	}
	return cmd.Command
}

// commandPreviewBox 复刻 .file-migrate-command-preview__body：等宽字体命令块。
func commandPreviewBox(text string) {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.MaxHeight(360), s.Radius(8), s.Padding(10, 12),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
		ui.Text(text).Style(s.Of(monoSt, s.FontSize(12), s.LineHeight(1.5), s.TextColor(colText)))
	})
}

// ---------------------------------------------------------------------------
// 跨服务器迁移（复刻 CrossServerMigrateDialog.vue）
// ---------------------------------------------------------------------------

func crossMigrateDialog(app *App, t *TerminalTab, panel ui.Element) {
	currentSid := ui.NewSignal(t.SessionID)
	otherSid := ui.NewSignal("")
	mode := ui.NewSignal(0) // 0 push / 1 pull
	start := t.listedDir
	if start == "" {
		start = t.Path.Peek()
	}

	// 可选的其他 SSH 服务器
	var ids, names []string
	for _, v := range app.Servers.Peek() {
		if v.ID != t.ServerID && v.Type == "ssh" {
			ids = append(ids, strconv.FormatInt(v.ID, 10))
			names = append(names, v.Name+" ("+v.Host+")")
		}
	}
	otherSel := ui.NewSignal("")
	trustChecking := ui.NewSignal(false)
	trustVerified := ui.NewSignal(-1) // -1 未知 0 不可 1 可用
	syncBusy := ui.NewSignal(false)
	connecting := ui.NewSignal(false)
	var otherEphemeral bool

	currentBrowser := newRemoteBrowser(app, currentSid, "", false, false)
	otherBrowser := newRemoteBrowser(app, otherSid, "", true, true)
	otherBrowser.noSession = "请先选择目标服务器"
	otherBrowser.busy = connecting

	releaseOther := func() {
		if otherEphemeral && otherSid.Peek() != "" {
			sid := otherSid.Peek()
			go func() {
				_ = app.Client.Delete(withQuery("/api/ssh/ephemeral-session", map[string]string{"session_id": sid}), nil)
			}()
		}
		otherEphemeral = false
		otherSid.Set("")
	}
	ui.OnCleanup(releaseOther)

	checkTrust := func(serverID int64) {
		if t.SessionID == "" || serverID <= 0 {
			trustChecking.Set(false)
			trustVerified.Set(-1)
			return
		}
		trustChecking.Set(true)
		trustVerified.Set(-1)
		go func() {
			var resp struct {
				Trusted bool `json:"trusted"`
			}
			err := app.Client.Post(withQuery("/api/ssh/check-cross-trust", map[string]string{"source_session_id": t.SessionID}),
				map[string]int64{"target_server_id": serverID}, &resp)
			app.schedule(func() {
				trustChecking.Set(false)
				if err != nil {
					trustVerified.Set(0)
					return
				}
				if resp.Trusted {
					trustVerified.Set(1)
				} else {
					trustVerified.Set(0)
				}
			})
		}()
	}

	applyOther := func(serverID int64) {
		releaseOther()
		otherBrowser.files.Set(nil)
		otherBrowser.path.Set("")
		otherBrowser.input.Set("")
		trustVerified.Set(-1)
		if serverID <= 0 {
			return
		}
		connecting.Set(true)
		go func() {
			var resp struct {
				Data struct {
					SessionID string `json:"session_id"`
					HomePath  string `json:"home_path"`
					Ephemeral bool   `json:"ephemeral"`
				} `json:"data"`
			}
			err := app.Client.Post("/api/ssh/target-session", map[string]int64{"server_id": serverID}, &resp)
			app.schedule(func() {
				connecting.Set(false)
				if err != nil {
					toastError(err)
					return
				}
				if resp.Data.SessionID == "" {
					toast("未获取到远程会话")
					return
				}
				otherEphemeral = resp.Data.Ephemeral
				otherSid.Set(resp.Data.SessionID)
				home := resp.Data.HomePath
				if home == "" {
					home = "/"
				}
				otherBrowser.load(home)
				checkTrust(serverID)
			})
		}()
	}

	syncKeys := func() {
		serverID, _ := strconv.ParseInt(otherSel.Peek(), 10, 64)
		if serverID <= 0 {
			toast("请先选择远程服务器")
			return
		}
		if syncBusy.Peek() {
			return
		}
		syncBusy.Set(true)
		go func() {
			var resp struct {
				Message   string `json:"message"`
				Already   bool   `json:"already"`
				Generated bool   `json:"generated"`
			}
			err := app.Client.Post(withQuery("/api/ssh/install-cross-trust", map[string]string{"source_session_id": t.SessionID}),
				map[string]int64{"target_server_id": serverID}, &resp)
			app.schedule(func() {
				syncBusy.Set(false)
				if err != nil {
					toastError(err)
					return
				}
				toast(resp.Message)
				checkTrust(serverID)
			})
		}()
	}

	ui.Watch(otherSel.Get, func(v, prev string) {
		if v == prev {
			return
		}
		id, _ := strconv.ParseInt(v, 10, 64)
		applyOther(id)
	})
	ui.Watch(mode.Get, func(v, prev int) {
		if v == prev {
			return
		}
		currentBrowser.checked.Set(map[string]bool{})
		otherBrowser.checked.Set(map[string]bool{})
	})

	// 面板标题随 PUSH/PULL 互换
	currentTitle := func() string {
		if mode.Get() == 0 {
			return "源目录（当前服务器）"
		}
		return "目标目录（当前服务器）"
	}
	otherTitle := func() string {
		if mode.Get() == 0 {
			return "目标（服务器与目录）"
		}
		return "源（其他服务器）"
	}

	currentServerInfo := func() string {
		for _, v := range app.Servers.Peek() {
			if v.ID == t.ServerID {
				if v.Name != "" && v.Host != "" {
					return v.Name + " (" + v.Host + ")"
				}
				return v.Name + v.Host
			}
		}
		return t.ServerName
	}

	currentPanel := func() {
		currentBrowser.pickDir = mode.Peek() == 1
		currentBrowser.accent = mode.Peek() == 1
		currentBrowser.title = currentTitle()
		currentBrowser.view()
	}
	otherPanel := func() {
		otherBrowser.pickDir = mode.Peek() == 0
		otherBrowser.accent = mode.Peek() == 0
		otherBrowser.title = otherTitle()
		otherBrowser.view()
	}

	// 服务器信息行（复刻 CrossMigrateCurrentServerRow）
	currentServerRow := func(label string) {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.MinHeight(48), s.Padding(8, 12), s.Gap(10), s.Align(s.Center),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
			ui.Text(label).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colTextMuted), s.Shrink(0)))
			ui.Text(currentServerInfo()).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.Grow(1), s.MinWidth(0), s.SingleLine(true)))
		})
	}

	// 目标/源服务器选择行（复刻 CrossMigrateRemoteServerRow）
	otherServerRow := func(label string) {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.MinHeight(48), s.Padding(8, 12), s.Gap(10), s.Align(s.Center),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
			ui.Text(label).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colTextMuted), s.Shrink(0)))
			dlgSelect(otherSel, ids, names, 0).Style(s.Grow(1), s.MinWidth(0))
			ui.Show(trustChecking.Get, func() {
				ui.Text("检测免密…").Style(s.Of(s.FontSize(12), s.TextColor(colAccentHover), s.Shrink(0)))
			}, func() {
				ui.Show(func() bool { return otherSel.Get() != "" && trustVerified.Get() == 1 }, func() {
					dlgTag("免密可用", colAccentHover, colAccentSoft)
				}, func() {
					ui.Show(func() bool { return otherSel.Get() != "" && trustVerified.Get() == 0 }, func() {
						coloredToolButton("同步密钥", colWarningText, colWarningSoft, colBorder, syncKeys).
							Disabled(syncBusy.Get)
					})
				})
			})
		})
	}

	toolDialogShell(panel, t, "跨服务器迁移", func() {
		modeSwitchRow("迁移方式", mode, []string{"PUSH（当前 → 其他）", "PULL（其他 → 当前）"}, true)
		ui.Dynamic(func() {
			push := mode.Get() == 0
			currentBrowser.extra = func() {
				if push {
					currentServerRow("源服务器")
				} else {
					currentServerRow("目标服务器")
				}
			}
			otherBrowser.extra = func() {
				if push {
					otherServerRow("目标服务器")
				} else {
					otherServerRow("源服务器")
				}
			}
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12), s.Align(s.Stretch))).Children(func() {
				if push {
					currentPanel()
					otherPanel()
				} else {
					otherPanel()
					currentPanel()
				}
			})
		})
		openLoad(func() { currentBrowser.load(start) })
	}, func() {
		footerHintRow("选择服务器后将自动检测免密；未配置时可点「同步密钥」后台自动写入。迁移在当前服务器终端执行 scp 传输。", func() {
			dlgDefaultButton("取消", func() { t.dialogOpen.Set("") })
			dlgPrimaryButton("在终端执行", func() {
				serverID, _ := strconv.ParseInt(otherSel.Peek(), 10, 64)
				if serverID <= 0 {
					toast("请选择有效的服务器")
					return
				}
				other := app.selectedServer(serverID)
				push := mode.Peek() == 0
				var (
					paths []string
					dest  string
					items []FileItem
				)
				if push {
					paths, dest, items = currentBrowser.checkedPaths(), otherBrowser.path.Peek(), currentBrowser.checkedItems()
				} else {
					paths, dest, items = otherBrowser.checkedPaths(), currentBrowser.path.Peek(), otherBrowser.checkedItems()
				}
				if len(paths) == 0 || dest == "" {
					toast("请选择文件与目标目录")
					return
				}
				var (
					command string
					err     error
				)
				if push {
					command, err = buildCrossServerScpCommand(other, paths, dest)
				} else {
					command, err = buildCrossServerScpPullCommand(other, paths, dest)
				}
				if err != nil {
					toast(err.Error())
					return
				}
				label := other.Name
				if label == "" {
					label = other.Host
				}
				text := fmt.Sprintf("复制已选 %d 项到「%s」的「%s」。", len(items), label, dest)
				title := "确认复制"
				if !push {
					text = fmt.Sprintf("从「%s」拉取已选 %d 项到当前服务器的「%s」。", label, len(items), dest)
					title = "确认拉取"
				}
				confirmDialog(ui.NewSignal(true), title, text+"\n\n"+command, "在终端执行", func() {
					go func() {
						var resp struct {
							Message string `json:"message"`
						}
						if err := app.Client.Post(withQuery("/api/ssh/install-cross-trust", map[string]string{"source_session_id": t.SessionID}),
							map[string]int64{"target_server_id": serverID}, &resp); err != nil {
							app.schedule(func() { toast("自动配置免密失败，仍将尝试执行 scp（可能需要输入密码）") })
						}
						app.schedule(func() { t.runTerminalCommand(app, command, false) })
					}()
				})
			}).Disabled(func() bool {
				if otherSel.Get() == "" {
					return true
				}
				if mode.Get() == 0 {
					return len(currentBrowser.checked.Get()) == 0 || otherBrowser.path.Get() == ""
				}
				return len(otherBrowser.checked.Get()) == 0 || currentBrowser.path.Get() == ""
			})
		})
	})
}

// ---------------------------------------------------------------------------
// 批量替换（复刻 BatchReplaceDialog.vue）
// ---------------------------------------------------------------------------

type replaceRule struct {
	id           int
	search, repl *ui.Signal[string]
}

func batchReplaceDialog(app *App, t *TerminalTab, panel ui.Element) {
	sid := ui.NewSignal(t.SessionID)
	mode := ui.NewSignal(0) // 0 文件名替换 / 1 文件内容替换
	start := t.listedDir
	if start == "" {
		start = t.Path.Peek()
	}
	ruleSeq := 0
	newRule := func() *replaceRule {
		ruleSeq++
		return &replaceRule{id: ruleSeq, search: ui.NewSignal(""), repl: ui.NewSignal("")}
	}
	rules := ui.NewSignalFunc([]*replaceRule{newRule()}, nil)
	selected := ui.NewSignalFunc([]FileItem{}, nil)
	previewItems := ui.NewSignalFunc([]terminal.ReplacePreviewItem{}, nil)
	previewOpen := ui.NewSignal(false)
	previewLoading := ui.NewSignal(false)

	browse := newRemoteBrowser(app, sid, "浏览目录", false, false)
	browse.pickFile = func(f FileItem) {
		next := append([]FileItem{}, selected.Peek()...)
		selected.Set(append(next, f))
	}
	browse.isPicked = func(p string) bool {
		for _, v := range selected.Peek() {
			if v.Path == p {
				return true
			}
		}
		return false
	}
	browse.extra = nil

	validRules := func() []terminal.ReplacePair {
		var out []terminal.ReplacePair
		for _, r := range rules.Peek() {
			if v := strings.TrimSpace(r.search.Peek()); v != "" {
				out = append(out, terminal.ReplacePair{Search: v, Replace: r.repl.Peek()})
			}
		}
		return out
	}
	modeName := func() string {
		if mode.Peek() == 1 {
			return "content"
		}
		return "filename"
	}
	selectedPaths := func() []string {
		out := make([]string, 0, len(selected.Peek()))
		for _, v := range selected.Peek() {
			out = append(out, v.Path)
		}
		return out
	}
	requestBody := func() map[string]any {
		return map[string]any{"paths": selectedPaths(), "mode": modeName(), "replacements": validRules()}
	}
	openFile := func(f FileItem) {
		go func() {
			var resp struct {
				Message string `json:"message"`
			}
			err := app.Client.Post(withQuery("/api/ssh/edit", map[string]string{"session_id": sid.Peek(), "path": f.Path}), nil, &resp)
			app.schedule(func() {
				if err != nil {
					toastError(err)
					return
				}
				msg := resp.Message
				if msg == "" {
					msg = "已在本地打开"
				}
				toast(msg)
			})
		}()
	}

	doPreview := func() {
		if previewLoading.Peek() {
			return
		}
		previewLoading.Set(true)
		body := requestBody()
		go func() {
			var resp struct {
				Items []terminal.ReplacePreviewItem `json:"items"`
			}
			err := app.Client.Post(withQuery("/api/ssh/replace-preview", map[string]string{"session_id": sid.Peek()}), body, &resp)
			app.schedule(func() {
				previewLoading.Set(false)
				if err != nil {
					toastError(err)
					return
				}
				changed := 0
				for _, v := range resp.Items {
					if v.Changed {
						changed++
					}
				}
				if changed == 0 {
					toast("所选文件均无匹配内容，无需替换")
				}
				previewItems.Set(resp.Items)
				previewOpen.Set(true)
			})
		}()
	}

	doReplace := func() {
		pairs := validRules()
		if len(pairs) == 0 {
			toast("请至少添加一组有效的替换规则")
			return
		}
		paths := selectedPaths()
		label := "文件名"
		if mode.Peek() == 1 {
			label = "文件内容"
		}
		summary := fmt.Sprintf("确定对已选的 %d 项执行%s替换？", len(paths), label)
		for i, r := range pairs {
			summary += fmt.Sprintf("\n%d. 「%s」→「%s」", i+1, r.Search, r.Replace)
		}
		names := make([]string, 0, 8)
		for i, v := range selected.Peek() {
			if i >= 8 {
				break
			}
			names = append(names, v.Name)
		}
		if len(names) > 0 {
			suffix := ""
			if len(paths) > 8 {
				suffix = "…"
			}
			summary += "\n" + strings.Join(names, "、") + suffix
		}
		confirmDialog(ui.NewSignal(true), "确认批量替换", summary, "替换", func() {
			go func() {
				var resp struct {
					Message string   `json:"message"`
					Done    int      `json:"done"`
					Failed  int      `json:"failed"`
					Errors  []string `json:"errors"`
				}
				err := app.Client.Post(withQuery("/api/ssh/replace-batch", map[string]string{
					"session_id": sid.Peek(), "dir": t.Path.Peek(),
				}), requestBody(), &resp)
				app.schedule(func() {
					t.refreshFiles(app)
					if err != nil {
						toastError(err)
						return
					}
					msg := resp.Message
					if resp.Failed > 0 {
						detail := strings.Join(resp.Errors[:min(3, len(resp.Errors))], "\n")
						toast(msg + "，失败 " + strconv.Itoa(resp.Failed) + " 项\n" + detail)
						return
					}
					if resp.Done > 0 {
						toast(msg)
						t.dialogOpen.Set("")
						return
					}
					toast(msg)
				})
			}()
		})
	}

	toolDialogShell(panel, t, "批量替换", func() {
		modeSwitchRow("替换方式", mode, []string{"文件名替换", "文件内容替换"}, false)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12), s.Align(s.Stretch))).Children(func() {
			browse.view()
			selectedPanel(t, selected, openFile)
			rulesPanel(rules, newRule)
		})
		openLoad(func() { browse.load(start) })
	}, func() {
		dlgDefaultButton("取消", func() { t.dialogOpen.Set("") })
		canSubmit := func() bool { return len(selected.Get()) > 0 && len(validRulesGet(rules)) > 0 }
		dlgDefaultButton("预览", doPreview).Disabled(func() bool { return !canSubmit() || previewLoading.Get() })
		dlgPrimaryButton("开始替换", doReplace).Disabled(func() bool { return !canSubmit() })
	})

	registerReplacePreviewDialog(app, previewOpen, previewItems, mode, rules)
}

func validRulesGet(rules *ui.Signal[[]*replaceRule]) []terminal.ReplacePair {
	var out []terminal.ReplacePair
	for _, r := range rules.Peek() {
		if v := strings.TrimSpace(r.search.Peek()); v != "" {
			out = append(out, terminal.ReplacePair{Search: v, Replace: r.repl.Peek()})
		}
	}
	return out
}

// selectedPanel 复刻已选文件面板：计数、双击打开、单项移除与清空。
func selectedPanel(t *TerminalTab, selected *ui.Signal[[]FileItem], openFile func(FileItem)) {
	ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Radius(10), s.Overflow(s.Clip),
		s.Background(colSidebar), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12, 8, 12), s.Gap(4), s.Shrink(0))).Children(func() {
			ui.Text("已选文件").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
			ui.Text(func() string { return fmt.Sprintf("共 %d 项", len(selected.Get())) }).
				Style(s.Of(s.FontSize(12), s.TextColor(colAccentHover), s.FontWeight(s.Medium)))
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
			ui.Text("双击文件可在本地打开查看").Style(subtleSt)
			toolLink("清空", colDangerText, func() { selected.Set(nil) }).
				Disabled(func() bool { return len(selected.Get()) == 0 })
		})
		ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(8))).Children(func() {
			ui.Show(func() bool { return len(selected.Get()) == 0 }, func() {
				browseEmpty(func() string { return "尚未选择文件" })
			}, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
					ui.For(ui.NewMemoFunc(func() []FileItem { return selected.Get() }, nil),
						func(f FileItem) string { return f.Path }, func(f FileItem) {
							ui.Row().Style(s.Of(s.Width(s.Fill), s.MinHeight(36), s.Padding(6, 8), s.Gap(8), s.Align(s.Center),
								s.Radius(6), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
								s.Cursor(s.CursorPointer))).Tooltip("双击在本地打开查看").
								OnPointer(func(e ui.PointerEvent) {
									if e.Kind == ui.PointerPress && e.Button == 0 && e.Clicks == 2 {
										openFile(f)
									}
								}).Children(func() {
								icon("document", 15, colTextMuted)
								ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
									ui.Text(f.Name).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.SingleLine(true), s.Width(s.Fill)))
									ui.Text(f.Path).Style(s.Of(monoSt, s.FontSize(10), s.TextColor(colTextMuted), s.SingleLine(true), s.Width(s.Fill)))
								})
								toolLink("移除", colDangerText, func() {
									next := make([]FileItem, 0, len(selected.Peek()))
									for _, v := range selected.Peek() {
										if v.Path != f.Path {
											next = append(next, v)
										}
									}
									selected.Set(next)
								})
							})
						})
				})
			})
		})
	})
}

// rulesPanel 复刻替换规则面板：多条规则 + 添加 / 删除。
func rulesPanel(rules *ui.Signal[[]*replaceRule], newRule func() *replaceRule) {
	ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Radius(10), s.Overflow(s.Clip),
		s.Background(colSidebar), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
			ui.Text("替换规则").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
			dlgDefaultButton("＋ 添加", func() {
				rules.Set(append(append([]*replaceRule{}, rules.Peek()...), newRule()))
			})
		})
		ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(8))).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				ui.Dynamic(func() {
					list := rules.Get()
					for _, r := range list {
						r := r
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 8, 10, 8), s.Gap(10), s.Radius(8),
							s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
							ui.Show(func() bool { return len(rules.Get()) > 1 }, func() {
								ui.Box().Style(s.Of(s.Position(s.Absolute), s.Top(6), s.Right(6), s.Width(20), s.Height(20),
									s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
									s.Background(s.Transparent))).Tooltip("删除规则").OnClick(func() {
									next := make([]*replaceRule, 0, len(list))
									for _, v := range rules.Peek() {
										if v.id != r.id {
											next = append(next, v)
										}
									}
									rules.Set(next)
								}).Children(func() { icon("close", 12, colTextMuted) })
							})
							ruleField("源字符串", r.search, "输入要查找的字符串")
							ruleField("替换为", r.repl, "输入替换后的字符串（可为空）")
						})
					}
				})
			})
		})
	})
}

func ruleField(label string, value *ui.Signal[string], placeholder string) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.MinWidth(0), s.Padding(0, 22, 0, 0))).Children(func() {
		ui.Text(label).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colTextMuted)))
		ui.TextInput(value).Placeholder(placeholder).Style(s.Of(s.Width(s.Fill), s.MinWidth(0), s.Height(32),
			s.Padding(0, 10), s.Radius(7), s.FontSize(13), s.Background(colSurface),
			s.BorderWidth(1), s.BorderColor(colBorder)))
	})
}

// ---------------------------------------------------------------------------
// 替换预览（复刻 BatchReplacePreviewDialog.vue）
// ---------------------------------------------------------------------------

// registerReplacePreviewDialog 注册替换预览子窗。
func registerReplacePreviewDialog(app *App, open *ui.Signal[bool], items *ui.Signal[[]terminal.ReplacePreviewItem],
	mode *ui.Signal[int], rules *ui.Signal[[]*replaceRule]) {
	active := ui.NewSignal("")
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(toolDialogPanelStyle())
		ui.Row().Style(dialogHeaderSt).Children(func() { ui.Text("替换预览").Style(titleSt) })
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16, 20), s.Gap(12))).Children(func() {
			list := items.Get()
			if len(list) == 0 {
				dlgEmpty("暂无预览数据")
				return
			}
			changed := 0
			for _, v := range list {
				if v.Changed {
					changed++
				}
			}
			ui.Text(fmt.Sprintf("共 %d 项，其中 %d 项将发生变更 · 替换规则 %d 组",
				len(list), changed, len(validRulesGet(rules)))).Style(subtleSt)
			pairs := validRulesGet(rules)
			if mode.Get() == 1 {
				contentPreviewLayout(list, pairs, active)
			} else {
				filenamePreviewList(list, pairs)
			}
		})
		ui.Row().Style(dialogFooterSt).Children(func() {
			dlgPrimaryButton("关闭", func() { open.Set(false) })
		})
		// 默认选中第一个「将变更」项
		list := items.Peek()
		if active.Peek() == "" && len(list) > 0 {
			pick := list[0].Path
			for _, v := range list {
				if v.Changed && v.Error == "" {
					pick = v.Path
					break
				} else if v.Error == "" && pick == list[0].Path {
					pick = v.Path
				}
			}
			active.Set(pick)
		}
	})
}

// filenamePreviewList 文件名模式：逐项卡片，before → after 高亮。
func filenamePreviewList(list []terminal.ReplacePreviewItem, pairs []terminal.ReplacePair) {
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
			for _, item := range list {
				item := item
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Radius(8),
					s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
						ui.Text(item.Name).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText),
							s.Grow(1), s.MinWidth(0), s.SingleLine(true))).Tooltip(item.Name)
						previewStateTag(item)
					})
					if item.Changed {
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
							ui.Text(item.Before).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted),
								s.Strikethrough(true), s.SingleLine(true)))
							ui.Text("→").Style(s.Of(s.FontSize(13), s.TextColor(colPurpleText)))
							ui.RichText(func() {
								for _, seg := range highlightSegments(item.Before, item.After, pairs) {
									ui.Text(seg.Text).Style(seg.Style)
								}
							}).Style(s.Of(s.FontSize(13), s.Grow(1), s.MinWidth(0), s.SingleLine(true)))
						})
					}
				})
			}
		})
	})
}

// contentPreviewLayout 内容模式：左侧文件列表 + 右侧高亮内容。
func contentPreviewLayout(list []terminal.ReplacePreviewItem, pairs []terminal.ReplacePair, active *ui.Signal[string]) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12))).Children(func() {
		ui.ScrollView().Style(s.Of(s.Width(280), s.MinWidth(200), s.Shrink(0), s.Height(s.Fill), s.Radius(8),
			s.Padding(6), s.Background(colSidebar), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(2))).Children(func() {
				for _, item := range list {
					item := item
					on := func() bool { return active.Get() == item.Path }
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 10), s.Gap(6), s.Radius(6),
						s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
							if on() {
								return s.Background(colPurpleSoft)
							}
							return s.Background(s.Transparent)
						}))).OnClick(func() { active.Set(item.Path) }).Children(func() {
						ui.Text(item.Name).Style(s.Of(s.FontSize(12), s.Width(s.Fill), s.Dynamic(func() s.Attr {
							if on() {
								return s.Of(s.TextColor(colPurpleText), s.FontWeight(s.Medium))
							}
							return s.TextColor(colText)
						})))
						previewStateTag(item)
					})
				}
			})
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Radius(8), s.Padding(12), s.Gap(10),
			s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder), s.Overflow(s.Clip))).Children(func() {
			var cur *terminal.ReplacePreviewItem
			for i := range list {
				if list[i].Path == active.Get() {
					cur = &list[i]
				}
			}
			if cur == nil {
				dlgEmpty("请选择左侧文件")
				return
			}
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(0, 0, 10, 0),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
				ui.Text(cur.Name).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText),
					s.Grow(1), s.MinWidth(0), s.SingleLine(true))).Tooltip(cur.Name)
				previewStateTag(*cur)
			})
			if cur.Error != "" {
				dlgEmpty("无法预览此文件")
				return
			}
			after := cur.After
			if after == "" {
				after = cur.Before
			}
			ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Radius(6), s.Padding(10, 12),
				s.Background(colSidebar), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
				ui.RichText(func() {
					segs := highlightSegments(cur.Before, after, pairs)
					if !cur.Changed {
						segs = []highlightSeg{{Text: after, Style: s.Of(monoSt, s.FontSize(12), s.TextColor(colText))}}
					}
					for _, seg := range segs {
						ui.Text(seg.Text).Style(s.Of(monoSt, s.FontSize(12), seg.Style))
					}
				}).Style(s.Of(s.Width(s.Fill), s.LineHeight(1.5), s.TextColor(colText)))
			})
			if cur.Truncated {
				ui.Text("内容较长，仅显示前 8000 个字符").Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.Shrink(0)))
			}
		})
	})
}

// previewStateTag 复刻预览状态标签：错误 / 无变更 / 将变更。
func previewStateTag(item terminal.ReplacePreviewItem) {
	switch {
	case item.Error != "":
		dlgTag("错误", colDangerText, colDangerSoft)
	case !item.Changed:
		dlgTag("无变更", colTextMuted, colMuted)
	default:
		dlgTag("将变更", colAccentHover, colAccentSoft)
	}
}

// highlightSeg 一段带样式的文本。
type highlightSeg struct {
	Text  string
	Style s.Attr
}

var (
	hlInsertStyle = s.Of(s.Background(s.RGBA(250, 204, 21, 0.5)), s.TextColor(colText), s.Radius(2))
	hlRemoveStyle = s.Of(s.Background(s.RGBA(248, 113, 113, 0.22)), s.TextColor(s.Hex("#b91c1c")),
		s.Radius(2), s.Strikethrough(true))
	hlPlainStyle = s.Of(s.TextColor(colText))
)

// highlightSegments 复刻 buildMultiHighlightedAfterHtml / buildMarkedParts：
// 对 before 应用多组规则，标记「插入」（黄色）与「删除」（红色删除线）片段。
func highlightSegments(before, after string, pairs []terminal.ReplacePair) []highlightSeg {
	type part struct {
		kind int // 0 文本 1 插入 2 删除
		text string
	}
	rules := make([]terminal.ReplacePair, 0, len(pairs))
	for _, p := range pairs {
		if strings.TrimSpace(p.Search) != "" {
			rules = append(rules, p)
		}
	}
	if len(rules) == 0 {
		return []highlightSeg{{Text: after, Style: hlPlainStyle}}
	}
	parts := []part{{0, before}}
	for _, r := range rules {
		needle, insert := r.Search, r.Replace
		var next []part
		for _, p := range parts {
			if p.kind != 0 {
				next = append(next, p)
				continue
			}
			remain, from := p.text, 0
			for from <= len(remain) {
				at := strings.Index(remain[from:], needle)
				if at < 0 {
					if from < len(remain) {
						next = append(next, part{0, remain[from:]})
					}
					break
				}
				at += from
				if at > from {
					next = append(next, part{0, remain[from:at]})
				}
				if insert != "" {
					next = append(next, part{1, insert})
				} else {
					next = append(next, part{2, needle})
				}
				from = at + len(needle)
			}
		}
		parts = next
	}
	out := make([]highlightSeg, 0, len(parts))
	for _, p := range parts {
		switch p.kind {
		case 1:
			out = append(out, highlightSeg{p.text, hlInsertStyle})
		case 2:
			out = append(out, highlightSeg{p.text, hlRemoveStyle})
		default:
			out = append(out, highlightSeg{p.text, hlPlainStyle})
		}
	}
	return out
}
