package recording

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// RecordingLogic 录音文件查询与下载逻辑。
type RecordingLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewRecordingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RecordingLogic {
	return &RecordingLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// List 分页查询录音文件。
func (l *RecordingLogic) List(req types.ListRecordingsReq) (*types.ListRecordingsResp, error) {
	start, err := common.ParseOptionalTime(req.StartTime)
	if err != nil {
		return nil, service.ErrParam("RecordingLogic.List", err.Error())
	}
	end, err := common.ParseOptionalTime(req.EndTime)
	if err != nil {
		return nil, service.ErrParam("RecordingLogic.List", err.Error())
	}
	if start != nil && end != nil && end.Before(*start) {
		return nil, service.ErrParam("RecordingLogic.List", "endTime 不能早于 startTime")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.RecordingService.List(l.ctx, service.RecordingQuery{
		Keyword:   strings.TrimSpace(req.Keyword),
		StartTime: start,
		EndTime:   end,
		Offset:    offset,
		Limit:     limit,
	})
	if err != nil {
		l.Errorf("list recordings err=%s", err.Error())
		return nil, err
	}

	return &types.ListRecordingsResp{
		List:     rows,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
		Dir:      l.svcCtx.RecordingService.Dir(),
	}, nil
}

// Download 输出录音文件；http.ServeContent 自带 Range 支持，便于前端拖动进度条。
// 路径校验失败发生在写响应头之前，仍可按 JSON 错误返回。
func (l *RecordingLogic) Download(w http.ResponseWriter, r *http.Request, req types.DownloadRecordingReq) error {
	abs, info, err := l.svcCtx.RecordingService.Resolve(req.Path)
	if err != nil {
		return err
	}

	f, err := os.Open(abs)
	if err != nil {
		return service.ErrNotFound("RecordingLogic.Download", "path="+req.Path)
	}
	defer f.Close()

	name := filepath.Base(abs)
	w.Header().Set("Content-Type", recordingContentType(name))
	w.Header().Set("Content-Disposition", recordingDisposition(name))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, name, info.ModTime(), f)

	return nil
}

// recordingContentType 按扩展名返回音频 MIME。
func recordingContentType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp3":
		return "audio/mpeg"
	case ".ogg":
		return "audio/ogg"
	default:
		return "audio/wav"
	}
}

// recordingDisposition 生成附件下载头：ASCII 兜底 + RFC 5987 编码，兼容中文文件名。
func recordingDisposition(name string) string {
	ascii := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)

	return `attachment; filename="` + ascii + `"; filename*=UTF-8''` + url.PathEscape(name)
}
