package types

import (
	"time"

	"fspbx/internal/pbx/model"
)

// MohVo 等待音条目对外结构（C7）。
type MohVo struct {
	Id          uint64    `json:"id"`
	Name        string    `json:"name"`
	Uri         string    `json:"uri"`
	Description string    `json:"description"`
	Enabled     int64     `json:"enabled"`
	Remark      string    `json:"remark"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func ToMohVo(m *model.PbxMoh) MohVo {
	if m == nil {
		return MohVo{}
	}
	return MohVo{
		Id: m.Id, Name: m.Name, Uri: m.Uri, Description: m.Description,
		Enabled: m.Enabled, Remark: m.Remark, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

// MohUsageQueueVo 引用某等待音的队列摘要。
type MohUsageQueueVo struct {
	QueueNo string `json:"queueNo"`
	Name    string `json:"name"`
	Enabled int64  `json:"enabled"`
}

type ListMohReq struct {
	Name     string `form:"name,optional"`
	Uri      string `form:"uri,optional"`
	Enabled  string `form:"enabled,optional"`
	Page     int64  `form:"page,default=1"`
	PageSize int64  `form:"pageSize,default=20"`
}

type GetMohReq struct {
	Id uint64 `path:"id"`
}

type CreateMohReq struct {
	Name        string `json:"name"`
	Uri         string `json:"uri"`
	Description string `json:"description,optional"`
	Enabled     int64  `json:"enabled,optional,default=1"`
	Remark      string `json:"remark,optional"`
}

type UpdateMohReq struct {
	Id          uint64 `path:"id"`
	Name        string `json:"name"`
	Uri         string `json:"uri"`
	Description string `json:"description,optional"`
	Enabled     int64  `json:"enabled,optional,default=1"`
	Remark      string `json:"remark,optional"`
}

type DeleteMohReq struct {
	Id uint64 `path:"id"`
}

type MohResp struct {
	Moh MohVo `json:"moh"`
}

type MohListResp struct {
	List     []MohVo `json:"list"`
	Total    int64   `json:"total"`
	Page     int64   `json:"page"`
	PageSize int64   `json:"pageSize"`
}

// MohUsageResp 某等待音的使用面：被哪些队列引用。
type MohUsageResp struct {
	Queues []MohUsageQueueVo `json:"queues"`
}
