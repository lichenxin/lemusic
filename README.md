# 乐音乐（LeMusic）

多音源音乐搜索、边下边播，基于 Go + Wails v3 + Vue 3 构建，支持 macOS / Windows / Linux（当前主要验证 macOS）。

## 功能

- **多音源搜索**：酷我 / 网易云 / 酷狗 / QQ 音乐 / 音乐库一起搜，支持歌名、歌手、专辑筛选（含 `歌手:xxx` 字段限定）
- **下载**：Range 分片 + 断点续传 + 暂停 / 继续 / 取消 + 多首并行；可只下歌词
- **播放**：内置播放条与歌词浮层（逐字 / 译文 / 纯文本）；双击任意一行从该行起播，没下过的**边下边播**
- **下载管理**：任务 / 历史 / 已下载三页，右键可定位文件、复制文件名、删除、重试失败项、整理旧歌词
- **歌词**：双语 / 只要原文 / 只要译文；`.lrc` 与跟唱用的逐字旁车 `.lrcx`
- **文件名**：歌名 - 歌手 / 歌手 - 歌名 可切换，已下载文件支持批量改名
- **本地播放**：打开本地目录（递归扫描子目录，支持 mp3/flac/wav/ogg）直接加载到列表播放，自动识别同名歌词，跨重启记住上次目录
- **界面**：字号可调；设置、关于、确认框均为窗口内浮层；支持空格播放/暂停、Esc 关闭浮层、左右切歌

## 构建与运行

通用前置：Go 1.26+、Node.js，以及安装 Wails v3 CLI：

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
```

开发模式：

```bash
wails3 task dev
```

### macOS

需要 Xcode Command Line Tools：

```bash
# 构建 macOS 应用（universal：x86_64 + arm64）与 dmg
wails3 task darwin:package:universal
wails3 task darwin:create:dmg
```

产物在 `bin/`：`bin/LeMusic.app`（universal）与 `bin/LeMusic.dmg`（ad-hoc 签名）。

> **首次打开说明**：GitHub Release 下载的 macOS 包为 ad-hoc 签名、未做 Apple Developer ID 公证，首次打开可能被 Gatekeeper 拦截（提示“无法验证开发者”或“已损坏”）。请将 `乐音乐.app` 拖入“应用程序”后，在终端执行：
> ```bash
> xattr -dr com.apple.quarantine "/Applications/乐音乐.app"
> open "/Applications/乐音乐.app"
> ```
> 或在「系统设置 → 隐私与安全性」中点击「仍要打开」。

### Linux（Ubuntu 24.04 / Debian 13，amd64）

安装系统依赖：

```bash
sudo apt-get update
sudo apt-get install -y build-essential pkg-config \
  libgtk-4-dev libwebkitgtk-6.0-dev libsoup-3.0-dev \
  libasound2-dev libx11-dev libfuse2t64 desktop-file-utils
```

编译与打包：

```bash
wails3 task linux:build ARCH=amd64
wails3 task linux:create:appimage ARCH=amd64
wails3 task linux:create:deb ARCH=amd64
wails3 task linux:create:rpm ARCH=amd64
```

产物在 `bin/`：`LeMusic`、`LeMusic-*.AppImage`、`LeMusic-*.deb`、`LeMusic-*.rpm`。

### Windows（Windows 10/11，amd64）

需要 [NSIS](https://nsis.sourceforge.io/)（制作安装包需要 `makensis`，例如 `choco install nsis -y`）。

PowerShell 中执行：

```powershell
wails3 task windows:build ARCH=amd64
wails3 task windows:package ARCH=amd64
```

产物在 `bin/`：`LeMusic.exe`（便携版）、`LeMusic-amd64-installer.exe`（NSIS 安装包）。

> Windows 版使用纯 Go 的 oto 音频后端（`CGO_ENABLED=0`），可在 macOS/Linux 上交叉编译出 `LeMusic.exe`；NSIS 安装包需要 `makensis` 或使用 GitHub Actions 构建。

### GitHub Actions 自动发布

推送 `v*` 标签后，`.github/workflows/release.yml` 会在 macOS / Ubuntu / Windows 原生 runner 上构建三端产物并自动创建 GitHub Release（也支持 `workflow_dispatch` 手动触发）。

- macOS 包内应用为 `乐音乐.app`（Release 资源标签显示为中文 `乐音乐-<版本>-...`）
- 由于 GitHub Release 会剥离资产文件名中的非 ASCII 字符，实际下载到本地的文件名仍为 `LeMusic-<版本>-...`（dmg / zip / exe / AppImage / deb / rpm）
- 本地 `wails3 task` 构建产物使用 `bin/LeMusic*` 命名

## 测试

```bash
go test ./internal/...
go vet ./internal/...
```

## AI 编码说明

- 本项目的 Go + Wails + Vue 3 版本由 **AI 辅助编码（AI Coding）** 完成，编码代理：[opencode](https://opencode.ai)
- 使用的模型：**`deepseek/deepseek-flash`**
- 代码已通过单元测试、类型检查与打包验证；使用或二次开发前请按需自行审查

## 说明

- 本工具不提供内容分发。
- 下载内容的版权归各平台与权利人所有，请仅用于个人学习、试听，并遵守平台服务条款。
- 运行时数据目录：macOS 为 `~/Library/Application Support/LeMusic`，默认下载目录为 `~/Downloads/乐音乐`。
