package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"z-ssh-mygo/backend/internal/settings"
	"z-ssh-mygo/backend/internal/servicestat"
)

func registerServiceStatRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/service-stats", handleServiceStats)
}

func handleServiceStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	switch r.Method {
	case http.MethodGet:
		serverID, _ := strconv.ParseInt(r.URL.Query().Get("server_id"), 10, 64)
		if serverID <= 0 {
			writeJSONAPIError(w, 400, "server_id 不能为空")
			return
		}
		list, err := servicestat.ListByServer(serverID)
		if err != nil {
			writeJSONAPIError(w, 500, err.Error())
			return
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"data":    list,
		})

	case http.MethodPost:
		var req struct {
			ServerID int64  `json:"server_id"`
			Name     string `json:"name"`
			Host     string `json:"host"`
			Port     int    `json:"port"`
			Username string `json:"username"`
			Password string `json:"password"`
			Remark   string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		if req.Port <= 0 {
			req.Port = 22
		}
		item, err := servicestat.Create(
			req.ServerID, req.Name, req.Host, req.Port,
			req.Username, req.Password, req.Remark,
		)
		if err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		syncServiceStatsToGit()
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"data":    item,
		})

	case http.MethodPut:
		var req struct {
			ID       int64  `json:"id"`
			ServerID int64  `json:"server_id"`
			Name     string `json:"name"`
			Host     string `json:"host"`
			Port     int    `json:"port"`
			Username string `json:"username"`
			Password string `json:"password"`
			Remark   string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		if req.Port <= 0 {
			req.Port = 22
		}
		if err := servicestat.Update(
			req.ID, req.ServerID, req.Name, req.Host, req.Port,
			req.Username, req.Password, req.Remark,
		); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		syncServiceStatsToGit()
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true})

	case http.MethodDelete:
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		serverID, _ := strconv.ParseInt(r.URL.Query().Get("server_id"), 10, 64)
		if err := servicestat.Delete(id, serverID); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		syncServiceStatsToGit()
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true})

	default:
		writeJSONAPIError(w, 405, "Method not allowed")
	}
}

func syncServiceStatsToGit() {
	s, err := settings.Get()
	if err != nil || s.GitRepo == "" {
		return
	}
	go func() {
		_ = settings.GitSync("push")
	}()
}
