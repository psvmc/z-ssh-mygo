package terminal

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// SystemUser 远程系统用户信息
type SystemUser struct {
	Name     string   `json:"name"`
	UID      int      `json:"uid"`
	GID      int      `json:"gid"`
	Home     string   `json:"home"`
	Shell    string   `json:"shell"`
	Groups   []string `json:"groups"`
	Status   string   `json:"status"` // active | locked | no_password | unknown
	IsSystem bool     `json:"is_system"`
	IsSudo   bool     `json:"is_sudo"`
}

// SystemGroup 远程系统用户组信息
type SystemGroup struct {
	Name    string   `json:"name"`
	GID     int      `json:"gid"`
	Members []string `json:"members"`
}

// SystemUsersResult 用户管理列表数据
type SystemUsersResult struct {
	Users   []SystemUser  `json:"users"`
	Groups  []SystemGroup `json:"groups"`
	CanSudo bool          `json:"can_sudo"`
}

// AddSystemUserRequest 新建系统用户请求
type AddSystemUserRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	Shell      string `json:"shell"`
	Home       string `json:"home"`
	CreateHome bool   `json:"create_home"`
	Groups     string `json:"groups"`
}

// UpdateSystemUserRequest 修改系统用户请求
type UpdateSystemUserRequest struct {
	Username string `json:"username"`
	Action   string `json:"action"` // lock | unlock | set_shell | set_password | add_group | remove_group | set_groups
	Value    string `json:"value"`
}

var (
	validSystemUsername = regexp.MustCompile(`^[a-z_][a-z0-9_-]*\$?$`)
	validSystemGroup    = regexp.MustCompile(`^[a-z_][a-z0-9_-]*$`)
	validSafePath       = regexp.MustCompile(`^/[a-zA-Z0-9_./+-]+$`)
)

func validateSystemUsername(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 32 || !validSystemUsername.MatchString(name) {
		return fmt.Errorf("用户名无效（需以小写字母或下划线开头，仅含小写字母、数字、下划线、连字符）")
	}
	return nil
}

func validateSystemGroupName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 32 || !validSystemGroup.MatchString(name) {
		return fmt.Errorf("用户组名称无效")
	}
	return nil
}

func validateSafePath(p, label string) error {
	p = strings.TrimSpace(p)
	if p == "" || len(p) > 256 || !validSafePath.MatchString(p) || strings.Contains(p, "..") {
		return fmt.Errorf("%s无效", label)
	}
	return nil
}

func validateUserPassword(password string) error {
	if password == "" || len(password) > 128 || strings.ContainsAny(password, "\r\n") {
		return fmt.Errorf("密码无效（不能为空或包含换行，长度不超过 128）")
	}
	return nil
}

func normalizeGroupList(groups string) string {
	var cleaned []string
	seen := make(map[string]bool)
	for _, g := range strings.Split(groups, ",") {
		g = strings.TrimSpace(g)
		if g == "" || seen[g] {
			continue
		}
		seen[g] = true
		cleaned = append(cleaned, g)
	}
	return strings.Join(cleaned, ",")
}

func validateGroupList(groups string) error {
	for _, g := range strings.Split(groups, ",") {
		if err := validateSystemGroupName(g); err != nil {
			return err
		}
	}
	return nil
}

// GetSystemUsers 读取远程 /etc/passwd、/etc/group 与密码状态
func (m *Manager) GetSystemUsers(sessionID string) (*SystemUsersResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	return readSystemUsers(sess)
}

