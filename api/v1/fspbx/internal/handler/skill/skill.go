package skill

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/skill"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// ListSkillsHandler 技能定义列表。
func ListSkillsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListSkillsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListSkillsHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// GetSkillHandler 技能详情。
func GetSkillHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetSkillReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetSkillHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// CreateSkillHandler 新增技能。
func CreateSkillHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateSkillReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateSkillHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// UpdateSkillHandler 更新技能。
func UpdateSkillHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateSkillReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateSkillHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// DeleteSkillHandler 删除技能。
func DeleteSkillHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteSkillReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteSkillHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ListAgentSkillsHandler 坐席技能列表。
func ListAgentSkillsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListAgentSkillsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListAgentSkillsHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.ListAgentSkills(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// BindAgentSkillHandler 绑定坐席技能。
func BindAgentSkillHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.BindAgentSkillReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("BindAgentSkillHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.BindAgentSkill(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// UpdateAgentSkillHandler 更新坐席技能等级。
func UpdateAgentSkillHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateAgentSkillReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateAgentSkillHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.UpdateAgentSkill(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// UnbindAgentSkillHandler 解除坐席技能。
func UnbindAgentSkillHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UnbindAgentSkillReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UnbindAgentSkillHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.UnbindAgentSkill(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ListQueueSkillsHandler 队列技能要求列表。
func ListQueueSkillsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListQueueSkillsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListQueueSkillsHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.ListQueueSkills(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// BindQueueSkillHandler 绑定队列技能要求。
func BindQueueSkillHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.BindQueueSkillReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("BindQueueSkillHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.BindQueueSkill(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// UpdateQueueSkillHandler 更新队列技能最低等级。
func UpdateQueueSkillHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateQueueSkillReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateQueueSkillHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.UpdateQueueSkill(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// UnbindQueueSkillHandler 解除队列技能要求。
func UnbindQueueSkillHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UnbindQueueSkillReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UnbindQueueSkillHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.UnbindQueueSkill(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ---------- P3：技能组 ----------

// ListSkillGroupsHandler 技能组列表。
func ListSkillGroupsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListSkillGroupsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListSkillGroupsHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.ListGroups(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// GetSkillGroupHandler 技能组详情。
func GetSkillGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetSkillGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetSkillGroupHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.GetGroup(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// CreateSkillGroupHandler 新增技能组。
func CreateSkillGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateSkillGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateSkillGroupHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.CreateGroup(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// UpdateSkillGroupHandler 更新技能组。
func UpdateSkillGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateSkillGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateSkillGroupHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.UpdateGroup(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// DeleteSkillGroupHandler 删除技能组。
func DeleteSkillGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteSkillGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteSkillGroupHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.DeleteGroup(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ListGroupItemsHandler 组成员技能列表。
func ListGroupItemsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListGroupItemsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListGroupItemsHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.ListGroupItems(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// BindGroupItemHandler 新增组成员技能。
func BindGroupItemHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.BindGroupItemReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("BindGroupItemHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.BindGroupItem(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// UpdateGroupItemHandler 更新组成员技能等级。
func UpdateGroupItemHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateGroupItemReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateGroupItemHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.UpdateGroupItem(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// UnbindGroupItemHandler 删除组成员技能。
func UnbindGroupItemHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UnbindGroupItemReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UnbindGroupItemHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.UnbindGroupItem(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ListAgentGroupsHandler 坐席技能组归属。
func ListAgentGroupsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListAgentGroupsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListAgentGroupsHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.ListAgentGroups(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ListGroupAgentsHandler 技能组内坐席。
func ListGroupAgentsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListGroupAgentsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListGroupAgentsHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.ListGroupAgents(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// BindAgentGroupHandler 坐席加入技能组。
func BindAgentGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.BindAgentGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("BindAgentGroupHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.BindAgentGroup(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// UnbindAgentGroupHandler 坐席退出技能组。
func UnbindAgentGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UnbindAgentGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UnbindAgentGroupHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.UnbindAgentGroup(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ---------- P3：队列技能路由 ----------

// ListQueueSkillRoutesHandler 队列技能路由列表。
func ListQueueSkillRoutesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListQueueSkillRoutesReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListQueueSkillRoutesHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.ListQueueRoutes(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// BindQueueSkillRouteHandler 新增队列技能路由。
func BindQueueSkillRouteHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.BindQueueSkillRouteReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("BindQueueSkillRouteHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.BindQueueRoute(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// UpdateQueueSkillRouteHandler 更新队列技能路由。
func UpdateQueueSkillRouteHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateQueueSkillRouteReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateQueueSkillRouteHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.UpdateQueueRoute(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// UnbindQueueSkillRouteHandler 删除队列技能路由。
func UnbindQueueSkillRouteHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UnbindQueueSkillRouteReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UnbindQueueSkillRouteHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.UnbindQueueRoute(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// MonitorHandler 技能队列监控聚合。
func MonitorHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.SkillMonitorReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("MonitorHandler", r, w, err)
			return
		}

		l := skill.NewSkillLogic(r.Context(), ctx)
		resp, err := l.Monitor(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
