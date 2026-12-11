//go:build windows

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if _, ok := acquireSingleInstance("Global\\StarSyncLAN_SingleInstance"); !ok {
		// Already running: open the local Web UI directly for convenience
		openURL(syncthingAPIURL, true)
		return
	}

	exePath, err := os.Executable()
	if err != nil {
		showMessageBox("StarSync-LAN", "无法获取程序路径: "+err.Error())
		return
	}
	exePath, _ = filepath.Abs(exePath)
	exeDir := filepath.Dir(exePath)

	// Auto-enable startup on launch (updates path if portable folder was moved)
	if !strings.EqualFold(getAutoStartValue(), expectedAutoStartValue(exePath)) {
		_ = setAutoStart(true, exePath)
	}

	dataDir := filepath.Join(exeDir, "data")
	_ = os.MkdirAll(dataDir, 0755)
	iconPath := filepath.Join(dataDir, "starsync.ico")
	_ = ensureIconFile(iconPath)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	isAutoStart := false
	for _, arg := range os.Args[1:] {
		if arg == "--autostart" {
			isAutoStart = true
			break
		}
	}

	runner := newSyncthingRunner(exeDir)
	if err := runner.start(ctx, !isAutoStart); err != nil {
		showMessageBox("StarSync-LAN 启动失败", err.Error())
		return
	}

	runTray(
		iconPath,
		exePath,
		func() {
			openURL(syncthingAPIURL, false)
		},
		func() {
			cancel()
			closeWebUIWindow()
			runner.stop()
		},
	)
}