func readSystemUsers(sess *Session) (*SystemUsersResult, error) {
	passwdOut, err := readRemoteEtc(sess, "getent passwd", "/etc/passwd")
	if err != nil {
		return nil, fmt.Errorf("读取用户列表失败: %w", err)
	}
	groupOut, err := readRemoteEtc(sess, "getent group", "/etc/group")
	if err != nil {
		return nil, fmt.Errorf("读取用户组列表失败: %w", err)
	}

	groups := parseSystemGroups(groupOut)
	groupsByUser := make(map[string][]string)
	groupNameByGID := make(map[int]string, len(groups))
	isSudoGroup := make(map[string]bool)
	for _, g := range groups {
		groupNameByGID[g.GID] = g.Name
		if g.Name == "sudo" || g.Name == "wheel" {
			isSudoGroup[g.Name] = true
		}
		for _, member := range g.Members {
			groupsByUser[member] = append(groupsByUser[member], g.Name)
		}
	}
	for name := range groupsByUser {
		sort.Strings(groupsByUser[name])
	}

	shadowStatus := parseShadowStatuses(readShadowBestEffort(sess))
	users := parseSystemUsers(passwdOut, groupsByUser, shadowStatus, groupNameByGID, isSudoGroup)
	enrichGroupMembersWithPrimaryUsers(groups, users)

	_, canSudoErr := sess.RunCommand("sudo -n true")
	return &SystemUsersResult{
		Users:   users,
		Groups:  groups,
		CanSudo: canSudoErr == nil,
	}, nil
}

// enrichGroupMembersWithPrimaryUsers Linux 不会把主组用户写入 /etc/group 第 4 列，
// 需要根据 /etc/passwd 的 GID 补齐主组成员
func enrichGroupMembersWithPrimaryUsers(groups []SystemGroup, users []SystemUser) {
	usersByGID := make(map[int][]string)
	for _, u := range users {
		usersByGID[u.GID] = append(usersByGID[u.GID], u.Name)
	}
	for i := range groups {
		seen := make(map[string]bool, len(groups[i].Members))
		for _, m := range groups[i].Members {
			seen[m] = true
		}
		for _, name := range usersByGID[groups[i].GID] {
			if !seen[name] {
				groups[i].Members = append(groups[i].Members, name)
				seen[name] = true
			}
		}
		sort.Strings(groups[i].Members)
	}
}

func readRemoteEtc(sess *Session, cmd, fallbackPath string) (string, error) {
	out, err := sess.RunCommand(cmd)
	if err == nil && strings.TrimSpace(out) != "" {
		return out, nil
	}
	return sess.RunCommand("cat " + shellQuote(fallbackPath))
}

// readShadowBestEffort 尽力读取 /etc/shadow，绝不触发交互式密码提示
func readShadowBestEffort(sess *Session) string {
	if out, err := sess.RunCommand("getent shadow"); err == nil && strings.TrimSpace(out) != "" {
		return out
	}
	if out, err := sess.RunCommand("sudo -n -p '' getent shadow"); err == nil && strings.TrimSpace(out) != "" {
		return out
	}
	if sess.getSudoPassword() != "" {
		if out, err := runElevated(sess, "getent shadow"); err == nil && strings.TrimSpace(out) != "" {
			return out
		}
	}
	return ""
}

func parseSystemUsers(out string, groupsByUser map[string][]string, shadowStatus map[string]string, groupNameByGID map[int]string, sudoGroups map[string]bool) []SystemUser {
	var users []SystemUser
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ":")
		if len(fields) < 7 {
			continue
		}
		uid, err := strconv.Atoi(fields[2])
		if err != nil {
			continue
		}
		gid, _ := strconv.Atoi(fields[3])
		name := fields[0]
		status := shadowStatus[name]
		if status == "" {
			status = "unknown"
		}
		groups := append([]string{}, groupsByUser[name]...)
		if primary := groupNameByGID[gid]; primary != "" && !containsString(groups, primary) {
			groups = append(groups, primary)
		}
		sort.Strings(groups)
		isSudo := false
		for _, g := range groups {
			if sudoGroups[g] {
				isSudo = true
				break
			}
		}
		users = append(users, SystemUser{
			Name:     name,
			UID:      uid,
			GID:      gid,
			Home:     fields[5],
			Shell:    fields[6],
			Groups:   groups,
			Status:   status,
			IsSystem: uid < 1000,
			IsSudo:   isSudo,
		})
	}
	// 状态正常的用户排在前面，同状态内按 UID 升序
	sort.Slice(users, func(i, j int) bool {
		ri, rj := userStatusRank(users[i].Status), userStatusRank(users[j].Status)
		if ri != rj {
			return ri < rj
		}
		if users[i].UID == users[j].UID {
			return users[i].Name < users[j].Name
		}
		return users[i].UID < users[j].UID
	})
	return users
}

