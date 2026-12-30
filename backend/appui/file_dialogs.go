package appui

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"z-ssh-mygo/backend/internal/dialog"
)

func pickExecutable() (string, error) { return dialog.PickExecutable() }
func pickDirectory() (string, error)  { return dialog.PickDirectory() }

func uploadPickFile() ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:    "选择要上传的文件",
		Multiple: true,
	})
}

// openFileDialog 在终端标签页内注册一次文件操作对话框集合。
func (t *TerminalTab) openFileDialog(app *App, action string) {
	switch action {
	case "create":
		t.dialogOpen.Set("file-create")
	case "upload":
		t.openUploadDialog(app)
	case "rename":
		t.dialogOpen.Set("file-rename")
	case "delete":
		t.dialogOpen.Set("file-delete")
	case "chmod":
		t.dialogOpen.Set("file-chmod")
	case "symlink":
		t.dialogOpen.Set("file-symlink")
	case "batch":
		t.dialogOpen.Set("file-batch")
	case "batch-delete":
		t.dialogOpen.Set("file-batch-delete")
	}
}

func (t *TerminalTab) renderFileDialog(app *App, open string, panel ui.Element) {
	fileFormDialog(panel, open, app, t, "file-create", "新建",
		[]toolField{{Key: "name", Label: "名称"}, {Key: "type", Label: "类型 (file/dir)", Default: "file"}},
		func(vals map[string]string) (string, any) {
			return withQuery("/api/ssh/create", map[string]string{
				"session_id": t.SessionID, "dir": t.Path.Peek(),
				"name": vals["name"], "type": vals["type"],
			}), nil
		})
	fileFormDialog(panel, open, app, t, "file-rename", "重命名",
		[]toolField{{Key: "name", Label: "新名称"}},
		func(vals map[string]string) (string, any) {
			f, _ := t.selectedFile()
			return withQuery("/api/ssh/rename", map[string]string{
				"session_id": t.SessionID, "path": f.Path, "name": vals["name"],
			}), nil
		})
	fileFormDialog(panel, open, app, t, "file-delete", "删除", nil,
		func(vals map[string]string) (string, any) {
			f, _ := t.selectedFile()
			return withQuery("/api/ssh/delete", map[string]string{
				"session_id": t.SessionID, "path": f.Path,
			}), nil
		})
	fileFormDialog(panel, open, app, t, "file-chmod", "修改权限",
		[]toolField{{Key: "mode", Label: "权限 (如 755)", Default: "755"}},
		func(vals map[string]string) (string, any) {
			f, _ := t.selectedFile()
			return withQuery("/api/ssh/chmod", map[string]string{
				"session_id": t.SessionID, "path": f.Path, "mode": vals["mode"],
			}), nil
		})
	fileFormDialog(panel, open, app, t, "file-symlink", "创建软链接",
		[]toolField{{Key: "name", Label: "链接名称"}, {Key: "target", Label: "目标路径"}},
		func(vals map[string]string) (string, any) {
			return "/api/ssh/symlink", map[string]any{
				"session_id": t.SessionID, "remote_dir": t.Path.Peek(),
				"name": vals["name"], "target": vals["target"],
			}
		})

}

func fileFormDialog(panel ui.Element, open string, app *App, t *TerminalTab, id, title string, fields []toolField,
	build func(vals map[string]string) (string, any)) {

	if open != id {
		return
	}
	panel.Style(toolDialogPanelStyle())
	ui.Row().Style(dialogHeaderSt).Children(func() {
		ui.Text(title).Style(titleSt)
	})
	vals := map[string]*ui.Signal[string]{}
	for _, f := range fields {
		if id == "file-rename" {
			if item, ok := t.selectedFile(); ok {
				f.Default = item.Name
			}
		}
		vals[f.Key] = ui.NewSignal(f.Default)
	}
	ui.Column().Style(s.Of(dialogBodySt, s.Padding(20), s.Gap(12))).Children(func() {
		if item, ok := t.selectedFile(); ok && id != "file-create" {
			ui.Text(item.Path).Style(subtleSt)
		}
		for _, f := range fields {
			if f.Key == "type" {
				dlgSelect(vals[f.Key], []string{"file", "dir"}, []string{"文件", "目录"}, 220)
				continue
			}
			field(f.Label, vals[f.Key], f.Placeholder)
		}
	})
	formFooter(func() {
		actionButton("取消", btnDefault, btnRegular, func() { t.dialogOpen.Set("") })
		actionButton("确定", btnPrimary, btnRegular, func() {
			v := map[string]string{}
			for k, sig := range vals {
				v[k] = sig.Peek()
			}
			path, body := build(v)
			go func() {
				var resp map[string]any
				err := app.Client.Post(path, body, &resp)
				app.postError(err)
				if err == nil {
					if msg := MapString(resp, "message"); msg != "" {
						app.schedule(func() { toast(msg) })
					}
					app.schedule(func() { t.refreshFiles(app); t.dialogOpen.Set("") })
				}
			}()
		})
	})
}

// openUploadDialog 弹出原生文件选择框，并以 multipart/form-data 上传到远程目录。
func (t *TerminalTab) openUploadDialog(app *App) {
	paths, err := uploadPickFile()
	if err != nil {
		toastError(err)
		return
	}
	t.uploadPaths(app, paths)
}
func (t *TerminalTab) uploadPaths(app *App, paths []string) {
	sid, dir := t.SessionID, t.listedDir
	if sid == "" || dir == "" || dir != t.Path.Peek() {
		toast("请先加载远程目录")
		return
	}
	if len(paths) > 0 {
		t.startTask(app, "上传", func() []fileTaskItem {
			return uploadItems(app, sid, dir, paths)
		})
	}
}

// WalkDir 按父目录优先的顺序遍历，不跟随符号链接。目录单独创建以保留空文件夹。
func uploadItems(app *App, sid, dir string, paths []string) []fileTaskItem {
	var items []fileTaskItem
	for _, local := range paths {
		if local == "" {
			continue
		}
		root, absErr := filepath.Abs(local)
		if absErr != nil || filepath.Dir(root) == root {
			items = append(items, fileTaskItem{path: local, run: func() error {
				if absErr != nil {
					return absErr
				}
				return fmt.Errorf("请选择具体的文件或文件夹")
			}})
			continue
		}
		base := filepath.Base(root)
		target := path.Join(dir, base)
		if path.Base(dir) == base {
			target = dir
		}
		err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				items = append(items, fileTaskItem{path: file, run: func() error { return walkErr }})
				return nil
			}
			rel, err := filepath.Rel(root, file)
			if err != nil {
				return err
			}
			remoteDir := dir
			if entry.IsDir() {
				dst := path.Join(target, filepath.ToSlash(rel))
				items = append(items, fileTaskItem{path: file, run: func() error {
					sess, err := app.SSH.GetSession(sid)
					if err != nil {
						return err
					}
					return sess.SFTP.MkdirAll(dst)
				}})
				return nil
			}
			if rel != "." {
				remoteDir = path.Dir(path.Join(target, filepath.ToSlash(rel)))
			}
			items = append(items, fileTaskItem{path: file, run: func() error {
				if !entry.Type().IsRegular() {
					return fmt.Errorf("不支持上传符号链接或特殊文件")
				}
				f, err := os.Open(file)
				if err != nil {
					return err
				}
				defer f.Close()
				return app.SSH.UploadFile(sid, remoteDir, entry.Name(), f, "")
			}})
			return nil
		})
		if err != nil {
			items = append(items, fileTaskItem{path: root, run: func() error { return err }})
		}
	}
	return items
}
