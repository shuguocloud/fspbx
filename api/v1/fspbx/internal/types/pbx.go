package types

import (
	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"
)

// ---------- 分机 ----------

type ListExtensionsReq struct {
	Page     int64  `form:"page,optional"`
	PageSize int64  `form:"pageSize,optional"`
	Account  string `form:"account,optional"`
	Status   string `form:"status,optional"`
}

type ListExtensionsResp struct {
	List     []model.SipAccount `json:"list"`
	Total    int64              `json:"total"`
	Page     int64              `json:"page"`
	PageSize int64              `json:"pageSize"`
}

type GetExtensionReq struct {
	Account string `path:"account"`
	// Domain 定位域（M3.2-1b）：省略=不限域但要求唯一；`*`=通配行；其它=精确域
	Domain *string `form:"domain,optional"`
}

type ExtensionResp struct {
	Extension *model.SipAccount `json:"extension"`
}

type CreateExtensionReq struct {
	Account  string `json:"account"`
	Password string `json:"password"`
	Status   int64  `json:"status,optional"`
	// 呼叫策略（C1）：不传则取最严格缺省值 local / 5 / 不分组
	TollAllow *string `json:"tollAllow,optional"`
	LimitMax  *int64  `json:"limitMax,optional"`
	CallGroup *string `json:"callGroup,optional"`
	// Domain 注册域（M3.2-1b）：留空=通配（任何域均可注册该账号）
	Domain string `json:"domain,optional"`
}

type UpdateExtensionReq struct {
	Account  string `path:"account"`
	Password string `json:"password,optional"`
	Status   int64  `json:"status,optional"`
	// 呼叫策略（C1）：用指针区分「不传=保持原值」与「显式传空串=移出分组」
	TollAllow *string `json:"tollAllow,optional"`
	LimitMax  *int64  `json:"limitMax,optional"`
	CallGroup *string `json:"callGroup,optional"`
	// Domain 定位域（query，M3.2-1b）：同账号多域并存时必须显式指定（通配域用 *）
	Domain *string `form:"domain,optional"`
	// NewDomain 新注册域（body）：不传=不改；传空串=改回通配；其它=改为该域
	NewDomain *string `json:"newDomain,optional"`
}

type DeleteExtensionReq struct {
	Account string  `path:"account"`
	Domain  *string `form:"domain,optional"`
}

type GetExtensionRegistrationReq struct {
	Account string  `path:"account"`
	Domain  *string `form:"domain,optional"`
}

type ExtensionRegistrationResp struct {
	Account    string `json:"account"`
	Status     int64  `json:"status"`
	Registered bool   `json:"registered"`
	Contact    string `json:"contact,omitempty"`
	Hostpart   string `json:"hostpart,omitempty"`
	Error      string `json:"error,omitempty"`
}

// ---------- 网关 ----------

type ListGatewaysReq struct{}

type ListGatewaysResp struct {
	List []service.GatewayItem `json:"list"`
}

type GetGatewayContactReq struct {
	Account string `path:"account"`
}

type GatewayContactResp struct {
	Gateway *service.GatewayItem `json:"gateway"`
}

type RouteGatewayReq struct {
	Account     string `path:"account"`
	Destination string `json:"destination"`
}

type RouteGatewayResp struct {
	Route *service.RouteResult `json:"route"`
}

// ---------- LCR ----------

type ListLcrRulesReq struct {
	Page       int64  `form:"page,optional"`
	PageSize   int64  `form:"pageSize,optional"`
	LcrProfile string `form:"lcrProfile,optional"`
	Prefix     string `form:"prefix,optional"`
	Enabled    string `form:"enabled,optional"`
}

type ListLcrRulesResp struct {
	List     []model.FsLcrRule `json:"list"`
	Total    int64             `json:"total"`
	Page     int64             `json:"page"`
	PageSize int64             `json:"pageSize"`
}

