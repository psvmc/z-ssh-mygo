package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"z-ssh-mygo/backend/internal/terminal"
)

// RegisterIptablesRoutes 注册防火墙相关路由
func RegisterIptablesRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/iptables-list", func(w http.ResponseWriter, r *http.Request) {
		handleIptablesList(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/iptables-add", func(w http.ResponseWriter, r *http.Request) {
		handleIptablesAdd(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/iptables-delete", func(w http.ResponseWriter, r *http.Request) {
		handleIptablesDelete(w, r, sshMgr)
	})
}

type iptablesRule struct {
	Num         int    `json:"num"`
	Chain       string `json:"chain"`
	Target      string `json:"target"`
	Protocol    string `json:"protocol"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Port        string `json:"port"`
	Extra       string `json:"extra"`
}

var iptablesLineRe = regexp.MustCompile(`^\s*(\d+)\s+(\S+)\s+(\S+)\s+(\S+)\s+(\S+)\s+(\S+)\s*(.*)`)

func handleIptablesList(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Table     string `json:"table"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	sess, err := sshMgr.GetSession(req.SessionID)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	table := req.Table
	if table == "" {
		table = "filter"
	}

	// 获取 iptables 规则（带行号）
	cmd := fmt.Sprintf("iptables -t %s -L -n -v --line-numbers 2>/dev/null", table)
	output, err := sess.RunCommand(cmd)
	if err != nil {
		writeJSONAPIError(w, http.StatusInternalServerError, "获取防火墙规则失败: "+err.Error())
		return
	}

	lines := strings.Split(string(output), "\n")
	var rules []iptablesRule
	currentChain := ""

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// 检测链头: Chain INPUT (policy ACCEPT)
		if strings.HasPrefix(line, "Chain ") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				currentChain = parts[1]
			}
			continue
		}

		// 跳过表头
		if strings.HasPrefix(line, "pkts") || strings.HasPrefix(line, "num") {
			continue
		}

		// 解析规则行
		// iptables -L -v --line-numbers 格式:
		// num pkts bytes target prot opt in out source destination [extra]
		parts := strings.Fields(line)
		if len(parts) < 10 {
			continue
		}

		// 解析行号
		num := 0
		fmt.Sscanf(parts[0], "%d", &num)
		if num == 0 {
			continue
		}

		rule := iptablesRule{
			Num:         num,
			Chain:       currentChain,
			Target:      parts[3],
			Protocol:    parts[4],
			Source:      parts[8],
			Destination: parts[9],
		}

		// 提取端口和额外参数
		if len(parts) > 10 {
			extra := strings.Join(parts[10:], " ")
			rule.Extra = extra
			// 尝试提取端口信息
			if idx := strings.Index(extra, "dpt:"); idx >= 0 {
				portStr := extra[idx+4:]
				if spaceIdx := strings.Index(portStr, " "); spaceIdx >= 0 {
					rule.Port = portStr[:spaceIdx]
				} else {
					rule.Port = portStr
				}
			} else if idx := strings.Index(extra, "dpts:"); idx >= 0 {
				portStr := extra[idx+5:]
				if spaceIdx := strings.Index(portStr, " "); spaceIdx >= 0 {
					rule.Port = portStr[:spaceIdx]
				} else {
					rule.Port = portStr
				}
			}
		}

		rules = append(rules, rule)
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"rules":   rules,
	})
}

func handleIptablesAdd(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req struct {
		SessionID  string `json:"session_id"`
		Table      string `json:"table"`
		Chain      string `json:"chain"`
		Target     string `json:"target"`
		Protocol   string `json:"protocol"`
		Source     string `json:"source"`
		Port       string `json:"port"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	sess, err := sshMgr.GetSession(req.SessionID)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	table := req.Table
	if table == "" {
		table = "filter"
	}
	chain := req.Chain
	if chain == "" {
		chain = "INPUT"
	}
	target := req.Target
	if target == "" {
		target = "ACCEPT"
	}

	// 构建 iptables 命令
	cmd := fmt.Sprintf("iptables -t %s -A %s", table, chain)
	if req.Protocol != "" && req.Protocol != "all" {
		cmd += fmt.Sprintf(" -p %s", req.Protocol)
	}
	if req.Source != "" {
		cmd += fmt.Sprintf(" -s %s", req.Source)
	}
	if req.Port != "" {
		cmd += fmt.Sprintf(" --dport %s", req.Port)
	}
	cmd += fmt.Sprintf(" -j %s", target)

	_, err = sess.RunCommand(cmd)
	if err != nil {
		writeJSONAPIError(w, http.StatusInternalServerError, "添加规则失败: "+err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
	})
}

func handleIptablesDelete(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if r.Method != http.MethodPost {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Table     string `json:"table"`
		Chain     string `json:"chain"`
		RuleNum   int    `json:"rule_num"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	sess, err := sshMgr.GetSession(req.SessionID)
	if err != nil {
		writeJSONAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	table := req.Table
	if table == "" {
		table = "filter"
	}

	// 删除指定规则
	cmd := fmt.Sprintf("iptables -t %s -D %s %d", table, req.Chain, req.RuleNum)
	_, err = sess.RunCommand(cmd)
	if err != nil {
		writeJSONAPIError(w, http.StatusInternalServerError, "删除规则失败: "+err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
	})
}
