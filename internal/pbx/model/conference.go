package model

import (
	"strings"
	"time"
)

// ConferenceRecordingPrefix 会议录音文件名前缀（C11）。
// 会议录音不像通话录音那样有 CDR UUID，靠「conf-<会议号>_<时间戳>.wav」这个约定与会议关联，
// 渲染侧（内部 xmlcurl）与列表侧（RecordingService）必须用同一个前缀，故放在 model 层共享。
const ConferenceRecordingPrefix = "conf-"

// ConferenceRecordingNamePrefix 返回某会议录音的文件名前缀，如 conf-3001_。
func ConferenceRecordingNamePrefix(number string) string {
	return ConferenceRecordingPrefix + strings.TrimSpace(number) + "_"
}

// PbxConference 会议（C4）。
// Pin / ModeratorPin 需要回传：它们是共享入会凭据，管理员必须能查看并分发给参会人，
// 与 SipAccount.Password 那种「单账号私有口令、绝不明文出后端」的性质不同。
// 访问面由 /api/v1/conferences 的鉴权与 RBAC 控制，仅登录的管理侧账号可见。
type PbxConference struct {
	Id           uint64 `db:"id" json:"id"`
	Name         string `db:"name" json:"name"`
	Number       string `db:"number" json:"number"`
	// Domain 会议所属域（M3.2-2）：空串=通配（任何域拨该号都命中，存量行为）
	Domain       string `db:"domain" json:"domain"`
	Pin          string `db:"pin" json:"pin"`
	ModeratorPin string `db:"moderator_pin" json:"moderatorPin"`
	MaxMembers   int64  `db:"max_members" json:"maxMembers"`
	// RecordEnabled 1 表示该会议自动录音（C11）
	RecordEnabled int64     `db:"record_enabled" json:"recordEnabled"`
	Enabled       int64     `db:"enabled" json:"enabled"`
	Remark        string    `db:"remark" json:"remark"`
	CreatedAt     time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt     time.Time `db:"updated_at" json:"updatedAt"`
}
