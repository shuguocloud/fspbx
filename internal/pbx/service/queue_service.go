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

// queueNoPattern 队列号允许的字符。
var queueNoPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// mohFileIllegalChars 等待音文件不允许的字符：XML 元字符会破坏 dialplan，空白与 .. 也不允许（审计 053）。
const mohFileIllegalChars = "<>\"'& \t\r\n"

// maxCallSecLimit 队列级最长通话时长上限（秒），0 表示沿用全局 Acd.MaxCallSeconds（审计 068）。
const maxCallSecLimit = 86400

// 队列分配策略（差异化调度由 internal/acd/matchScript 实现）。
const (
	StrategyLongestIdle   = "longest-idle"
	StrategyRoundRobin    = "round-robin"
	StrategyFewestCalls   = "fewest-calls"
	StrategySkillWeighted = "skill-weighted"
)

// validStrategies 允许的分配策略集合。
var validStrategies = map[string]bool{
	StrategyLongestIdle:   true,
	StrategyRoundRobin:    true,
	StrategyFewestCalls:   true,
	StrategySkillWeighted: true,
}

// QueueService 队列与队列坐席绑定管理。
type QueueService struct {
	queueRepo *repo.QueueRepo
	agentRepo *repo.AgentRepo
	esl       *esl.Client
	// conferences 会议号存在性校验（C6）：队列号与会议号共用被叫号码空间，
	// 撞号会让同一被叫同时命中两种动态路由。nil 表示不校验。
	conferences *repo.ConferenceRepo
	// mohRepo 等待音目录（C7）：校验 moh_file 引用完整性。nil 表示不校验。
	mohRepo *repo.MohRepo
	// domainEnabled 按域路由开关（XmlCurl.DomainRoutingEnabled，M3.2-2 二期）。
	// 关闭时忽略 domain 字段且不写该列，未执行 41 号脚本的库照常可用。
	domainEnabled bool
}

// NewQueueService 创建 QueueService。eslClient 可传 nil。
func NewQueueService(queueRepo *repo.QueueRepo, agentRepo *repo.AgentRepo, eslClient *esl.Client) *QueueService {
	return &QueueService{queueRepo: queueRepo, agentRepo: agentRepo, esl: eslClient}
}

// SetConferenceRepo 注入会议仓储，用于队列号的跨表排重（C6）。
// 采用可选 setter，避免改动既有构造签名与调用方。
func (s *QueueService) SetConferenceRepo(r *repo.ConferenceRepo) {
	s.conferences = r
}

// SetMohRepo 注入等待音仓储，启用 moh_file 引用完整性校验（C7）。
func (s *QueueService) SetMohRepo(r *repo.MohRepo) {
	s.mohRepo = r
}

// SetDomainEnabled 打开/关闭按域路由（M3.2-2 二期）。由 ServiceContext 按配置注入。
func (s *QueueService) SetDomainEnabled(enabled bool) {
	s.domainEnabled = enabled
}

// dialableQueueNoPattern 需要与会议号做撞号检查的队列号形态：2-6 位数字、首位非 0。
// 会议号是数字，含字母的队列号（FSPBX-NEW-09 遗留① 起也可直拨）不可能与会议号冲突，
// 因此这里仍只看数字形态，与 xmlcurl 侧的 queueDialable 判定口径不同属预期。
// 与 internal/xmlcurl 的 queueDialablePattern 保持一致：只有这种形态才会生成拨号计划入口。
var dialableQueueNoPattern = regexp.MustCompile(`^[1-9][0-9]{1,5}$`)

// checkDialableCollision 校验可直拨的队列号未与会议号冲突（C6）。
// 不可直拨的队列号（含字母）不参与被叫号码匹配，因此无需排重。
func (s *QueueService) checkDialableCollision(ctx context.Context, where, queueNo string) error {
	if s.conferences == nil || !dialableQueueNoPattern.MatchString(queueNo) {
		return nil
	}
	conf, err := s.conferences.FindByNumber(ctx, queueNo)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil
		}
		return err
	}
	if conf != nil {
		return ErrParam(where, "队列号 "+queueNo+" 与会议「"+conf.Name+"」重复，同一被叫不能既是队列又是会议")
	}
	return nil
}

