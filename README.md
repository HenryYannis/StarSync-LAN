# StarSync-LAN

**简体中文** | [繁體中文](README.zh-Hant.md) | [English](README.en.md)

基于 Syncthing 的轻量级局域网多中心星型（Multi-Hub Star）文件同步工具 —— 专为告别全网状 P2P 导致的 Wi-Fi 空口拥塞与连接爆炸而设计。适用于小型公司、培训机构、电脑教室、实验室等数十台设备在同一局域网内的零配置团队文件同步。

[![Build Portable ZIP](https://github.com/HenryYannis/StarSync-LAN/actions/workflows/build.yml/badge.svg)](https://github.com/HenryYannis/StarSync-LAN/actions/workflows/build.yml)
![Go Version](https://img.shields.io/badge/Go-1.20-00ADD8?logo=go&logoColor=white)
![Syncthing Core](https://img.shields.io/badge/Syncthing-v1.27.0-0891B2)
![Platform](https://img.shields.io/badge/Windows-7%20%7C%2010%20%7C%2011-0078D6?logo=windows&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

---

## 为什么做 StarSync-LAN？

传统的全网状 P2P 同步工具（如微力同步、Resilio Sync 等会自动组成全网状互连的工具，或手动配对成网状的 Syncthing）会让局域网内的所有设备两两互连（**Full Mesh**）。当同一个 Wi-Fi 下有 $N$ 台设备时，连接数会按 $\frac{N(N-1)}{2}$ 爆炸式增长：

- **35 台电脑全网互连** = **595 对** P2P 连接、持续的心跳与索引同步扇出、双倍无线空口消耗（`电脑A -> 路由器 -> 电脑B`），对老旧家用路由器压力明显，容易出现全员卡顿、掉线。
- **35 台电脑使用 StarSync-LAN（3 中心星型）** = **99 对**连接（约 100 对），终端设备之间零直连互传，大幅降低无线信道争用与路由器负载；且任意一台中心机离线时，其余中心机仍可继续完成全网同步。**省空口的前提**：中心节点尽量有线接入路由器——这样源机只需上传一份、由中心机分发给其余设备，空口占用可比全网状低约一半；若中心机也走 Wi-Fi，则节省有限。

```text
  传统全网状互连 (595 对连接)               StarSync-LAN 多中心星型 (~100 对连接)
        PC1 ─── PC2 ─── PC3                        Hub-1 ═══════ Hub-2
         │  ╲  ╱ │  ╲  ╱ │                        ╱  │  ╲       ╱  │  ╲
        PC4 ─── PC5 ─── PC6                     PC1 PC2 PC3   PC4 PC5 PC6
   (Wi-Fi 空口拥塞、连接数爆炸)                (终端只连中心节点，大幅减负)
```

---

## 核心特性

- **多中心星型拓扑**：在 `hubs.txt` 中指定 `2~3` 台常开机的主力机作为中心节点（Hub）。终端机只连中心节点，中心节点之间自动互连并同步全网文件。
- **零配置默认目录配对**：彻底消除原版 Syncthing 繁琐的双向手动确认。终端机首次启动自动绑定中心节点，中心节点后台通过本地 REST API 自动放行局域网新设备，并自动共享**默认同步目录**。
- **全网统一绿色压缩包**：所有电脑使用完全相同的一份 `.zip`（不区分服务端/客户端安装包），所有配置、证书与索引数据库均保存在 `./data` 目录，解压即用。
- **局域网防拥塞调优**：自动关闭全局发现（Global Discovery）、公网中继（Relaying）、UPnP、匿名统计上报与自动升级，并限制并发目录同步数，减少不必要的后台探测与公网开销。
- **极简原生 Win32 托盘**：纯 Go 编写（无 Electron/Python 运行库），老旧电脑秒开、极低内存占用，自动注册当前用户开机自启（`HKCU\...\Run`），退出时干净关闭子进程 `syncthing.exe`。
- **全 Windows 兼容**：基于 **Go 1.20** + **Syncthing v1.27.0**（已禁用自动升级），同一份包兼容 **Windows 7 / Windows 10 / Windows 11**。

> 📌 **默认目录与额外目录的共享规则说明（非 Bug，按设计生效）**：
> - **默认共享目录（`starsync-shared`）**：用于全网零配置同步。中心节点会自动勾选所有已配对设备，且每次重启时会自动补齐漏掉的共享勾选——**如果某台机器不需要同步全员文件，请不要放在默认目录中**。
> - **手动新建的额外目录（如管理员专用、分组目录）**：**不会**自动共享给全员。中心节点默认关闭「自动接收文件夹」，需在接收端网页上手动点击一次「添加」同意接收；在中心节点取消勾选任何设备后，也不会再被自动加回。（终端机对中心机仍保留自动接收，方便管理员单向分发目录给指定成员。）
> - **额外目录在终端机上的存放位置**：终端机自动接收的额外目录，存放位置由 Syncthing 的「默认文件夹路径」决定，默认在该机用户目录下（如 `C:\Users\该机用户名\文件夹名`），**并非**首次运行时所选同步文件夹之内。若希望集中存放，可在终端机网页管理界面「操作 → 设置 → 常规 → 默认文件夹路径」中修改，此后自动接收的目录会创建在该路径下（仅对新接收的目录生效）。
> - **已有文件夹的路径无法在网页界面直接修改**：Syncthing 对已创建的文件夹锁定路径（编辑时路径框为只读）。如需更换某台电脑上的存放位置：先把文件移动到新位置，再在网页界面移除该文件夹（**不会**删除硬盘上的文件），然后以**相同的文件夹 ID** 重新添加并重新勾选共享设备；其他设备凭相同 ID 自动接回，无需重新传输。

---

## 快速开始（3 步部署）

> 📖 **图文使用教程**：[StarSync-LAN 详细图文部署教程](https://xbkjz.cn/posts/2026/12-07-starsync-lan-tutorial/) ｜ 🚀 **国内高速下载镜像**：[files.xbkjz.cn/apps/starsync-lan](https://files.xbkjz.cn/apps/starsync-lan/)

1. **下载压缩包**：从 [GitHub Releases](https://github.com/HenryYannis/StarSync-LAN/releases)（或 [国内下载镜像](https://files.xbkjz.cn/apps/starsync-lan/)）下载 `StarSync-LAN-win64.zip`（64 位）或 `StarSync-LAN-win32.zip`（32 位，兼容老式设备与混用环境），解压到 `2~3` 台常开机的主力机（中心节点）上。
2. **填写 `hubs.txt`**：
   - 在这几台中心节点上双击运行 `StarSync.exe`，再双击右下角托盘图标打开 `http://127.0.0.1:8384`。
   - 复制每台中心节点的**设备 ID（Device ID）**，填入 `hubs.txt`（每行一个 ID）。
   - *（可选）* 在 ID 后空格附上固定内网地址，直连更快：
     ```text
     XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX-XXXXXXX tcp://192.168.1.100:22000
     ```
3. **批量分发**：将包含已填好 `hubs.txt` 的整个 `StarSync` 文件夹拷贝到其余所有电脑，每台双击运行一次 `StarSync.exe`，在弹窗中选择本地同步目录后即可自动组网、自动配对并开启开机自启动。

---

## 托盘操作与目录结构

- **双击托盘图标**：在默认浏览器打开 `http://127.0.0.1:8384`，可查看已连接设备、同步进度，或添加/移除同步文件夹、调整共享（已有文件夹的路径不可修改，见上方说明）。
- **右键菜单**：
  - `打开管理界面 (127.0.0.1:8384)`
  - `开机自启动`（支持一键勾选/取消，手动取消后不会再自动复选）
  - `使用教程`
  - `检查更新`
  - `重启 StarSync`（热重启内核并重新加载 `hubs.txt`）
  - `退出 StarSync`（同步安全停止后台 `syncthing.exe`）

```text
StarSync/
├── StarSync.exe           # 纯 Go 1.20 原生 Win32 托盘启动器
├── hubs.txt               # 中心节点 Device ID 名单（建议 2~3 台）
├── LICENSE                # MIT 许可证（Go 托盘包装器）
├── core/
│   ├── syncthing.exe      # 内置 Syncthing v1.27.0 内核
│   └── LICENSE            # Syncthing MPL-2.0 许可证
└── data/                  # 首次运行自动生成的便携配置、证书与索引库
```

---

## 从源码编译

使用内置的 GitHub Actions（`.github/workflows/build.yml`）即可在云端自动编译打包，无需本地环境。如需手动交叉编译，请使用 **Go 1.20**：

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-H windowsgui -s -w" -o StarSync.exe .
```

将编译出的 `StarSync.exe` 与 `core/syncthing.exe`（v1.27.0 以兼容 Win 7，或置于同目录）放在一起即可运行。

---

## 致谢

本项目核心同步引擎基于开源项目 [Syncthing](https://syncthing.net/)（MPL-2.0 协议）。

---

## 许可证

- 本项目（Go 托盘包装器）以 **MIT** 许可证开源，全文见 [LICENSE](LICENSE)。
- 分发包内附的同步引擎 `core/syncthing.exe` 为 **Syncthing v1.27.0**，采用 **MPL-2.0** 许可证，其许可证文本随包提供于 `core/LICENSE`，源码见 [syncthing/syncthing](https://github.com/syncthing/syncthing/releases/tag/v1.27.0)。
