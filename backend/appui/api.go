package appui

import (
	"z-ssh-mygo/backend/internal/api"
	"z-ssh-mygo/backend/internal/terminal"
)

// Client 进程内 API 客户端（复用后端全部路由，无 WebView）。
type Client = api.Client

func NewClient(ssh *terminal.Manager) *Client { return api.NewClient(ssh) }

var (
	DecodeMap = api.DecodeMap
	MapString = api.MapString
	MapSlice  = api.MapSlice
	WithQuery = api.WithQuery
)

func withQuery(path string, params map[string]string) string { return api.WithQuery(path, params) }
