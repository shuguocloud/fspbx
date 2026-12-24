package service

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shuguocloud/go-zero/core/logx"
)

const (
	// recordingDefaultMaxList 未配置 MaxList 时的单页最大返回条数。
	recordingDefaultMaxList = 2000
	// recordingScanCacheTTL 目录扫描结果缓存时长：录音目录以写入为主、极少删除，
	// 短暂缓存可避免同一批分页/翻页请求重复 WalkDir 全目录（审计 022）。
	recordingScanCacheTTL = 3 * time.Second
)

// recordingExts 允许播放/下载的录音扩展名白名单（FreeSWITCH 默认 wav）。
var recordingExts = map[string]bool{".wav": true, ".mp3": true, ".ogg": true}

// RecordingConfig 录音文件管理运行参数（来自 yaml Recording 段）。
type RecordingConfig struct {
	// Enabled 是否启用录音管理
	Enabled bool
	// Dir 录音根目录（FreeSWITCH record_session 输出目录）
	Dir string
	// MaxList 单页最大返回条数（limit 上限），不再影响总数统计；<=0 使用默认值
	MaxList int64
	// UuidPattern 从文件名提取话单 UUID 的正则（取第一个分组）；留空时按「文件名去扩展名」关联
	UuidPattern string
}

// RecordingFile 录音文件元信息（列表接口返回）。
type RecordingFile struct {
	Name string `json:"name"`
	// Path 相对录音根目录的路径（斜杠分隔），下载时原样回传
	Path        string `json:"path"`
	Size        int64  `json:"size"`
	ModTime     int64  `json:"modTime"`
	RelatedUuid string `json:"relatedUuid"`
	Ext         string `json:"ext"`
}

// RecordingQuery 录音列表查询条件。
type RecordingQuery struct {
	// Keyword 文件名/相对路径模糊匹配（忽略大小写）
	Keyword string
	// StartTime / EndTime 按文件修改时间过滤，含边界
	StartTime *time.Time
	EndTime   *time.Time
	Offset    int64
	Limit     int64
}

// RecordingService 录音文件管理：只读扫描录音目录，不落库。
type RecordingService struct {
	cfg RecordingConfig

	// mu/cache/cacheAt 目录扫描结果短时缓存，避免分页请求重复全目录扫描
	mu      sync.Mutex
	cache   []RecordingFile
	cacheAt time.Time
}

func NewRecordingService(cfg RecordingConfig) *RecordingService {
	return &RecordingService{cfg: cfg}
}

// Enabled 开关打开且目录非空才视为可用。
func (s *RecordingService) Enabled() bool {
	return s.cfg.Enabled && strings.TrimSpace(s.cfg.Dir) != ""
}

// Dir 返回配置的录音根目录（未配置时为空串）。
func (s *RecordingService) Dir() string {
	return strings.TrimSpace(s.cfg.Dir)
}

// List 扫描录音目录并按条件过滤、排序、分页。
// total 为过滤后的真实文件数（不再被 MaxList 截断），MaxList 仅用于夹紧单页条数。
func (s *RecordingService) List(_ context.Context, q RecordingQuery) ([]RecordingFile, int64, error) {
	root, err := s.rootDir()
	if err != nil {
		return nil, 0, err
	}

	all, err := s.scan(root)
	if err != nil {
		return nil, 0, err
	}

	matched := filterRecordingFiles(all, q.Keyword, q.StartTime, q.EndTime)

	return paginateRecordingFiles(matched, q.Offset, clampRecordingLimit(q.Limit, s.maxList())), int64(len(matched)), nil
}

// ListByPrefix 按文件名前缀精确过滤（C11 会议录音）。
// 不复用 List 的 Keyword：那是模糊匹配，`conf-3001_` 会误命中 `conf-30011_` 的文件。
func (s *RecordingService) ListByPrefix(_ context.Context, prefix string, limit int64) ([]RecordingFile, error) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return nil, ErrParam("RecordingService.ListByPrefix", "prefix 不能为空")
	}

	root, err := s.rootDir()
	if err != nil {
		return nil, err
	}

	all, err := s.scan(root)
	if err != nil {
		return nil, err
	}

	matched := make([]RecordingFile, 0, len(all))
	for _, f := range all {
		if strings.HasPrefix(f.Name, prefix) {
			matched = append(matched, f)
		}
	}

	if limit <= 0 || limit > s.maxList() {
		limit = s.maxList()
	}
	if int64(len(matched)) > limit {
		matched = matched[:limit]
	}

	return matched, nil
}

