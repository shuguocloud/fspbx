package types

import (
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/service"
)

// ---------- P2-3 IVR 语音菜单 ----------

type ListIvrMenusReq struct {
	Page     int64  `form:"page,optional"`
	PageSize int64  `form:"pageSize,optional"`
	Keyword  string `form:"keyword,optional"`
	Enabled  string `form:"enabled,optional"`
}

type ListIvrMenusResp struct {
	List     []service.IvrMenuSummary `json:"list"`
	Total    int64                    `json:"total"`
	Page     int64                    `json:"page"`
	PageSize int64                    `json:"pageSize"`
}

type GetIvrMenuReq struct {
	MenuNo string `path:"menuNo"`
}

type IvrMenuResp struct {
	Menu  *model.PbxIvrMenu      `json:"menu"`
	Items []model.PbxIvrMenuItem `json:"items"`
}

// IvrMenuItemInput 按键动作入参。
type IvrMenuItemInput struct {
	Digit      string `json:"digit"`
	ActionType string `json:"actionType"`
	Target     string `json:"target,optional"`
	Sort       int64  `json:"sort,optional"`
}

type CreateIvrMenuReq struct {
	MenuNo        string             `json:"menuNo"`
	Name          string             `json:"name"`
	WelcomePrompt string             `json:"welcomePrompt"`
	InvalidPrompt string             `json:"invalidPrompt,optional"`
	TimeoutMs     int64              `json:"timeoutMs,optional,default=5000"`
	MaxRetries    int64              `json:"maxRetries,optional,default=3"`
	Enabled       int64              `json:"enabled,optional,default=1"`
	Remark        string             `json:"remark,optional"`
	Items         []IvrMenuItemInput `json:"items,optional"`
}

type UpdateIvrMenuReq struct {
	MenuNo        string             `path:"menuNo"`
	Name          string             `json:"name"`
	WelcomePrompt string             `json:"welcomePrompt"`
	InvalidPrompt string             `json:"invalidPrompt,optional"`
	TimeoutMs     int64              `json:"timeoutMs,optional,default=5000"`
	MaxRetries    int64              `json:"maxRetries,optional,default=3"`
	Enabled       int64              `json:"enabled,optional,default=1"`
	Remark        string             `json:"remark,optional"`
	Items         []IvrMenuItemInput `json:"items,optional"`
}

type DeleteIvrMenuReq struct {
	MenuNo string `path:"menuNo"`
}

// SetIvrMenuEnabledReq 启停切换。
type SetIvrMenuEnabledReq struct {
	MenuNo  string `path:"menuNo"`
	Enabled int64  `json:"enabled"`
}

type SetIvrMenuEnabledResp struct {
	Menu *model.PbxIvrMenu `json:"menu"`
}

type PreviewIvrMenuReq struct {
	MenuNo string `path:"menuNo"`
}

type PreviewIvrMenuResp struct {
	Preview *service.IvrPreview `json:"preview"`
}

// ApplyIvrMenuReq 把菜单生成的 dialplan 片段写入 fs_xml_config 并 reloadxml。
type ApplyIvrMenuReq struct {
	MenuNo string `path:"menuNo"`
	// Context 目标 dialplan context，默认 default
	Context string `json:"context,optional"`
	// CfgKey xml_curl 请求键，默认取菜单号
	CfgKey string `json:"cfgKey,optional"`
}

type ApplyIvrMenuResp struct {
	Config *model.FsXmlConfig `json:"config"`
}
