//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	syncthingGUIAddr = "127.0.0.1:8384"
	syncthingAPIURL  = "http://" + syncthingGUIAddr
	defaultFolderID  = "starsync-shared"
)

type hubEntry struct {
	ID      string
	Address string
}

type xmlConfig struct {
	GUI struct {
		APIKey string `xml:"apikey"`
	} `xml:"gui"`
}

type syncthingRunner struct {
	exeDir       string
	dataDir      string
	coreExe      string
	hubsFile     string
	chosenDir    string
	hasChosenDir bool

	mu              sync.Mutex
	cmd             *exec.Cmd
	cmdDone         chan struct{}
	cmdErr          error
	jobHandle       uintptr
	apiKey          string
	client          *http.Client
	unsharedDevices map[string]bool
}

func newSyncthingRunner(exeDir string) *syncthingRunner {
	coreDir := filepath.Join(exeDir, "core")
	coreExe := filepath.Join(coreDir, "syncthing.exe")
	if _, err := os.Stat(coreExe); err == nil {
		hidePath(coreDir)
	} else {
		coreExe = filepath.Join(exeDir, "syncthing.exe")
	}
	return &syncthingRunner{
		exeDir:          exeDir,
		dataDir:         filepath.Join(exeDir, "data"),
		coreExe:         coreExe,
		hubsFile:        filepath.Join(exeDir, "hubs.txt"),
		client:          &http.Client{Timeout: 5 * time.Second},
		unsharedDevices: make(map[string]bool),
	}
}

func hidePath(path string) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	attrs, err := syscall.GetFileAttributes(p)
	if err != nil {
		return
	}
	if attrs&syscall.FILE_ATTRIBUTE_HIDDEN == 0 {
		_ = syscall.SetFileAttributes(p, attrs|syscall.FILE_ATTRIBUTE_HIDDEN)
	}
}

func (s *syncthingRunner) start(ctx context.Context, openUIOnReady bool) error {
	if _, err := os.Stat(s.coreExe); err != nil {
		return fmt.Errorf("未找到核心组件 syncthing.exe，请确保 core 目录完整: %w", err)
	}
	if err := os.MkdirAll(s.dataDir, 0755); err != nil {
		return err
	}

	configPath := filepath.Join(s.dataDir, "config.xml")
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		dir, ok := pickFolder("请选择 StarSync 同步文件夹（用于存放和同步共享文件）")
		if !ok || strings.TrimSpace(dir) == "" {
			return fmt.Errorf("未选择同步文件夹，已取消初始化")
		}
		s.chosenDir = filepath.Clean(dir)
		s.hasChosenDir = true
		genCmd := exec.Command(s.coreExe, "generate", "--home="+s.dataDir)
		genCmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
		if out, err := genCmd.CombinedOutput(); err != nil {
			return fmt.Errorf("初始化配置失败: %v (%s)", err, string(out))
		}
	}

	apiKey, err := readAPIKey(configPath)
	if err != nil {
		return fmt.Errorf("读取 API Key 失败: %w", err)
	}
	s.apiKey = apiKey

	cmd := exec.Command(s.coreExe, "serve", "--no-browser", "--no-upgrade", "--home="+s.dataDir)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 syncthing.exe 失败: %w", err)
	}

	cmdDone := make(chan struct{})
	s.mu.Lock()
	s.cmd = cmd
	s.cmdDone = cmdDone
	s.cmdErr = nil
	s.mu.Unlock()

	// Bind syncthing.exe to a kill-on-close Job Object so it can never become
	// an orphan (e.g. if StarSync is force-killed from Task Manager)
	s.jobHandle = newKillOnCloseJob()
	assignProcessToJob(s.jobHandle, cmd)

	go func() {
		waitErr := cmd.Wait()
		s.mu.Lock()
		s.cmdErr = waitErr
		s.mu.Unlock()
		close(cmdDone)
	}()

	go func() {
		myID, err := s.waitUntilReady(ctx, cmdDone)
		if err != nil {
			if ctx.Err() == nil {
				go showMessageBox("StarSync-LAN 启动异常", err.Error())
			}
			return
		}
		hubs, invalidHubs := readHubEntries(s.hubsFile)
		if len(invalidHubs) > 0 {
			go showMessageBox("hubs.txt 格式警告", "以下中心节点 ID 格式无效，已自动跳过：\n"+strings.Join(invalidHubs, "\n"))
		}
		isHub := false
		for _, h := range hubs {
			if strings.EqualFold(h.ID, myID) {
				isHub = true
				break
			}
		}
		if err := s.applyStarSyncConfig(myID, hubs, isHub); err != nil && ctx.Err() == nil {
			go showMessageBox("StarSync-LAN 配置失败", "应用星型拓扑配置失败: "+err.Error())
		}
		if isHub {
			// Recover devices that were accepted but never got folders shared
			// (e.g. the process exited between the two API calls before restart)
			s.seedUnsharedDevices(myID)
		}
		if openUIOnReady {
			openURL(syncthingAPIURL, false)
		}
		if isHub {
			s.hubAutoAcceptLoop(ctx)
		}
	}()

	return nil
}

