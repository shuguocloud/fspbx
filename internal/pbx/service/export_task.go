package service

import (
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"

	"github.com/shuguocloud/go-zero/core/logx"
	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// 导出任务类型与状态（与 docs/sql/23_pbx_export_task.sql 保持一致）。
const (
	ExportKindCdr     = "cdr"
	ExportKindTraffic = "traffic"

	ExportStatusQueued    int64 = 0
	ExportStatusRunning   int64 = 1
	ExportStatusSucceeded int64 = 2
	ExportStatusFailed    int64 = 3
)

const (
	// exportCdrBatchSize 异步导出每批从数据库取的行数。
	exportCdrBatchSize = 1000
	// exportDispatchInterval 排队任务扫描周期：入队消息丢失或进程重启后由扫描兜底。
	exportDispatchInterval = 5 * time.Second
	// exportCleanInterval 过期任务与文件清理周期。
	exportCleanInterval = 6 * time.Hour
	// exportMaxListLimit 任务列表单次最多返回条数。
	exportMaxListLimit int64 = 200
	// exportDefaultKeepDays 导出文件保留天数默认值。
	exportDefaultKeepDays int64 = 7
	// exportDefaultWorkers 默认并发生成任务数。
	exportDefaultWorkers int64 = 2
)

// errExportLimitReached 导出达到上限时提前终止分批遍历（非异常）。
var errExportLimitReached = errors.New("export limit reached")

// exportTimeLayouts 与 API 层 common.ParseOptionalTime 保持一致的时间格式。
var exportTimeLayouts = []string{
	time.RFC3339,
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	"2006-01-02",
}

// ExportParams 导出任务查询条件：kind=cdr 使用话单筛选，kind=traffic 只用时间范围与 Context。
type ExportParams struct {
	StartTime   string `json:"startTime,omitempty"`
	EndTime     string `json:"endTime,omitempty"`
	Caller      string `json:"caller,omitempty"`
	Destination string `json:"destination,omitempty"`
	Context     string `json:"context,omitempty"`
	HangupCause string `json:"hangupCause,omitempty"`
	Answered    string `json:"answered,omitempty"`
	MinBillsec  int64  `json:"minBillsec,omitempty"`
}

// BuildCdrQuery 构造话单查询条件（同步接口与异步导出任务共用）。
func BuildCdrQuery(startTime, endTime, caller, destination, cdrContext, hangupCause, answered string,
	minBillsec int64) (*repo.CdrQuery, error) {
	return ExportParams{
		StartTime:   startTime,
		EndTime:     endTime,
		Caller:      caller,
		Destination: destination,
		Context:     cdrContext,
		HangupCause: hangupCause,
		Answered:    answered,
		MinBillsec:  minBillsec,
	}.CdrQuery()
}

// CdrQuery 由任务参数构造话单查询条件。
func (p ExportParams) CdrQuery() (*repo.CdrQuery, error) {
	start, err := parseExportTime(p.StartTime)
	if err != nil {
		return nil, ErrParam("CdrService", err.Error())
	}
	end, err := parseExportTime(p.EndTime)
	if err != nil {
		return nil, ErrParam("CdrService", err.Error())
	}
	answered, err := ParseAnswered(p.Answered)
	if err != nil {
		return nil, err
	}
	if p.MinBillsec < 0 {
		return nil, ErrParam("CdrService", "minBillsec 不能为负数")
	}

	return &repo.CdrQuery{
		StartTime:   start,
		EndTime:     end,
		Caller:      Trimmed(p.Caller),
		Destination: Trimmed(p.Destination),
		Context:     Trimmed(p.Context),
		HangupCause: Trimmed(p.HangupCause),
		Answered:    answered,
		MinBillsec:  p.MinBillsec,
	}, nil
}

// TrafficQuery 由任务参数构造话务统计查询条件。
func (p ExportParams) TrafficQuery() (TrafficQuery, error) {
	start, err := parseExportTime(p.StartTime)
	if err != nil {
		return TrafficQuery{}, ErrParam("TrafficService", "startTime 格式错误，应为 YYYY-MM-DD HH:mm:ss")
	}
	end, err := parseExportTime(p.EndTime)
	if err != nil {
		return TrafficQuery{}, ErrParam("TrafficService", "endTime 格式错误，应为 YYYY-MM-DD HH:mm:ss")
	}

	return TrafficQuery{StartTime: start, EndTime: end, Context: Trimmed(p.Context)}, nil
}

// ParseAnswered 解析接通状态过滤值：空/all → 不限，true/1 → 已接通，false/0 → 未接通。
func ParseAnswered(v string) (*bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "all":
		return nil, nil
	case "true", "1":
		b := true
		return &b, nil
	case "false", "0":
		b := false
		return &b, nil
	default:
		return nil, ErrParam("CdrService", "answered 仅支持 true/false")
	}
}

