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
