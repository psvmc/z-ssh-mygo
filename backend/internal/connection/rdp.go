package connection

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"z-ssh-mygo/backend/internal/models"
)

func mstscTarget(host string, port int) string {
	if port <= 0 || port == 3389 {
		return host
	}
	return fmt.Sprintf("%s:%d", host, port)
}

func rdpWindowSize() (desktopW, desktopH, winLeft, winTop, winW, winH int) {
	screenW, screenH := screenSize()
	if screenW <= 0 || screenH <= 0 {
		desktopW, desktopH = 1440, 810
		winW, winH = desktopW, desktopH
		winLeft, winTop = 80, 40
		return
	}
	const ratio = 0.88
	winW = int(float64(screenW) * ratio)
	winH = int(float64(screenH) * ratio)
	desktopW, desktopH = winW, winH
	winLeft = (screenW - winW) / 2
	winTop = (screenH - winH) / 2
	if winTop < 0 {
		winTop = 0
	}
	return
}

func writeTempRDPFile(s models.Server, target string) (string, error) {
	desktopW, desktopH, winLeft, winTop, winW, winH := rdpWindowSize()
	content := fmt.Sprintf(
		"screen mode id:i:1\r\n"+
			"desktopwidth:i:%d\r\n"+
			"desktopheight:i:%d\r\n"+
			"winposstr:s:0,3,%d,%d,%d,%d\r\n"+
			"session bpp:i:32\r\n"+
			"displayconnectionbar:i:1\r\n"+
			"full address:s:%s\r\n",
		desktopW, desktopH, winLeft, winTop, winW, winH, target,
	)
	if s.Username != "" {
		content += "username:s:" + s.Username + "\r\n"
	}
	f, err := os.CreateTemp("", "zlink-*.rdp")
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// LaunchRDP 启动系统 RDP 客户端
func LaunchRDP(s models.Server) error {
	target := mstscTarget(s.Host, s.Port)
	desktopW, desktopH, _, _, _, _ := rdpWindowSize()

	switch runtime.GOOS {
	case "windows":
		if s.Username != "" && s.Password != "" {
			termsrv := "TERMSRV/" + s.Host
			cmd := exec.Command("cmdkey", "/generic:"+termsrv, "/user:"+s.Username, "/pass:"+s.Password)
			hideCmdWindow(cmd)
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("写入 RDP 凭据失败: %w", err)
			}
		}
		rdpFile, err := writeTempRDPFile(s, target)
		if err != nil {
			return err
		}
		go func(path string) {
			time.Sleep(15 * time.Second)
			os.Remove(path)
		}(rdpFile)
		return exec.Command("mstsc", rdpFile).Start()

	case "darwin":
		rdpURL := "rdp://full%20address=s:" + target
		if s.Username != "" {
			rdpURL = fmt.Sprintf("rdp://%s@%s", s.Username, target)
		}
		return exec.Command("open", rdpURL).Start()

	default:
		args := []string{
			fmt.Sprintf("/v:%s", target),
			"/cert:ignore",
			fmt.Sprintf("/size:%dx%d", desktopW, desktopH),
		}
		if s.Username != "" {
			args = append(args, "/u:"+s.Username)
		}
		if s.Password != "" {
			args = append(args, "/p:"+s.Password)
		}
		return exec.Command("xfreerdp", args...).Start()
	}
}