// ExportStatusText 任务状态 → 前端可读字符串。
func ExportStatusText(status int64) string {
	switch status {
	case ExportStatusQueued:
		return "queued"
	case ExportStatusRunning:
		return "running"
	case ExportStatusSucceeded:
		return "succeeded"
	case ExportStatusFailed:
		return "failed"
	default:
		return "unknown"
	}
}

// ExportTaskService 异步导出任务服务（审计 075）。
//
// 同步导出会长时间占用 HTTP 连接，大跨度导出容易触发网关超时；这里改为
// 「创建任务落库 → 后台协程生成 CSV → 前端轮询状态 → 完成后下载」。
// 任务表同时充当下载中心：列表只返回本人任务（admin 可见全部）。
type ExportTaskService struct {
	tasks   *repo.ExportTaskRepo
	cdr     *CdrService
	traffic *TrafficService
	dir     string
	keep    time.Duration
	workers int

	queue    chan int64
	stopCh   chan struct{}
	stopOnce sync.Once
}

func NewExportTaskService(tasks *repo.ExportTaskRepo, cdr *CdrService, traffic *TrafficService,
	dir string, keepDays, workers int64) *ExportTaskService {
	if strings.TrimSpace(dir) == "" {
		dir = filepath.Join("data", "exports")
	}
	if keepDays <= 0 {
		keepDays = exportDefaultKeepDays
	}
	if workers <= 0 {
		workers = exportDefaultWorkers
	}

	return &ExportTaskService{
		tasks:   tasks,
		cdr:     cdr,
		traffic: traffic,
		dir:     dir,
		keep:    time.Duration(keepDays) * 24 * time.Hour,
		workers: int(workers),
		queue:   make(chan int64, int(workers)*8),
		stopCh:  make(chan struct{}),
	}
}

// Start 启动调度、生成与清理协程；依赖为空时直接返回（不影响主流程）。
func (s *ExportTaskService) Start(ctx context.Context) {
	if s == nil || s.tasks == nil {
		return
	}

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		logx.Errorf("export task dir create failed dir=%s err=%v", s.dir, err)
	}

	// 进程重启后无法续跑「生成中」任务：置为失败，避免前端一直等待
	if n, err := s.tasks.FailRunning(ctx, "服务重启导致导出任务中断，请重新发起"); err != nil {
		logx.Errorf("export task reset running failed: %v", err)
	} else if n > 0 {
		logx.Infof("export task reset %d interrupted tasks to failed", n)
	}

	for i := 0; i < s.workers; i++ {
		go s.workerLoop(ctx)
	}
	go s.dispatchLoop(ctx)
	go s.cleanLoop(ctx)
}

// Stop 停止后台协程；已在生成的任务随进程退出结束，残留状态由下次启动置失败。
func (s *ExportTaskService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
}

// Create 创建导出任务并入队；队列满时由调度协程兜底领取。
func (s *ExportTaskService) Create(ctx context.Context, username, kind string, params ExportParams) (*repo.ExportTask, error) {
	kind = strings.ToLower(Trimmed(kind))
	switch kind {
	case ExportKindCdr:
		if _, err := params.CdrQuery(); err != nil {
			return nil, err
		}
	case ExportKindTraffic:
		if _, err := params.TrafficQuery(); err != nil {
			return nil, err
		}
	default:
		return nil, ErrParam("ExportTaskService.Create", "kind 仅支持 cdr / traffic")
	}

	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}

	taskNo := newExportTaskNo()
	task := &repo.ExportTask{
		TaskNo:   taskNo,
		Kind:     kind,
		Username: Trimmed(username),
		Params:   string(raw),
		Status:   ExportStatusQueued,
		FileName: fmt.Sprintf("%s-%s.csv", kind, taskNo),
	}
	id, err := s.tasks.Create(ctx, task)
	if err != nil {
		return nil, err
	}
	task.Id = id

	select {
	case s.queue <- id:
	default:
		// 队列已满：留给调度协程下一轮扫描
	}

	return task, nil
}

// List 查询任务列表；username 为空表示全部发起人（admin 视角）。
func (s *ExportTaskService) List(ctx context.Context, username string, limit int64) ([]repo.ExportTask, error) {
	if limit <= 0 || limit > exportMaxListLimit {
		limit = exportMaxListLimit
	}

	return s.tasks.List(ctx, Trimmed(username), limit)
}

