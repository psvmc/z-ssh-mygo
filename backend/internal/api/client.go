package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"z-ssh-mygo/backend/internal/terminal"
)

// Client 以进程内方式调用后端全部 HTTP API，不启动网络监听，也不依赖 WebView。
type Client struct {
	mux *http.ServeMux
	SSH *terminal.Manager
}

// NewClient 创建进程内 API 客户端。
func NewClient(ssh *terminal.Manager) *Client {
	mux := http.NewServeMux()
	Register(mux, ssh)
	return &Client{mux: mux, SSH: ssh}
}

// Do 执行 API 调用并返回原始响应；非 2xx 或 success=false 时返回带服务端消息的错误。
func (c *Client) Do(method, path string, body any) ([]byte, error) {
	var r io.Reader
	if body != nil {
		switch v := body.(type) {
		case []byte:
			r = bytes.NewReader(v)
		case string:
			r = strings.NewReader(v)
		default:
			raw, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			r = bytes.NewReader(raw)
		}
	}
	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.DoRequest(req)
}

// DoRequest 执行一个已构造的 HTTP 请求，直接交给内部路由，不经过网络。
func (c *Client) DoRequest(req *http.Request) ([]byte, error) {
	rec := httptest.NewRecorder()
	c.mux.ServeHTTP(rec, req)
	raw := rec.Body.Bytes()
	if rec.Code >= http.StatusBadRequest {
		var errBody struct {
			Error   string `json:"error"`
			Message string `json:"message"`
			Sudo    bool   `json:"sudo_password_required"`
			Data    any    `json:"data"`
		}
		_ = json.Unmarshal(raw, &errBody)
		msg := errBody.Error
		if msg == "" {
			msg = errBody.Message
		}
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", rec.Code)
		}
		err := fmt.Errorf("%s", msg)
		if errBody.Sudo {
			return raw, &SudoError{Err: err, Data: errBody.Data}
		}
		return raw, err
	}
	var envelope struct {
		Success *bool  `json:"success"`
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &envelope) == nil && envelope.Success != nil && !*envelope.Success {
		msg := envelope.Error
		if msg == "" {
			msg = envelope.Message
		}
		if msg == "" {
			msg = "操作失败"
		}
		return raw, fmt.Errorf("%s", msg)
	}
	return raw, nil
}

// Call 执行 API 并把响应 JSON 解码到 out。
func (c *Client) Call(method, path string, body, out any) error {
	raw, err := c.Do(method, path, body)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (c *Client) Get(path string, out any) error   { return c.Call(http.MethodGet, path, nil, out) }
func (c *Client) Post(path string, body, out any) error { return c.Call(http.MethodPost, path, body, out) }
func (c *Client) Put(path string, body, out any) error  { return c.Call(http.MethodPut, path, body, out) }
func (c *Client) Delete(path string, out any) error     { return c.Call(http.MethodDelete, path, nil, out) }

// WithQuery 把参数附加到 API 路径。
func WithQuery(path string, params map[string]string) string {
	if len(params) == 0 {
		return path
	}
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	if strings.Contains(path, "?") {
		return path + "&" + q.Encode()
	}
	return path + "?" + q.Encode()
}

// SudoError 表示远程命令需要 sudo 密码。
type SudoError struct {
	Err  error
	Data any
}

func (e *SudoError) Error() string { return e.Err.Error() }
func (e *SudoError) Unwrap() error { return e.Err }

// DecodeMap 把响应解析为通用 map。
func DecodeMap(raw []byte) map[string]any {
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return m
}

// MapString 从 map 中读取字符串字段。
func MapString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return fmt.Sprintf("%.0f", x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}

// MapSlice 从 map 中读取对象数组。
func MapSlice(m map[string]any, key string) []map[string]any {
	if m == nil {
		return nil
	}
	arr, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, item := range arr {
		if obj, ok := item.(map[string]any); ok {
			out = append(out, obj)
		}
	}
	return out
}
