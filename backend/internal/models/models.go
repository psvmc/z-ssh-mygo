package models

// ServerGroup 服务器分组
type ServerGroup struct {
	ID       int64         `json:"id"`
	Name     string        `json:"name"`
	ParentID int64         `json:"parent_id"`
	Children []ServerGroup `json:"children,omitempty"`
}

// Server 服务器信息
type Server struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Password   string `json:"password,omitempty"`
	PrivateKey string `json:"private_key,omitempty"`
	AuthMethod string `json:"auth_method,omitempty"` // password | key（SSH）
	Type       string `json:"type"`
	GroupID    int64  `json:"group_id"`
	CreatedAt  string `json:"created_at"`
}

// ServerListItem 列表展示用（含分组名）
type ServerListItem struct {
	Server
	GroupName string `json:"group_name"`
}

// ServerExportItem Excel 导出用（含凭据）
type ServerExportItem struct {
	ID         int64  `json:"id"`
	GroupName  string `json:"group_name"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	AuthMethod string `json:"auth_method"`
	Password   string `json:"password"`
	PrivateKey string `json:"private_key,omitempty"`
}

// ConnectionLog 连接日志
type ConnectionLog struct {
	ID          int64  `json:"id"`
	ServerID    int64  `json:"server_id"`
	ServerName  string `json:"server_name"`
	Host        string `json:"host"`
	Type        string `json:"type"`
	Status      string `json:"status"`
	Message     string `json:"message"`
	ConnectedAt string `json:"connected_at"`
}

// ServerStatus 服务器状态
type ServerStatus struct {
	ID        int64  `json:"id"`
	GroupName string `json:"group_name"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Message   string `json:"message"`
}

// ServerStatusTarget 状态检测目标
type ServerStatusTarget struct {
	ID        int64
	Name      string
	Host      string
	Port      int
	Type      string
	GroupName string
}
