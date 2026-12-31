package appui

import (
	"errors"
	"net/url"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestComposeFolderSelection(t *testing.T) {
	a := newTestApp(t)
	for _, clicks := range []int{0, 1, 2} {
		b := newRemoteBrowser(a, ui.NewSignal("session"), "浏览", true, false)
		b.path.Set("/home/deploy")
		b.input.Set(b.path.Peek())
		b.files.Set([]FileItem{{Name: "services", Path: "/home/deploy/services", IsDir: true}})
		got := ""
		tt := ui.NewTester(func() {
			composeFolderDialog(b, func(dir string) { got = dir })
		}, 1080, 720)
		defer tt.Close()
		tt.Frame()
		for range clicks {
			if err := tt.Click("services"); err != nil {
				t.Log(tt.Find("services"))
				t.Log(tt.Find("进入"))
				t.Fatal(err, tt.Texts())
			}
			tt.Frame()
		}
		want := "/home/deploy"
		if clicks == 1 {
			want += "/services"
			if !tt.HasExactText("已选择：" + want) {
				t.Fatal(tt.Texts())
			}
		}
		if err := tt.Click("选择此文件夹"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
		if got != want {
			t.Fatalf("clicks=%d got %q want %q %v", clicks, got, want, tt.Texts())
		}
	}
}

func TestComposeFolderHomeFallback(t *testing.T) {
	const home = "/home/deploy"
	for _, tc := range []struct {
		name, start, want   string
		fallback, homeFails bool
		requests            []string
	}{
		{"missing", composeDefault, home, true, false, []string{composeDefault, ""}},
		{"existing", "/srv", "/srv", true, false, []string{"/srv"}},
		{"explicit root", "/", "/", true, false, []string{"/"}},
		{"empty", "", home, true, false, []string{""}},
		{"home unavailable", composeDefault, "", true, true, []string{composeDefault, ""}},
		{"manual navigation", composeDefault, "", false, false, []string{composeDefault}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			got, err := readRemoteDir("ssh-1", tc.start, tc.fallback, func(raw string, out any) error {
				u, err := url.Parse(raw)
				if err != nil || u.Path != "/api/ssh/files" || u.Query().Get("session_id") != "ssh-1" {
					t.Fatalf("unexpected request %q", raw)
				}
				dir := u.Query().Get("path")
				calls = append(calls, dir)
				if dir == composeDefault || (dir == "" && tc.homeFails) {
					return errors.New("directory unavailable")
				}
				if dir == "" {
					dir = home
				}
				*out.(*remoteListing) = remoteListing{Path: dir, Files: []FileItem{{IsDir: true}}}
				return nil
			})
			if !slices.Equal(calls, tc.requests) || got.Path != tc.want || (err != nil) != (tc.want == "") || (err == nil && len(got.Files) != 1) {
				t.Fatalf("calls=%q listing=%+v err=%v", calls, got, err)
			}
		})
	}
}
