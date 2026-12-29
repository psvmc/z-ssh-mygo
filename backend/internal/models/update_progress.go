package models

// UpdateDownloadProgress 更新下载进度，供 HTTP 轮询。
type UpdateDownloadProgress struct {
	Active   bool    `json:"active"`
	Stage    string  `json:"stage"` // idle | downloading | verifying
	Written  int64   `json:"written"`
	Total    int64   `json:"total"`
	Rate     float64 `json:"rate"`
}
