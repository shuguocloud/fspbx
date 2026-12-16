package skill

import (
	"context"
	"strings"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/acd"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// SkillLogic 技能组 / 技能路由 / 技能队列逻辑。写操作同步 ACD 运行态（Redis）。
type SkillLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSkillLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SkillLogic {
	return &SkillLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// List 技能定义列表。
func (l *SkillLogic) List(req types.ListSkillsReq) (*types.ListSkillsResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("SkillLogic.List", "enabled 必须为 0 或 1")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.SkillService.List(l.ctx, repo.SkillQuery{
		SkillKey: strings.TrimSpace(req.SkillKey),
		Name:     strings.TrimSpace(req.Name),
		Enabled:  enabled,
		Offset:   offset,
		Limit:    limit,
	})
	if err != nil {
		l.Errorf("list skills err=%s", err.Error())
		return nil, err
	}

	return &types.ListSkillsResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

// Get 技能详情。
func (l *SkillLogic) Get(req types.GetSkillReq) (*types.SkillResp, error) {
	row, err := l.svcCtx.SkillService.Get(l.ctx, req.SkillKey)
	if err != nil {
		return nil, err
	}

	return &types.SkillResp{Skill: row}, nil
}

// Create 新增技能。
func (l *SkillLogic) Create(req types.CreateSkillReq) (*types.SkillResp, error) {
	row, err := l.svcCtx.SkillService.Create(l.ctx, &model.PbxSkill{
		SkillKey: req.SkillKey,
		Name:     req.Name,
		Enabled:  normalizeEnabled(req.Enabled),
		Remark:   req.Remark,
	})
	if err != nil {
		return nil, err
	}

	return &types.SkillResp{Skill: row}, nil
}

// Update 更新技能。
func (l *SkillLogic) Update(req types.UpdateSkillReq) (*types.SkillResp, error) {
	row, err := l.svcCtx.SkillService.Update(l.ctx, &model.PbxSkill{
		SkillKey: req.SkillKey,
		Name:     req.Name,
		Enabled:  normalizeEnabled(req.Enabled),
		Remark:   req.Remark,
	})
	if err != nil {
		return nil, err
	}

	return &types.SkillResp{Skill: row}, nil
}

// Delete 删除技能，并刷新各队列的技能要求运行态。
func (l *SkillLogic) Delete(req types.DeleteSkillReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.SkillService.Delete(l.ctx, req.SkillKey); err != nil {
		return nil, err
	}
	l.refreshAllQueueSkills()

	return &types.DeleteResp{Affected: 1}, nil
}

// ---------- 坐席技能 ----------

// ListAgentSkills 坐席技能列表。
func (l *SkillLogic) ListAgentSkills(req types.ListAgentSkillsReq) (*types.ListAgentSkillsResp, error) {
	rows, err := l.svcCtx.SkillService.ListAgentSkills(l.ctx, req.AgentNo)
	if err != nil {
		return nil, err
	}

	return &types.ListAgentSkillsResp{List: rows, Total: int64(len(rows))}, nil
}

// BindAgentSkill 给坐席绑定技能。
func (l *SkillLogic) BindAgentSkill(req types.BindAgentSkillReq) (*types.AgentSkillResp, error) {
	level := req.Level
	if level == 0 {
		level = 1
	}

	binding, err := l.svcCtx.SkillService.BindAgentSkill(l.ctx, &model.PbxAgentSkill{
		AgentNo:  req.AgentNo,
		SkillKey: req.SkillKey,
		Level:    level,
	}, "SkillLogic.BindAgentSkill")
	if err != nil {
		return nil, err
	}
	l.syncAgentSkills(binding.AgentNo)

	return &types.AgentSkillResp{Binding: binding}, nil
}

// UpdateAgentSkill 更新坐席技能等级。
func (l *SkillLogic) UpdateAgentSkill(req types.UpdateAgentSkillReq) (*types.AgentSkillResp, error) {
	binding, err := l.svcCtx.SkillService.UpdateAgentSkill(l.ctx, &model.PbxAgentSkill{
		AgentNo:  req.AgentNo,
		SkillKey: req.SkillKey,
		Level:    req.Level,
	}, "SkillLogic.UpdateAgentSkill")
	if err != nil {
		return nil, err
	}
	l.syncAgentSkills(binding.AgentNo)

	return &types.AgentSkillResp{Binding: binding}, nil
}

// UnbindAgentSkill 解除坐席技能。
func (l *SkillLogic) UnbindAgentSkill(req types.UnbindAgentSkillReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.SkillService.UnbindAgentSkill(l.ctx, req.AgentNo, req.SkillKey); err != nil {
		return nil, err
	}
	l.syncAgentSkills(req.AgentNo)

	return &types.DeleteResp{Affected: 1}, nil
}

// ---------- 队列技能要求 ----------

// ListQueueSkills 队列技能要求列表。
func (l *SkillLogic) ListQueueSkills(req types.ListQueueSkillsReq) (*types.ListQueueSkillsResp, error) {
	rows, err := l.svcCtx.SkillService.ListQueueSkills(l.ctx, req.QueueNo)
	if err != nil {
		return nil, err
	}

	return &types.ListQueueSkillsResp{List: rows, Total: int64(len(rows))}, nil
}

// BindQueueSkill 给队列绑定技能要求。
func (l *SkillLogic) BindQueueSkill(req types.BindQueueSkillReq) (*types.QueueSkillResp, error) {
	minLevel := req.MinLevel
	if minLevel == 0 {
		minLevel = 1
	}

	binding, err := l.svcCtx.SkillService.BindQueueSkill(l.ctx, &model.PbxQueueSkill{
		QueueNo:  req.QueueNo,
		SkillKey: req.SkillKey,
		MinLevel: minLevel,
	}, "SkillLogic.BindQueueSkill")
	if err != nil {
		return nil, err
	}
	l.syncQueueSkills(binding.QueueNo)

	return &types.QueueSkillResp{Binding: binding}, nil
}

// UpdateQueueSkill 更新队列技能最低等级。
func (l *SkillLogic) UpdateQueueSkill(req types.UpdateQueueSkillReq) (*types.QueueSkillResp, error) {
	binding, err := l.svcCtx.SkillService.UpdateQueueSkill(l.ctx, &model.PbxQueueSkill{
		QueueNo:  req.QueueNo,
		SkillKey: req.SkillKey,
		MinLevel: req.MinLevel,
	}, "SkillLogic.UpdateQueueSkill")
	if err != nil {
		return nil, err
	}
	l.syncQueueSkills(binding.QueueNo)

	return &types.QueueSkillResp{Binding: binding}, nil
}

// UnbindQueueSkill 解除队列技能要求。
func (l *SkillLogic) UnbindQueueSkill(req types.UnbindQueueSkillReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.SkillService.UnbindQueueSkill(l.ctx, req.QueueNo, req.SkillKey); err != nil {
		return nil, err
	}
	l.syncQueueSkills(req.QueueNo)

	return &types.DeleteResp{Affected: 1}, nil
}

// syncAgentSkills 把坐席技能写入运行态（仅影响在线坐席）。
func (l *SkillLogic) syncAgentSkills(agentNo string) {
	if l.svcCtx.Acd == nil {
		return
	}

	skills, err := l.svcCtx.SkillService.AgentSkillMap(l.ctx, agentNo)
	if err != nil {
		l.Errorf("load agent %s skills err=%s", agentNo, err.Error())
		return
	}
	if err := l.svcCtx.Acd.UpdateAgentSkills(l.ctx, agentNo, skills); err != nil && err != acd.ErrDisabled {
		l.Errorf("sync agent %s skills err=%s", agentNo, err.Error())
	}
}

// syncQueueSkills 把队列技能要求写入运行态。
func (l *SkillLogic) syncQueueSkills(queueNo string) {
	if l.svcCtx.Acd == nil {
		return
	}

	rows, err := l.svcCtx.SkillService.ListQueueSkills(l.ctx, queueNo)
	if err != nil {
		l.Errorf("load queue %s skills err=%s", queueNo, err.Error())
		return
	}
	skills := make([]acd.QueueSkill, 0, len(rows))
	for _, row := range rows {
		if row.Enabled == 0 {
			continue
		}
		skills = append(skills, acd.QueueSkill{SkillKey: row.SkillKey, MinLevel: row.MinLevel})
	}
	if err := l.svcCtx.Acd.SetQueueSkills(l.ctx, queueNo, skills); err != nil && err != acd.ErrDisabled {
		l.Errorf("sync queue %s skills err=%s", queueNo, err.Error())
	}
}

// refreshAllQueueSkills 技能删除后刷新全部队列的运行态技能要求。
func (l *SkillLogic) refreshAllQueueSkills() {
	if l.svcCtx.Acd == nil {
		return
	}
	queues, err := l.svcCtx.Acd.ListQueues(l.ctx)
	if err != nil {
		return
	}
	for _, queueNo := range queues {
		l.syncQueueSkills(queueNo)
	}
}

// normalizeEnabled 未显式传 enabled 时默认启用（1）。
func normalizeEnabled(v int64) int64 {
	if v != 0 && v != 1 {
		return 1
	}

	return v
}

// ---------- P3：技能组 ----------

// ListGroups 技能组分页。
func (l *SkillLogic) ListGroups(req types.ListSkillGroupsReq) (*types.ListSkillGroupsResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("SkillLogic.ListGroups", "enabled 必须为 0 或 1")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.SkillService.ListGroups(l.ctx, req.Keyword, enabled, offset, limit)
	if err != nil {
		return nil, err
	}

	return &types.ListSkillGroupsResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

// GetGroup 技能组详情。
func (l *SkillLogic) GetGroup(req types.GetSkillGroupReq) (*types.SkillGroupResp, error) {
	group, err := l.svcCtx.SkillService.GetGroup(l.ctx, req.GroupKey)
	if err != nil {
		return nil, err
	}

	return &types.SkillGroupResp{Group: group}, nil
}

// CreateGroup 新增技能组。
func (l *SkillLogic) CreateGroup(req types.CreateSkillGroupReq) (*types.SkillGroupResp, error) {
	group, err := l.svcCtx.SkillService.CreateGroup(l.ctx, &model.PbxSkillGroup{
		GroupKey: req.GroupKey, Name: req.Name, Enabled: normalizeEnabled(req.Enabled), Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}

	return &types.SkillGroupResp{Group: group}, nil
}

// UpdateGroup 更新技能组。
func (l *SkillLogic) UpdateGroup(req types.UpdateSkillGroupReq) (*types.SkillGroupResp, error) {
	group, err := l.svcCtx.SkillService.UpdateGroup(l.ctx, &model.PbxSkillGroup{
		GroupKey: req.GroupKey, Name: req.Name, Enabled: normalizeEnabled(req.Enabled), Remark: req.Remark,
	})
	if err != nil {
		return nil, err
	}

	return &types.SkillGroupResp{Group: group}, nil
}

// DeleteGroup 删除技能组并刷新在线坐席运行态。
func (l *SkillLogic) DeleteGroup(req types.DeleteSkillGroupReq) (*types.DeleteResp, error) {
	if _, err := l.svcCtx.SkillService.DeleteGroup(l.ctx, req.GroupKey); err != nil {
		return nil, err
	}
	l.refreshOnlineAgents()
	l.refreshAllQueueRoutes()

	return &types.DeleteResp{Affected: 1}, nil
}

// ListGroupItems 组成员技能列表。
func (l *SkillLogic) ListGroupItems(req types.ListGroupItemsReq) (*types.ListGroupItemsResp, error) {
	rows, err := l.svcCtx.SkillService.ListGroupItems(l.ctx, req.GroupKey)
	if err != nil {
		return nil, err
	}

	return &types.ListGroupItemsResp{List: rows, Total: int64(len(rows))}, nil
}

// BindGroupItem 新增组成员技能。
func (l *SkillLogic) BindGroupItem(req types.BindGroupItemReq) (*types.GroupItemResp, error) {
	level := req.DefaultLevel
	if level == 0 {
		level = 1
	}
	item, err := l.svcCtx.SkillService.BindGroupItem(l.ctx, &model.PbxSkillGroupItem{
		GroupKey: req.GroupKey, SkillKey: req.SkillKey, DefaultLevel: level,
	}, "SkillLogic.BindGroupItem")
	if err != nil {
		return nil, err
	}
	l.refreshOnlineAgents()

	return &types.GroupItemResp{Item: item}, nil
}

// UpdateGroupItem 更新组成员技能默认等级。
func (l *SkillLogic) UpdateGroupItem(req types.UpdateGroupItemReq) (*types.GroupItemResp, error) {
	item, err := l.svcCtx.SkillService.UpdateGroupItem(l.ctx, &model.PbxSkillGroupItem{
		GroupKey: req.GroupKey, SkillKey: req.SkillKey, DefaultLevel: req.DefaultLevel,
	}, "SkillLogic.UpdateGroupItem")
	if err != nil {
		return nil, err
	}
	l.refreshOnlineAgents()

	return &types.GroupItemResp{Item: item}, nil
}

// UnbindGroupItem 删除组成员技能。
func (l *SkillLogic) UnbindGroupItem(req types.UnbindGroupItemReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.SkillService.UnbindGroupItem(l.ctx, req.GroupKey, req.SkillKey, "SkillLogic.UnbindGroupItem"); err != nil {
		return nil, err
	}
	l.refreshOnlineAgents()

	return &types.DeleteResp{Affected: 1}, nil
}

// ListAgentGroups 坐席技能组归属列表。
func (l *SkillLogic) ListAgentGroups(req types.ListAgentGroupsReq) (*types.ListAgentGroupsResp, error) {
	rows, err := l.svcCtx.SkillService.ListAgentGroups(l.ctx, req.AgentNo)
	if err != nil {
		return nil, err
	}

	return &types.ListAgentGroupsResp{List: rows, Total: int64(len(rows))}, nil
}

// ListGroupAgents 技能组内坐席工号。
func (l *SkillLogic) ListGroupAgents(req types.ListGroupAgentsReq) (*types.ListGroupAgentsResp, error) {
	agentNos, err := l.svcCtx.SkillService.GroupAgentNos(l.ctx, req.GroupKey)
	if err != nil {
		return nil, err
	}

	return &types.ListGroupAgentsResp{List: agentNos, Total: int64(len(agentNos))}, nil
}

// BindAgentGroup 坐席加入技能组（批量发放技能）。
func (l *SkillLogic) BindAgentGroup(req types.BindAgentGroupReq) (*types.AgentGroupResp, error) {
	membership, err := l.svcCtx.SkillService.BindAgentGroup(l.ctx, req.AgentNo, req.GroupKey, "SkillLogic.BindAgentGroup")
	if err != nil {
		return nil, err
	}
	l.syncAgentRuntime(membership.AgentNo)

	return &types.AgentGroupResp{Membership: membership}, nil
}

// UnbindAgentGroup 坐席退出技能组（回收技能）。
func (l *SkillLogic) UnbindAgentGroup(req types.UnbindAgentGroupReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.SkillService.UnbindAgentGroup(l.ctx, req.AgentNo, req.GroupKey); err != nil {
		return nil, err
	}
	l.syncAgentRuntime(req.AgentNo)

	return &types.DeleteResp{Affected: 1}, nil
}

// ---------- P3：队列技能路由 ----------

// ListQueueRoutes 队列技能路由配置。
func (l *SkillLogic) ListQueueRoutes(req types.ListQueueSkillRoutesReq) (*types.ListQueueSkillRoutesResp, error) {
	rows, err := l.svcCtx.SkillService.ListQueueRoutes(l.ctx, req.QueueNo)
	if err != nil {
		return nil, err
	}

	return &types.ListQueueSkillRoutesResp{List: rows, Total: int64(len(rows))}, nil
}

// BindQueueRoute 新增队列技能路由。
func (l *SkillLogic) BindQueueRoute(req types.BindQueueSkillRouteReq) (*types.QueueSkillRouteResp, error) {
	priority := req.Priority
	if priority == 0 {
		priority = 1
	}
	route, err := l.svcCtx.SkillService.BindQueueRoute(l.ctx, &model.PbxQueueSkillRoute{
		QueueNo: req.QueueNo, GroupKey: req.GroupKey, Priority: priority, Enabled: normalizeEnabled(req.Enabled),
	}, "SkillLogic.BindQueueRoute")
	if err != nil {
		return nil, err
	}
	l.syncQueueRoutes(route.QueueNo)

	return &types.QueueSkillRouteResp{Route: route}, nil
}

// UpdateQueueRoute 更新队列技能路由。
func (l *SkillLogic) UpdateQueueRoute(req types.UpdateQueueSkillRouteReq) (*types.QueueSkillRouteResp, error) {
	route, err := l.svcCtx.SkillService.UpdateQueueRoute(l.ctx, &model.PbxQueueSkillRoute{
		QueueNo: req.QueueNo, GroupKey: req.GroupKey, Priority: req.Priority, Enabled: normalizeEnabled(req.Enabled),
	}, "SkillLogic.UpdateQueueRoute")
	if err != nil {
		return nil, err
	}
	l.syncQueueRoutes(route.QueueNo)

	return &types.QueueSkillRouteResp{Route: route}, nil
}

// UnbindQueueRoute 删除队列技能路由。
func (l *SkillLogic) UnbindQueueRoute(req types.UnbindQueueSkillRouteReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.SkillService.UnbindQueueRoute(l.ctx, req.QueueNo, req.GroupKey); err != nil {
		return nil, err
	}
	l.syncQueueRoutes(req.QueueNo)

	return &types.DeleteResp{Affected: 1}, nil
}

// ---------- P3：技能队列监控 ----------

// Monitor 技能队列监控聚合：队列技能/路由、技能组覆盖、技能维度分布。
func (l *SkillLogic) Monitor(_ types.SkillMonitorReq) (*types.SkillMonitorResp, error) {
	resp := &types.SkillMonitorResp{
		Queues: []acd.QueueStat{},
		Groups: []types.SkillMonitorGroup{},
		Skills: []types.SkillMonitorSkill{},
	}
	if l.svcCtx.Acd == nil || !l.svcCtx.Acd.Enabled() {
		return resp, nil
	}
	resp.RedisAvailable = true

	states, err := l.svcCtx.Acd.AgentStates(l.ctx)
	if err != nil {
		return nil, err
	}
	queues, err := l.svcCtx.Acd.ListQueues(l.ctx)
	if err == nil {
		for _, queueNo := range queues {
			if stat, err := l.svcCtx.Acd.QueueStat(l.ctx, queueNo); err == nil {
				resp.Queues = append(resp.Queues, *stat)
			}
		}
	}

	// 技能名称映射
	skills, _, err := l.svcCtx.SkillService.List(l.ctx, repo.SkillQuery{Limit: 1000})
	skillNames := make(map[string]string, len(skills))
	for _, skill := range skills {
		skillNames[skill.SkillKey] = skill.Name
	}

	// 技能维度分布
	skillOnline := make(map[string]int)
	skillReady := make(map[string]int)
	agentGroupSet := make(map[string]map[string]struct{})
	for _, st := range states {
		for key := range st.Skills {
			skillOnline[key]++
			if st.Status == acd.StatusIdle {
				skillReady[key]++
			}
		}
		for _, group := range st.Groups {
			if _, ok := agentGroupSet[group]; !ok {
				agentGroupSet[group] = make(map[string]struct{})
			}
			agentGroupSet[group][st.AgentNo] = struct{}{}
		}
	}
	for key, online := range skillOnline {
		name := skillNames[key]
		if name == "" {
			name = key
		}
		resp.Skills = append(resp.Skills, types.SkillMonitorSkill{
			SkillKey: key, Name: name, Online: online, Ready: skillReady[key],
		})
	}

	// 技能组覆盖
	groups, err := l.svcCtx.SkillService.AllGroups(l.ctx)
	if err != nil {
		return resp, nil
	}
	// 组成员技能与成员工号各自一次批量查询，避免按组循环查库（审计 023）
	groupKeys := make([]string, 0, len(groups))
	for _, group := range groups {
		groupKeys = append(groupKeys, group.GroupKey)
	}
	groupItems, err := l.svcCtx.SkillService.ListGroupItemsByGroups(l.ctx, groupKeys)
	if err != nil {
		return resp, nil
	}
	itemsByGroup := make(map[string][]repo.SkillGroupItemView, len(groupKeys))
	for _, item := range groupItems {
		itemsByGroup[item.GroupKey] = append(itemsByGroup[item.GroupKey], item)
	}
	groupMembers, err := l.svcCtx.SkillService.GroupAgentNosByGroups(l.ctx, groupKeys)
	if err != nil {
		return resp, nil
	}

	for _, group := range groups {
		items := itemsByGroup[group.GroupKey]
		members := groupMembers[group.GroupKey]

		coverage := types.SkillMonitorGroup{
			GroupKey: group.GroupKey, Name: group.Name, Agents: len(members),
			Skills: make([]types.SkillMonitorSkill, 0, len(items)),
		}
		for _, item := range items {
			name := item.SkillName
			if name == "" {
				name = item.SkillKey
			}
			coverage.Skills = append(coverage.Skills, types.SkillMonitorSkill{
				SkillKey: item.SkillKey, Name: name, Online: skillOnline[item.SkillKey], Ready: skillReady[item.SkillKey],
			})
		}
		for _, st := range states {
			if _, ok := agentGroupSet[group.GroupKey][st.AgentNo]; ok {
				coverage.Online++
				if st.Status == acd.StatusIdle {
					coverage.Ready++
				}
			}
		}
		resp.Groups = append(resp.Groups, coverage)
	}

	return resp, nil
}

// refreshOnlineAgents 刷新全部在线坐席的技能与技能组运行态。
func (l *SkillLogic) refreshOnlineAgents() {
	if l.svcCtx.Acd == nil {
		return
	}
	states, err := l.svcCtx.Acd.AgentStates(l.ctx)
	if err != nil {
		return
	}
	for _, st := range states {
		l.syncAgentRuntime(st.AgentNo)
	}
}

// syncAgentRuntime 同步单个坐席的技能与技能组到运行态。
func (l *SkillLogic) syncAgentRuntime(agentNo string) {
	if l.svcCtx.Acd == nil {
		return
	}

	if skills, err := l.svcCtx.SkillService.AgentSkillMap(l.ctx, agentNo); err == nil {
		if err := l.svcCtx.Acd.UpdateAgentSkills(l.ctx, agentNo, skills); err != nil && err != acd.ErrDisabled {
			l.Errorf("sync agent %s skills err=%s", agentNo, err.Error())
		}
	}
	if groups, err := l.svcCtx.SkillService.AgentGroupKeys(l.ctx, agentNo); err == nil {
		if err := l.svcCtx.Acd.UpdateAgentGroups(l.ctx, agentNo, groups); err != nil && err != acd.ErrDisabled {
			l.Errorf("sync agent %s groups err=%s", agentNo, err.Error())
		}
	}
}

// syncQueueRoutes 把队列技能路由写入运行态。
func (l *SkillLogic) syncQueueRoutes(queueNo string) {
	if l.svcCtx.Acd == nil {
		return
	}
	rows, err := l.svcCtx.SkillService.ListQueueRoutes(l.ctx, queueNo)
	if err != nil {
		return
	}
	routes := make([]acd.QueueRoute, 0, len(rows))
	for _, row := range rows {
		if row.Enabled == 0 {
			continue
		}
		routes = append(routes, acd.QueueRoute{GroupKey: row.GroupKey, Priority: row.Priority})
	}
	if err := l.svcCtx.Acd.SetQueueRoutes(l.ctx, queueNo, routes); err != nil && err != acd.ErrDisabled {
		l.Errorf("sync queue %s routes err=%s", queueNo, err.Error())
	}
}

// refreshAllQueueRoutes 技能组删除后刷新全部队列路由运行态。
func (l *SkillLogic) refreshAllQueueRoutes() {
	if l.svcCtx.Acd == nil {
		return
	}
	queues, err := l.svcCtx.Acd.ListQueues(l.ctx)
	if err != nil {
		return
	}
	for _, queueNo := range queues {
		l.syncQueueRoutes(queueNo)
	}
}
