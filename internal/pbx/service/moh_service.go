package service

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// mohNamePattern 等待音标识：小写字母、数字、下划线，长度 1~32。
var mohNamePattern = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

// mohSchemePattern 允许的 URI scheme。
// 只放行 FS 明确支持且不会引入外呼/命令执行的几类：
//   local_stream     内置或自定义等待音流
//   tone_stream      提示音
//   silence_stream   静默
//   file_string      单个音频文件
// 刻意不放行 switch://、http:// 等：前者可加载模块，后者会让 FS 去访问外部主机。
var mohSchemePattern = regexp.MustCompile(`^(local_stream|tone_stream|silence_stream|file_string)://(.*)$`)

// mohIllegalChars 与队列侧 mohFileIllegalChars 保持同一口径：
// XML 元字符会破坏 dialplan，空白无法在 action data 里稳定表达。
const mohIllegalChars = "<>\"'& \t\r\n"

// MohService 等待音目录（C7）。
//
// 职责边界：只管理「引用」，不管理「文件」。音频文件需运维放到 FS 主机
// （local_stream.conf.xml 的 directory 或 sounds 目录），因为 fspbx 与 FS
// 可能不同机且当前无共享存储/上传通道。
type MohService struct {
	repo      *repo.MohRepo
	queueRepo *repo.QueueRepo
	esl       *esl.Client
}

func NewMohService(r *repo.MohRepo, queueRepo *repo.QueueRepo, eslClient *esl.Client) *MohService {
	return &MohService{repo: r, queueRepo: queueRepo, esl: eslClient}
}

func (s *MohService) List(ctx context.Context, q repo.MohQuery) ([]model.PbxMoh, int64, error) {
	return s.repo.List(ctx, q)
}

// ListEnabled 供前端下拉选择使用。
func (s *MohService) ListEnabled(ctx context.Context) ([]model.PbxMoh, error) {
	return s.repo.ListEnabled(ctx)
}

func (s *MohService) Get(ctx context.Context, id uint64) (*model.PbxMoh, error) {
	row, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("MohService.Get", "id 不存在")
		}
		return nil, err
	}
	return row, nil
}

func (s *MohService) Create(ctx context.Context, m *model.PbxMoh) (*model.PbxMoh, error) {
	if err := normalizeAndValidateMoh(m, "MohService.Create"); err != nil {
		return nil, err
	}
	if existing, err := s.repo.FindByUri(ctx, m.Uri); err == nil {
		return nil, ErrParam("MohService.Create", "等待音 "+existing.Uri+" 已登记（id="+itoa(existing.Id)+"）")
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.repo.Insert(ctx, m)
	if err != nil {
		return nil, err
	}
	m.Id = uint64(id)
	ReloadXmlIfDirty(ctx, s.esl, "moh.Create", m.Uri)
	return s.Get(ctx, m.Id)
}

func (s *MohService) Update(ctx context.Context, m *model.PbxMoh) (*model.PbxMoh, error) {
	if m.Id == 0 {
		return nil, ErrParam("MohService.Update", "id 不能为空")
	}
	if err := normalizeAndValidateMoh(m, "MohService.Update"); err != nil {
		return nil, err
	}

	current, err := s.repo.FindById(ctx, m.Id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("MohService.Update", "id 不存在")
		}
		return nil, err
	}

	if existing, err := s.repo.FindByUri(ctx, m.Uri); err == nil {
		if existing.Id != m.Id {
			return nil, ErrParam("MohService.Update", "等待音 "+existing.Uri+" 已被其他条目登记（id="+itoa(existing.Id)+"）")
		}
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	// 改 URI 会影响所有引用该条的队列，必须先确认没有引用
	if current.Uri != m.Uri {
		refs, err := s.queueRepo.ListByMohFile(ctx, current.Uri)
		if err != nil {
			return nil, err
		}
		if len(refs) > 0 {
			return nil, ErrParam("MohService.Update",
				"该等待音仍被队列引用（"+queueNoList(refs)+"），请先改掉这些队列的等待音再修改 URI")
		}
	}

	// 停用但仍被引用：不允许，否则队列会播不出等待音且无人察觉
	if current.Enabled == 1 && m.Enabled == 0 {
		refs, err := s.queueRepo.ListByMohFile(ctx, current.Uri)
		if err != nil {
			return nil, err
		}
		if len(refs) > 0 {
			return nil, ErrParam("MohService.Update",
				"该等待音仍被队列引用（"+queueNoList(refs)+"），请先改掉这些队列的等待音再停用")
		}
	}

	affected, err := s.repo.Update(ctx, m)
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, ErrNotFound("MohService.Update", "id 不存在")
	}
	ReloadXmlIfDirty(ctx, s.esl, "moh.Update", m.Uri)
	return s.Get(ctx, m.Id)
}

