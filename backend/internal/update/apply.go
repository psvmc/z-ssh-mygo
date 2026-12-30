package update

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	helperEnv       = "ZLINK_UPDATE_HELPER"
	helperArtifact  = "ZLINK_UPDATE_ARTIFACT"
	helperTarget    = "ZLINK_UPDATE_TARGET"
	helperExe       = "ZLINK_UPDATE_EXE"
	helperParentPID = "ZLINK_UPDATE_PARENT_PID"
)

// installPlan 更新安装计划：已下载的更新包、安装目录以及安装后要启动的程序。
type installPlan struct {
	artifact   string
	installDir string
	exe        string
}

// preferredAssetSuffixes 返回当前平台优先选择的发布资源名（新版本命名含版本号，按后缀匹配）。
func preferredAssetSuffixes(goos, goarch string) []string {
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	switch goos {
	case "windows":
		if goarch == "386" {
			return []string{"windows-386-setup.exe", "windows-386.exe"}
		}
		if goarch == "arm64" {
			return []string{"windows-arm64-setup.exe", "windows-arm64.exe"}
		}
		return []string{"windows-amd64-setup.exe", "windows-amd64.exe"}
	case "linux":
		if goarch == "arm64" {
			return []string{"linux-arm64.tar.gz"}
		}
		return []string{"linux-amd64.tar.gz"}
	case "darwin":
		return []string{"macos-universal.dmg", "macos-universal.zip"}
	}
	return nil
}

// selectAsset 从发布资源中挑选当前平台的更新包。
func selectAsset(assets []releaseAsset, goos, goarch string) *releaseAsset {
	suffixes := preferredAssetSuffixes(goos, goarch)
	for _, suffix := range suffixes {
		for i := range assets {
			if strings.HasSuffix(strings.ToLower(assets[i].Name), strings.ToLower(suffix)) {
				return &assets[i]
			}
		}
	}
	return nil
}

// prepareUpdateDir 为本次更新创建临时目录。
func prepareUpdateDir(version string) (string, error) {
	dir, err := os.MkdirTemp("", "zlink-update-"+version+"-")
	if err != nil {
		return "", fmt.Errorf("创建更新目录失败: %w", err)
	}
	return dir, nil
}

// appBundlePath 从 .app 内的可执行文件路径向上找到 .app 目录；找不到时返回空字符串。
func appBundlePath(exe string) string {
	clean := filepath.Clean(exe)
	parts := strings.Split(clean, string(os.PathSeparator))
	for i, p := range parts {
		if strings.HasSuffix(p, ".app") {
			return string(os.PathSeparator) + filepath.Join(parts[1:i+1]...)
		}
	}
	return ""
}

// planInstall 根据已下载的更新包生成安装计划。
func planInstall(artifact string) (installPlan, error) {
	self, err := os.Executable()
	if err != nil {
		return installPlan{}, fmt.Errorf("获取当前程序路径失败: %w", err)
	}
	if resolved, e := filepath.EvalSymlinks(self); e == nil {
		self = resolved
	}
	dir := filepath.Dir(self)
	plan := installPlan{artifact: artifact, installDir: dir, exe: self}
	switch runtime.GOOS {
	case "windows":
		// NSIS 安装包默认安装到原目录，安装后启动 ZLink.exe。
		if target := filepath.Join(dir, "ZLink.exe"); fileExists(target) {
			plan.exe = target
		}
	case "darwin":
		// macOS 更新整个 .app 包，安装目录记录为 .app 所在路径。
		if bundle := appBundlePath(self); bundle != "" {
			name := strings.TrimSuffix(filepath.Base(bundle), ".app")
			plan.installDir = bundle
			plan.exe = filepath.Join(bundle, "Contents", "MacOS", name)
		}
	}
	return plan, nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// spawnHelper 把当前程序复制到临时目录后作为独立更新助手启动。
// 助手不在安装目录内运行，避免 Windows 安装器关闭同目录进程时被一并结束；
// 助手等待当前进程退出后完成安装并重新启动应用。
func spawnHelper(plan installPlan) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, e := filepath.EvalSymlinks(self); e == nil {
		self = resolved
	}
	helper := self
	if copied, cerr := copyHelperExe(self); cerr == nil {
		helper = copied
	}
	cmd := exec.Command(helper)
	cmd.Dir = os.TempDir()
	cmd.Env = append(os.Environ(),
		helperEnv+"=1",
		helperArtifact+"="+plan.artifact,
		helperTarget+"="+plan.installDir,
		helperExe+"="+plan.exe,
		helperParentPID+"="+strconv.Itoa(os.Getpid()),
	)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	detachProcess(cmd)
	return cmd.Start()
}