func (s *syncthingRunner) stop() {
	if s.apiKey != "" {
		_, _ = s.doAPI("POST", "/rest/system/shutdown", nil)
	}

	s.mu.Lock()
	cmd := s.cmd
	done := s.cmdDone
	s.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	if done == nil {
		_ = cmd.Process.Kill()
		return
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}

	// The child is confirmed dead at this point, so closing the job handle
	// (which would kill any processes still in the job) is safe.
	closeJobHandle(s.jobHandle)
	s.jobHandle = 0
}

func (s *syncthingRunner) waitUntilReady(ctx context.Context, cmdDone <-chan struct{}) (string, error) {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-cmdDone:
			s.mu.Lock()
			err := s.cmdErr
			s.mu.Unlock()
			if err != nil {
				return "", fmt.Errorf("syncthing.exe 异常退出（可能是端口 8384 被占用或已有实例在运行）: %w", err)
			}
			return "", fmt.Errorf("syncthing.exe 已提前退出")
		case <-ticker.C:
			body, err := s.doAPI("GET", "/rest/system/status", nil)
			if err != nil {
				continue
			}
			var status struct {
				MyID string `json:"myID"`
			}
			if json.Unmarshal(body, &status) == nil && status.MyID != "" {
				return status.MyID, nil
			}
		}
	}
}

