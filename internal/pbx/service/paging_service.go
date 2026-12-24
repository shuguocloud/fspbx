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

// pagingGroupNoPattern 寻呼组号：2-4 位、首位非 0。
// 组号直接作为被叫号渲染进 destination_number 正则，因此只能收数字。
var pagingGroupNoPattern = regexp.MustCompile(`^[1-9][0-9]{1,3}$`)

// pagingMemberPattern 成员必须是真实存在的分机号（与分机号段一致）。
var pagingMemberPattern = regexp.MustCompile(`^[1-9][0-9]{2,5}$`)

// pagingMaxMembers 单组最多成员数。
// 上限不是为了性能，而是为了防止「一个组号把全公司话机同时振铃」——那是事故不是功能。
const pagingMaxMembers = 50

// PagingService 寻呼组管理（C12）。
type PagingService struct {
	repo        *repo.PagingRepo
	extensions  *repo.ExtensionRepo
	conferences *repo.ConferenceRepo
	queues      *repo.QueueRepo
	esl         *esl.Client
	// domainEnabled 按域路由开关（XmlCurl.DomainRoutingEnabled，M3.2-2 二期）。
	// 关闭时忽略 domain 字段且不写该列，未执行 41 号脚本的库照常可用。
	domainEnabled bool
}

// NewPagingService 创建 PagingService。eslClient 可传 nil（不触发 xml 重载）。
func NewPagingService(pagingRepo *repo.PagingRepo, extensionRepo *repo.ExtensionRepo, eslClient *esl.Client) *PagingService {
	return &PagingService{repo: pagingRepo, extensions: extensionRepo, esl: eslClient}
}

// SetConferenceRepo 注入会议仓储，用于组号与会议号跨表排重。
func (s *PagingService) SetConferenceRepo(r *repo.ConferenceRepo) { s.conferences = r }

// SetQueueRepo 注入队列仓储，用于组号与队列号跨表排重。
func (s *PagingService) SetQueueRepo(r *repo.QueueRepo) { s.queues = r }

// SetDomainEnabled 打开/关闭按域路由（M3.2-2 二期）。由 ServiceContext 按配置注入。
func (s *PagingService) SetDomainEnabled(enabled bool) { s.domainEnabled = enabled }

// List 分页查询寻呼组。
func (s *PagingService) List(ctx context.Context, q repo.PagingQuery) ([]model.PbxPagingGroup, int64, error) {
	if s.domainEnabled {
		q.IncludeDomain = true
	}

	return s.repo.List(ctx, q)
}

// Get 查询单个寻呼组（含成员，供管理页编辑）。
func (s *PagingService) Get(ctx context.Context, groupNo string) (*model.PbxPagingGroup, []model.PbxPagingMember, error) {
	groupNo = Trimmed(groupNo)
	if !pagingGroupNoPattern.MatchString(groupNo) {
		return nil, nil, ErrParam("PagingService.Get", "groupNo 必须是 2~4 位数字且首位非 0")
	}

	var (
		row *model.PbxPagingGroup
		err error
	)
	if s.domainEnabled {
		row, err = s.repo.FindByGroupNoWithDomain(ctx, groupNo)
	} else {
		row, err = s.repo.FindByGroupNo(ctx, groupNo)
	}
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, nil, ErrNotFound("PagingService.Get", "groupNo="+groupNo)
		}
		return nil, nil, err
	}

	members, err := s.repo.ListAllMembers(ctx, groupNo)
	if err != nil {
		return nil, nil, err
	}

	return row, members, nil
}

