package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo"
)

// ============================================================
// 数据类型
// ============================================================

// Finding 是一条扫描出的可清理项。
type Finding struct {
	Path   string `json:"path"`
	Type   string `json:"type"` // "dir" | "file"
	Size   int64  `json:"size"` // 字节；目录为目录内所有文件之和
	Files  int    `json:"files"`
	Reason string `json:"reason"`
}

// ScanProgress 是扫描进度事件。
type ScanProgress struct {
	Root    string `json:"root"`
	Current string `json:"current"`
	Found   int    `json:"found"`
}

// DeleteFailure 是删除失败的条目。
type DeleteFailure struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// DeleteResult 是批量删除的结果。
type DeleteResult struct {
	Deleted int             `json:"deleted"`
	Failed  []DeleteFailure `json:"failed"`
}

// ScanProgressEvent 在扫描过程中持续推送到前端。
var ScanProgressEvent = mygo.NewEvent[ScanProgress]("scanProgress")

// ============================================================
// 扩展名规则
// ============================================================

var videoExts = map[string]bool{
	".mp4": true, ".mkv": true, ".avi": true, ".mov": true, ".wmv": true,
	".flv": true, ".webm": true, ".m4v": true, ".mpg": true, ".mpeg": true,
	".ts": true, ".m2ts": true, ".mts": true, ".iso": true, ".vob": true,
	".rmvb": true, ".rm": true, ".3gp": true, ".asf": true, ".wtv": true,
	".tp": true, ".trp": true, ".divx": true, ".f4v": true, ".ogm": true,
	".evo": true, ".pmp": true, ".mpe": true, ".qt": true, ".vro": true,
}

// 字幕文件常见的语言/标签"假扩展名"，匹配视频时先剥掉。
var subTags = map[string]bool{
	"zh": true, "chs": true, "cht": true, "eng": true, "chi": true,
	"en": true, "cn": true, "tw": true, "hk": true, "sc": true, "tc": true,
	"jp": true, "jpn": true, "kor": true, "ko": true, "default": true,
	"forced": true, "sdh": true, "cc": true, "simple": true,
	"simplified": true, "traditional": true,
}

// tinyMediaManager / Kodi 风格的美术图后缀，如 "片名-clearlogo.png"。
var assetSuffixes = []string{
	"clearlogo", "clearart", "fanart", "poster", "banner", "disc", "discart",
	"art", "landscape", "thumb", "backdrop", "logo", "keyart", "characterart",
	"albumart", "music", "wide", "16x9", "2x3", "hero", "square",
}

// 通用命名的元数据文件（poster.jpg / movie.nfo 这种），不属于任何具体视频。
var genericNames = map[string]bool{
	"poster": true, "fanart": true, "banner": true, "clearlogo": true,
	"clearart": true, "landscape": true, "thumb": true, "backdrop": true,
	"logo": true, "disc": true, "discart": true, "art": true, "cover": true,
	"folder": true, "movie": true, "tvshow": true, "keyart": true,
	"characterart": true, "albumart": true, "season": true,
}

// ============================================================
// 媒体库列表持久化（用户配置目录）
// ============================================================

func storePath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "media-clean")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "libraries.json"), nil
}

func loadLibraries() []string {
	p, err := storePath()
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var libs []string
	if json.Unmarshal(data, &libs) != nil {
		return nil
	}
	return libs
}

