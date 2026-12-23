package model

import "time"

// PbxSystemParam 系统参数键值对：key 唯一，value 存字符串。
type PbxSystemParam struct {
	Id        uint64    `db:"id" json:"id"`
	ParamKey  string    `db:"param_key" json:"paramKey"`
	ParamValue string   `db:"param_value" json:"paramValue"`
	Remark    string    `db:"remark" json:"remark"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

// PbxRecordingMeta 录音元数据：一次呼叫对应一条录音记录。
type PbxRecordingMeta struct {
	Id          uint64    `db:"id" json:"id"`
	CallUuid    string    `db:"call_uuid" json:"callUuid"`
	Account     string    `db:"account" json:"account"`
	FileName    string    `db:"file_name" json:"fileName"`
	FilePath    string    `db:"file_path" json:"filePath"`
	DurationSec int64     `db:"duration_sec" json:"durationSec"`
	CreatedAt   time.Time `db:"created_at" json:"createdAt"`
}