// List 分页查询队列。
func (s *QueueService) List(ctx context.Context, q repo.QueueQuery) ([]model.PbxQueue, int64, error) {
	if s.domainEnabled {
		q.IncludeDomain = true
	}

	return s.queueRepo.List(ctx, q)
}

// Get 查询单个队列。
func (s *QueueService) Get(ctx context.Context, queueNo string) (*model.PbxQueue, error) {
	queueNo = Trimmed(queueNo)
	if !queueNoPattern.MatchString(queueNo) {
		return nil, ErrParam("QueueService.Get", "queueNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}

	var (
		row *model.PbxQueue
		err error
	)
	if s.domainEnabled {
		row, err = s.queueRepo.FindByQueueNoWithDomain(ctx, queueNo)
	} else {
		row, err = s.queueRepo.FindByQueueNo(ctx, queueNo)
	}
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("QueueService.Get", "queueNo="+queueNo)
		}
		return nil, err
	}

	return row, nil
}

// Create 新增队列。
func (s *QueueService) Create(ctx context.Context, q *model.PbxQueue) (*model.PbxQueue, error) {
	if err := s.normalizeAndValidate(ctx, q, "QueueService.Create"); err != nil {
		return nil, err
	}

	if _, err := s.queueRepo.FindByQueueNo(ctx, q.QueueNo); err == nil {
		return nil, ErrConflict("QueueService.Create", "queueNo="+q.QueueNo)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	// C6：可直拨的队列号不能与会议号撞车，否则同一被叫会同时命中两种动态路由
	if err := s.checkDialableCollision(ctx, "QueueService.Create", q.QueueNo); err != nil {
		return nil, err
	}

	id, err := s.insertQueue(ctx, q)
	if err != nil {
		return nil, ErrConflictIfDuplicate(err, "QueueService.Create", "queueNo="+q.QueueNo)
	}
	q.Id = uint64(id)

	ReloadXmlIfDirty(ctx, s.esl, "queue.Create", q.QueueNo)
	return q, nil
}

// Update 更新队列。
func (s *QueueService) Update(ctx context.Context, q *model.PbxQueue) (*model.PbxQueue, error) {
	if err := s.normalizeAndValidate(ctx, q, "QueueService.Update"); err != nil {
		return nil, err
	}

	current, err := s.queueRepo.FindByQueueNo(ctx, q.QueueNo)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("QueueService.Update", "queueNo="+q.QueueNo)
		}
		return nil, err
	}

	// 不在此处做会议号排重：Update 以 queue_no 定位，队列号本身不可改，
	// 存量撞号数据若在这里拦截会导致该队列再也无法编辑。
	if _, err := s.updateQueue(ctx, q); err != nil {
		return nil, err
	}
	q.Id = current.Id

	ReloadXmlIfDirty(ctx, s.esl, "queue.Update", q.QueueNo)
	return q, nil
}

// insertQueue 按开关决定是否写 domain 列：关闭时不碰该列，兼容未执行 41 号脚本的库。
func (s *QueueService) insertQueue(ctx context.Context, q *model.PbxQueue) (int64, error) {
	if s.domainEnabled {
		return s.queueRepo.InsertWithDomain(ctx, q)
	}
	q.Domain = ""

	return s.queueRepo.Insert(ctx, q)
}

// updateQueue 按开关决定是否写 domain 列。
func (s *QueueService) updateQueue(ctx context.Context, q *model.PbxQueue) (int64, error) {
	if s.domainEnabled {
		return s.queueRepo.UpdateWithDomain(ctx, q)
	}
	q.Domain = ""

	return s.queueRepo.Update(ctx, q)
}

