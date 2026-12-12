package types

import "fspbx/internal/pbx/service"

// ---------- P2-2 录音管理（只读扫描录音目录） ----------

// ListRecordingsReq 时间筛选按文件修改时间，格式与话单查询一致。
type ListRecordingsReq struct {
	Page      int64  `form:"page,optional"`
	PageSize  int64  `form:"pageSize,optional"`
	StartTime string `form:"startTime,optional"`
	EndTime   string `form:"endTime,optional"`
	Keyword   string `form:"keyword,optional"`
}

type ListRecordingsResp struct {
	List     []service.RecordingFile `json:"list"`
	Total    int64                   `json:"total"`
	Page     int64                   `json:"page"`
	PageSize int64                   `json:"pageSize"`
	// Dir 当前扫描的录音根目录，便于运维确认配置
	Dir string `json:"dir"`
}

// DownloadRecordingReq path 为列表返回的相对路径（斜杠分隔）。
type DownloadRecordingReq struct {
	Path string `form:"path"`
}
