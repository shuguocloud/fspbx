package types

import (
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/service"
)

// ---------- P2-1 话机自动配置 ----------

type ListDeviceTemplatesReq struct {
	Page     int64  `form:"page,optional"`
	PageSize int64  `form:"pageSize,optional"`
	Vendor   string `form:"vendor,optional"`
	Model    string `form:"model,optional"`
	Enabled  string `form:"enabled,optional"`
}

type ListDeviceTemplatesResp struct {
	List     []model.PbxDeviceTemplate `json:"list"`
	Total    int64                     `json:"total"`
	Page     int64                     `json:"page"`
	PageSize int64                     `json:"pageSize"`
}

type GetDeviceTemplateReq struct {
	Id uint64 `path:"id"`
}

type DeviceTemplateResp struct {
	Template *model.PbxDeviceTemplate `json:"template"`
}

type CreateDeviceTemplateReq struct {
	Name      string `json:"name"`
	Vendor    string `json:"vendor,optional"`
	Model     string `json:"model,optional"`
	IsDefault int64  `json:"isDefault,optional"`
	Content   string `json:"content"`
	Enabled   int64  `json:"enabled,optional,default=1"`
	Remark    string `json:"remark,optional"`
}

type UpdateDeviceTemplateReq struct {
	Id        uint64 `path:"id"`
	Name      string `json:"name"`
	Vendor    string `json:"vendor,optional"`
	Model     string `json:"model,optional"`
	IsDefault int64  `json:"isDefault,optional"`
	Content   string `json:"content"`
	Enabled   int64  `json:"enabled,optional,default=1"`
	Remark    string `json:"remark,optional"`
}

type DeleteDeviceTemplateReq struct {
	Id uint64 `path:"id"`
}

// DeviceProvisionReq 配置预览：选择某台设备渲染其下发的配置内容。
type DeviceProvisionReq struct {
	DeviceKey string `path:"deviceKey"`
}

type DeviceProvisionResp struct {
	Provision *service.ProvisionResult `json:"provision"`
}

// ProvisionFileReq 话机免 JWT 拉取配置，token 为每设备 HMAC 签名，exp 为签名过期时间戳（秒）。
type ProvisionFileReq struct {
	DeviceKey string `path:"deviceKey"`
	Token     string `form:"token,optional"`
	Exp       int64  `form:"exp,optional"`
}