// Delete 删除队列，同时清理坐席绑定关系。
func (s *QueueService) Delete(ctx context.Context, queueNo string) error {
	queueNo = Trimmed(queueNo)
	if !queueNoPattern.MatchString(queueNo) {
		return ErrParam("QueueService.Delete", "queueNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}

	affected, err := s.queueRepo.Delete(ctx, queueNo)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("QueueService.Delete", "queueNo="+queueNo)
	}

	ReloadXmlIfDirty(ctx, s.esl, "queue.Delete", queueNo)
	return nil
}

// ListAgents 查询队列下的坐席绑定。
func (s *QueueService) ListAgents(ctx context.Context, queueNo string) ([]repo.QueueAgentItem, error) {
	queueNo = Trimmed(queueNo)
	if queueNo == "" {
		return nil, ErrParam("QueueService.ListAgents", "queueNo 不能为空")
	}

	return s.queueRepo.ListAgents(ctx, queueNo)
}

// Bind 绑定坐席到队列。队列与坐席都必须存在。
func (s *QueueService) Bind(ctx context.Context, b *model.PbxQueueAgent) (*model.PbxQueueAgent, error) {
	b.QueueNo = Trimmed(b.QueueNo)
	b.AgentNo = Trimmed(b.AgentNo)

	if err := s.checkQueueAndAgent(ctx, "QueueService.Bind", b.QueueNo, b.AgentNo); err != nil {
		return nil, err
	}
	if b.TierLevel < 1 || b.TierLevel > 99 {
		return nil, ErrParam("QueueService.Bind", "tierLevel 取值范围 1~99（越小优先级越高）")
	}
	if b.TierPosition < 0 {
		return nil, ErrParam("QueueService.Bind", "tierPosition 不能为负数")
	}
	if b.Enabled != 0 && b.Enabled != 1 {
		return nil, ErrParam("QueueService.Bind", "enabled 只能为 0 或 1")
	}

	if _, err := s.queueRepo.FindBinding(ctx, b.QueueNo, b.AgentNo); err == nil {
		return nil, ErrConflict("QueueService.Bind", "坐席 "+b.AgentNo+" 已绑定队列 "+b.QueueNo)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.queueRepo.Bind(ctx, b)
	if err != nil {
		return nil, err
	}
	b.Id = uint64(id)

	ReloadXmlIfDirty(ctx, s.esl, "queue.Bind", b.QueueNo)
	return b, nil
}

// UpdateBinding 更新绑定的优先级与启用状态。
func (s *QueueService) UpdateBinding(ctx context.Context, b *model.PbxQueueAgent) (*model.PbxQueueAgent, error) {
	b.QueueNo = Trimmed(b.QueueNo)
	b.AgentNo = Trimmed(b.AgentNo)

	if b.TierLevel < 1 || b.TierLevel > 99 {
		return nil, ErrParam("QueueService.UpdateBinding", "tierLevel 取值范围 1~99（越小优先级越高）")
	}
	if b.Enabled != 0 && b.Enabled != 1 {
		return nil, ErrParam("QueueService.UpdateBinding", "enabled 只能为 0 或 1")
	}

	if _, err := s.queueRepo.FindBinding(ctx, b.QueueNo, b.AgentNo); err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("QueueService.UpdateBinding", "绑定关系不存在")
		}
		return nil, err
	}

	if _, err := s.queueRepo.UpdateBinding(ctx, b); err != nil {
		return nil, err
	}

	ReloadXmlIfDirty(ctx, s.esl, "queue.UpdateBinding", b.QueueNo)
	return b, nil
}

// Unbind 解除绑定。
func (s *QueueService) Unbind(ctx context.Context, queueNo, agentNo string) error {
	queueNo = Trimmed(queueNo)
	agentNo = Trimmed(agentNo)

	affected, err := s.queueRepo.Unbind(ctx, queueNo, agentNo)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("QueueService.Unbind", "queueNo="+queueNo+" agentNo="+agentNo)
	}

	ReloadXmlIfDirty(ctx, s.esl, "queue.Unbind", queueNo)
	return nil
}

