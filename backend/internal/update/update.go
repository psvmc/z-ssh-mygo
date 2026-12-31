package update

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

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

	releaseMu sync.RWMutex
	latestRel releaseInfo
	latestURL string

	httpClient  = &http.Client{Timeout: 15 * time.Minute}
	apiEndpoint = "https://api.github.com"
	webBase     = defaultGitHubWebBase

	// 不跟随重定向的客户端，用于从 releases/latest 的 302 跳转读取最新标签。
	noRedirectClient = &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	releaseTagFromLocationRe = regexp.MustCompile(`/releases/tag/([^/?#]+)`)
)

type releaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type releaseInfo struct {
	TagName string         `json:"tag_name"`
	Name    string         `json:"name"`
	Body    string         `json:"body"`
	HTMLURL string         `json:"html_url"`
	Assets  []releaseAsset `json:"assets"`
}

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

	rel, err := fetchLatestRelease()
	if err != nil {
		return result, err
	}
	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	result.LatestVersion = latest
	result.ReleaseName = rel.Name
	result.ReleaseURL = rel.HTMLURL
	if result.ReleaseURL == "" {
		result.ReleaseURL = defaultGitHubWebBase + "/releases/latest"
	}
	if err := classifyRelease(&result, skipped); err != nil {
		return result, err
	}
	if result.Available {
		result.Notes = releaseNotes(rel, currentVersion, latest)
	} else {
		result.Notes = strings.TrimSpace(rel.Body)
	}
	releaseMu.Lock()
	latestRel = rel
	latestURL = result.ReleaseURL
	releaseMu.Unlock()
	return result, nil
}

// allAssetSuffixes 发布产物的平台后缀，供 API 不可用时按命名规则生成下载地址。
var allAssetSuffixes = []string{
	"windows-amd64-setup.exe", "windows-amd64.exe",
	"windows-386-setup.exe", "windows-386.exe",
	"windows-arm64-setup.exe", "windows-arm64.exe",
	"linux-amd64.tar.gz", "linux-arm64.tar.gz",
	"macos-universal.dmg",
}

func fetchLatestRelease() (releaseInfo, error) {
	rel, apiErr := fetchLatestReleaseAPI()
	if apiErr == nil {
		return rel, nil
	}
	// GitHub REST API 匿名请求受 60 次/小时/IP 限制，触发 403 或网络受限时
	// 回退到发布页方式：从 releases/latest 的跳转读取版本号，按命名规则拼出资源地址。
	rel, webErr := fetchLatestReleaseWeb()
	if webErr == nil {
		return rel, nil
	}
	return releaseInfo{}, apiErr
}

func fetchLatestReleaseAPI() (releaseInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		apiEndpoint+"/repos/"+GitHubRepository+"/releases/latest", nil)
	if err != nil {
		return releaseInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ZLink-MyGo")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return releaseInfo{}, fmt.Errorf("检查更新失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return releaseInfo{}, fmt.Errorf("检查更新失败: HTTP %d", resp.StatusCode)
	}
	var rel releaseInfo
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return releaseInfo{}, fmt.Errorf("解析发布信息失败: %w", err)
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return releaseInfo{}, fmt.Errorf("解析发布信息失败: 缺少版本标签")
	}
	return rel, nil
}

