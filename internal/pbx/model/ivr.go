package model

import "time"

// PbxIvrMenu IVR 语音菜单主表。
// 菜单号用于拨号计划入口（destination_number），同时作为子菜单引用目标。
type PbxIvrMenu struct {
	Id            uint64    `db:"id" json:"id"`
	MenuNo        string    `db:"menu_no" json:"menuNo"`
	Name          string    `db:"name" json:"name"`
	WelcomePrompt string    `db:"welcome_prompt" json:"welcomePrompt"`
	InvalidPrompt string    `db:"invalid_prompt" json:"invalidPrompt"`
	TimeoutMs     int64     `db:"timeout_ms" json:"timeoutMs"`
	MaxRetries    int64     `db:"max_retries" json:"maxRetries"`
	Enabled       int64     `db:"enabled" json:"enabled"`
	Remark        string    `db:"remark" json:"remark"`
	UpdatedAt     time.Time `db:"updated_at" json:"updatedAt"`
}

// PbxIvrMenuItem IVR 菜单按键动作。
// action_type 取值：playback / transfer / queue / voicemail / submenu / hangup。
type PbxIvrMenuItem struct {
	Id         uint64    `db:"id" json:"id"`
	MenuNo     string    `db:"menu_no" json:"menuNo"`
	Digit      string    `db:"digit" json:"digit"`
	ActionType string    `db:"action_type" json:"actionType"`
	Target     string    `db:"target" json:"target"`
	Sort       int64     `db:"sort" json:"sort"`
	UpdatedAt  time.Time `db:"updated_at" json:"updatedAt"`
}
