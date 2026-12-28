# 媒体库清理 (media-clean)

基于 [mygo](https://github.com/egoist/mygo)（Go + Web 前端）的桌面小工具：扫描电影/剧集媒体库，找出**主视频文件已丢失**的残留目录和元数据文件，人工确认后批量删除。

典型场景：视频文件删了，但 nfo、poster、clearlogo、字幕等还散落在原地；或者整个影片目录只剩一堆没有视频的元数据。

## 功能

- **媒体库管理**：通过系统文件夹选择框添加媒体库（如 `Z:\movies`、`Z:\shows`），持久化保存，下次直接用；每个库可单独扫描或移除。
- **扫描**：递归找出两类残留——
  - 整个目录里没有任何视频文件（含嵌套，如只剩 nfo 的 Season 目录）；
  - 散落在库根目录的元数据/美术图/字幕文件，按文件名匹配不到主视频的。
- **人工核对**：每条结果带类型徽章、大小、文件数和删除原因；「打开所在目录」——文件会打开上级目录并定位选中它，目录则直接打开；单击行任意位置切换勾选，当前行高亮固定。
- **删除**：默认全选，可全选/全不选；支持底部批量删除和每行单独删除；确认框在按钮旁弹出。

## 扫描规则

- **视频扩展名**：mp4/mkv/avi/mov/ts/m2ts/iso/rmvb 等常见格式（含蓝光原盘的 m2ts）。
- **蓝光原盘**：目录里出现 `BDMV` 子目录即按原盘整体处理——`BDMV\STREAM` 里有 m2ts 则整个目录保留，没有则整个目录（含 `BDMV`、`CERTIFICATE` 及任何杂项目录）作为一条残留项。不拆开评判 `BACKUP`/`CLIPINF`/`META` 等内部结构。
- **根目录散落文件**：非视频文件按文件名 stem 与同目录视频匹配（能识别 `-clearlogo`、`-fanart` 等美术图后缀和 `.chs.srt` 这类字幕语言标签）；匹配不到主视频才判残留。
- **辅助目录**：`tmdb`（TMDB 元数据缓存）不单独标记；但若所在影片目录主视频没了，它会随整个目录一起删。
- **不碰的东西**：视频文件本身、仍在使用中的元数据、隐藏文件、符号链接、`$RECYCLE.BIN`、`System Volume Information`。

## 安全机制

- 删除前后端二次校验：路径必须在已添加的媒体库内；目录里确实没有视频；文件确实匹配不到归属视频。任何一条不满足直接拒绝。
- 删除是**永久删除，不进回收站**，确认框会明确提示。
- 「打开所在目录」遇到路径已不存在（多半已被删掉）会自动把该行从列表移除。

## 开发与构建

依赖：Go 1.27+、[Bun](https://bun.sh/)。

```bash
bun install        # 安装前端依赖
bun run dev        # 开发模式（自动热重载）
bun run generate   # 修改 Go 侧服务后重新生成 TS 绑定
bun run typecheck  # TS 类型检查
bun run test       # Go 测试（go test .）
bun run build      # 打包桌面应用，产物在 build/
```

## 项目结构

```
main.go            Go 后端：Cleaner 服务（媒体库/扫描/删除/打开目录）+ 扫描进度事件
reveal_windows.go  Windows 打开并定位（shell32 SHOpenFolderAndSelectItems / ShellExecuteW）
reveal_other.go    macOS/Linux 降级实现
main_test.go       扫描与删除校验的测试用例
index.html         页面结构
src/main.ts        前端逻辑（库管理、扫描、列表、弹出确认框）
src/style.css      样式（深浅色自适应）
src/mygo.ts        mygo generate 生成的 TS 绑定（勿手改）
```

媒体库列表保存在 `%APPDATA%\media-clean\libraries.json`。
