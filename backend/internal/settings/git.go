package settings

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"z-ssh-mygo/backend/internal/database"
)

const (
	gitLocalTimeout   = 30 * time.Second
	gitNetworkTimeout = 90 * time.Second
)

func getGitDir() string {
	return filepath.Join(database.DataDir(), "git-sync")
}

func GitSync(action string) error {
	s, err := Get()
	if err != nil {
		return err
	}
	if s.GitRepo == "" {
		return fmt.Errorf("未配置 Git 仓库地址")
	}

	switch action {
	case "push":
		return gitPush(s)
	case "pull":
		return gitPull(s)
	default:
		return fmt.Errorf("未知操作: %s", action)
	}
}

func buildRepoURL(s *Settings) string {
	repo := s.GitRepo
	if s.GitToken != "" && strings.HasPrefix(repo, "https://") {
		parts := strings.SplitN(repo, "://", 2)
		if len(parts) == 2 {
			host := parts[1]
			if strings.Contains(host, "gitee.com") {
				repo = fmt.Sprintf("https://%s:%s@%s", "oauth2", s.GitToken, host)
			} else {
				repo = fmt.Sprintf("https://%s@%s", s.GitToken, host)
			}
		}
	}
	return repo
}

func gitPush(s *Settings) error {
	dir := getGitDir()
	os.MkdirAll(dir, 0755)

	repoURL := buildRepoURL(s)
	branch := s.GitBranch
	if branch == "" {
		branch = "master"
	}

	if _, err := os.Stat(filepath.Join(dir, ".git")); os.IsNotExist(err) {
		if err := runGit(dir, "init"); err != nil {
			return fmt.Errorf("git init 失败: %w", err)
		}
		runGit(dir, "checkout", "-b", branch)
		if err := runGit(dir, "remote", "add", "origin", repoURL); err != nil {
			return fmt.Errorf("git remote add 失败: %w", err)
		}
	} else {
		runGit(dir, "remote", "set-url", "origin", repoURL)
	}

	runGit(dir, "config", "user.email", "zlink@local")
	runGit(dir, "config", "user.name", "ZLink")

	data, err := ExportJSON()
	if err != nil {
		return fmt.Errorf("导出配置失败: %w", err)
	}

	configFile := filepath.Join(dir, "servers.json")
	if err := os.WriteFile(configFile, data, 0644); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}

	runGit(dir, "add", "-A")

	msg := fmt.Sprintf("sync: %s %s", time.Now().Format("2006-01-02 15:04:05"), getHostname())
	runGit(dir, "commit", "-m", msg, "--allow-empty")

	if err := runGitNetwork(dir, "push", "-u", "origin", branch, "--force"); err != nil {
		return fmt.Errorf("git push 失败: %w", err)
	}

	return nil
}

func gitPull(s *Settings) error {
	dir := getGitDir()
	os.MkdirAll(dir, 0755)

	repoURL := buildRepoURL(s)
	branch := s.GitBranch
	if branch == "" {
		branch = "master"
	}

	gitDir := filepath.Join(dir, ".git")
	if _, err := os.Stat(gitDir); os.IsNotExist(err) {
		if err := runGitNetwork(
			dir, "clone", "--depth", "1", "--branch", branch, "--single-branch", repoURL, ".",
		); err != nil {
			os.RemoveAll(gitDir)
			if err2 := runGit(dir, "init"); err2 != nil {
				return fmt.Errorf("git init 失败: %w", err2)
			}
			if err2 := runGit(dir, "remote", "add", "origin", repoURL); err2 != nil {
				return fmt.Errorf("git remote add 失败: %w", err2)
			}
			if err2 := fetchRemoteBranch(dir, branch); err2 != nil {
				return err2
			}
		}
	} else {
		runGit(dir, "remote", "set-url", "origin", repoURL)
		if err := fetchRemoteBranch(dir, branch); err != nil {
			return err
		}
	}

	configFile := filepath.Join(dir, "servers.json")
	raw, err := os.ReadFile(configFile)
	if err != nil {
		return fmt.Errorf("读取配置文件失败: %w", err)
	}

	if err := ImportJSON(raw); err != nil {
		return fmt.Errorf("导入配置失败: %w", err)
	}

	return nil
}

func fetchRemoteBranch(dir, branch string) error {
	if err := runGitNetwork(dir, "fetch", "--depth", "1", "origin", branch); err != nil {
		return fmt.Errorf("git fetch 失败: %w", err)
	}
	if err := runGit(dir, "reset", "--hard", "FETCH_HEAD"); err != nil {
		return fmt.Errorf("git reset 失败: %w", err)
	}
	return nil
}

func runGit(dir string, args ...string) error {
	return runGitWithTimeout(dir, gitLocalTimeout, args...)
}

func runGitNetwork(dir string, args ...string) error {
	networkArgs := []string{
		"-c", "http.lowSpeedLimit=1000",
		"-c", "http.lowSpeedTime=30",
	}
	networkArgs = append(networkArgs, args...)
	return runGitWithTimeout(dir, gitNetworkTimeout, networkArgs...)
}

func runGitWithTimeout(dir string, timeout time.Duration, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	hideCmdWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("git 操作超时（超过 %v）", timeout)
		}
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func getHostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return h
}