func saveLibraries(libs []string) error {
	p, err := storePath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(libs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// ============================================================
// Cleaner 服务（暴露给前端）
// ============================================================

type Cleaner struct{}

// ListLibraries 返回已添加的媒体库目录。
func (Cleaner) ListLibraries() []string {
	return loadLibraries()
}

// AddLibrary 添加一个媒体库目录并持久化，返回更新后的列表。
func (Cleaner) AddLibrary(path string) ([]string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("路径不能为空")
	}
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("需要绝对路径，例如 Z:\\movies（收到: %s）", path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("目录不存在或无法访问: %s", path)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("不是目录: %s", path)
	}
	libs := loadLibraries()
	for _, l := range libs {
		if strings.EqualFold(l, path) {
			return libs, nil // 已存在，幂等
		}
	}
	libs = append(libs, path)
	if err := saveLibraries(libs); err != nil {
		return nil, err
	}
	return libs, nil
}

// RemoveLibrary 删除一个媒体库目录（只移出列表，不动磁盘），返回更新后的列表。
func (Cleaner) RemoveLibrary(path string) []string {
	libs := loadLibraries()
	out := libs[:0]
	for _, l := range libs {
		if !strings.EqualFold(l, path) {
			out = append(out, l)
		}
	}
	_ = saveLibraries(out)
	return out
}

// PickLibrary 弹出系统文件夹选择框，返回选中的目录（取消返回空串）。
func (Cleaner) PickLibrary() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       "选择媒体库目录",
		Directory:   true,
		ButtonLabel: "添加",
	})
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil // 用户取消
	}
	return filepath.Clean(paths[0]), nil
}

// Scan 扫描指定的一个媒体库，返回"主视频文件缺失"的目录和散落文件。
func (Cleaner) Scan(root string) ([]Finding, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, errors.New("请选择要扫描的媒体库")
	}
	root = filepath.Clean(root)
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("目录不存在或无法访问: %s", root)
	}
	win := mygo.CurrentWindow()
	findings := scanRoot(root, win, 0)
	sort.Slice(findings, func(i, j int) bool { return findings[i].Path < findings[j].Path })
	return findings, nil
}

// OpenInExplorer 打开路径所在位置，方便人工核对：
// 文件 -> 打开上级目录并定位选中它；目录 -> 直接打开该目录。
func (Cleaner) OpenInExplorer(path string) error {
	path = filepath.Clean(strings.TrimSpace(path))
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("路径不存在: %s", path)
	}
	if info.IsDir() {
		return openFolderInFileManager(path)
	}
	return revealInFileManager(path)
}

func emitProgress(win *mygo.Window, root, current string, found int) {
	if win == nil {
		return
	}
	_ = ScanProgressEvent.Emit(win, ScanProgress{Root: root, Current: current, Found: found})
}

func skipName(name string) bool {
	return strings.HasPrefix(name, ".") || strings.EqualFold(name, "$RECYCLE.BIN") ||
		strings.EqualFold(name, "System Volume Information")
}

// isAuxDir 是辅助目录（如 TMDB 元数据缓存）：
// - 作为独立条目时不标记（在影片目录里主视频还在、或在媒体库根目录是全局缓存）
// - 但它不豁免所在目录：所在影片目录主视频没了，整个目录（含 tmdb）一起标记删除
func isAuxDir(name string) bool {
	return strings.EqualFold(name, "tmdb")
}

// isAtomicName 是蓝光原盘的结构目录名（BDMV/CERTIFICATE）。
// 不靠固定子目录白名单排除，而是靠结构探测：只要目录里出现 BDMV 子目录，
// 整个目录就按原盘处理——不再往里下钻，BACKUP/CLIPINF/CERTIFICATE 等内部结构
// 天生没视频也不单独评判；主视频就是 STREAM 里的 m2ts，整个原盘由包含它的
// 目录统一判定（有 m2ts 就整体保留，没有就整体删除）。
func isAtomicName(name string) bool {
	return strings.EqualFold(name, "bdmv") || strings.EqualFold(name, "certificate")
}

// isDiscDir 判断 dir 是否为蓝光原盘目录：自身叫 BDMV/CERTIFICATE，
// 或其直接子目录里存在 BDMV。
func isDiscDir(dir string, entries []os.DirEntry) bool {
	if isAtomicName(filepath.Base(dir)) {
		return true
	}
	for _, e := range entries {
		if e.IsDir() && isAtomicName(e.Name()) {
			return true
		}
	}
	return false
}

