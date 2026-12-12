package model

import "time"

// PbxDeviceTemplate 话机自动配置模板。
// vendor/model 为空串表示「通用」；匹配优先级：厂商+型号精确 > 厂商通用 > 全局通用。
type PbxDeviceTemplate struct {
	Id        uint64    `db:"id" json:"id"`
	Name      string    `db:"name" json:"name"`
	Vendor    string    `db:"vendor" json:"vendor"`
	Model     string    `db:"model" json:"model"`
	IsDefault int64     `db:"is_default" json:"isDefault"`
	Content   string    `db:"content" json:"content"`
	Enabled   int64     `db:"enabled" json:"enabled"`
	Remark    string    `db:"remark" json:"remark"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}
