package types

// ---------- 异步导出中心（审计 075） ----------

// CreateExportTaskReq 创建导出任务：kind=cdr 话单 / traffic 话务统计，
// 其余字段与列表/同步导出筛选一致（traffic 只用 startTime/endTime/context）。
type CreateExportTaskReq struct {
	Kind        string `json:"kind"`
	StartTime   string `json:"startTime,optional"`
	EndTime     string `json:"endTime,optional"`
	Caller      string `json:"caller,optional"`
	Destination string `json:"destination,optional"`
	Context     string `json:"context,optional"`
	HangupCause string `json:"hangupCause,optional"`
	Answered    string `json:"answered,optional"`
	MinBillsec  int64  `json:"minBillsec,optional"`
}

type CreateExportTaskResp struct {
	Task ExportTaskItem `json:"task"`
}

// ListExportTasksReq 任务列表：默认只返回本人任务，admin 返回全部。
type ListExportTasksReq struct {
	Limit int64 `form:"limit,optional"`
}

type ListExportTasksResp struct {
	List []ExportTaskItem `json:"list"`
}

// DownloadExportTaskReq 下载任务产物（path 参数为任务号）。
type DownloadExportTaskReq struct {
	TaskNo string `path:"taskNo"`
}

// ExportTaskItem 导出任务视图：status 为 queued/running/succeeded/failed。
type ExportTaskItem struct {
	TaskNo     string `json:"taskNo"`
	Kind       string `json:"kind"`
	Username   string `json:"username"`
	Status     string `json:"status"`
	RowCount   int64  `json:"rowCount"`
	Progress   int64  `json:"progress"`
	FileName   string `json:"fileName"`
	FileSize   int64  `json:"fileSize"`
	Error      string `json:"error,omitempty"`
	CreatedAt  string `json:"createdAt"`
	StartedAt  string `json:"startedAt,omitempty"`
	FinishedAt string `json:"finishedAt,omitempty"`
}