func (s *syncthingRunner) applyStarSyncConfig(myID string, hubs []hubEntry, isHub bool) error {
	body, err := s.doAPI("GET", "/rest/config", nil)
	if err != nil {
		return err
	}

	var cfg map[string]any
	if err := json.Unmarshal(body, &cfg); err != nil {
		return err
	}

	// 1. Apply LAN Star-Topology & anti-storm defaults
	if opts, ok := cfg["options"].(map[string]any); ok {
		opts["globalAnnounceEnabled"] = false
		opts["relaysEnabled"] = false
		opts["natEnabled"] = false
		opts["urAccepted"] = -1
		opts["autoUpgradeIntervalH"] = 0
		opts["localAnnounceEnabled"] = true
		opts["maxFolderConcurrency"] = 2

		// Acknowledge the localhost-only GUI auth warning banner by default
		if rawIDs, ok := opts["unackedNotificationIDs"].([]any); ok {
			filtered := make([]string, 0, len(rawIDs))
			for _, id := range rawIDs {
				if s, ok := id.(string); ok && s != "authenticationUserAndPassword" {
					filtered = append(filtered, s)
				}
			}
			opts["unackedNotificationIDs"] = filtered
		}
	}

	// 2. Ensure all hub devices (excluding self) are configured
	devices, _ := cfg["devices"].([]any)
	existingDev := make(map[string]bool)
	for _, d := range devices {
		if dm, ok := d.(map[string]any); ok {
			if id, _ := dm["deviceID"].(string); id != "" {
				existingDev[strings.ToUpper(id)] = true
			}
		}
	}

	var peerHubIDs []string
	for i, h := range hubs {
		if strings.EqualFold(h.ID, myID) {
			continue
		}
		peerHubIDs = append(peerHubIDs, h.ID)
		if existingDev[strings.ToUpper(h.ID)] {
			continue
		}
		addr := "dynamic"
		if h.Address != "" {
			addr = h.Address
		}
		devices = append(devices, map[string]any{
			"deviceID":          h.ID,
			"name":              fmt.Sprintf("Hub-%d", i+1),
			"addresses":         []string{addr},
			"autoAcceptFolders": true,
		})
		existingDev[strings.ToUpper(h.ID)] = true
	}
	cfg["devices"] = devices

	// 3. Ensure default shared folder exists & is shared with hubs
	// Note: `syncthing generate` creates a built-in "default" folder pointing to ~/Sync;
	// replace it on first run with our portable ./StarSyncFiles folder.
	folders, _ := cfg["folders"].([]any)
	hasStarSyncFolder := false
	onlySyncthingDefault := len(folders) == 1
	for _, f := range folders {
		if fm, ok := f.(map[string]any); ok {
			id, _ := fm["id"].(string)
			if id == defaultFolderID {
				hasStarSyncFolder = true
			}
			if id != "default" {
				onlySyncthingDefault = false
			}
		} else {
			onlySyncthingDefault = false
		}
	}

	if len(folders) == 0 || (!hasStarSyncFolder && onlySyncthingDefault) {
		if s.hasChosenDir && s.chosenDir != "" {
			_ = os.MkdirAll(s.chosenDir, 0755)
			folderDevs := []map[string]any{{"deviceID": myID}}
			for _, hid := range peerHubIDs {
				folderDevs = append(folderDevs, map[string]any{"deviceID": hid})
			}
			folder := map[string]any{
				"id":      defaultFolderID,
				"label":   "StarSync 共享文件夹",
				"path":    s.chosenDir,
				"type":    "sendreceive",
				"devices": folderDevs,
			}
			if isHub {
				folder["versioning"] = map[string]any{
					"type":   "trashcan",
					"params": map[string]any{"cleanoutDays": "14"},
				}
			}
			folders = []any{folder}
		} else {
			folders = []any{}
		}
	} else {
		// Only the default folder is auto-managed (peer hubs re-added on
		// startup). Manually created folders are left untouched so user
		// sharing choices persist.
		for _, f := range folders {
			fm, ok := f.(map[string]any)
			if !ok {
				continue
			}
			if id, _ := fm["id"].(string); id != defaultFolderID {
				continue
			}
			fDevs, _ := fm["devices"].([]any)
			hasDev := make(map[string]bool)
			for _, fd := range fDevs {
				if fdm, ok := fd.(map[string]any); ok {
					if id, _ := fdm["deviceID"].(string); id != "" {
						hasDev[strings.ToUpper(id)] = true
					}
				}
			}
			for _, hid := range peerHubIDs {
				if !hasDev[strings.ToUpper(hid)] {
					fDevs = append(fDevs, map[string]any{"deviceID": hid})
				}
			}
			fm["devices"] = fDevs
		}
	}
	cfg["folders"] = folders

	updated, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = s.doAPI("PUT", "/rest/config", updated)
	return err
}

func (s *syncthingRunner) hubAutoAcceptLoop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.acceptPendingDevices()
		}
	}
}

// seedUnsharedDevices scans the current config on hub startup and marks any
// configured device that is missing from the default folder's device list,
// so the next hubAutoAcceptLoop tick re-shares it. Only the default folder is
// auto-managed; manually created folders are left exactly as configured.
func (s *syncthingRunner) seedUnsharedDevices(myID string) {
	dBody, err := s.doAPI("GET", "/rest/config/devices", nil)
	if err != nil {
		return
	}
	var devices []map[string]any
	if json.Unmarshal(dBody, &devices) != nil {
		return
	}

	fBody, err := s.doAPI("GET", "/rest/config/folders", nil)
	if err != nil {
		return
	}
	var folders []map[string]any
	if json.Unmarshal(fBody, &folders) != nil || len(folders) == 0 {
		return
	}

	for _, d := range devices {
		id, _ := d["deviceID"].(string)
		if id == "" || strings.EqualFold(id, myID) {
			continue
		}
		upID := strings.ToUpper(id)
		for _, fm := range folders {
			fid, _ := fm["id"].(string)
			if fid != defaultFolderID {
				continue
			}
			fDevs, _ := fm["devices"].([]any)
			present := false
			for _, fd := range fDevs {
				if fdm, ok := fd.(map[string]any); ok {
					if fid, _ := fdm["deviceID"].(string); strings.EqualFold(fid, upID) {
						present = true
						break
					}
				}
			}
			if !present {
				s.unsharedDevices[upID] = true
				break
			}
		}
	}
}

