package update

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"z-ssh-mygo/backend/internal/database"
	"z-ssh-mygo/backend/internal/models"
	"z-ssh-mygo/backend/internal/settings"
)

func TestClassifyRelease(t *testing.T) {
	for _, tc := range []struct {
		latest, skip       string
		available, skipped bool
	}{
		{"1.16.8", "", false, false}, {"v1.16.8+build", "", false, false}, {"1.16.7", "", false, false}, {"1.16.8-rc.1", "", false, false}, {"1.16.10", "", true, false}, {"1.16.10", "v1.16.10", false, true}, {"1.16.11", "1.16.10", true, false},
	} {
		r := models.UpdateCheckResult{CurrentVersion: "v1.16.8", LatestVersion: tc.latest}
		if err := classifyRelease(&r, tc.skip); err != nil || r.Available != tc.available || r.Skipped != tc.skipped {
			t.Errorf("%+v: %+v, %v", tc, r, err)
		}
	}
	if classifyRelease(&models.UpdateCheckResult{CurrentVersion: "1.16.8", LatestVersion: "invalid"}, "") == nil {
		t.Fatal("invalid version accepted")
	}
}

func TestSelectAsset(t *testing.T) {
	assets := []releaseAsset{
		{Name: "ZLink-v1.17.0-windows-amd64-setup.exe", BrowserDownloadURL: "https://example.com/setup.exe", Size: 10},
		{Name: "ZLink-v1.17.0-windows-amd64.exe", BrowserDownloadURL: "https://example.com/portable.exe", Size: 20},
		{Name: "ZLink-v1.17.0-linux-amd64.tar.gz", BrowserDownloadURL: "https://example.com/linux.tar.gz", Size: 30},
		{Name: "ZLink-v1.17.0-macos-universal.dmg", BrowserDownloadURL: "https://example.com/macos.dmg", Size: 40},
		{Name: "SHA256SUMS.txt", Size: 50},
	}
	cases := []struct {
		goos, goarch, want string
	}{
		{"windows", "amd64", "ZLink-v1.17.0-windows-amd64-setup.exe"},
		{"windows", "arm64", ""},
		{"linux", "amd64", "ZLink-v1.17.0-linux-amd64.tar.gz"},
		{"linux", "arm64", ""},
		{"darwin", "universal", "ZLink-v1.17.0-macos-universal.dmg"},
		{"darwin", "arm64", "ZLink-v1.17.0-macos-universal.dmg"},
		{"plan9", "amd64", ""},
	}
	for _, tc := range cases {
		got := selectAsset(assets, tc.goos, tc.goarch)
		name := ""
		if got != nil {
			name = got.Name
		}
		if name != tc.want {
			t.Errorf("selectAsset(%s,%s)=%q want %q", tc.goos, tc.goarch, name, tc.want)
		}
	}
	// 无 setup 时回退到便携版 exe。
	portable := selectAsset(assets[1:], "windows", "amd64")
	if portable == nil || portable.Name != "ZLink-v1.17.0-windows-amd64.exe" {
		t.Fatalf("portable fallback failed: %+v", portable)
	}
}

func TestHasNoteText(t *testing.T) {
	cases := []struct {
		body string
		want bool
	}{
		{"", false},
		{"  \n\n ", false},
		{"**Full Changelog**: https://github.com/psvmc/z-ssh-mygo/compare/v1.16.9...v1.16.10", false},
		{"## 本次更新\n- 修复问题", true},
		{"**Full Changelog**: https://x/compare/a...b\n- 修复问题", true},
	}
	for _, tc := range cases {
		if got := hasNoteText(tc.body); got != tc.want {
			t.Errorf("hasNoteText(%q)=%v want %v", tc.body, got, tc.want)
		}
	}
}

