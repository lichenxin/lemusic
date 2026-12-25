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

需要 Go 1.26+、Node.js 与 Xcode Command Line Tools（macOS）：

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0

# 开发模式
wails3 task dev

# 构建 macOS 应用（universal：x86_64 + arm64）与 dmg
wails3 task darwin:package:universal
wails3 task darwin:create:dmg
```

产物在 `bin/`：`bin/LeMusic.app`（universal）与 `bin/LeMusic.dmg`（ad-hoc 签名）。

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