// scanDirForFindings 递归扫描：目录本身没有视频则整目录记为残留；
// 有视频则继续下钻子目录，把嵌套的无视频子目录（如空的 Season）也找出来。
// 蓝光原盘目录（含 BDMV 子目录）不下钻，内部结构不单独评判。
func scanDirForFindings(dir string, win *mygo.Window, root string, found int, findings *[]Finding) {
	hasVideo, size, count := scanTree(dir)
	if !hasVideo {
		*findings = append(*findings, Finding{
			Path:   dir,
			Type:   "dir",
			Size:   size,
			Files:  count,
			Reason: fmt.Sprintf("整个目录里没有任何视频文件，残留 %d 个文件（%s）", count, humanSize(size)),
		})
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	if isDiscDir(dir, entries) {
		return // 原盘目录：整体保留，内部结构不拆开评判
	}
	for _, e := range entries {
		if !e.IsDir() || skipName(e.Name()) || isAuxDir(e.Name()) || isAtomicName(e.Name()) {
			continue
		}
		emitProgress(win, root, filepath.Join(dir, e.Name()), found+len(*findings))
		scanDirForFindings(filepath.Join(dir, e.Name()), win, root, found, findings)
	}
}

func scanRoot(root string, win *mygo.Window, found int) []Finding {
	var findings []Finding
	entries, err := os.ReadDir(root)
	if err != nil {
		return findings
	}

	// 先收集根目录下所有视频文件的 stem，用于判断散落文件是否有归属。
	videoStems := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !videoExts[strings.ToLower(filepath.Ext(e.Name()))] {
			continue
		}
		videoStems[strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))] = true
	}

	for _, e := range entries {
		name := e.Name()
		if skipName(name) {
			continue
		}
		full := filepath.Join(root, name)
		info, err := e.Info()
		if err != nil {
			continue // 失效的符号链接等
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			continue // 不碰符号链接
		}

		emitProgress(win, root, full, found+len(findings))

		if info.IsDir() {
			if isAuxDir(name) {
				continue // tmdb 等辅助目录不清理；BDMV 等原盘结构交给 scanDirForFindings 统一评判
			}
			scanDirForFindings(full, win, root, found, &findings)
			continue
		}

		// 根目录散落文件：视频本身不清理，只清理失去主视频的元数据/美术图/字幕。
		ext := strings.ToLower(filepath.Ext(name))
		if videoExts[ext] {
			continue
		}
		if isOrphanAsset(name, videoStems) {
			reason := "同目录下没有与之对应的主视频文件"
			if genericNames[strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))] ||
				genericNames[strings.ToLower(stripSuffixes(strings.TrimSuffix(name, filepath.Ext(name))))] {
				reason = "通用元数据文件（poster/fanart/nfo 等），已不属于任何视频"
			}
			findings = append(findings, Finding{
				Path:   full,
				Type:   "file",
				Size:   info.Size(),
				Files:  1,
				Reason: reason,
			})
		}
	}
	return findings
}

// scanTree 递归统计一个目录：是否包含视频、总大小、文件数。
func scanTree(dir string) (hasVideo bool, size int64, count int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, 0, 0
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || info.Mode()&fs.ModeSymlink != 0 {
			continue
		}
		if info.IsDir() {
			hv, s, c := scanTree(filepath.Join(dir, e.Name()))
			hasVideo = hasVideo || hv
			size += s
			count += c
			continue
		}
		count++
		size += info.Size()
		if videoExts[strings.ToLower(filepath.Ext(e.Name()))] {
			hasVideo = true
		}
	}
	return hasVideo, size, count
}

// isOrphanAsset 判断根目录下的非视频文件是否已经失去主视频。
func isOrphanAsset(name string, videoStems map[string]bool) bool {
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	base := strings.ToLower(stripSubTags(stem))
	base = strings.ToLower(stripSuffixes(base))
	if base == "" {
		return false
	}
	if genericNames[base] {
		return true
	}
	for vs := range videoStems {
		if vs == base {
			return false // 视频还在
		}
		// 保守前缀匹配：视频名以 asset 名开头且边界是分隔符，视为同一部片
		if strings.HasPrefix(vs, base) && len(vs) > len(base) {
			next := vs[len(base)]
			if next == '.' || next == '-' || next == '_' || next == ' ' || next == '(' || next == '[' {
				return false
			}
		}
	}
	return true
}

