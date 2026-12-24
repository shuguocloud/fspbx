package service

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/logx"
)

const (
	// voicemailDefaultMaxList 未配置 MaxList 时单个信箱最多返回的留言条数。
	voicemailDefaultMaxList = 500
	// voicemailDefaultProfile voicemail.conf.xml 里的 profile 名（本项目为 default）。
	voicemailDefaultProfile = "default"
)

var (
	// voicemailMailboxPattern 信箱目录名白名单。FS 用 mailbox id 作目录名，
	// 单域即分机号，多域形态可能是 user@domain，因此允许这些字符但禁止路径分隔与点开头。
	voicemailMailboxPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)
	// voicemailMessagePattern 留言文件名白名单。mod_voicemail 落盘为 msg_<uuid>.<ext>，
	// 广播留言是 msg_<uuid>_broadcast_<原文件名>，字符集同样落在该模式内。
	// 该正则同时承担路径穿越防护：不允许出现 / \ 与 ..
	voicemailMessagePattern = regexp.MustCompile(`^msg_[A-Za-z0-9][A-Za-z0-9._-]*\.(wav|mp3|ogg)$`)
)

// voicemailExts 允许播放/下载的扩展名白名单（与 mod_voicemail 的 file-extension 对齐）。
var voicemailExts = map[string]bool{".wav": true, ".mp3": true, ".ogg": true}

// VoicemailConfig 留言管理的运行参数（来自 yaml 的 Voicemail 段）。
type VoicemailConfig struct {
	// Enabled 是否启用留言管理
	Enabled bool
	// Dir 留言根目录（FreeSWITCH 的 $${storage_dir}/voicemail）
	Dir string
	// Profile voicemail.conf.xml 的 profile 名，留空按 default
	Profile string
	// Domains 域目录白名单，留空表示扫描全部域目录
	Domains []string
	// MaxList 单信箱返回上限，<=0 用默认值
	MaxList int64
	// MetaEnabled 是否读 FreeSWITCH 核心库 voicemail_msgs 表补充主叫/时长/已读状态。
	// 该表不是本项目所有，只读；表缺失或查询失败时自动降级为「仅文件事实」并只记一条告警。
	MetaEnabled bool
}

// VoicemailMetaReader 只读读取 FS 核心库留言元数据的抽象（实现见 repo.VoicemailMsgRepo）。
// 传 nil 表示不需要补充元数据。
type VoicemailMetaReader interface {
	ListByMailbox(ctx context.Context, mailbox, domain string, limit int) ([]model.FsVoicemailMsg, error)
}

// VoicemailMessage 一条留言。
// 文件事实来自目录扫描；主叫/时长/已读状态来自 FS 核心库 voicemail_msgs（配置开启且表可用时才有值）。
type VoicemailMessage struct {
	Name string `json:"name"`
	// Path 相对留言根目录的路径（斜杠分隔），仅用于展示与排障，下载按信箱 + 文件名定位
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
	Ext     string `json:"ext"`
	// Uuid 从 msg_<uuid>.<ext> 提取的留言 UUID，便于与 CDR / 审计做关联
	Uuid string `json:"uuid"`
	// 以下字段仅在元数据可用时有值（否则为零值，前端按 Meta 标志决定是否展示）
	CidName      string `json:"cidName"`
	CidNumber    string `json:"cidNumber"`
	Folder       string `json:"folder"`
	DurationSec  int64  `json:"durationSec"`
	CreatedEpoch int64  `json:"createdEpoch"`
	Read         bool   `json:"read"`
}

// VoicemailMessageService 语音信箱留言管理：只读扫描留言目录，不落库。
type VoicemailMessageService struct {
	cfg VoicemailConfig
	// meta 只读的 FS 核心库元数据来源，nil 表示不补充
	meta VoicemailMetaReader
	// metaBroken 首次查询失败后置位，后续请求不再重试（表缺失属于部署形态，不该每次请求都打库）
	metaBroken atomic.Bool
}

func NewVoicemailMessageService(cfg VoicemailConfig, meta VoicemailMetaReader) *VoicemailMessageService {
	return &VoicemailMessageService{cfg: cfg, meta: meta}
}

// Enabled 开关打开且目录非空才视为可用。
func (s *VoicemailMessageService) Enabled() bool {
	return s != nil && s.cfg.Enabled && strings.TrimSpace(s.cfg.Dir) != ""
}

