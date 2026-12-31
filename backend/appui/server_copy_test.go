package appui

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/server"
)

func TestServerCopyConnection(t *testing.T) {
	for _, tc := range []struct {
		protocol, auth string
		port           int
	}{
		{"ssh", "password", 2222}, {"rdp", "password", 3389}, {"ssh", "key", 22},
	} {
		t.Run(tc.protocol+"-"+tc.auth, func(t *testing.T) {
			a := newTestApp(t)
			password := "test\"\\中\n<>"
			if tc.auth == "key" {
				password = ""
			}
			id, err := server.Create("测试机", "example.invalid", tc.port, "tester", password, "test-private-key", tc.auth, tc.protocol, 0)
			if err != nil {
				t.Fatal(err)
			}
			a.Servers.Set([]ServerItem{{ID: id, Name: "测试机", Host: "example.invalid", Port: tc.port, Username: "tester", AuthMethod: tc.auth, Type: tc.protocol}})
			tt := ui.NewTester(a.serverTable, 1080, 510)
			defer tt.Close()
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(label, err, tt.Texts())
				}
				tt.Frame()
			}
			click("更多")
			click("复制连接")
			click("取消")
			if tt.Clipboard() != "" {
				t.Fatal("cancel wrote clipboard")
			}
			click("更多")
			click("复制连接")
			click("确认复制")
			var got map[string]any
			if err := json.Unmarshal([]byte(tt.Clipboard()), &got); err != nil {
				t.Fatal(err, tt.Texts())
			}
			want := map[string]any{"type": tc.protocol, "auth_method": tc.auth, "port": float64(tc.port), "name": "测试机", "host": "example.invalid", "username": "tester", "password": password, "group_id": float64(0)}
			if len(got) != len(want) {
				t.Fatal("unexpected connection fields")
			}
			for k, v := range want {
				if got[k] != v {
					t.Errorf("incorrect %s", k)
				}
			}
		})
	}
}

func TestPasteConnection(t *testing.T) {
	a := newTestApp(t)
	m := newServerFormModel()
	a.GroupFilter.Set(7)
	a.ServerDialog.Set(true)
	tt := ui.NewTester(func() { serverForm(a, m) }, 1150, 750)
	defer tt.Close()
	paste := func(raw string) {
		t.Helper()
		tt.SetClipboard(raw)
		if err := tt.Click("粘贴连接"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
	}
	paste(`{"name":"测试","host":"example.invalid","username":"root","password":"a\"b","type":"ssh","port":2222,"group_id":99}`)
	if m.name.Peek() != "测试" || m.password.Peek() != "a\"b" || m.port.Peek() != "2222" || m.groupID.Peek() != "7" || m.editing.Peek() {
		t.Fatal("incorrect ssh form")
	}
	paste("invalid")
	paste(`{"host":"wrong","port":65536}`)
	if m.host.Peek() != "example.invalid" {
		t.Fatal("invalid input modified form")
	}
	paste(`{"host":"work","type":"rdp"}`)
	if m.port.Peek() != "3389" || m.password.Peek() != "" {
		t.Fatal("invalid RDP defaults")
	}
	paste(`{"host":"key","auth_method":"key","private_key":"dummy"}`)
	if m.privateKey.Peek() != "" || m.port.Peek() != "22" || m.authMethod.Peek() != "key" {
		t.Fatal("invalid SSH key form")
	}
}
