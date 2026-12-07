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

	mu     sync.Mutex
	cmd    *exec.Cmd
	apiKey string
	client *http.Client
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
		exeDir:   exeDir,
		dataDir:  filepath.Join(exeDir, "data"),
		coreExe:  coreExe,
		hubsFile: filepath.Join(exeDir, "hubs.txt"),
		client:   &http.Client{Timeout: 5 * time.Second},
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

func (s *syncthingRunner) start(ctx context.Context) error {
	if _, err := os.Stat(s.coreExe); err != nil {
		return fmt.Errorf("未找到核心组件 syncthing.exe，请确保 core 目录完整: %w", err)
	}
	if err := os.MkdirAll(s.dataDir, 0755); err != nil {
		return err
	}

	configPath := filepath.Join(s.dataDir, "config.xml")
	isFirstRun := false
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		isFirstRun = true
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

	s.mu.Lock()
	s.cmd = cmd
	s.mu.Unlock()

	go func() {
		myID, err := s.waitUntilReady(ctx)
		if err != nil {
			return
		}
		hubs := readHubEntries(s.hubsFile)
		isHub := false
		for _, h := range hubs {
			if strings.EqualFold(h.ID, myID) {
				isHub = true
				break
			}
		}
		_ = s.applyStarSyncConfig(myID, hubs, isHub)
		if isFirstRun {
			openURL(syncthingAPIURL)
			time.Sleep(1 * time.Second)
			if dir, ok := pickFolder("请选择 StarSync 同步文件夹（用于存放和同步共享文件）"); ok && dir != "" {
				s.chosenDir = filepath.Clean(dir)
				s.hasChosenDir = true
				_ = s.applyStarSyncConfig(myID, hubs, isHub)
			}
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
	s.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}

	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
	}
}

func (s *syncthingRunner) waitUntilReady(ctx context.Context) (string, error) {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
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
		for _, f := range folders {
			fm, ok := f.(map[string]any)
			if !ok {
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

func (s *syncthingRunner) acceptPendingDevices() {
	body, err := s.doAPI("GET", "/rest/cluster/pending/devices", nil)
	if err != nil {
		return
	}
	var pending map[string]struct {
		Name    string `json:"name"`
		Address string `json:"address"`
	}
	if json.Unmarshal(body, &pending) != nil || len(pending) == 0 {
		return
	}

	var addedIDs []string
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
			addedIDs = append(addedIDs, devID)
		}
	}

	if len(addedIDs) == 0 {
		return
	}

	// Share existing folders with newly accepted LAN devices
	fBody, err := s.doAPI("GET", "/rest/config/folders", nil)
	if err != nil {
		return
	}
	var folders []map[string]any
	if json.Unmarshal(fBody, &folders) != nil {
		return
	}
	for _, fm := range folders {
		fDevs, _ := fm["devices"].([]any)
		hasDev := make(map[string]bool)
		for _, fd := range fDevs {
			if fdm, ok := fd.(map[string]any); ok {
				if id, _ := fdm["deviceID"].(string); id != "" {
					hasDev[strings.ToUpper(id)] = true
				}
			}
		}
		for _, newID := range addedIDs {
			if !hasDev[strings.ToUpper(newID)] {
				fDevs = append(fDevs, map[string]any{"deviceID": newID})
			}
		}
		fm["devices"] = fDevs
	}
	if updated, err := json.Marshal(folders); err == nil {
		_, _ = s.doAPI("PUT", "/rest/config/folders", updated)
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

func readHubEntries(path string) []hubEntry {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var hubs []hubEntry
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		entry := hubEntry{ID: strings.ToUpper(fields[0])}
		if len(fields) > 1 {
			entry.Address = fields[1]
		}
		hubs = append(hubs, entry)
	}
	return hubs
}
