package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"z-ssh-mygo/backend/internal/quickcmd"
)

func registerQuickCommandGroupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/quick-command-groups", handleQuickCommandGroups)
}

func handleQuickCommandGroups(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	switch r.Method {
	case http.MethodGet:
		list, err := quickcmd.ListGroups()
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
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		g, err := quickcmd.CreateGroup(req.Name)
		if err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		syncQuickCommandsToGit()
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"data":    g,
		})

	case http.MethodPut:
		var req struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		if err := quickcmd.UpdateGroup(req.ID, req.Name); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		syncQuickCommandsToGit()
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true})

	case http.MethodDelete:
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		if err := quickcmd.DeleteGroup(id); err != nil {
			writeJSONAPIError(w, 400, err.Error())
			return
		}
		syncQuickCommandsToGit()
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true})

	default:
		writeJSONAPIError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}