// scan 返回目录内全部白名单文件（已按修改时间倒序），命中缓存时不重复 WalkDir。
func (s *RecordingService) scan(root string) ([]RecordingFile, error) {
	now := time.Now()

	s.mu.Lock()
	cached, cachedAt := s.cache, s.cacheAt
	s.mu.Unlock()

	if cached != nil && now.Sub(cachedAt) < recordingScanCacheTTL {
		return cached, nil
	}

	files, err := scanRecordingFiles(root, s.uuidMatcher())
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.cache = files
	s.cacheAt = now
	s.mu.Unlock()

	return files, nil
}

// Resolve 校验下载路径并返回绝对路径与文件信息。
func (s *RecordingService) Resolve(relPath string) (string, os.FileInfo, error) {
	root, err := s.rootDir()
	if err != nil {
		return "", nil, err
	}

	abs, err := resolveRecordingPath(root, relPath)
	if err != nil {
		return "", nil, err
	}

	info, statErr := os.Stat(abs)
	if statErr != nil || info.IsDir() {
		return "", nil, ErrNotFound("RecordingService.Download", "path="+relPath)
	}
	if !allowedRecordingExt(filepath.Ext(abs)) {
		return "", nil, ErrParam("RecordingService.Download", "不支持的录音格式")
	}

	return abs, info, nil
}

// rootDir 返回校验通过的录音根目录绝对路径。
// 未启用/未配置/目录不存在属于部署配置问题，返回 10503 并把原因写进 msg，
// 避免前端只看到笼统的「参数错误」（audit 2026-12-17）。
func (s *RecordingService) rootDir() (string, error) {
	if !s.cfg.Enabled {
		return "", ErrServiceUnavailable("RecordingService.List",
			"录音管理未启用，请设置 Recording.Enabled=true", "Recording.Enabled=false")
	}

	dir := strings.TrimSpace(s.cfg.Dir)
	if dir == "" {
		return "", ErrServiceUnavailable("RecordingService.List",
			"录音目录未配置，请设置 Recording.Dir 指向 FreeSWITCH 录音目录", "Recording.Dir 为空")
	}

	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", ErrServiceUnavailable("RecordingService.List",
			"录音目录无效："+dir, err.Error())
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return "", ErrServiceUnavailable("RecordingService.List",
			"录音目录不存在："+abs, "请检查 Recording.Dir 与挂载")
	}

	return filepath.Clean(abs), nil
}

// maxList 单页最大返回条数。
func (s *RecordingService) maxList() int64 {
	if s.cfg.MaxList > 0 {
		return s.cfg.MaxList
	}

	return recordingDefaultMaxList
}

// uuidMatcher 编译文件名 UUID 提取正则；未配置时返回 nil（按文件名去扩展名关联）。
// 正则非法时不阻断列表，退化为默认口径并在日志侧可见（构造期无法返回错误）。
func (s *RecordingService) uuidMatcher() *regexp.Regexp {
	pattern := strings.TrimSpace(s.cfg.UuidPattern)
	if pattern == "" {
		return nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		logx.Errorf("[recording] invalid Recording.UuidPattern=%q err=%v, fallback to filename", pattern, err)
		return nil
	}

	return re
}

// scanRecordingFiles 递归扫描目录，返回全部白名单文件（按修改时间倒序），uuidRe 用于提取话单 UUID（nil 时用文件名）。
// 无权限的子目录/文件直接跳过，不阻断整体扫描。
func scanRecordingFiles(root string, uuidRe *regexp.Regexp) ([]RecordingFile, error) {
	files := make([]RecordingFile, 0, 64)

	walkErr := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}

		name := d.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if !allowedRecordingExt(ext) {
			return nil
		}

		info, infoErr := d.Info()
		if infoErr != nil || info.IsDir() {
			return nil
		}

		rel, relErr := filepath.Rel(root, p)
		if relErr != nil {
			return nil
		}

		file := RecordingFile{
			Name:        name,
			Path:        filepath.ToSlash(rel),
			Size:        info.Size(),
			ModTime:     info.ModTime().Unix(),
			RelatedUuid: relatedUuid(name, uuidRe),
			Ext:         ext,
		}

		files = append(files, file)
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}

	sortRecordingFiles(files)

	return files, nil
}

// relatedUuid 由文件名推导关联话单 UUID：配置了正则取第一个分组（无分组取整个匹配），
// 否则按 FreeSWITCH 默认命名「<uuid>.<ext>」去扩展名（审计 073）。
func relatedUuid(name string, uuidRe *regexp.Regexp) string {
	if uuidRe != nil {
		if m := uuidRe.FindStringSubmatch(name); len(m) > 1 && m[1] != "" {
			return m[1]
		} else if len(m) == 1 && m[0] != "" {
			return m[0]
		}
	}

	return strings.TrimSuffix(name, filepath.Ext(name))
}