// Get 按任务号查询；不存在时返回业务「记录不存在」错误。
func (s *ExportTaskService) Get(ctx context.Context, taskNo string) (*repo.ExportTask, error) {
	taskNo = Trimmed(taskNo)
	if taskNo == "" {
		return nil, ErrParam("ExportTaskService.Get", "taskNo 不能为空")
	}
	task, err := s.tasks.GetByTaskNo(ctx, taskNo)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, ErrNotFound("ExportTaskService.Get", "taskNo="+taskNo)
		}
		return nil, err
	}

	return task, nil
}

// dispatchLoop 周期扫描排队任务并分发给生成协程。
func (s *ExportTaskService) dispatchLoop(ctx context.Context) {
	ticker := time.NewTicker(exportDispatchInterval)
	defer ticker.Stop()

	s.dispatchQueued(ctx)
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.dispatchQueued(ctx)
		}
	}
}

func (s *ExportTaskService) dispatchQueued(ctx context.Context) {
	ids, err := s.tasks.ListQueuedIDs(ctx, int64(s.workers*4))
	if err != nil {
		logx.Errorf("export task list queued err=%v", err)
		return
	}

	for _, id := range ids {
		// 只投递不抢占：抢占放到 worker 内执行，避免「投递后又调度重复投递」导致同一任务并发生成
		select {
		case s.queue <- id:
		case <-s.stopCh:
			return
		}
	}
}

// cleanLoop 周期清理过期任务记录与落盘文件。
func (s *ExportTaskService) cleanLoop(ctx context.Context) {
	s.cleanExpired(ctx)

	ticker := time.NewTicker(exportCleanInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.cleanExpired(ctx)
		}
	}
}

func (s *ExportTaskService) cleanExpired(ctx context.Context) {
	before := time.Now().Add(-s.keep)

	files, err := s.tasks.ListExpiredFiles(ctx, before)
	if err != nil {
		logx.Errorf("export task list expired files err=%v", err)
		return
	}
	for _, path := range files {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			logx.Errorf("export task remove file=%s err=%v", path, err)
		}
	}

	n, err := s.tasks.DeleteExpired(ctx, before)
	if err != nil {
		logx.Errorf("export task delete expired err=%v", err)
		return
	}
	if n > 0 {
		logx.Infof("export task cleanup tasks=%d files=%d", n, len(files))
	}
}

// workerLoop 消费任务主键并生成文件。
func (s *ExportTaskService) workerLoop(ctx context.Context) {
	for {
		select {
		case <-s.stopCh:
			return
		case id := <-s.queue:
			s.runTask(ctx, id)
		}
	}
}

// runTask 生成单个任务的文件并回写状态；失败不重试，错误原样落库供前端展示。
// 先抢占再生成：同一条任务可能被投递多次（创建时入队 + 调度扫描），抢占失败即跳过。
func (s *ExportTaskService) runTask(ctx context.Context, id int64) {
	ok, err := s.tasks.Claim(ctx, id)
	if err != nil {
		logx.Errorf("export task claim id=%d err=%v", id, err)
		return
	}
	if !ok {
		return
	}

	task, err := s.tasks.GetByID(ctx, id)
	if err != nil {
		logx.Errorf("export task load id=%d err=%v", id, err)
		return
	}

	lastPct := int64(-1)
	path, rows, err := s.generate(ctx, task, func(rows, percent int64) {
		if percent == lastPct {
			return
		}
		lastPct = percent
		if perr := s.tasks.UpdateProgress(ctx, id, rows, percent); perr != nil {
			logx.Errorf("export task progress id=%d err=%v", id, perr)
		}
	})
	if err != nil {
		logx.Errorf("export task failed id=%d kind=%s err=%v", id, task.Kind, err)
		if merr := s.tasks.MarkFailed(ctx, id, truncateErrMsg(err.Error())); merr != nil {
			logx.Errorf("export task mark failed id=%d err=%v", id, merr)
		}
		return
	}

	size := int64(0)
	if info, statErr := os.Stat(path); statErr == nil {
		size = info.Size()
	}
	if err := s.tasks.MarkSucceeded(ctx, id, rows, path, size); err != nil {
		logx.Errorf("export task mark succeeded id=%d err=%v", id, err)
		return
	}
	logx.Infof("export task done id=%d kind=%s rows=%d size=%d", id, task.Kind, rows, size)
}