func containsString(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func userStatusRank(status string) int {
	switch status {
	case "active":
		return 0
	case "no_password":
		return 1
	case "locked":
		return 2
	default:
		return 3
	}
}

func parseSystemGroups(out string) []SystemGroup {
	var groups []SystemGroup
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ":")
		if len(fields) < 4 {
			continue
		}
		gid, err := strconv.Atoi(fields[2])
		if err != nil {
			continue
		}
		members := []string{}
		for _, m := range strings.Split(fields[3], ",") {
			m = strings.TrimSpace(m)
			if m != "" {
				members = append(members, m)
			}
		}
		groups = append(groups, SystemGroup{Name: fields[0], GID: gid, Members: members})
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].GID == groups[j].GID {
			return groups[i].Name < groups[j].Name
		}
		return groups[i].GID < groups[j].GID
	})
	return groups
}

func parseShadowStatuses(out string) map[string]string {
	status := make(map[string]string)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ":")
		if len(fields) < 2 {
			continue
		}
		pwd := fields[1]
		switch {
		case pwd == "":
			status[fields[0]] = "no_password"
		case strings.HasPrefix(pwd, "!") || strings.HasPrefix(pwd, "*"):
			status[fields[0]] = "locked"
		default:
			status[fields[0]] = "active"
		}
	}
	return status
}

// AddSystemUser 创建系统用户，必要时自动通过 sudo 提权
func (m *Manager) AddSystemUser(sessionID string, req AddSystemUserRequest) (string, error) {
	if err := validateSystemUsername(req.Username); err != nil {
		return "", err
	}
	shell := strings.TrimSpace(req.Shell)
	if shell == "" {
		shell = "/bin/bash"
	}
	if err := validateSafePath(shell, "登录 Shell"); err != nil {
		return "", err
	}
	parts := []string{"useradd"}
	if req.CreateHome {
		parts = append(parts, "-m")
	}
	parts = append(parts, "-s", shell)
	if home := strings.TrimSpace(req.Home); home != "" {
		if err := validateSafePath(home, "主目录"); err != nil {
			return "", err
		}
		parts = append(parts, "-d", home)
	}
	if groups := normalizeGroupList(req.Groups); groups != "" {
		if err := validateGroupList(groups); err != nil {
			return "", err
		}
		parts = append(parts, "-G", groups)
	}
	parts = append(parts, req.Username)

	if _, err := m.RunElevatedCommand(sessionID, buildShellCommand(parts...)); err != nil {
		return "", fmt.Errorf("创建用户失败: %w", err)
	}
	if req.Password != "" {
		if _, err := m.SetSystemUserPassword(sessionID, req.Username, req.Password); err != nil {
			return "", fmt.Errorf("用户已创建，但设置密码失败: %w", err)
		}
	}
	return fmt.Sprintf("用户 %s 已创建", req.Username), nil
}

// DeleteSystemUser 删除系统用户，禁止删除 root 和当前登录用户
func (m *Manager) DeleteSystemUser(sessionID, username string, removeHome bool) (string, error) {
	if err := validateSystemUsername(username); err != nil {
		return "", err
	}
	if username == "root" {
		return "", fmt.Errorf("禁止删除 root 用户")
	}
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	if username == sess.ServerUser {
		return "", fmt.Errorf("禁止删除当前登录用户 %s", username)
	}
	parts := []string{"userdel"}
	if removeHome {
		parts = append(parts, "-r")
	}
	parts = append(parts, username)
	if _, err := runElevated(sess, buildShellCommand(parts...)); err != nil {
		return "", fmt.Errorf("删除用户失败: %w", err)
	}
	return fmt.Sprintf("用户 %s 已删除", username), nil
}