func TestReleaseNotesFallsBackToCompare(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/repos/"+GitHubRepository+"/compare/v1.16.9...v1.16.10") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"commits": []map[string]any{
				{"commit": map[string]string{"message": "发布 ZLink 1.16.10：优化界面"}},
				{"commit": map[string]string{"message": "修复文件列表排序\n\n详细说明"}},
				{"commit": map[string]string{"message": "发布 ZLink 1.16.10：优化界面"}},
			},
		})
	}))
	defer srv.Close()
	oldEndpoint := apiEndpoint
	apiEndpoint = srv.URL
	defer func() { apiEndpoint = oldEndpoint }()

	rel := releaseInfo{
		TagName: "v1.16.10",
		Body:    "**Full Changelog**: https://github.com/psvmc/z-ssh-mygo/compare/v1.16.9...v1.16.10",
	}
	got := releaseNotes(rel, "1.16.9", "1.16.10")
	if !strings.Contains(got, "- 发布 ZLink 1.16.10：优化界面") || !strings.Contains(got, "- 修复文件列表排序") {
		t.Fatalf("compare notes missing: %q", got)
	}
	if strings.Count(got, "发布 ZLink 1.16.10：优化界面") != 1 {
		t.Fatalf("duplicate commit not removed: %q", got)
	}
	// 已有正文时直接使用，不查询 Compare。
	rel.Body = "## 本次更新\n- 新功能"
	if got := releaseNotes(rel, "1.16.9", "1.16.10"); got != "## 本次更新\n- 新功能" {
		t.Fatalf("body notes changed: %q", got)
	}
}

func TestCheckForUpdateWithMockServer(t *testing.T) {
	t.Setenv("ZLINK_DATA_DIR", t.TempDir())
	if err := database.Init(); err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := settings.Init(); err != nil {
		t.Fatal(err)
	}
	var compareCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/"+GitHubRepository+"/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":   "v1.17.0",
				"name":       "ZLink v1.17.0",
				"body":       "**Full Changelog**: https://x/compare/v1.16.10...v1.17.0",
				"html_url":   "https://github.com/psvmc/z-ssh-mygo/releases/tag/v1.17.0",
				"assets":     []map[string]any{{"name": "ZLink-v1.17.0-windows-amd64-setup.exe", "browser_download_url": "https://example.com/setup.exe", "size": 123}},
				"draft":      false,
				"prerelease": false,
			})
		case strings.Contains(r.URL.Path, "/compare/"):
			compareCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"commits": []map[string]any{{"commit": map[string]string{"message": "新增自动更新下载"}}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	oldEndpoint := apiEndpoint
	apiEndpoint = srv.URL
	defer func() { apiEndpoint = oldEndpoint }()

	res, err := CheckForUpdate("1.16.10")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Available || res.LatestVersion != "1.17.0" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if compareCalls != 1 {
		t.Fatalf("compare calls = %d", compareCalls)
	}
	if !strings.Contains(res.Notes, "新增自动更新下载") {
		t.Fatalf("notes = %q", res.Notes)
	}
	got := selectAsset([]releaseAsset{{Name: "ZLink-v1.17.0-windows-amd64-setup.exe"}}, "windows", "amd64")
	if got == nil {
		t.Fatal("asset not selected")
	}
	// 已是最新版时不标记可用。
	res, err = CheckForUpdate("1.17.0")
	if err != nil {
		t.Fatal(err)
	}
	if res.Available {
		t.Fatalf("same version should not be available: %+v", res)
	}
}

func TestPlanInstallWindowsTarget(t *testing.T) {
	plan, err := planInstall("C:\\Temp\\setup.exe")
	if err != nil {
		t.Fatal(err)
	}
	if plan.artifact != "C:\\Temp\\setup.exe" || plan.installDir == "" || plan.exe == "" {
		t.Fatalf("unexpected plan: %+v", plan)
	}
}

func TestUpdateProgressStages(t *testing.T) {
	defer clearProgress()
	setProgress("downloading", 50, 100, 10)
	p := GetDownloadProgress()
	if !p.Active || p.Stage != "downloading" || p.Written != 50 || p.Total != 100 || p.Rate != 10 {
		t.Fatalf("unexpected progress: %+v", p)
	}
	setStage("verifying", 100)
	p = GetDownloadProgress()
	if !p.Active || p.Stage != "verifying" || p.Written != 100 {
		t.Fatalf("verifying progress: %+v", p)
	}
	setStage("launching", 0)
	p = GetDownloadProgress()
	if p.Stage != "launching" || p.Written != 100 {
		t.Fatalf("launching progress: %+v", p)
	}
	clearProgress()
	p = GetDownloadProgress()
	if p.Active || p.Stage != "idle" || p.Written != 0 {
		t.Fatalf("cleared progress: %+v", p)
	}
}

