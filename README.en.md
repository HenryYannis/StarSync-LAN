# StarSync-LAN

[简体中文](README.md) | [繁體中文](README.zh-Hant.md) | **English**

A lightweight, zero-config, Multi-Hub Star Topology LAN file sync wrapper built on Syncthing — engineered to eliminate full-mesh P2P Wi-Fi airtime congestion and connection explosion. Ideal for small businesses, training centers, computer classrooms, and labs syncing files across dozens of PCs on a local network.

[![Build Portable ZIP](https://github.com/HenryYannis/StarSync-LAN/actions/workflows/build.yml/badge.svg)](https://github.com/HenryYannis/StarSync-LAN/actions/workflows/build.yml)
![Go Version](https://img.shields.io/badge/Go-1.20-00ADD8?logo=go&logoColor=white)
![Syncthing Core](https://img.shields.io/badge/Syncthing-v1.27.0-0891B2)
![Platform](https://img.shields.io/badge/Windows-7%20%7C%2010%20%7C%2011-0078D6?logo=windows&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

---

## Why StarSync-LAN?

Traditional full-mesh P2P sync tools (such as VerySync or Resilio Sync, or manually full-meshed Syncthing setups) connect every device to every other device (**Full Mesh**). With $N$ devices on a shared Wi-Fi network, peer connections scale quadratically as $\frac{N(N-1)}{2}$:

- **35 PCs in Full Mesh** = **595** peer-to-peer connections, constant keepalive and index-sync fan-out across all peers, double Wi-Fi airtime consumption (`PC-A -> Router -> PC-B`), which can strain older consumer routers and cause lag or drops for everyone on the network.
- **35 PCs in StarSync-LAN (3-Hub Star)** = **99** connections (~100 links), zero peer-to-peer links among leaf nodes to cut wireless contention and router load, and high availability even if one hub is powered off. **To actually cut Wi-Fi airtime**, keep hubs wired to the router: the source then uploads a single copy for the hubs to redistribute, roughly halving airtime versus full mesh — savings are limited if the hubs are on Wi-Fi too.

```text
  Traditional Full Mesh (595 links)        StarSync-LAN Multi-Hub Star (~100 links)
        PC1 ─── PC2 ─── PC3                        Hub-1 ═══════ Hub-2
         │  ╲  ╱ │  ╲  ╱ │                        ╱  │  ╲       ╱  │  ╲
        PC4 ─── PC5 ─── PC6                     PC1 PC2 PC3   PC4 PC5 PC6
  (Wi-Fi airtime & link saturation)           (Leaf PCs only talk to Hubs)
```

---

## Key Features

- **Multi-Hub Star Topology**: List `2–3` reliable host PCs in `hubs.txt`. Leaf PCs only connect to hubs; hubs automatically mesh with each other and sync everything across the LAN.
- **Zero-Click Default Folder Pairing**: Eliminates Syncthing's tedious two-way manual approval. Leaf PCs auto-add hubs on startup, and hub PCs automatically accept LAN leaf devices and share the **default sync folder** via the local REST API.
- **Single Unified Portable Package**: One identical `.zip` for all machines — no separate server/client installers. All state, certs, and DB live in `./data`.
- **Congestion-Aware LAN Tuning**: Automatically disables Global Discovery, Relaying, NAT/UPnP, anonymous telemetry, and auto-upgrades, while capping concurrent folder scans to eliminate unnecessary WAN/background chatter.
- **Ultra-Lightweight Native Win32 Tray**: Pure Go wrapper (no Electron, no Python runtime), instant startup, minimal RAM footprint, automatic `HKCU\...\Run` startup registration, and clean shutdown of child `syncthing.exe`.
- **Broad Windows Compatibility**: Built with **Go 1.20** + **Syncthing v1.27.0** (auto-upgrade disabled), running smoothly on **Windows 7**, **Windows 10**, and **Windows 11**.

> 📌 **Default vs. Extra Folder Sharing Rules (By Design, Not a Bug)**:
> - **Default shared folder (`starsync-shared`)**: Intended for fleet-wide zero-config sync. Hubs automatically share it with all paired devices and re-ensure missing devices on startup—**do not use the default folder if you want to exclude specific devices**.
> - **Manually added extra folders (e.g., admin-only or group folders)**: **Never** auto-shared fleet-wide. Hubs keep "Auto Accept Folders" disabled, so a receiving hub must click **Add** once in the Web UI to accept a new extra folder, and unchecking any device on a hub stays permanent without bouncing back. *(Leaf PCs still auto-accept folders shared by hubs so admins can push extra folders to selected members without manual clicks on those leaf PCs.)*
> - **Where extra folders land on leaf PCs**: Extra folders auto-accepted by leaf PCs are placed according to Syncthing's **Default Folder Path**, which defaults to that PC's user profile directory (e.g., `C:\<LeafPC-Username>\<Folder Name>`) — **not** inside the sync folder chosen at first run. To keep them in one place, change it in the leaf PC's Web UI under **Actions → Settings → General → Default Folder Path**; auto-accepted folders will then be created under that path (affects newly accepted folders only).
> - **Existing folder paths cannot be edited in the Web UI**: Syncthing locks the path of an already-created folder (the path field is read-only when editing). To relocate a folder on a given PC: move the files to the new location first, remove the folder in the Web UI (this **does not** delete any files on disk), then re-add it with the **same folder ID** and re-tick the shared devices; other devices re-connect automatically by ID with nothing re-transferred.

---

## Quick Start (3 Steps)

> 📖 **Detailed Tutorial (zh-CN)**: [StarSync-LAN Step-by-Step Guide](https://xbkjz.cn/posts/2026/12-07-starsync-lan-tutorial/) ｜ 🚀 **Mirror Download**: [files.xbkjz.cn/apps/starsync-lan](https://files.xbkjz.cn/apps/starsync-lan/)

1. **Download**: Grab `StarSync-LAN-win64.zip` (64-bit) or `StarSync-LAN-win32.zip` (32-bit, for legacy/mixed PCs) from [GitHub Releases](https://github.com/HenryYannis/StarSync-LAN/releases) (or [Mirror](https://files.xbkjz.cn/apps/starsync-lan/)) and extract it on `2–3` always-on/primary PCs (your Hubs).
2. **Configure `hubs.txt`**:
   - Double-click `StarSync.exe` on each Hub PC, then double-click the system tray icon to open `http://127.0.0.1:8384`.
   - Copy each Hub's **Device ID** and paste them into `hubs.txt` (one ID per line).
   - *(Optional)* Append a static LAN address after the ID for faster direct connection:
     ```text
     XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX tcp://192.168.1.100:22000
     ```
3. **Deploy to All PCs**: Copy the entire `StarSync` folder (including the updated `hubs.txt`) to all remaining Windows PCs, double-click `StarSync.exe`, and pick the local sync folder on first launch. Every machine will auto-configure, auto-pair, and register auto-start.

---

## Tray Controls & Portable Layout

- **Double-click tray icon**: Opens `http://127.0.0.1:8384` in your default browser to inspect connected devices and sync progress, or to add/remove synced folders and adjust sharing (existing folder paths cannot be changed — see the note above).
- **Right-click tray menu**:
  - `打开管理界面 (127.0.0.1:8384)` — Open Web UI
  - `开机自启动` — Toggle auto-start on Windows boot (manual opt-out persists across launches)
  - `使用教程` — Open tutorial guide
  - `检查更新` — Check for updates
  - `重启 StarSync` — Restart `syncthing.exe` in place and reload `hubs.txt`
  - `退出 StarSync` — Cleanly shut down both the tray app and `syncthing.exe`

```text
StarSync/
├── StarSync.exe           # Pure Go 1.20 Win32 tray launcher
├── hubs.txt               # List of Hub Device IDs (2–3 recommended)
├── LICENSE                # MIT license (Go tray wrapper)
├── core/
│   ├── syncthing.exe      # Bundled Syncthing v1.27.0 core
│   └── LICENSE            # Syncthing MPL-2.0 license text
└── data/                  # Auto-generated portable config, certs, and index DB
```

---

## Build from Source

No local Go toolchain is required if you use GitHub Actions (`.github/workflows/build.yml`). To cross-compile manually with **Go 1.20**:

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-H windowsgui -s -w" -o StarSync.exe .
```

Place `core/syncthing.exe` (v1.27.0 for Windows 7 compatibility, or place it alongside `StarSync.exe`).

---

## Credits

Built on top of the open-source [Syncthing](https://syncthing.net/) project (MPL-2.0).

---

## License

- The Go tray wrapper in this project is released under the **MIT** license; see [LICENSE](LICENSE).
- The bundled sync engine `core/syncthing.exe` is **Syncthing v1.27.0**, licensed under **MPL-2.0**; its license text ships as `core/LICENSE`, and the source is available at [syncthing/syncthing](https://github.com/syncthing/syncthing/releases/tag/v1.27.0).