// fetchLatestReleaseWeb 通过 GitHub 发布页（不经过 REST API）获取最新版本。
func fetchLatestReleaseWeb() (releaseInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	base := strings.TrimRight(webBase, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/releases/latest", nil)
	if err != nil {
		return releaseInfo{}, err
	}
	req.Header.Set("User-Agent", "ZLink-MyGo")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := noRedirectClient.Do(req)
	if err != nil {
		return releaseInfo{}, fmt.Errorf("检查更新失败: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.CopyN(io.Discard, resp.Body, 4096)
	location := resp.Header.Get("Location")
	match := releaseTagFromLocationRe.FindStringSubmatch(location)
	if len(match) != 2 {
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return releaseInfo{}, fmt.Errorf("检查更新失败: 无法解析最新版本 %s", location)
		}
		return releaseInfo{}, fmt.Errorf("检查更新失败: HTTP %d", resp.StatusCode)
	}
	tag := match[1]
	rel := releaseInfo{
		TagName: tag,
		Name:    "ZLink " + tag,
		HTMLURL: base + "/releases/tag/" + tag,
	}
	for _, suffix := range allAssetSuffixes {
		name := "ZLink-" + tag + "-" + suffix
		rel.Assets = append(rel.Assets, releaseAsset{
			Name:               name,
			BrowserDownloadURL: base + "/releases/download/" + url.PathEscape(tag) + "/" + url.PathEscape(name),
		})
	}
	return rel, nil
}

// releaseNotes 返回更新说明：优先用 Release 正文；正文缺失或只有 Full Changelog
// 链接时，通过 GitHub Compare API 按提交记录生成更新日志。
func releaseNotes(rel releaseInfo, currentVersion, latest string) string {
	body := strings.TrimSpace(rel.Body)
	if hasNoteText(body) {
		return body
	}
	commits, err := fetchCompareCommits(currentVersion, latest)
	if err == nil && len(commits) > 0 {
		lines := make([]string, 0, len(commits))
		for _, c := range commits {
			lines = append(lines, "- "+c)
		}
		text := strings.Join(lines, "\n")
		if body != "" {
			return text + "\n\n" + body
		}
		return text
	}
	return body
}

// hasNoteText 判断发布正文里是否除了 Full Changelog 链接外还有内容。
func hasNoteText(body string) bool {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.Contains(line, "Full Changelog") || strings.Contains(line, "/compare/") {
			continue
		}
		return true
	}
	return false
}

// fetchCompareCommits 查询两个版本之间的提交标题。
// 优先使用 GitHub Compare API；API 限流或失败时改为读取发布页的 .patch 文件。
func fetchCompareCommits(currentVersion, latest string) ([]string, error) {
	if commits, err := fetchCompareCommitsAPI(currentVersion, latest); err == nil && len(commits) > 0 {
		return commits, nil
	}
	return fetchCompareCommitsPatch(currentVersion, latest)
}

func fetchCompareCommitsAPI(currentVersion, latest string) ([]string, error) {
	normalize := func(v string) string { return "v" + strings.TrimPrefix(strings.TrimSpace(v), "v") }
	target := fmt.Sprintf("%s/repos/%s/compare/%s...%s", apiEndpoint, GitHubRepository,
		normalize(currentVersion), normalize(latest))
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ZLink-MyGo")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var body struct {
		Commits []struct {
			Commit struct {
				Message string `json:"message"`
			} `json:"commit"`
		} `json:"commits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	var messages []string
	for _, c := range body.Commits {
		messages = append(messages, c.Commit.Message)
	}
	return cleanCommitTitles(messages), nil
}

// fetchCompareCommitsPatch 从 GitHub Compare 的 .patch 文件读取提交标题。
func fetchCompareCommitsPatch(currentVersion, latest string) ([]string, error) {
	normalize := func(v string) string { return "v" + strings.TrimPrefix(strings.TrimSpace(v), "v") }
	target := fmt.Sprintf("%s/compare/%s...%s.patch", strings.TrimRight(webBase, "/"),
		normalize(currentVersion), normalize(latest))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ZLink-MyGo")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var messages []string
	scanner := bufio.NewScanner(io.LimitReader(resp.Body, 4<<20))
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	var subject strings.Builder
	flush := func() {
		if subject.Len() > 0 {
			messages = append(messages, subject.String())
			subject.Reset()
		}
	}
	decoder := &mime.WordDecoder{}
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "Subject: "):
			flush()
			value := strings.TrimSpace(strings.TrimPrefix(line, "Subject: "))
			value = strings.TrimSpace(strings.TrimPrefix(value, "[PATCH]"))
			if decoded, err := decoder.DecodeHeader(value); err == nil {
				value = decoded
			}
			value = strings.TrimPrefix(strings.TrimSpace(value), "Re: ")
			subject.WriteString(value)
		case strings.HasPrefix(line, " ") && subject.Len() > 0:
			// 折行的 Subject 续行（RFC 2822）。
			part := strings.TrimSpace(line)
			if decoded, err := decoder.DecodeHeader(part); err == nil {
				part = decoded
			}
			subject.WriteString(part)
		case line == "":
			flush()
		}
	}
	flush()
	return cleanCommitTitles(messages), nil
}

// cleanCommitTitles 取每条提交消息的首行并去重。
func cleanCommitTitles(messages []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, msg := range messages {
		msg = strings.TrimSpace(msg)
		if msg == "" {
			continue
		}
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = strings.TrimSpace(msg[:i])
		}
		if msg == "" || seen[msg] {
			continue
		}
		seen[msg] = true
		out = append(out, msg)
	}
	return out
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

// ApplyUpdate 下载当前平台更新包，校验后启动独立更新助手完成安装并重启应用。
func ApplyUpdate() error {
	if !Enabled {
		return fmt.Errorf("开发模式不支持自动更新")
	}
	progressMu.Lock()
	if progress.Active {
		progressMu.Unlock()
		return fmt.Errorf("更新正在进行中，请稍候")
	}
	progress = models.UpdateDownloadProgress{Active: true, Stage: "preparing"}
	progressMu.Unlock()
	releaseMu.RLock()
	rel := latestRel
	releaseMu.RUnlock()
	if rel.TagName == "" {
		fetched, err := fetchLatestRelease()
		if err != nil {
			clearProgress()
			return err
		}
		rel = fetched
	}
	asset := selectAsset(rel.Assets, runtime.GOOS, runtime.GOARCH)
	if asset == nil {
		clearProgress()
		return fmt.Errorf("当前平台没有可用的更新包")
	}
	if asset.BrowserDownloadURL == "" {
		clearProgress()
		return fmt.Errorf("更新包下载地址无效")
	}
	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	dir, err := prepareUpdateDir(latest)
	if err != nil {
		clearProgress()
		return err
	}
	path := filepath.Join(dir, asset.Name)
	if err := downloadFile(asset, path); err != nil {
		clearProgress()
		return fmt.Errorf("下载更新包失败: %w", err)
	}
	setStage("verifying", asset.Size)
	if err := verifyPackage(rel, asset.Name, path); err != nil {
		_ = os.Remove(path)
		clearProgress()
		return fmt.Errorf("更新包校验失败: %w", err)
	}
	plan, err := planInstall(path)
	if err != nil {
		clearProgress()
		return err
	}
	if err := spawnHelper(plan); err != nil {
		clearProgress()
		return fmt.Errorf("启动更新程序失败: %w", err)
	}
	setStage("launching", 0)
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

func setProgress(stage string, written, total int64, rate float64) {
	progressMu.Lock()
	defer progressMu.Unlock()
	progress = models.UpdateDownloadProgress{
		Active:  stage != "idle",
		Stage:   stage,
		Written: written,
		Total:   total,
		Rate:    rate,
	}
}

func setStage(stage string, total int64) {
	progressMu.Lock()
	defer progressMu.Unlock()
	progress.Active = stage != "idle"
	progress.Stage = stage
	if total > 0 && stage == "verifying" {
		progress.Total = total
		progress.Written = total
	}
	if stage == "launching" {
		progress.Written = progress.Total
	}
}

func clearProgress() {
	setProgress("idle", 0, 0, 0)
}

// downloadFile 下载文件并持续更新全局进度。
func verifyPackage(rel releaseInfo, name, path string) error {
	manifest := strings.TrimRight(webBase, "/") + "/releases/download/" + url.PathEscape(rel.TagName) + "/SHA256SUMS.txt"
	for _, v := range rel.Assets {
		if v.Name == "SHA256SUMS.txt" && v.BrowserDownloadURL != "" {
			manifest = v.BrowserDownloadURL
			break
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifest, nil)
	if err != nil {
		return err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("无法读取 SHA256SUMS.txt (HTTP %d)", resp.StatusCode)
	}
	lines := bufio.NewScanner(io.LimitReader(resp.Body, 128<<10))
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != name {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		hash := sha256.New()
		if _, err = io.Copy(hash, f); err != nil {
			return err
		}
		if !strings.EqualFold(fmt.Sprintf("%x", hash.Sum(nil)), fields[0]) {
			return fmt.Errorf("SHA-256 不匹配，已停止安装")
		}
		return nil
	}
	if err := lines.Err(); err != nil {
		return err
	}
	return fmt.Errorf("校验清单缺少 %s", name)
}

func downloadFile(asset *releaseAsset, dst string) error {
	req, err := http.NewRequest(http.MethodGet, asset.BrowserDownloadURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ZLink-MyGo")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	total := resp.ContentLength
	if total <= 0 {
		total = asset.Size
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		_ = out.Close()
		if !ok {
			_ = os.Remove(dst)
		}
	}()
	buf := make([]byte, 32*1024)
	var written, prevWritten int64
	rate := 0.0
	last := time.Now()
	setProgress("downloading", 0, total, 0)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
			written += int64(n)
			now := time.Now()
			if elapsed := now.Sub(last).Seconds(); elapsed >= 0.2 {
				speed := float64(written-prevWritten) / elapsed
				if rate == 0 {
					rate = speed
				} else {
					rate = speed*0.3 + rate*0.7
				}
				prevWritten = written
				last = now
			}
			setProgress("downloading", written, total, rate)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if err := out.Close(); err != nil {
		return err
	}
	if asset.Size > 0 && written != asset.Size {
		return fmt.Errorf("文件大小不符（期望 %d，实际 %d）", asset.Size, written)
	}
	if total > 0 && written != total {
		return fmt.Errorf("下载不完整（期望 %d，实际 %d）", total, written)
	}
	ok = true
	return nil
}
