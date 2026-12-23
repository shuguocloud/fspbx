package types

import (
	"time"

	"fspbx/internal/pbx/model"
)

// SystemParamVo 系统参数对外视图。
type SystemParamVo struct {
	Id         uint64    `json:"id"`
	ParamKey   string    `json:"paramKey"`
	ParamValue string    `json:"paramValue"`
	Remark     string    `json:"remark"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// ToSystemParamVo 转换。
func ToSystemParamVo(p *model.PbxSystemParam) SystemParamVo {
	return SystemParamVo{
		Id:         p.Id,
		ParamKey:   p.ParamKey,
		ParamValue: p.ParamValue,
		Remark:     p.Remark,
		CreatedAt:  p.CreatedAt,
		UpdatedAt:  p.UpdatedAt,
	}
}

// SystemParamListResp 列表响应。
type SystemParamListResp struct {
	List []SystemParamVo `json:"list"`
}

// UpsertSystemParamReq 新增/更新请求（按 param_key upsert）。
type UpsertSystemParamReq struct {
	ParamKey   string `json:"paramKey"`
	ParamValue string `json:"paramValue"`
	Remark     string `json:"remark,optional"`
}

// DeleteSystemParamReq 删除请求。
type DeleteSystemParamReq struct {
	Id uint64 `path:"id"`
}

// RecordingMetaVo 录音元数据对外视图。
type RecordingMetaVo struct {
	Id          uint64    `json:"id"`
	CallUuid    string    `json:"callUuid"`
	Account     string    `json:"account"`
	FileName    string    `json:"fileName"`
	FilePath    string    `json:"filePath"`
	DurationSec int64     `json:"durationSec"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ToRecordingMetaVo 转换。
func ToRecordingMetaVo(m *model.PbxRecordingMeta) RecordingMetaVo {
	return RecordingMetaVo{
		Id:          m.Id,
		CallUuid:    m.CallUuid,
		Account:     m.Account,
		FileName:    m.FileName,
		FilePath:    m.FilePath,
		DurationSec: m.DurationSec,
		CreatedAt:   m.CreatedAt,
	}
}

// RecordingMetaListResp 录音列表响应。
type RecordingMetaListResp struct {
	List     []RecordingMetaVo `json:"list"`
	Total    int64             `json:"total"`
	Page     int64             `json:"page"`
	PageSize int64             `json:"pageSize"`
}

// ListRecordingMetasReq 录音列表查询请求。
type ListRecordingMetasReq struct {
	Account  string `form:"account"`
	Page     int64  `form:"page,default=1"`
	PageSize int64  `form:"pageSize,default=20"`
}