// SetSystemUserPassword 通过 chpasswd + 临时文件设置密码，避免密码出现在命令行参数中
func (m *Manager) SetSystemUserPassword(sessionID, username, password string) (string, error) {
	if err := validateSystemUsername(username); err != nil {
		return "", err
	}
	if err := validateUserPassword(password); err != nil {
		return "", err
	}
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	tmpPath, err := uploadTempRemoteFile(sess, []byte(username+":"+password+"\n"))
	if err != nil {
		return "", err
	}
	defer func() {
		_ = sess.SFTP.Remove(tmpPath)
	}()
	if _, err := runElevated(sess, "chpasswd < "+shellQuote(tmpPath)); err != nil {
		return "", fmt.Errorf("设置密码失败: %w", err)
	}
	return fmt.Sprintf("用户 %s 密码已更新", username), nil
}

// UpdateSystemUser 执行锁定、解锁、修改 Shell、修改密码、调整用户组等操作
func (m *Manager) UpdateSystemUser(sessionID string, req UpdateSystemUserRequest) (string, error) {
	if err := validateSystemUsername(req.Username); err != nil {
		return "", err
	}
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(req.Value)

	var cmd string
	switch req.Action {
	case "lock":
		if req.Username == sess.ServerUser || req.Username == "root" {
			return "", fmt.Errorf("禁止锁定 root 或当前登录用户")
		}
		cmd = buildShellCommand("passwd", "-l", req.Username)
	case "unlock":
		cmd = buildShellCommand("passwd", "-u", req.Username)
	case "set_shell":
		if err := validateSafePath(value, "登录 Shell"); err != nil {
			return "", err
		}
		cmd = buildShellCommand("chsh", "-s", value, req.Username)
	case "set_password":
		return m.SetSystemUserPassword(sessionID, req.Username, value)
	case "add_group":
		if err := validateSystemGroupName(value); err != nil {
			return "", err
		}
		cmd = buildShellCommand("usermod", "-aG", value, req.Username)
	case "remove_group":
		if err := validateSystemGroupName(value); err != nil {
			return "", err
		}
		cmd = buildShellCommand("gpasswd", "-d", req.Username, value)
	case "set_groups":
		groups := normalizeGroupList(value)
		if groups != "" {
			if err := validateGroupList(groups); err != nil {
				return "", err
			}
		} else {
			groups = `""`
		}
		cmd = "usermod -G " + groups + " " + shellQuote(req.Username)
	default:
		return "", fmt.Errorf("不支持的操作: %s", req.Action)
	}

	if _, err := runElevated(sess, cmd); err != nil {
		return "", fmt.Errorf("操作失败: %w", err)
	}
	return "操作成功", nil
}

// AddSystemGroup 创建系统用户组
func (m *Manager) AddSystemGroup(sessionID, name string) (string, error) {
	if err := validateSystemGroupName(name); err != nil {
		return "", err
	}
	if _, err := m.RunElevatedCommand(sessionID, buildShellCommand("groupadd", name)); err != nil {
		return "", fmt.Errorf("创建用户组失败: %w", err)
	}
	return fmt.Sprintf("用户组 %s 已创建", name), nil
}

// DeleteSystemGroup 删除系统用户组，禁止删除核心组
func (m *Manager) DeleteSystemGroup(sessionID, name string) (string, error) {
	if err := validateSystemGroupName(name); err != nil {
		return "", err
	}
	if name == "root" || name == "sudo" || name == "wheel" {
		return "", fmt.Errorf("禁止删除系统核心组 %s", name)
	}
	if _, err := m.RunElevatedCommand(sessionID, buildShellCommand("groupdel", name)); err != nil {
		return "", fmt.Errorf("删除用户组失败: %w", err)
	}
	return fmt.Sprintf("用户组 %s 已删除", name), nil
}