// stripSubTags 去掉字幕的语言标签伪扩展名："Movie.zh" -> "Movie"。
func stripSubTags(stem string) string {
	for {
		ext := strings.ToLower(filepath.Ext(stem))
		if ext == "" || !subTags[ext[1:]] {
			return stem
		}
		stem = stem[:len(stem)-len(ext)]
	}
}

// stripSuffixes 去掉 "-clearlogo" 这类美术图后缀（可叠加，可含 "-" / "." / 空格分隔）。
func stripSuffixes(stem string) string {
	for changed := true; changed; {
		changed = false
		lower := strings.ToLower(stem)
		for _, suf := range assetSuffixes {
			for _, sep := range []string{"-", ".", " "} {
				s := sep + suf
				if len(stem) > len(s) && strings.HasSuffix(lower, s) {
					stem = stem[:len(stem)-len(s)]
					changed = true
					break
				}
			}
			if changed {
				break
			}
		}
	}
	return stem
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// ============================================================
// 删除（带安全复核）
// ============================================================

// Delete 删除选中的路径。删除前会重新校验：必须在已添加的媒体库内，
// 且目录里确实没有视频、文件确实没有归属视频，防止删掉误勾的正常内容。
func (Cleaner) Delete(paths []string) (DeleteResult, error) {
	libs := loadLibraries()
	if len(libs) == 0 {
		return DeleteResult{}, errors.New("没有已添加的媒体库")
	}
	var res DeleteResult
	for _, p := range paths {
		p = filepath.Clean(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if err := validateForDelete(p, libs); err != nil {
			res.Failed = append(res.Failed, DeleteFailure{Path: p, Error: err.Error()})
			continue
		}
		var err error
		if info, statErr := os.Lstat(p); statErr == nil && info.IsDir() {
			err = os.RemoveAll(p)
		} else {
			err = os.Remove(p)
		}
		if err != nil {
			res.Failed = append(res.Failed, DeleteFailure{Path: p, Error: err.Error()})
		} else {
			res.Deleted++
		}
	}
	return res, nil
}

func validateForDelete(p string, libs []string) error {
	inLibrary := false
	for _, l := range libs {
		lp := strings.ToLower(filepath.Clean(l)) + string(os.PathSeparator)
		pp := strings.ToLower(p)
		if strings.HasPrefix(pp, lp) && pp != strings.ToLower(filepath.Clean(l)) {
			inLibrary = true
			break
		}
	}
	if !inLibrary {
		return errors.New("路径不在已添加的媒体库内，拒绝删除")
	}

	info, err := os.Lstat(p)
	if err != nil {
		return errors.New("路径已不存在（可能已被删除）")
	}
	if info.IsDir() {
		if hasVideo, _, _ := scanTree(p); hasVideo {
			return errors.New("目录里存在视频文件，拒绝删除")
		}
		return nil
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return errors.New("符号链接，拒绝删除")
	}
	ext := strings.ToLower(filepath.Ext(p))
	if videoExts[ext] {
		return errors.New("这是视频文件，拒绝删除")
	}
	// 重新确认当前目录里没有归属视频
	dir := filepath.Dir(p)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	stems := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if videoExts[strings.ToLower(filepath.Ext(e.Name()))] {
			stems[strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))] = true
		}
	}
	if !isOrphanAsset(filepath.Base(p), stems) {
		return errors.New("该文件的主视频仍然存在，拒绝删除")
	}
	return nil
}

// ============================================================
// 应用入口
// ============================================================

func main() {
	mygo.Bind(Cleaner{})

	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "媒体库清理",
			Width:           1360,
			Height:          900,
			MinWidth:        1024,
			MinHeight:       768,
			BackgroundColor: "light-dark(#f6f7f9, #0f1115)",
			StateKey:        "main",
			URL:             "/",
		})
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}