// Dir 返回配置的留言根目录（未配置时为空串）。
func (s *VoicemailMessageService) Dir() string {
	if s == nil {
		return ""
	}

	return strings.TrimSpace(s.cfg.Dir)
}

// List 返回指定信箱的留言，按修改时间倒序（调用方需先校验信箱存在）。
// 第二个返回值是实际扫描到的目录列表，返回给前端便于排障（目录为空说明 FS 侧还没落盘）。
// 第三个返回值表示本次是否成功补充了 FS 核心库元数据（false 时前端不展示主叫/时长/状态列）。
func (s *VoicemailMessageService) List(ctx context.Context, mailbox, domain string) ([]VoicemailMessage, []string, bool, error) {
	if !s.Enabled() {
		return nil, nil, false, ErrParam("VoicemailMessageService.List",
			"留言管理未启用：请配置 Voicemail.Enabled=true 与 Voicemail.Dir")
	}

	dirs, err := s.mailboxDirs(mailbox, domain)
	if err != nil {
		return nil, nil, false, err
	}
	if len(dirs) == 0 {
		// 目录不存在不是错误：FS 侧尚未收到过该信箱的留言，或信箱号与实际目录不一致
		return []VoicemailMessage{}, nil, false, nil
	}

	root := s.Dir()
	max := s.cfg.MaxList
	if max <= 0 {
		max = voicemailDefaultMaxList
	}

	out := make([]VoicemailMessage, 0, 16)
	scanned := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		entries, readErr := os.ReadDir(dir)
		if readErr != nil {
			if os.IsNotExist(readErr) {
				continue
			}

			return nil, nil, false, ErrParam("VoicemailMessageService.List", "读取留言目录失败："+readErr.Error())
		}
		scanned = append(scanned, dir)

		for _, entry := range entries {
			if entry.IsDir() || !isVoicemailMessageFile(entry.Name()) {
				continue
			}
			info, infoErr := entry.Info()
			if infoErr != nil {
				continue
			}
			out = append(out, VoicemailMessage{
				Name:    entry.Name(),
				Path:    relSlash(root, filepath.Join(dir, entry.Name())),
				Size:    info.Size(),
				ModTime: info.ModTime().Unix(),
				Ext:     strings.ToLower(filepath.Ext(entry.Name())),
				Uuid:    voicemailMessageUuid(entry.Name()),
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].ModTime != out[j].ModTime {
			return out[i].ModTime > out[j].ModTime
		}

		return out[i].Name < out[j].Name
	})
	if int64(len(out)) > max {
		out = out[:max]
	}

	metaApplied := s.applyMeta(ctx, out, mailbox, domain, int(max))

	return out, scanned, metaApplied, nil
}

