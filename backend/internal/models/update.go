package models

// UpdateCheckResult 检查更新结果，供 HTTP API 返回。
type UpdateCheckResult struct {
	Skipped        bool   `json:"skipped,omitempty"`
	Available      bool   `json:"available"`
	Enabled        bool   `json:"enabled"`
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	ReleaseName    string `json:"releaseName,omitempty"`
	Notes          string `json:"notes,omitempty"`
	ReleaseURL     string `json:"releaseURL,omitempty"`
}