type CreateLcrRuleReq struct {
	LcrProfile    string  `json:"lcrProfile,optional"`
	Prefix        string  `json:"prefix"`
	GwName        string  `json:"gwName"`
	Rate          float64 `json:"rate,optional"`
	Weight        int64   `json:"weight,optional"`
	Priority      int64   `json:"priority,optional"`
	StripDigits   int64   `json:"stripDigits,optional"`
	Prepend       string  `json:"prepend,optional"`
	Append        string  `json:"append,optional"`
	EffectiveFrom string  `json:"effectiveFrom,optional"`
	EffectiveTo   string  `json:"effectiveTo,optional"`
	Enabled       int64   `json:"enabled,optional"`
	Remark        string  `json:"remark,optional"`
}

type UpdateLcrRuleReq struct {
	Id            uint64  `path:"id"`
	LcrProfile    string  `json:"lcrProfile,optional"`
	Prefix        string  `json:"prefix"`
	GwName        string  `json:"gwName"`
	Rate          float64 `json:"rate,optional"`
	Weight        int64   `json:"weight,optional"`
	Priority      int64   `json:"priority,optional"`
	StripDigits   int64   `json:"stripDigits,optional"`
	Prepend       string  `json:"prepend,optional"`
	Append        string  `json:"append,optional"`
	EffectiveFrom string  `json:"effectiveFrom,optional"`
	EffectiveTo   string  `json:"effectiveTo,optional"`
	Enabled       int64   `json:"enabled,optional"`
	Remark        string  `json:"remark,optional"`
}

type DeleteLcrRuleReq struct {
	Id uint64 `path:"id"`
}

type LcrRuleResp struct {
	Rule *model.FsLcrRule `json:"rule"`
}

type ProbeLcrReq struct {
	Profile string `json:"profile,optional"`
	Number  string `json:"number"`
	Limit   int64  `json:"limit,optional"`
}

type ProbeLcrResp struct {
	List []service.ProbeItem `json:"list"`
}

// ---------- 话单 ----------

type ListCdrsReq struct {
	Page        int64  `form:"page,optional"`
	PageSize    int64  `form:"pageSize,optional"`
	StartTime   string `form:"startTime,optional"`
	EndTime     string `form:"endTime,optional"`
	Caller      string `form:"caller,optional"`
	Destination string `form:"destination,optional"`
	Context     string `form:"context,optional"`
	HangupCause string `form:"hangupCause,optional"`
	Answered    string `form:"answered,optional"`
	MinBillsec  int64  `form:"minBillsec,optional"`
}

type ListCdrsResp struct {
	List     []model.Cdr `json:"list"`
	Total    int64       `json:"total"`
	Page     int64       `json:"page"`
	PageSize int64       `json:"pageSize"`
}

type CdrStatsReq struct {
	StartTime   string `form:"startTime,optional"`
	EndTime     string `form:"endTime,optional"`
	Caller      string `form:"caller,optional"`
	Destination string `form:"destination,optional"`
	Context     string `form:"context,optional"`
	HangupCause string `form:"hangupCause,optional"`
	Answered    string `form:"answered,optional"`
	MinBillsec  int64  `form:"minBillsec,optional"`
}

type CdrStatsResp struct {
	Stats *repo.CdrStats `json:"stats"`
}

// CdrExportReq 话单导出条件（与列表筛选一致，无分页；服务端流式输出 CSV）。
type CdrExportReq struct {
	StartTime   string `form:"startTime,optional"`
	EndTime     string `form:"endTime,optional"`
	Caller      string `form:"caller,optional"`
	Destination string `form:"destination,optional"`
	Context     string `form:"context,optional"`
	HangupCause string `form:"hangupCause,optional"`
	Answered    string `form:"answered,optional"`
	MinBillsec  int64  `form:"minBillsec,optional"`
}

// ---------- FreeSWITCH 运维 ----------

type FsStatusReq struct{}

type FsStatusResp struct {
	Status esl.Status `json:"status"`
}

type FsApiReq struct {
	Command string `json:"command"`
}

type FsApiResp struct {
	Output string `json:"output"`
}