// applyMeta 用 FS 核心库的 voicemail_msgs 行补充主叫/时长/已读状态。
// 关联顺序：先按 file_path 的文件名精确匹配（FS 落盘名），再退化为按 uuid 匹配。
// 任何失败都只降级不报错——元数据是增强项，不能因为它让留言列表不可用。
func (s *VoicemailMessageService) applyMeta(ctx context.Context, msgs []VoicemailMessage, mailbox, domain string, limit int) bool {
	if s.meta == nil || !s.cfg.MetaEnabled || len(msgs) == 0 || s.metaBroken.Load() {
		return false
	}

	rows, err := s.meta.ListByMailbox(ctx, mailbox, domain, limit)
	if err != nil {
		// 表不存在（部署未启用 FS 核心库 MySQL）是常态，只记一次，后续直接跳过
		s.metaBroken.Store(true)
		logx.Errorf("读取 voicemail_msgs 失败，留言元数据降级为仅文件事实：%v", err)

		return false
	}
	if len(rows) == 0 {
		return false
	}

	byName := make(map[string]*model.FsVoicemailMsg, len(rows))
	byUuid := make(map[string]*model.FsVoicemailMsg, len(rows))
	for i := range rows {
		row := &rows[i]
		if name := filepath.Base(strings.ReplaceAll(row.FilePath.String, `\`, "/")); name != "" && name != "." {
			byName[name] = row
		}
		if row.Uuid != "" {
			byUuid[row.Uuid] = row
		}
	}

	for i := range msgs {
		row := byName[msgs[i].Name]
		if row == nil && msgs[i].Uuid != "" {
			row = byUuid[msgs[i].Uuid]
		}
		if row == nil {
			continue
		}
		msgs[i].CidName = row.CidName.String
		msgs[i].CidNumber = row.CidNumber.String
		msgs[i].Folder = row.InFolder.String
		msgs[i].DurationSec = row.MessageLen
		msgs[i].CreatedEpoch = row.CreatedEpoch
		msgs[i].Read = row.ReadEpoch > 0
	}

	return true
}

// Resolve 定位某个信箱下的留言文件，返回绝对路径与文件信息。
// 文件名走白名单正则 + 目录归属校验，双重防路径穿越。
func (s *VoicemailMessageService) Resolve(mailbox, domain, name string) (string, os.FileInfo, error) {
	if !s.Enabled() {
		return "", nil, ErrParam("VoicemailMessageService.Download",
			"留言管理未启用：请配置 Voicemail.Enabled=true 与 Voicemail.Dir")
	}
	if !isVoicemailMessageFile(name) {
		return "", nil, ErrParam("VoicemailMessageService.Download", "非法的留言文件名")
	}

	dirs, err := s.mailboxDirs(mailbox, domain)
	if err != nil {
		return "", nil, err
	}
	for _, dir := range dirs {
		abs := filepath.Join(dir, name)
		// 白名单已排除分隔符与 ..，这里再做一次归属校验，防止拼接后被解析到目录外
		if relSlash(dir, abs) != name {
			continue
		}
		info, statErr := os.Stat(abs)
		if statErr != nil || info.IsDir() {
			continue
		}
		if !voicemailExts[strings.ToLower(filepath.Ext(abs))] {
			continue
		}

		return abs, info, nil
	}

	return "", nil, ErrNotFound("VoicemailMessageService.Download", "mailbox="+mailbox+" name="+name)
}

// mailboxDirs 解析信箱可能存在的留言目录。
// 布局：<Dir>/<Profile>/<Domain>/<Mailbox>；domain 为空时遍历所有域目录，
// 同时兜底 <Dir>/<Profile>/<Mailbox>（无域目录的部署形态）。
func (s *VoicemailMessageService) mailboxDirs(mailbox, domain string) ([]string, error) {
	mailbox = strings.TrimSpace(mailbox)
	if !voicemailMailboxPattern.MatchString(mailbox) {
		return nil, ErrParam("VoicemailMessageService", "非法的信箱号")
	}

	profile := strings.TrimSpace(s.cfg.Profile)
	if profile == "" {
		profile = voicemailDefaultProfile
	}
	base := filepath.Join(s.Dir(), profile)

	var candidates []string
	if d := strings.TrimSpace(domain); d != "" {
		if !voicemailMailboxPattern.MatchString(d) {
			return nil, ErrParam("VoicemailMessageService", "非法的域")
		}
		candidates = append(candidates, filepath.Join(base, d, mailbox))
	} else {
		for _, d := range s.domainDirs(base) {
			candidates = append(candidates, filepath.Join(base, d, mailbox))
		}
		candidates = append(candidates, filepath.Join(base, mailbox))
	}

	dirs := make([]string, 0, len(candidates))
	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			dirs = append(dirs, dir)
		}
	}

	return dirs, nil
}

// domainDirs 列出 <Dir>/<Profile> 下的域目录；配置了 Domains 白名单时只保留名单内目录。
func (s *VoicemailMessageService) domainDirs(base string) []string {
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil
	}

	allowed := make(map[string]struct{}, len(s.cfg.Domains))
	for _, d := range s.cfg.Domains {
		if d = strings.TrimSpace(d); d != "" {
			allowed[d] = struct{}{}
		}
	}

	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if len(allowed) > 0 {
			if _, ok := allowed[entry.Name()]; !ok {
				continue
			}
		}
		out = append(out, entry.Name())
	}

	return out
}

// isVoicemailMessageFile 判定文件名是否为可对外提供的留言文件。
func isVoicemailMessageFile(name string) bool {
	if !voicemailMessagePattern.MatchString(name) {
		return false
	}

	return voicemailExts[strings.ToLower(filepath.Ext(name))]
}

// voicemailMessageUuid 从 msg_<uuid>.<ext> 中取出 uuid 部分；不符合命名时返回空串。
func voicemailMessageUuid(name string) string {
	trimmed := strings.TrimSuffix(name, filepath.Ext(name))
	if !strings.HasPrefix(trimmed, "msg_") {
		return ""
	}

	return strings.TrimPrefix(trimmed, "msg_")
}

// relSlash 计算相对路径并统一为斜杠分隔；失败时返回空串（调用方按「不在目录内」处理）。
func relSlash(base, target string) string {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return ""
	}

	return filepath.ToSlash(rel)
}
