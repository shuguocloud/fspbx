package model

import "time"

// PbxSkill 技能定义（技能组的最小单元）。
type PbxSkill struct {
	Id        uint64    `db:"id" json:"id"`
	SkillKey  string    `db:"skill_key" json:"skillKey"`
	Name      string    `db:"name" json:"name"`
	Enabled   int64     `db:"enabled" json:"enabled"`
	Remark    string    `db:"remark" json:"remark"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

// PbxAgentSkill 坐席技能（技能组成员关系），level 越大越熟练。
type PbxAgentSkill struct {
	Id        uint64    `db:"id" json:"id"`
	AgentNo   string    `db:"agent_no" json:"agentNo"`
	SkillKey  string    `db:"skill_key" json:"skillKey"`
	Level     int64     `db:"level" json:"level"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

// PbxQueueSkill 队列技能要求：撮合时只有满足全部技能与最低等级的坐席才会被分配。
type PbxQueueSkill struct {
	Id        uint64    `db:"id" json:"id"`
	QueueNo   string    `db:"queue_no" json:"queueNo"`
	SkillKey  string    `db:"skill_key" json:"skillKey"`
	MinLevel  int64     `db:"min_level" json:"minLevel"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}