func TestFetchLatestReleaseFallsBackToWeb(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + GitHubRepository + "/releases/latest":
			http.Error(w, "rate limited", http.StatusForbidden)
		case "/releases/latest":
			w.Header().Set("Location", "/releases/tag/v1.17.0")
			w.WriteHeader(http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	oldAPI, oldWeb := apiEndpoint, webBase
	apiEndpoint, webBase = srv.URL, srv.URL
	defer func() { apiEndpoint, webBase = oldAPI, oldWeb }()

	rel, err := fetchLatestRelease()
	if err != nil {
		t.Fatalf("web fallback failed: %v", err)
	}
	if rel.TagName != "v1.17.0" || rel.HTMLURL != srv.URL+"/releases/tag/v1.17.0" {
		t.Fatalf("unexpected rel: %+v", rel)
	}
	asset := selectAsset(rel.Assets, "windows", "amd64")
	if asset == nil || asset.Name != "ZLink-v1.17.0-windows-amd64-setup.exe" {
		t.Fatalf("web asset = %+v", asset)
	}
	if !strings.HasSuffix(asset.BrowserDownloadURL, "/releases/download/v1.17.0/ZLink-v1.17.0-windows-amd64-setup.exe") {
		t.Fatalf("asset url = %q", asset.BrowserDownloadURL)
	}
}

func TestFetchCompareCommitsPatchFallback(t *testing.T) {
	patch := "From abc Mon Sep 17 00:00:00 2001\n" +
		"From: dev <dev@example.com>\n" +
		"Date: Mon, 1 Jan 2026 00:00:00 +0000\n" +
		"Subject: [PATCH] =?UTF-8?q?=E5=8F=91=E5=B8=83=20ZLink=201.17.0=EF=BC=9A?=\n" +
		" =?UTF-8?q?=E4=BF=AE=E5=A4=8D=E8=87=AA=E5=8A=A8=E6=9B=B4=E6=96=B0?=\n" +
		"\n" +
		"---\n" +
		"From def Mon Sep 17 00:00:00 2001\n" +
		"Subject: [PATCH] 修复文件列表排序\n" +
		"\n" +
		"---\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/compare/v1.16.10...v1.17.0.patch" {
			_, _ = w.Write([]byte(patch))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	oldAPI, oldWeb := apiEndpoint, webBase
	apiEndpoint, webBase = srv.URL, srv.URL
	defer func() { apiEndpoint, webBase = oldAPI, oldWeb }()

	got, err := fetchCompareCommits("1.16.10", "1.17.0")
	if err != nil {
		t.Fatalf("patch fallback failed: %v", err)
	}
	if len(got) != 2 || got[0] != "发布 ZLink 1.17.0：修复自动更新" || got[1] != "修复文件列表排序" {
		t.Fatalf("patch commits = %#v", got)
	}
}

func TestDownloadFileProgress(t *testing.T) {
	payload := strings.Repeat("zlink", 4096)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()
	defer clearProgress()
	dir := t.TempDir()
	dst := filepath.Join(dir, "asset.bin")
	asset := &releaseAsset{Name: "asset.bin", BrowserDownloadURL: srv.URL + "/asset.bin", Size: int64(len(payload))}
	if err := downloadFile(asset, dst); err != nil {
		t.Fatalf("downloadFile: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil || len(data) != len(payload) {
		t.Fatalf("downloaded size = %d, err=%v", len(data), err)
	}
	p := GetDownloadProgress()
	if p.Stage != "downloading" || p.Written != int64(len(payload)) || p.Total != int64(len(payload)) {
		t.Fatalf("progress = %+v", p)
	}
	// 大小不符应报错并清理残留文件。
	bad := filepath.Join(dir, "bad.bin")
	wrong := &releaseAsset{Name: "bad.bin", BrowserDownloadURL: srv.URL + "/bad.bin", Size: int64(len(payload) + 10)}
	if err := downloadFile(wrong, bad); err == nil {
		t.Fatal("size mismatch accepted")
	}
	if _, err := os.Stat(bad); !os.IsNotExist(err) {
		t.Fatalf("partial file not removed: %v", err)
	}
}

func TestVerifyPackage(t *testing.T) {
	manifest := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  app.exe\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, manifest) }))
	defer srv.Close()
	rel := releaseInfo{Assets: []releaseAsset{{Name: "SHA256SUMS.txt", BrowserDownloadURL: srv.URL}}}
	p := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(p, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyPackage(rel, "app.exe", p); err != nil {
		t.Fatal(err)
	}
	if err := verifyPackage(rel, "other.exe", p); err == nil {
		t.Fatal("accepted absent file")
	}
	if err := os.WriteFile(p, []byte("abd"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyPackage(rel, "app.exe", p); err == nil {
		t.Fatal("accepted changed bytes")
	}
}
