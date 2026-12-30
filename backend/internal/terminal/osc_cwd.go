package terminal

import (
	"bytes"
	"io"
	"net/url"
	"strings"
)

const (
	oscCwdPrefix       = "\x1b]7;"
	maxPendingOscBytes = 8192
)

// shellCwdHookCommand 在 bash 的 PROMPT_COMMAND 中直接内联 printf 上报目录，不依赖外部函数名，
// 即使将来环境变化也不会出现 command not found。zsh 分支放在 eval 字符串中执行，避免 dash/sh 解析数组语法。
// PTY 关闭回显时提交命令的换行可能不可见。仅在安装结束时输出一次 CRLF，避免两个提示符连在同一行。
const shellCwdHookCommand = `stty -echo; __zlink_pwd(){ printf '\033]7;%s\007' "$PWD"; }; PROMPT_COMMAND='printf "\033]7;%s\007" "$PWD"'${PROMPT_COMMAND:+";$PROMPT_COMMAND"}; [ -n "$ZSH_VERSION" ] && eval 'precmd_functions+=("__zlink_pwd")' 2>/dev/null; printf '\r\n'; stty echo`

// writeShellCwdHook 在会话刚创建、尚未暴露给用户输入前同步写入钩子命令。
// 配合 RequestPty 初始 ECHO=0，安装命令不会被 tty 回显；末尾 stty echo 恢复交互回显。
func writeShellCwdHook(stdin io.Writer) error {
	return writeAll(stdin, []byte(shellCwdHookCommand+"\n"))
}

var oscCwdSeqPrefix = []byte(oscCwdPrefix)

// consumeOscCwd 从 PTY 输出流中剥离 OSC 7 序列并解析其中的路径，支持序列跨 chunk 分割。
// 返回本次可转发的字节、未闭合序列的暂存尾部，以及本次解析出的路径列表。
func consumeOscCwd(remain, data []byte) (clean, nextRemain []byte, paths []string) {
	buf := make([]byte, 0, len(remain)+len(data))
	buf = append(buf, remain...)
	buf = append(buf, data...)

	for len(buf) > 0 {
		idx := bytes.Index(buf, oscCwdSeqPrefix)
		if idx < 0 {
			keep := trailingPartialPrefixLen(buf, oscCwdSeqPrefix)
			safe := len(buf) - keep
			clean = append(clean, buf[:safe]...)
			nextRemain = append([]byte(nil), buf[safe:]...)
			return clean, nextRemain, paths
		}

		// 完整前缀之前的普通字节直接转发（但要注意整段尾部是否有未闭合前缀，此处完整前缀已定位，前半段直接转发即可）
		clean = append(clean, buf[:idx]...)
		rest := buf[idx+len(oscCwdSeqPrefix):]
		belIdx := bytes.IndexByte(rest, '\x07')
		stIdx := bytes.Index(rest, []byte("\x1b\\"))

		termLen := 0
		payloadEnd := -1
		switch {
		case belIdx >= 0 && (stIdx < 0 || belIdx < stIdx):
			payloadEnd = belIdx
			termLen = 1
		case stIdx >= 0:
			payloadEnd = stIdx
			termLen = 2
		}

		if payloadEnd < 0 {
			// 未找到结束符：序列过长视为异常字节直接放行，避免吞掉后续正常终端输出
			if len(rest) > maxPendingOscBytes {
				clean = append(clean, oscCwdSeqPrefix...)
				buf = rest
				continue
			}
			nextRemain = append([]byte(nil), buf[idx:]...)
			return clean, nextRemain, paths
		}

		payload := string(rest[:payloadEnd])
		if p := parseOsc7Path(payload); p != "" {
			paths = append(paths, p)
		}
		buf = rest[payloadEnd+termLen:]
	}
	return clean, nextRemain, paths
}

// trailingPartialPrefixLen 返回 buf 末尾属于 target 前缀的字节数（用于处理跨包的半条转义序列）。
func trailingPartialPrefixLen(buf, target []byte) int {
	maxCheck := len(target) - 1
	if len(buf) < maxCheck {
		maxCheck = len(buf)
	}
	for n := maxCheck; n > 0; n-- {
		if bytes.Equal(buf[len(buf)-n:], target[:n]) {
			return n
		}
	}
	return 0
}

// parseOsc7Path 支持两种格式：OSC 7;file://host/path 或私有简式 OSC 7;/abs/path。
func parseOsc7Path(payload string) string {
	if strings.HasPrefix(payload, "file://") {
		rest := strings.TrimPrefix(payload, "file://")
		slash := strings.IndexByte(rest, '/')
		if slash < 0 {
			return ""
		}
		p, err := url.PathUnescape(rest[slash:])
		if err != nil {
			return rest[slash:]
		}
		return p
	}
	if strings.HasPrefix(payload, "/") {
		return payload
	}
	return ""
}