func (s *syncthingRunner) acceptPendingDevices() {
	body, err := s.doAPI("GET", "/rest/cluster/pending/devices", nil)
	if err == nil {
		var pending map[string]struct {
			Name    string `json:"name"`
			Address string `json:"address"`
		}
		if json.Unmarshal(body, &pending) == nil && len(pending) > 0 {
			for devID, info := range pending {
				name := strings.TrimSpace(info.Name)
				if name == "" {
					if len(devID) >= 7 {
						name = "PC-" + devID[:7]
					} else {
						name = devID
					}
				}
				payload, _ := json.Marshal(map[string]any{
					"deviceID":          devID,
					"name":              name,
					"addresses":         []string{"dynamic"},
					"autoAcceptFolders": true,
				})
				if _, err := s.doAPI("POST", "/rest/config/devices", payload); err == nil {
					s.unsharedDevices[strings.ToUpper(devID)] = true
				}
			}
		}
	}

	if len(s.unsharedDevices) == 0 {
		return
	}

	// Share existing folders with newly accepted LAN devices (retried on next tick if it fails)
	fBody, err := s.doAPI("GET", "/rest/config/folders", nil)
	if err != nil {
		return
	}
	var folders []map[string]any
	if json.Unmarshal(fBody, &folders) != nil {
		return
	}
	for _, fm := range folders {
		// Auto-sharing only applies to the default folder; folders added
		// manually (via the GUI) keep whatever sharing the user configured,
		// so unchecking a device there is never silently reverted.
		fid, _ := fm["id"].(string)
		if fid != defaultFolderID {
			continue
		}
		fDevs, _ := fm["devices"].([]any)
		hasDev := make(map[string]bool)
		for _, fd := range fDevs {
			if fdm, ok := fd.(map[string]any); ok {
				if id, _ := fdm["deviceID"].(string); id != "" {
					hasDev[strings.ToUpper(id)] = true
				}
			}
		}
		for newID := range s.unsharedDevices {
			if !hasDev[newID] {
				fDevs = append(fDevs, map[string]any{"deviceID": newID})
			}
		}
		fm["devices"] = fDevs
	}
	updated, err := json.Marshal(folders)
	if err != nil {
		return
	}
	if _, err := s.doAPI("PUT", "/rest/config/folders", updated); err == nil {
		s.unsharedDevices = make(map[string]bool)
	}
}

func (s *syncthingRunner) doAPI(method, path string, body []byte) ([]byte, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, syncthingAPIURL+path, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-API-Key", s.apiKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("API %s %s returned %d: %s", method, path, resp.StatusCode, string(respBytes))
	}
	return respBytes, nil
}

func readAPIKey(configPath string) (string, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return "", err
	}
	var cfg xmlConfig
	if err := xml.Unmarshal(data, &cfg); err != nil {
		return "", err
	}
	if cfg.GUI.APIKey == "" {
		return "", fmt.Errorf("config.xml 中未找到 API Key")
	}
	return cfg.GUI.APIKey, nil
}

func isValidDeviceID(id string) bool {
	parts := strings.Split(id, "-")
	if len(parts) != 8 {
		return false
	}
	for _, p := range parts {
		if len(p) != 7 {
			return false
		}
		for i := 0; i < len(p); i++ {
			c := p[i]
			if !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
				return false
			}
		}
	}
	return true
}

func readHubEntries(path string) ([]hubEntry, []string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	var hubs []hubEntry
	var invalid []string
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		id := strings.ToUpper(fields[0])
		if !isValidDeviceID(id) {
			invalid = append(invalid, fields[0])
			continue
		}
		entry := hubEntry{ID: id}
		if len(fields) > 1 {
			entry.Address = fields[1]
		}
		hubs = append(hubs, entry)
	}
	return hubs, invalid
}