// Create 新增寻呼组并写入成员。
func (s *PagingService) Create(ctx context.Context, g *model.PbxPagingGroup, members []string) (*model.PbxPagingGroup, error) {
	if err := s.normalizeAndValidate(ctx, g, members, "PagingService.Create"); err != nil {
		return nil, err
	}

	if _, err := s.repo.FindByGroupNo(ctx, g.GroupNo); err == nil {
		return nil, ErrConflict("PagingService.Create", "groupNo="+g.GroupNo)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	if err := s.checkDialableCollision(ctx, "PagingService.Create", g.GroupNo); err != nil {
		return nil, err
	}

	id, err := s.insertGroup(ctx, g)
	if err != nil {
		return nil, ErrConflictIfDuplicate(err, "PagingService.Create", "groupNo="+g.GroupNo)
	}
	g.Id = uint64(id)

	if err := s.repo.ReplaceMembers(ctx, g.GroupNo, members); err != nil {
		return nil, err
	}

	ReloadXmlIfDirty(ctx, s.esl, "paging.Create", g.GroupNo)
	return g, nil
}

// Update 更新寻呼组与成员。
func (s *PagingService) Update(ctx context.Context, g *model.PbxPagingGroup, members []string) (*model.PbxPagingGroup, error) {
	if err := s.normalizeAndValidate(ctx, g, members, "PagingService.Update"); err != nil {
		return nil, err
	}

	current, err := s.repo.FindByGroupNo(ctx, g.GroupNo)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("PagingService.Update", "groupNo="+g.GroupNo)
		}
		return nil, err
	}

	// 与队列一致：Update 以 group_no 定位、组号本身不可改，不在这里做跨表排重，
	// 否则存量撞号数据会再也改不了。
	if _, err := s.updateGroup(ctx, g); err != nil {
		return nil, err
	}
	g.Id = current.Id

	if err := s.repo.ReplaceMembers(ctx, g.GroupNo, members); err != nil {
		return nil, err
	}

	ReloadXmlIfDirty(ctx, s.esl, "paging.Update", g.GroupNo)
	return g, nil
}

// insertGroup 按开关决定是否写 domain 列：关闭时不碰该列，兼容未执行 41 号脚本的库。
func (s *PagingService) insertGroup(ctx context.Context, g *model.PbxPagingGroup) (int64, error) {
	if s.domainEnabled {
		return s.repo.InsertWithDomain(ctx, g)
	}
	g.Domain = ""

	return s.repo.Insert(ctx, g)
}

// updateGroup 按开关决定是否写 domain 列。
func (s *PagingService) updateGroup(ctx context.Context, g *model.PbxPagingGroup) (int64, error) {
	if s.domainEnabled {
		return s.repo.UpdateWithDomain(ctx, g)
	}
	g.Domain = ""

	return s.repo.Update(ctx, g)
}

// Delete 删除寻呼组并清理成员。
func (s *PagingService) Delete(ctx context.Context, groupNo string) error {
	groupNo = Trimmed(groupNo)
	if !pagingGroupNoPattern.MatchString(groupNo) {
		return ErrParam("PagingService.Delete", "groupNo 必须是 2~4 位数字且首位非 0")
	}

	affected, err := s.repo.Delete(ctx, groupNo)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("PagingService.Delete", "groupNo="+groupNo)
	}

	ReloadXmlIfDirty(ctx, s.esl, "paging.Delete", groupNo)
	return nil
}

// normalizeAndValidate 归一化并校验寻呼组与成员。
// 成员重复直接报错而不是静默去重：管理页是显式多选，出现重复说明数据来源有问题。
func (s *PagingService) normalizeAndValidate(ctx context.Context, g *model.PbxPagingGroup,
	members []string, where string) error {

	g.GroupNo = Trimmed(g.GroupNo)
	g.Name = Trimmed(g.Name)
	g.Remark = Trimmed(g.Remark)

	// M3.2-2 二期：按域路由未开启时忽略 domain（写成空 = 通配）。
	g.Domain = strings.ToLower(Trimmed(g.Domain))
	if !s.domainEnabled {
		g.Domain = ""
	} else if g.Domain != "" && !domainPattern.MatchString(g.Domain) {
		return ErrParam(where, "domain 只允许字母数字与 . -，长度 1~128；留空表示通配")
	}

	if !pagingGroupNoPattern.MatchString(g.GroupNo) {
		return ErrParam(where, "groupNo 必须是 2~4 位数字且首位非 0")
	}
	if g.Name == "" || utf8.RuneCountInString(g.Name) > 128 {
		return ErrParam(where, "name 不能为空且长度不超过 128")
	}
	if g.Enabled != 0 && g.Enabled != 1 {
		return ErrParam(where, "enabled 只能为 0 或 1")
	}
	if utf8.RuneCountInString(g.Remark) > 255 {
		return ErrParam(where, "remark 长度不能超过 255")
	}

	return s.validateMembers(ctx, where, members)
}

