package api

import (
	"net/http"

	"z-ssh-mygo/backend/internal/terminal"
)

// RegisterSSHTimeRoutes 注册系统时间/时区/NTP 路由
func RegisterSSHTimeRoutes(mux *http.ServeMux, sshMgr *terminal.Manager) {
	mux.HandleFunc("/api/ssh/time/info", func(w http.ResponseWriter, r *http.Request) {
		handleSSHTimeInfo(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/time/set-timezone", func(w http.ResponseWriter, r *http.Request) {
		handleSSHTimeSetTimezone(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/time/set-ntp", func(w http.ResponseWriter, r *http.Request) {
		handleSSHTimeSetNTP(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/time/setup-ntp", func(w http.ResponseWriter, r *http.Request) {
		handleSSHTimeSetupNTP(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/time/sync", func(w http.ResponseWriter, r *http.Request) {
		handleSSHTimeSync(w, r, sshMgr)
	})
	mux.HandleFunc("/api/ssh/time/set-datetime", func(w http.ResponseWriter, r *http.Request) {
		handleSSHTimeSetDateTime(w, r, sshMgr)
	})
}

func handleSSHTimeInfo(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	result, err := sshMgr.GetTimeInfo(req.SessionID)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{
		"local_time":                 result.LocalTime,
		"utc_time":                   result.UTCTime,
		"timezone":                   result.Timezone,
		"rtc_in_local_tz":            result.RTCInLocalTZ,
		"ntp_enabled":                result.NTPEnabled,
		"ntp_synced":                 result.NTPSynced,
		"ntp_service":                result.NTPService,
		"ntp_service_installed":      result.NTPServiceInstalled,
		"ntp_servers":                result.NTPServers,
		"last_offset":                result.LastOffset,
		"local_vs_server_offset_sec": result.LocalVsServerOffsetSec,
		"timezones":                  result.Timezones,
		"raw_timedatectl":            result.RawTimedatectl,
		"raw_tracking":               result.RawTracking,
		"can_sudo":                   result.CanSudo,
	})
}

func handleSSHTimeSetTimezone(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Timezone  string `json:"timezone"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	msg, err := sshMgr.SetTimezone(req.SessionID, req.Timezone)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{"message": msg})
}

func handleSSHTimeSetNTP(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Enabled   bool   `json:"enabled"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	msg, err := sshMgr.SetNTPEnabled(req.SessionID, req.Enabled)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{"message": msg})
}

func handleSSHTimeSetupNTP(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Server    string `json:"server"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	msg, err := sshMgr.SetupAutoNTP(req.SessionID, req.Server)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{"message": msg})
}

func handleSSHTimeSync(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	msg, err := sshMgr.SyncTimeNow(req.SessionID)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{"message": msg})
}

func handleSSHTimeSetDateTime(w http.ResponseWriter, r *http.Request, sshMgr *terminal.Manager) {
	if !requirePostMethod(w, r) {
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		DateTime  string `json:"date_time"`
	}
	if !decodeSSHUserBody(w, r, &req) {
		return
	}
	msg, err := sshMgr.SetDateTime(req.SessionID, req.DateTime)
	if err != nil {
		writeSSHUserError(w, err)
		return
	}
	writeSSHUserSuccess(w, map[string]interface{}{"message": msg})
}
