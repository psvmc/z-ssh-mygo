package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/pkg/browser"
	"golang.org/x/mod/semver"

	"z-ssh-mygo/backend/internal/models"
	"z-ssh-mygo/backend/internal/settings"
)

// GitHubRepository 用于检查更新和打开发布页。
const GitHubRepository = "psvmc/z-ssh-mygo"

const defaultGitHubWebBase = "https://github.com/" + GitHubRepository

var (
	progressMu sync.RWMutex
	progress   models.UpdateDownloadProgress
	latestURL  string
)

// CheckForUpdate 查询 GitHub Release 是否有新版本。
func CheckForUpdate(currentVersion string) (models.UpdateCheckResult, error) {
	result := models.UpdateCheckResult{
		CurrentVersion: currentVersion,
		Enabled:        Enabled,
	}
	if !Enabled {
		return result, nil
	}
	skipped, err := settings.GetSkippedUpdateVersion()
	if err != nil {
		return result, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.github.com/repos/"+GitHubRepository+"/releases/latest", nil)
	if err != nil {
		return result, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ZLink-MyGo")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return result, fmt.Errorf("检查更新失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return result, fmt.Errorf("检查更新失败: HTTP %d", resp.StatusCode)
	}
	var rel struct {
		TagName string `json:"tag_name"`
		Name    string `json:"name"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return result, fmt.Errorf("解析发布信息失败: %w", err)
	}
	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	result.LatestVersion = latest
	result.ReleaseName = rel.Name
	result.Notes = rel.Body
	result.ReleaseURL = rel.HTMLURL
	if result.ReleaseURL == "" {
		result.ReleaseURL = defaultGitHubWebBase + "/releases/latest"
	}
	if err := classifyRelease(&result, skipped); err != nil {
		return result, err
	}
	progressMu.Lock()
	latestURL = result.ReleaseURL
	progressMu.Unlock()
	return result, nil
}

func classifyRelease(result *models.UpdateCheckResult, skipped string) error {
	normalize := func(v string) string { return "v" + strings.TrimPrefix(strings.TrimSpace(v), "v") }
	current, latest := normalize(result.CurrentVersion), normalize(result.LatestVersion)
	if !semver.IsValid(current) || !semver.IsValid(latest) {
		return fmt.Errorf("无法识别版本号 %q 或 %q", result.CurrentVersion, result.LatestVersion)
	}
	newer := semver.Compare(latest, current) > 0
	result.Skipped = newer && semver.Compare(latest, normalize(skipped)) == 0
	result.Available = newer && !result.Skipped
	return nil
}

// GetDownloadProgress 返回更新进度快照。
func GetDownloadProgress() models.UpdateDownloadProgress {
	progressMu.RLock()
	defer progressMu.RUnlock()
	return progress
}

// ApplyUpdate 打开发布页，由用户下载对应平台的安装包。
func ApplyUpdate() error {
	if !Enabled {
		return fmt.Errorf("开发模式不支持自动更新")
	}
	progressMu.RLock()
	url := latestURL
	progressMu.RUnlock()
	if url == "" {
		url = defaultGitHubWebBase + "/releases/latest"
	}
	if err := browser.OpenURL(url); err != nil {
		return fmt.Errorf("打开发布页失败 (%s/%s): %w", runtime.GOOS, runtime.GOARCH, err)
	}
	return nil
}

// SkipUpdateVersion 跳过指定版本并持久化。
func SkipUpdateVersion(version string) error {
	version = strings.TrimSpace(version)
	if version == "" {
		return fmt.Errorf("版本号不能为空")
	}
	return settings.SetSkippedUpdateVersion(version)
}
