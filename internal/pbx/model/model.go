package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// SipAccount 对应 FS 库 tb_sip_account，是分机与网关账号的唯一来源。
// status=0 表示允许注册，非 0 表示停用（与 gen_dir_user_xml.lua 判定一致）。
// Password 不参与 JSON 序列化：分机列表/详情接口一律不回传明文注册口令（审计 004）。
// TollAllow/LimitMax/CallGroup 为分机级呼叫策略（FSPBX-NEW-07），
// 由 directory 渲染原样下发；空值时回落到渲染层的最严格缺省。
type SipAccount struct {
	Id      uint64 `db:"id" json:"id"`
	Account string `db:"account" json:"account"`
	// Domain 该账号所属注册域（M3.2）；空串表示通配，任何域都可注册（存量数据即此形态）
	Domain    string `db:"domain" json:"domain"`
	Password  string `db:"password" json:"-"`
	Status    int64  `db:"status" json:"status"`
	TollAllow string `db:"toll_allow" json:"tollAllow"`
	LimitMax  int64  `db:"limit_max" json:"limitMax"`
	CallGroup string `db:"callgroup" json:"callgroup"`
}

// FsXmlConfig 对应 mod_xml_mysql 的 fs_xml_config 表。
// 唯一键 (cfg_section,cfg_tag,cfg_key)，collate utf8mb4_bin。
type FsXmlConfig struct {
	Id         uint64    `db:"id" json:"id"`
	CfgSection string    `db:"cfg_section" json:"cfgSection"`
	CfgTag     string    `db:"cfg_tag" json:"cfgTag"`
	CfgKey     string    `db:"cfg_key" json:"cfgKey"`
	XmlData    string    `db:"xml_data" json:"xmlData"`
	Enabled    int64     `db:"enabled" json:"enabled"`
	UpdatedAt  time.Time `db:"updated_at" json:"updatedAt"`
}

// FsLcrRule 对应 mod_lcr_mysql 的 fs_lcr_rule 表。
// 选路顺序：LENGTH(prefix) DESC, priority ASC, rate ASC, weight DESC。
type FsLcrRule struct {
	Id            uint64       `db:"id" json:"id"`
	LcrProfile    string       `db:"lcr_profile" json:"lcrProfile"`
	Prefix        string       `db:"prefix" json:"prefix"`
	GwName        string       `db:"gw_name" json:"gwName"`
	Rate          float64      `db:"rate" json:"rate"`
	Weight        int64        `db:"weight" json:"weight"`
	Priority      int64        `db:"priority" json:"priority"`
	StripDigits   int64        `db:"strip_digits" json:"stripDigits"`
	Prepend       string       `db:"prepend" json:"prepend"`
	Append        string       `db:"append" json:"append"`
	EffectiveFrom NullableTime `db:"effective_from" json:"effectiveFrom"`
	EffectiveTo   NullableTime `db:"effective_to" json:"effectiveTo"`
	Enabled       int64        `db:"enabled" json:"enabled"`
	Remark        string       `db:"remark" json:"remark"`
	UpdatedAt     time.Time    `db:"updated_at" json:"updatedAt"`
}

// Cdr 对应 mod_cdr_mysql 的话单表（11 列固定契约，按天 RANGE 分区）。
type Cdr struct {
	Uuid              string         `db:"uuid" json:"uuid"`
	CallerIdName      NullableString `db:"caller_id_name" json:"callerIdName"`
	CallerIdNumber    NullableString `db:"caller_id_number" json:"callerIdNumber"`
	DestinationNumber NullableString `db:"destination_number" json:"destinationNumber"`
	Context           NullableString `db:"context" json:"context"`
	StartStamp        NullableTime   `db:"start_stamp" json:"startStamp"`
	AnswerStamp       NullableTime   `db:"answer_stamp" json:"answerStamp"`
	EndStamp          time.Time      `db:"end_stamp" json:"endStamp"`
	Duration          int64          `db:"duration" json:"duration"`
	Billsec           int64          `db:"billsec" json:"billsec"`
	HangupCause       string         `db:"hangup_cause" json:"hangupCause"`
}

// NullableString 可空字符串，正确区分 SQL NULL 与空串，并输出 JSON null。
type NullableString struct {
	String string
	Valid  bool
}

// Scan 实现 sql.Scanner。
func (n *NullableString) Scan(value interface{}) error {
	if value == nil {
		n.String = ""
		n.Valid = false
		return nil
	}

	switch v := value.(type) {
	case string:
		n.String = v
	case []byte:
		n.String = string(v)
	default:
		return fmt.Errorf("NullableString: 不支持的类型 %T", value)
	}
	n.Valid = true

	return nil
}

// Value 实现 driver.Valuer。
func (n NullableString) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}

	return n.String, nil
}

// MarshalJSON 输出字符串或 null。
func (n NullableString) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return []byte("null"), nil
	}

	return json.Marshal(n.String)
}

// NullableTime 可空时间，正确区分 SQL NULL，并输出 JSON null。
type NullableTime struct {
	Time  time.Time
	Valid bool
}

// NewNullableTime 由指针构造，nil 视为无效。
func NewNullableTime(t *time.Time) NullableTime {
	if t == nil {
		return NullableTime{}
	}

	return NullableTime{Time: *t, Valid: true}
}

var nullableTimeLayouts = []string{
	time.RFC3339,
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	"2006-01-02",
}

// Scan 实现 sql.Scanner。
func (n *NullableTime) Scan(value interface{}) error {
	if value == nil {
		n.Time = time.Time{}
		n.Valid = false
		return nil
	}

	switch v := value.(type) {
	case time.Time:
		n.Time = v
		n.Valid = true
		return nil
	case []byte:
		return n.parse(string(v))
	case string:
		return n.parse(v)
	default:
		return fmt.Errorf("NullableTime: 不支持的类型 %T", value)
	}
}

func (n *NullableTime) parse(s string) error {
	for _, layout := range nullableTimeLayouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			n.Time = t
			n.Valid = true
			return nil
		}
	}

	return fmt.Errorf("NullableTime: 无法解析时间 %q", s)
}

// Value 实现 driver.Valuer。
func (n NullableTime) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}

	return n.Time, nil
}

// MarshalJSON 输出时间字符串或 null。
func (n NullableTime) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return []byte("null"), nil
	}

	return json.Marshal(n.Time)
}
