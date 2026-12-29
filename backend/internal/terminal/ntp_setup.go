package terminal

import (
	"fmt"
	"regexp"
	"strings"
)

var validNTPServer = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]*(,[A-Za-z0-9][A-Za-z0-9._:-]*)*$`)

// SetupAutoNTP 检测并部署/启用远程自动 NTP 服务：
// 已有 chrony / systemd-timesyncd / ntpd 时直接配置并启用；否则按包管理器安装 chrony 并开机自启
func (m *Manager) SetupAutoNTP(sessionID, server string) (string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	server = strings.TrimSpace(server)
	if server == "" {
		server = "pool.ntp.org"
	}
	if len(server) > 256 || !validNTPServer.MatchString(server) {
		return "", fmt.Errorf("NTP 时间源无效（仅支持主机名、IP，多个用逗号分隔）")
	}
	return setupAutoNTP(sess, server)
}

func detectNTPService(sess *Session) string {
	if runCommandOutput(sess, "chronyc tracking 2>/dev/null") != "" {
		return "chrony"
	}
	if runCommandOutput(sess, "systemctl list-unit-files systemd-timesyncd.service --no-pager 2>/dev/null | grep -q systemd-timesyncd && echo yes") == "yes" {
		return "systemd-timesyncd"
	}
	if runCommandOutput(sess, "systemctl list-unit-files chronyd.service --no-pager 2>/dev/null | grep -q chronyd && echo yes") == "yes" ||
		runCommandOutput(sess, "systemctl list-unit-files chrony.service --no-pager 2>/dev/null | grep -q 'chrony.service' && echo yes") == "yes" ||
		runCommandOutput(sess, "command -v chronyc 2>/dev/null") != "" {
		return "chrony"
	}
	if runCommandOutput(sess, "command -v ntpd 2>/dev/null") != "" {
		return "ntpd"
	}
	return "none"
}

func readNTPServers(sess *Session) string {
	if out := runCommandOutput(sess, `chronyc sources -n 2>/dev/null | tail -n +5 | awk '{print $2}' | grep -v '^$' | head -n 5 | tr '\n' ' '`); out != "" {
		return strings.TrimSpace(out)
	}
	if out := runCommandOutput(sess, "timedatectl timesync-status --no-pager 2>/dev/null"); out != "" {
		for _, line := range strings.Split(out, "\n") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 && strings.EqualFold(strings.TrimSpace(parts[0]), "Server") {
				return strings.TrimSpace(parts[1])
			}
		}
	}
	return ""
}

func setupAutoNTP(sess *Session, server string) (string, error) {
	service := detectNTPService(sess)
	if service == "none" {
		pm := detectPackageManager(sess)
		installCmd, err := chronyInstallCommand(pm)
		if err != nil {
			return "", err
		}
		if _, err := runElevated(sess, installCmd); err != nil {
			return "", fmt.Errorf("安装 chrony 失败: %w", err)
		}
		service = "chrony"
	}

	switch service {
	case "chrony":
		if err := configureChrony(sess, server); err != nil {
			return "", err
		}
		return fmt.Sprintf("已启用 chrony 自动 NTP 服务，时间源：%s", server), nil
	case "systemd-timesyncd":
		if err := configureTimesyncd(sess, server); err != nil {
			return "", err
		}
		return fmt.Sprintf("已启用 systemd-timesyncd 自动 NTP 服务，时间源：%s", server), nil
	case "ntpd":
		if _, err := runElevated(sess, "systemctl enable --now ntpd"); err != nil {
			return "", fmt.Errorf("启用 ntpd 服务失败: %w", err)
		}
		return "已启用 ntpd 自动 NTP 服务（时间源请编辑 /etc/ntp.conf）", nil
	default:
		return "", fmt.Errorf("未识别的 NTP 服务类型")
	}
}

func detectPackageManager(sess *Session) string {
	for _, pm := range []string{"apt-get", "dnf", "yum", "apk"} {
		if runCommandOutput(sess, "command -v "+pm+" 2>/dev/null") != "" {
			return pm
		}
	}
	return ""
}

func chronyInstallCommand(pm string) (string, error) {
	switch pm {
	case "apt-get":
		return "DEBIAN_FRONTEND=noninteractive apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq chrony", nil
	case "dnf":
		return "dnf install -y chrony", nil
	case "yum":
		return "yum install -y chrony", nil
	case "apk":
		return "apk add --no-cache chrony", nil
	default:
		return "", fmt.Errorf("未识别系统包管理器，无法自动安装 chrony；请手动安装 chrony 或 systemd-timesyncd 后重试")
	}
}

func configureChrony(sess *Session, server string) error {
	conf := runCommandOutput(sess, "ls /etc/chrony/chrony.conf /etc/chrony.conf 2>/dev/null | head -n 1")
	if conf == "" {
		conf = "/etc/chrony/chrony.conf"
	}
	var entries []string
	for _, s := range strings.Split(server, ",") {
		s = strings.TrimSpace(s)
		if s != "" {
			entries = append(entries, "pool "+s+" iburst")
		}
	}
	block := "# ZLink NTP BEGIN\n" + strings.Join(entries, "\n") + "\n# ZLink NTP END"
	// 先清理上次写入的配置块，保证修改时间源可重复执行
	cmd := fmt.Sprintf(
		"touch %s && sed -i '/# ZLink NTP BEGIN/,/# ZLink NTP END/d' %s && printf '%%s\\n' %s >> %s",
		shellQuote(conf), shellQuote(conf), shellQuote(block), shellQuote(conf),
	)
	if _, err := runElevated(sess, cmd); err != nil {
		return fmt.Errorf("配置 chrony 时间源失败: %w", err)
	}
	unit := "chronyd"
	if runCommandOutput(sess, "systemctl list-unit-files chrony.service --no-pager 2>/dev/null | grep -q 'chrony.service' && echo yes") == "yes" {
		unit = "chrony"
	}
	if _, err := runElevated(sess, "systemctl enable --now "+unit); err != nil {
		return fmt.Errorf("启用 chrony 服务失败: %w", err)
	}
	// 立即触发一次步进校时（失败不阻断服务启用）
	_, _ = runElevated(sess, "chronyc makestep 2>/dev/null || true")
	return nil
}

func configureTimesyncd(sess *Session, server string) error {
	cmds := []string{
		"mkdir -p /etc/systemd/timesyncd.conf.d",
		fmt.Sprintf("printf '%%s\\n' '[Time]' %s > /etc/systemd/timesyncd.conf.d/99-zlink.conf", shellQuote("NTP="+server)),
		"systemctl daemon-reload",
		"systemctl enable --now systemd-timesyncd",
		"timedatectl set-ntp yes",
	}
	for _, cmd := range cmds {
		if _, err := runElevated(sess, cmd); err != nil {
			return fmt.Errorf("配置 systemd-timesyncd 失败: %w", err)
		}
	}
	return nil
}