// normalizeAndValidate 归一化并校验队列字段。
func (s *QueueService) normalizeAndValidate(ctx context.Context, q *model.PbxQueue, where string) error {
	q.QueueNo = Trimmed(q.QueueNo)
	q.Name = Trimmed(q.Name)
	q.Strategy = Trimmed(q.Strategy)
	q.MohFile = Trimmed(q.MohFile)
	q.Remark = Trimmed(q.Remark)

	// M3.2-2 二期：按域路由未开启时忽略 domain（写成空 = 通配），避免往没有该列的库写值。
	// 开启后 domain 只决定「哪个域的呼叫能拨到本队列」，队列号本身仍全局唯一。
	q.Domain = strings.ToLower(Trimmed(q.Domain))
	if !s.domainEnabled {
		q.Domain = ""
	} else if q.Domain != "" && !domainPattern.MatchString(q.Domain) {
		return ErrParam(where, "domain 只允许字母数字与 . -，长度 1~128；留空表示通配")
	}

	if !queueNoPattern.MatchString(q.QueueNo) {
		return ErrParam(where, "queueNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}
	if q.Name == "" || utf8.RuneCountInString(q.Name) > 128 {
		return ErrParam(where, "name 不能为空且长度不超过 128")
	}
	if q.Strategy == "" {
		q.Strategy = StrategyLongestIdle
	}
	if !validStrategies[q.Strategy] {
		return ErrParam(where, "strategy 只能是 longest-idle / round-robin / fewest-calls / skill-weighted")
	}
	if q.MaxWaitSec < 0 || q.MaxWaitSec > 3600 {
		return ErrParam(where, "maxWaitSec 取值范围 0~3600 秒")
	}
	if q.MaxQueueSize < 0 || q.MaxQueueSize > 1000 {
		return ErrParam(where, "maxQueueSize 取值范围 0~1000")
	}
	// maxCallSec 队列级最长通话时长（审计 068）：0 表示沿用全局 Acd.MaxCallSeconds
	if q.MaxCallSec < 0 || q.MaxCallSec > maxCallSecLimit {
		return ErrParam(where, "maxCallSec 取值范围 0~86400 秒（0 表示沿用全局）")
	}
	if q.Enabled != 0 && q.Enabled != 1 {
		return ErrParam(where, "enabled 只能为 0 或 1")
	}
	// moh_file 可能被拼进 dialplan XML：限制长度并禁止 XML 元字符、空白与路径穿越（审计 053）。
	// 不限制 : 与 $ 等字符，兼容 local_stream://moh、$${sound_prefix}/... 等 FS 写法。
	if len(q.MohFile) > 255 {
		return ErrParam(where, "mohFile 长度不能超过 255")
	}
	if q.MohFile != "" && (strings.ContainsAny(q.MohFile, mohFileIllegalChars) || strings.Contains(q.MohFile, "..")) {
		return ErrParam(where, "mohFile 不能包含 XML 元字符、空白或 ..")
	}
	// C7：等待音必须已在 pbx_moh 登记且启用。
	// 原先只校验字符，写错一个字母（例如 local_strem://moh）会静默变成「无等待音」，
	// 现网表现为「拨进去没有声音」，极难排查，因此在保存侧做引用完整性。
	if q.MohFile != "" && s.mohRepo != nil {
		item, err := s.mohRepo.FindByUri(ctx, q.MohFile)
		if err != nil {
			if repo.IsNotFound(err) {
				return ErrParam(where, "mohFile "+q.MohFile+" 未登记，请先在「等待音管理」中登记该 URI")
			}
			return err
		}
		if item.Enabled != 1 {
			return ErrParam(where, "mohFile "+q.MohFile+" 已停用，请先启用或换用其他等待音")
		}
	}
	if utf8.RuneCountInString(q.Remark) > 255 {
		return ErrParam(where, "remark 长度不能超过 255")
	}

	return nil
}

// checkQueueAndAgent 校验队列与坐席都存在。
func (s *QueueService) checkQueueAndAgent(ctx context.Context, where, queueNo, agentNo string) error {
	if !queueNoPattern.MatchString(queueNo) {
		return ErrParam(where, "queueNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}
	if !agentNoPattern.MatchString(agentNo) {
		return ErrParam(where, "agentNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}

	if _, err := s.queueRepo.FindByQueueNo(ctx, queueNo); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "queueNo="+queueNo+" 不存在")
		}
		return err
	}
	if _, err := s.agentRepo.FindByAgentNo(ctx, agentNo); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "agentNo="+agentNo+" 不存在")
		}
		return err
	}

	return nil
}