type FsBgapiResp struct {
	Reply string `json:"reply"`
}

type FsEventsReq struct {
	Limit int64 `form:"limit,optional"`
}

type FsEventsResp struct {
	Events []esl.Event `json:"events"`
}

type FsReloadXmlReq struct{}

type FsReloadXmlResp struct {
	Output string `json:"output"`
}

// ---------- XML 配置 ----------

type ListXmlConfigsReq struct {
	Page       int64  `form:"page,optional"`
	PageSize   int64  `form:"pageSize,optional"`
	CfgSection string `form:"cfgSection,optional"`
	CfgTag     string `form:"cfgTag,optional"`
	CfgKey     string `form:"cfgKey,optional"`
	Enabled    string `form:"enabled,optional"`
}

type ListXmlConfigsResp struct {
	List     []model.FsXmlConfig `json:"list"`
	Total    int64               `json:"total"`
	Page     int64               `json:"page"`
	PageSize int64               `json:"pageSize"`
}

type GetXmlConfigReq struct {
	Id uint64 `path:"id"`
}

type XmlConfigResp struct {
	Config *model.FsXmlConfig `json:"config"`
}

type CreateXmlConfigReq struct {
	CfgSection string `json:"cfgSection"`
	CfgTag     string `json:"cfgTag"`
	CfgKey     string `json:"cfgKey"`
	XmlData    string `json:"xmlData"`
	Enabled    int64  `json:"enabled,optional"`
}

type UpdateXmlConfigReq struct {
	Id         uint64 `path:"id"`
	CfgSection string `json:"cfgSection"`
	CfgTag     string `json:"cfgTag"`
	CfgKey     string `json:"cfgKey"`
	XmlData    string `json:"xmlData"`
	Enabled    int64  `json:"enabled,optional"`
}

type DeleteXmlConfigReq struct {
	Id uint64 `path:"id"`
}

type ProbeXmlConfigReq struct {
	CfgSection string `form:"cfgSection"`
	CfgTag     string `form:"cfgTag"`
	CfgKey     string `form:"cfgKey"`
}

type ProbeXmlConfigResp struct {
	Matched bool               `json:"matched"`
	Config  *model.FsXmlConfig `json:"config,omitempty"`
}

// ---------- 拨号计划 ----------

type ListDialplansReq struct {
	Page     int64  `form:"page,optional"`
	PageSize int64  `form:"pageSize,optional"`
	CfgKey   string `form:"cfgKey,optional"`
	Enabled  string `form:"enabled,optional"`
}

type ListDialplansResp struct {
	List     []model.FsXmlConfig `json:"list"`
	Total    int64               `json:"total"`
	Page     int64               `json:"page"`
	PageSize int64               `json:"pageSize"`
}

type GetDialplanReq struct {
	Id uint64 `path:"id"`
}

type DialplanResp struct {
	Dialplan *model.FsXmlConfig `json:"dialplan"`
}

type CreateDialplanReq struct {
	CfgKey  string `json:"cfgKey"`
	XmlData string `json:"xmlData"`
	Enabled int64  `json:"enabled,optional"`
}

type UpdateDialplanReq struct {
	Id      uint64 `path:"id"`
	CfgKey  string `json:"cfgKey"`
	XmlData string `json:"xmlData"`
	Enabled int64  `json:"enabled,optional"`
}

type DeleteDialplanReq struct {
	Id uint64 `path:"id"`
}

type PreviewDialplanReq struct {
	CfgKey string `form:"cfgKey"`
}

type PreviewDialplanResp struct {
	Dialplan *model.FsXmlConfig `json:"dialplan"`
}

// ---------- FreeSWITCH 实时查询 ----------

type FsRegistrationsReq struct{}

type FsChannelsReq struct{}

type FsGatewaysReq struct {
	Profile string `form:"profile,optional"`
}

type FsSofiaProfilesReq struct{}

type FsOutputResp struct {
	Output string `json:"output"`
}

// ---------- 通用 ----------

type DeleteResp struct {
	Affected int64 `json:"affected"`
}