// generate 先写临时文件，成功后再改名，避免下载侧读到半成品。
func (s *ExportTaskService) generate(ctx context.Context, task *repo.ExportTask,
	onProgress func(rows, percent int64)) (string, int64, error) {
	var params ExportParams
	if err := json.Unmarshal([]byte(task.Params), &params); err != nil {
		return "", 0, fmt.Errorf("导出条件解析失败: %w", err)
	}

	tmpPath := filepath.Join(s.dir, task.FileName+".tmp")
	f, err := os.Create(tmpPath)
	if err != nil {
		return "", 0, err
	}

	rows, genErr := s.writeCSV(ctx, task.Kind, params, f, onProgress)
	if genErr == nil {
		genErr = f.Sync()
	}
	if closeErr := f.Close(); closeErr != nil && genErr == nil {
		genErr = closeErr
	}
	if genErr != nil {
		os.Remove(tmpPath)
		return "", 0, genErr
	}

	finalPath := filepath.Join(s.dir, task.FileName)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		os.Remove(tmpPath)
		return "", 0, err
	}

	return finalPath, rows, nil
}

// writeCSV 写 BOM 与表头，按类型委派具体的导出实现。
func (s *ExportTaskService) writeCSV(ctx context.Context, kind string, params ExportParams, w io.Writer,
	onProgress func(rows, percent int64)) (int64, error) {
	// UTF-8 BOM：Excel 双击打开中文不乱码
	if _, err := w.Write([]byte("\uFEFF")); err != nil {
		return 0, err
	}

	cw := csv.NewWriter(w)
	cw.UseCRLF = true

	var rows int64
	var err error
	switch kind {
	case ExportKindCdr:
		rows, err = s.writeCdrCSV(ctx, params, cw, onProgress)
	case ExportKindTraffic:
		rows, err = s.writeTrafficCSV(ctx, params, cw, onProgress)
	default:
		return 0, ErrParam("ExportTaskService", "不支持的导出类型: "+kind)
	}
	if err != nil {
		return rows, err
	}

	cw.Flush()

	return rows, cw.Error()
}

// writeCdrCSV 分批遍历话单并逐行写出，按已写行数/总数更新进度。
func (s *ExportTaskService) writeCdrCSV(ctx context.Context, params ExportParams, cw *csv.Writer,
	onProgress func(rows, percent int64)) (int64, error) {
	query, err := params.CdrQuery()
	if err != nil {
		return 0, err
	}
	total, err := s.cdr.Count(ctx, *query)
	if err != nil {
		return 0, err
	}
	if total > MaxCdrExportRows {
		total = MaxCdrExportRows
	}

	if err := cw.Write(CdrExportHeader()); err != nil {
		return 0, err
	}

	var written int64
	eachErr := s.cdr.Each(ctx, *query, exportCdrBatchSize, func(rows []model.Cdr) error {
		for _, row := range rows {
			if written >= MaxCdrExportRows {
				return errExportLimitReached
			}
			if err := cw.Write(CdrExportRow(row)); err != nil {
				return err
			}
			written++
		}
		cw.Flush()
		if err := cw.Error(); err != nil {
			return err
		}
		if onProgress != nil {
			onProgress(written, exportPercent(written, total))
		}

		return nil
	})
	if eachErr != nil && !errors.Is(eachErr, errExportLimitReached) {
		return written, eachErr
	}

	return written, nil
}

// writeTrafficCSV 话务统计是聚合报告（行数有限），一次性生成后写出。
func (s *ExportTaskService) writeTrafficCSV(ctx context.Context, params ExportParams, cw *csv.Writer,
	onProgress func(rows, percent int64)) (int64, error) {
	query, err := params.TrafficQuery()
	if err != nil {
		return 0, err
	}
	report, err := s.traffic.Report(ctx, query)
	if err != nil {
		return 0, err
	}

	written := WriteTrafficReportCSV(cw, report)
	cw.Flush()
	if err := cw.Error(); err != nil {
		return written, err
	}
	if onProgress != nil {
		onProgress(written, 99)
	}

	return written, nil
}

// exportPercent 进度百分比：100 只在任务完成时由 MarkSucceeded 写入。
func exportPercent(done, total int64) int64 {
	if total <= 0 || done <= 0 {
		return 0
	}
	percent := done * 100 / total
	if percent > 99 {
		percent = 99
	}

	return percent
}

// newExportTaskNo 生成任务号：秒级时间戳 + 8 位随机十六进制，足够避免同日碰撞。
func newExportTaskNo() string {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}

	return time.Now().Format("20060102150405") + hex.EncodeToString(buf[:])
}

// truncateErrMsg 截断错误信息到 err_msg 列宽（512），避免写库失败。
func truncateErrMsg(msg string) string {
	const maxLen = 500
	if len(msg) <= maxLen {
		return msg
	}

	return msg[:maxLen]
}

// parseExportTime 解析可选时间字符串，空串返回 nil。
func parseExportTime(s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	for _, layout := range exportTimeLayouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return &t, nil
		}
	}

	return nil, fmt.Errorf("无法解析时间: %s（支持 RFC3339、2006-01-02 15:04:05、2006-01-02）", s)
}
