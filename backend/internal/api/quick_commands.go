package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"z-ssh-mygo/backend/internal/quickcmd"
	"z-ssh-mygo/backend/internal/settings"
)

func registerQuickCommandRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/quick-commands/reorder", handleQuickCommandsReorder)
	mux.HandleFunc("/api/quick-commands", handleQuickCommands)
}

func handleQuickCommands(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	switch r.Method {
	case http.MethodGet:
		list, err := quickcmd.List()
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
			GroupID int64  `json:"group_id"`
			Name    string `json:"name"`
			Command string `json:"command"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		c, err := quickcmd.Create(req.GroupID, req.Name, req.Command)
		if err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		syncQuickCommandsToGit()
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"data":    c,
		})

	case http.MethodPut:
		var req struct {
			ID      int64  `json:"id"`
			GroupID int64  `json:"group_id"`
			Name    string `json:"name"`
			Command string `json:"command"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		if err := quickcmd.Update(req.ID, req.GroupID, req.Name, req.Command); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		syncQuickCommandsToGit()
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true})

	case http.MethodDelete:
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		if err := quickcmd.Delete(id); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		syncQuickCommandsToGit()
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true})

	default:
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func handleQuickCommandsReorder(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method != http.MethodPost {
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var req struct {
		GroupID int64   `json:"group_id"`
		IDs     []int64 `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONAPIError(w, 400, err.Error())
		return
	}
	if err := quickcmd.ReorderInGroup(req.GroupID, req.IDs); err != nil {
		writeJSONAPIError(w, 400, err.Error())
		return
	}
	syncQuickCommandsToGit()
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true})
}

func syncQuickCommandsToGit() {
	s, err := settings.Get()
	if err != nil || s.GitRepo == "" {
		return
	}
	go func() {
		_ = settings.GitSync("push")
	}()
}