// copyHelperExe 将当前可执行文件复制为临时助手程序。
func copyHelperExe(self string) (string, error) {
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	dst := filepath.Join(os.TempDir(), fmt.Sprintf("zlink-update-helper-%d%s", os.Getpid(), ext))
	if err := copyFileMode(self, dst, 0o755); err != nil {
		return "", err
	}
	return dst, nil
}

// copyFileMode 复制文件并设置权限。
func copyFileMode(src, dst string, perm os.FileMode) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer func() {
		_ = out.Close()
		if err != nil {
			_ = os.Remove(dst)
		}
	}()
	if _, err = io.Copy(out, in); err != nil {
		return err
	}
	if err = out.Sync(); err != nil {
		return err
	}
	return out.Close()
}

// MaybeRunHelper 在应用初始化之前检查是否为更新助手进程。
// 返回 true 表示本次进程是助手且已完成安装，调用方应立即退出。
func MaybeRunHelper() bool {
	if os.Getenv(helperEnv) != "1" {
		cleanupStaleUpdateTemp()
		return false
	}
	plan := installPlan{
		artifact:   os.Getenv(helperArtifact),
		installDir: os.Getenv(helperTarget),
		exe:        os.Getenv(helperExe),
	}
	parentPID, _ := strconv.Atoi(os.Getenv(helperParentPID))
	if plan.artifact == "" || plan.installDir == "" {
		return true
	}
	// 等待主程序退出后再替换文件，避免文件占用。
	waitProcessExit(parentPID, 60*time.Second)
	installed, err := installPlatform(plan)
	if err != nil {
		logHelperError(err)
		return true
	}
	cleanupUpdateDir(plan.artifact)
	launchInstalled(installed)
	return true
}

// cleanupUpdateDir 删除已安装更新包的临时目录。
func cleanupUpdateDir(artifact string) {
	if artifact == "" {
		return
	}
	_ = os.RemoveAll(filepath.Dir(artifact))
}

// cleanupStaleUpdateTemp 清理历史遗留的更新临时文件（助手自身由新版本启动时清理）。
func cleanupStaleUpdateTemp() {
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		return
	}
	now := time.Now()
	for _, e := range entries {
		name := e.Name()
		isHelper := strings.HasPrefix(name, "zlink-update-helper-")
		isDir := strings.HasPrefix(name, "zlink-update-") && !isHelper
		if !isHelper && !isDir {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		age := now.Sub(info.ModTime())
		if isHelper && age > time.Hour || isDir && age > 24*time.Hour {
			_ = os.RemoveAll(filepath.Join(os.TempDir(), name))
		}
	}
}

// logHelperError 把助手执行的错误写入临时日志，便于排查。
func logHelperError(err error) {
	path := filepath.Join(os.TempDir(), "zlink-update-error.log")
	_ = os.WriteFile(path, []byte(time.Now().Format(time.RFC3339)+" "+err.Error()+"\n"), 0o644)
}

// cleanEnv 返回去掉更新助手环境变量的环境副本，
// 避免助手重新启动的新版本再次把自己当作助手。
func cleanEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case helperEnv, helperArtifact, helperTarget, helperExe, helperParentPID:
			continue
		}
		out = append(out, kv)
	}
	return out
}