// validateMembers 校验成员：去重、数量、格式、分机存在且启用。
func (s *PagingService) validateMembers(ctx context.Context, where string, members []string) error {
	if len(members) == 0 {
		// 空组的组号会被渲染成「不存在的路由」，留个空组只会让人以为配好了
		return ErrParam(where, "至少需要一个成员分机")
	}

	seen := make(map[string]struct{}, len(members))
	for _, ext := range members {
		ext = Trimmed(ext)
		if !pagingMemberPattern.MatchString(ext) {
			return ErrParam(where, "成员分机号 "+ext+" 不合法（应为 3~6 位数字且首位非 0）")
		}
		if _, dup := seen[ext]; dup {
			return ErrParam(where, "成员分机号 "+ext+" 重复")
		}
		seen[ext] = struct{}{}
	}
	if len(seen) > pagingMaxMembers {
		return ErrParam(where, "成员数量不能超过 50（防止一个组号把全公司话机同时振铃）")
	}

	if s.extensions == nil {
		return nil
	}
	for _, ext := range members {
		ext = Trimmed(ext)
		account, err := s.extensions.FindByAccount(ctx, ext)
		if err != nil {
			if repo.IsNotFound(err) {
				return ErrParam(where, "成员分机 "+ext+" 不存在")
			}
			return err
		}
		if account.Status != 1 {
			return ErrParam(where, "成员分机 "+ext+" 已停用，请先在分机管理里启用或从组里移除")
		}
	}

	return nil
}

// checkDialableCollision 校验组号未与会议号 / 队列号 / 分机号冲突。
// 三类号都是「被叫号」，撞号会让同一被叫命中不同路由，必须保存期拦截。
func (s *PagingService) checkDialableCollision(ctx context.Context, where, groupNo string) error {
	if s.conferences != nil {
		conf, err := s.conferences.FindByNumber(ctx, groupNo)
		if err != nil && !repo.IsNotFound(err) {
			return err
		}
		if conf != nil {
			return ErrParam(where, "组号 "+groupNo+" 与会议「"+conf.Name+"」重复")
		}
	}

	if s.queues != nil {
		queue, err := s.queues.FindByQueueNo(ctx, groupNo)
		if err != nil && !repo.IsNotFound(err) {
			return err
		}
		if queue != nil {
			return ErrParam(where, "组号 "+groupNo+" 与队列「"+queue.Name+"」重复")
		}
	}

	if s.extensions != nil {
		account, err := s.extensions.FindByAccount(ctx, groupNo)
		if err != nil && !repo.IsNotFound(err) {
			return err
		}
		if account != nil {
			return ErrParam(where, "组号 "+groupNo+" 与分机 "+account.Account+" 重复")
		}
	}

	return nil
}

// DialPlanMembers 返回渲染拨号计划用的成员列表（启用成员）。
// 空列表表示该组当前无人可呼，渲染侧应放弃生成路由（否则会生成一个只 answer 然后挂断的号码）。
func (s *PagingService) DialPlanMembers(ctx context.Context, groupNo string) ([]string, error) {
	return s.repo.ListMembers(ctx, groupNo)
}

// GroupsUsingExtension 统计引用某分机的启用组数（删除分机前的影响面校验）。
func (s *PagingService) GroupsUsingExtension(ctx context.Context, extension string) (int64, error) {
	return s.repo.CountGroupsByExtension(ctx, extension)
}