// sortRecordingFiles 修改时间倒序，同一时间按路径升序保证分页稳定。
func sortRecordingFiles(files []RecordingFile) {
	sort.Slice(files, func(i, j int) bool {
		if files[i].ModTime != files[j].ModTime {
			return files[i].ModTime > files[j].ModTime
		}

		return files[i].Path < files[j].Path
	})
}

// filterRecordingFiles 按关键字与修改时间过滤，返回过滤后的切片（保持原顺序）。
func filterRecordingFiles(files []RecordingFile, keyword string, start, end *time.Time) []RecordingFile {
	matched := make([]RecordingFile, 0, len(files))
	for _, f := range files {
		if matchRecordingFile(f, keyword, start, end) {
			matched = append(matched, f)
		}
	}

	return matched
}

// clampRecordingLimit 夹紧单页条数：limit<=0 返回 0（空页），超过 maxList 时按 maxList 截断。
func clampRecordingLimit(limit, maxList int64) int64 {
	if limit <= 0 {
		return 0
	}
	if maxList > 0 && limit > maxList {
		return maxList
	}

	return limit
}

// matchRecordingFile 关键字（文件名/相对路径，忽略大小写）与修改时间过滤。
func matchRecordingFile(f RecordingFile, keyword string, start, end *time.Time) bool {
	if kw := strings.ToLower(strings.TrimSpace(keyword)); kw != "" {
		if !strings.Contains(strings.ToLower(f.Name), kw) && !strings.Contains(strings.ToLower(f.Path), kw) {
			return false
		}
	}

	mtime := time.Unix(f.ModTime, 0)
	if start != nil && mtime.Before(*start) {
		return false
	}
	if end != nil && mtime.After(*end) {
		return false
	}

	return true
}

// paginateRecordingFiles 按 offset/limit 分页，越界返回空切片。
func paginateRecordingFiles(files []RecordingFile, offset, limit int64) []RecordingFile {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || offset >= int64(len(files)) {
		return []RecordingFile{}
	}

	end := offset + limit
	if end > int64(len(files)) {
		end = int64(len(files))
	}

	return files[offset:end]
}

// resolveRecordingPath 把前端回传的相对路径解析到录音根目录内。
// 拒绝绝对路径、盘符与 .. 穿越，并对符号链接按真实路径复核，保证只能访问 Recording.Dir 下的文件。
func resolveRecordingPath(root, relPath string) (string, error) {
	rel := strings.TrimSpace(relPath)
	if rel == "" {
		return "", ErrParam("RecordingService", "path 不能为空")
	}

	// 统一分隔符：Windows 下回传反斜杠也按目录分隔处理
	rel = filepath.FromSlash(strings.ReplaceAll(rel, "\\", "/"))
	// Windows 下 "/etc/passwd" 不算绝对路径，这里显式按绝对路径拒绝，
	// 保持接口契约「只接受相对录音目录的路径」在各平台一致。
	if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" || strings.HasPrefix(rel, string(filepath.Separator)) {
		return "", ErrParam("RecordingService", "path 必须为相对路径")
	}

	cleanRoot := filepath.Clean(root)
	abs := filepath.Clean(filepath.Join(cleanRoot, rel))
	inside, err := filepath.Rel(cleanRoot, abs)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return "", ErrParam("RecordingService", "path 超出录音目录范围")
	}

	// 字符串前缀判断无法拦住符号链接：目录内的软链可指向根目录之外。
	// 再按真实路径（EvalSymlinks）复核一次前缀（审计 073）
	realRoot, err := filepath.EvalSymlinks(cleanRoot)
	if err != nil {
		// 根目录无法解析（未创建/无权限）时退回上面的字符串前缀结果
		return abs, nil
	}
	realAbs, err := filepath.EvalSymlinks(abs)
	if err != nil {
		// 目标不存在时无法解析真实路径，保留原路径交给调用方 Stat 返回 404
		return abs, nil
	}
	inside, err = filepath.Rel(realRoot, realAbs)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return "", ErrParam("RecordingService", "path 超出录音目录范围")
	}

	return realAbs, nil
}

// allowedRecordingExt 扩展名白名单。注意 .wav 等已是小写，调用方需先 ToLower。
func allowedRecordingExt(ext string) bool {
	return recordingExts[strings.ToLower(ext)]
}