func (s *MohService) Delete(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrParam("MohService.Delete", "id 不能为空")
	}
	current, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound("MohService.Delete", "id 不存在")
		}
		return err
	}

	refs, err := s.queueRepo.ListByMohFile(ctx, current.Uri)
	if err != nil {
		return err
	}
	if len(refs) > 0 {
		return ErrParam("MohService.Delete",
			"该等待音仍被队列引用（"+queueNoList(refs)+"），删除后这些队列会失去等待音，请先调整引用")
	}

	if _, err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	ReloadXmlIfDirty(ctx, s.esl, "moh.Delete", current.Uri)
	return nil
}

// Usage 返回某条等待音被哪些队列引用，用于「使用面可见」。
func (s *MohService) Usage(ctx context.Context, id uint64) ([]model.PbxQueue, error) {
	current, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.queueRepo.ListByMohFile(ctx, current.Uri)
}

// queueNoList 把引用队列拼成可读串，错误提示里直接列出号码便于运维定位。
func queueNoList(queues []model.PbxQueue) string {
	const maxShow = 5
	parts := make([]string, 0, maxShow+1)
	for i, q := range queues {
		if i >= maxShow {
			parts = append(parts, "...")
			break
		}
		parts = append(parts, q.QueueNo)
	}
	return strings.Join(parts, "、")
}

// normalizeAndValidateMoh 归一化并校验等待音条目。拆成独立函数便于单测。
func normalizeAndValidateMoh(m *model.PbxMoh, where string) error {
	m.Name = strings.ToLower(Trimmed(m.Name))
	m.Uri = Trimmed(m.Uri)
	m.Description = Trimmed(m.Description)
	m.Remark = Trimmed(m.Remark)

	if !mohNamePattern.MatchString(m.Name) {
		return ErrParam(where, "name 仅允许小写字母、数字和下划线，长度 1~32")
	}
	if len(m.Uri) > 255 {
		return ErrParam(where, "uri 长度不能超过 255")
	}
	if reason := validateMohUri(m.Uri); reason != "" {
		return ErrParam(where, reason)
	}
	if m.Enabled != 0 && m.Enabled != 1 {
		return ErrParam(where, "enabled 只能为 0 或 1")
	}
	if utf8.RuneCountInString(m.Description) > 128 {
		return ErrParam(where, "description 长度不能超过 128")
	}
	if utf8.RuneCountInString(m.Remark) > 128 {
		return ErrParam(where, "remark 长度不能超过 128")
	}
	return nil
}

// validateMohUri 校验等待音 URI，返回空串表示合法。
// 该值最终会进入 dialplan 的 action data，必须在保存侧就挡住破坏性字符。
func validateMohUri(uri string) string {
	if uri == "" {
		return "uri 不能为空，留空请使用队列的「默认等待音」"
	}
	if strings.ContainsAny(uri, mohIllegalChars) {
		return "uri 不能包含 XML 元字符或空白"
	}
	if strings.Contains(uri, "..") {
		return "uri 不能包含 .."
	}

	// 无 scheme：按 FS sound prefix 解析的相对路径，只允许相对形式
	if !strings.Contains(uri, "://") {
		if strings.HasPrefix(uri, "/") {
			return "uri 不支持绝对路径，请使用 local_stream:// 形式或相对 sounds 目录的路径"
		}
		return ""
	}

	matched := mohSchemePattern.FindStringSubmatch(uri)
	if matched == nil {
		return "uri 仅支持 local_stream:// tone_stream:// silence_stream:// file_string:// 或相对路径"
	}
	// file_string 的路径部分同样不允许绝对路径（会脱离 sounds 目录约束）
	if matched[1] == "file_string" && strings.HasPrefix(matched[2], "/") {
		return "file_string:// 不支持绝对路径"
	}
	if strings.TrimSpace(matched[2]) == "" {
		return "uri 缺少 " + matched[1] + ":// 之后的取值"
	}
	return ""
}
