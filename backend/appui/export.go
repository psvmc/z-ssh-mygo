package appui

import (
	"fmt"
	"github.com/egoist/mygo"
	"github.com/xuri/excelize/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"z-ssh-mygo/backend/internal/models"
)

func (a *App) exportServers() {
	rows := a.filteredServers()
	if len(rows) == 0 {
		return
	}
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune("\\/:*?\"<>|", r) {
			return '_'
		}
		return r
	}, a.currentGroupName())
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: "导出 Excel（含明文密码和私钥）", DefaultPath: name + time.Now().Format("_20060102_150405.xlsx"), Filters: []mygo.FileFilter{{Name: "Excel", Extensions: []string{"xlsx"}}}})
	if err != nil {
		toastError(err)
		return
	}
	if path == "" {
		return
	}
	if !strings.EqualFold(filepath.Ext(path), ".xlsx") {
		path += ".xlsx"
	}
	go func() {
		if err := a.writeServers(path, rows); err != nil {
			a.postError(err)
			return
		}
		a.schedule(func() { toast("导出成功：" + path) })
	}()
}
func (a *App) writeServers(path string, rows []ServerItem) error {
	ids := make([]string, len(rows))
	for i, v := range rows {
		ids[i] = strconv.FormatInt(v.ID, 10)
	}
	var data []models.ServerExportItem
	if err := a.Client.Get(withQuery("/api/servers/export", map[string]string{"ids": strings.Join(ids, ",")}), &data); err != nil {
		return err
	}
	lookup := map[int64]models.ServerExportItem{}
	for _, v := range data {
		lookup[v.ID] = v
	}
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "服务器列表"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return err
	}
	for i, w := range []float64{18, 24, 10, 18, 8, 14, 10, 20, 32} {
		col := string(rune('A' + i))
		if err := f.SetColWidth(sheet, col, col, w); err != nil {
			return err
		}
	}
	header := []string{"分组", "名称", "类型", "地址", "端口", "用户名", "认证方式", "密码", "私钥"}
	if err := f.SetSheetRow(sheet, "A1", &header); err != nil {
		return err
	}
	for i, row := range rows {
		v, ok := lookup[row.ID]
		if !ok {
			return fmt.Errorf("服务器列表发生变化，请刷新后重新导出")
		}
		if v.GroupName == "" {
			v.GroupName = "未分组"
		}
		auth := "密码"
		if v.AuthMethod == "key" {
			auth = "密钥"
		}
		typ := map[string]string{"ssh": "Linux", "rdp": "Windows"}[v.Type]
		values := []any{v.GroupName, v.Name, typ, v.Host, v.Port, v.Username, auth, v.Password, v.PrivateKey}
		if err := f.SetSheetRow(sheet, "A"+strconv.Itoa(i+2), &values); err != nil {
			return err
		}
	}
	return saveWorkbook(path, f)
}

func saveWorkbook(path string, f *excelize.File) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".zlink-*.xlsx")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = f.Write(tmp)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (a *App) exportNginx(rows []map[string]string) {
	if len(rows) == 0 {
		toast("当前没有可导出的数据")
		return
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: "导出 Nginx 服务", DefaultPath: "Nginx服务管理" + time.Now().Format("_20060102_150405.xlsx"), Filters: []mygo.FileFilter{{Name: "Excel", Extensions: []string{"xlsx"}}}})
	if err != nil {
		toastError(err)
		return
	}
	if path == "" {
		return
	}
	if !strings.HasSuffix(strings.ToLower(path), ".xlsx") {
		path += ".xlsx"
	}
	go func() {
		f := excelize.NewFile()
		defer f.Close()
		const sheet = "Nginx服务管理"
		if err := f.SetSheetName("Sheet1", sheet); err != nil {
			a.postError(err)
			return
		}
		if err := f.SetColWidth(sheet, "A", "F", 32); err != nil {
			a.postError(err)
			return
		}
		header := []string{"类型", "域名", "监听", "本地路径", "反代地址", "配置文件"}
		if err := f.SetSheetRow(sheet, "A1", &header); err != nil {
			a.postError(err)
			return
		}
		for i, m := range rows {
			values := []string{m["type"], m["server_names"], m["listen"], m["root"], m["proxy_target"], m["config_file"]}
			if err := f.SetSheetRow(sheet, "A"+strconv.Itoa(i+2), &values); err != nil {
				a.postError(err)
				return
			}
		}
		if err := saveWorkbook(path, f); err != nil {
			a.postError(err)
			return
		}
		a.schedule(func() { toast("导出成功：" + path) })
	}()
}
