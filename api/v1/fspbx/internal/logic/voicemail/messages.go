package voicemail

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/service"
)

// ListMessages 列出一个信箱下的留言（FSPBX-NEW-15）。
// 只读扫描 FreeSWITCH 留言目录，不读 FS 核心库的 voicemail_msgs 表。
func (l *VoicemailLogic) ListMessages(req types.ListVoicemailMessagesReq) (*types.ListVoicemailMessagesResp, error) {
	mailbox, err := l.mailboxDirName(req.Id)
	if err != nil {
		return nil, err
	}

	msgs, dirs, metaApplied, err := l.svcCtx.VoicemailMessageService.List(l.ctx, mailbox, req.Domain)
	if err != nil {
		l.Errorf("list voicemail messages err=%s mailbox=%s", err.Error(), mailbox)
		return nil, err
	}

	list := make([]types.VoicemailMessageVo, 0, len(msgs))
	for i := range msgs {
		list = append(list, types.VoicemailMessageVo{
			Name:         msgs[i].Name,
			Path:         msgs[i].Path,
			Size:         msgs[i].Size,
			ModTime:      msgs[i].ModTime,
			Ext:          msgs[i].Ext,
			Uuid:         msgs[i].Uuid,
			CidName:      msgs[i].CidName,
			CidNumber:    msgs[i].CidNumber,
			Folder:       msgs[i].Folder,
			DurationSec:  msgs[i].DurationSec,
			CreatedEpoch: msgs[i].CreatedEpoch,
			Read:         msgs[i].Read,
		})
	}

	return &types.ListVoicemailMessagesResp{
		List:  list,
		Total: int64(len(list)),
		Root:  l.svcCtx.VoicemailMessageService.Dir(),
		Dirs:  dirs,
		Meta:  metaApplied,
	}, nil
}

// DownloadMessage 输出留言音频；http.ServeContent 自带 Range，支持进度条拖动。
// 路径校验失败发生在写响应头之前，仍可按 JSON 错误返回。
func (l *VoicemailLogic) DownloadMessage(w http.ResponseWriter, r *http.Request, req types.DownloadVoicemailMessageReq) error {
	mailbox, err := l.mailboxDirName(req.Id)
	if err != nil {
		return err
	}

	abs, info, err := l.svcCtx.VoicemailMessageService.Resolve(mailbox, req.Domain, req.Name)
	if err != nil {
		return err
	}

	f, err := os.Open(abs)
	if err != nil {
		return service.ErrNotFound("VoicemailLogic.DownloadMessage", "name="+req.Name)
	}
	defer f.Close()

	name := filepath.Base(abs)
	w.Header().Set("Content-Type", voicemailContentType(name))
	w.Header().Set("Content-Disposition", voicemailDisposition(name))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, name, info.ModTime(), f)

	return nil
}

// mailboxDirName 取用于定位留言目录的信箱名：优先 mailbox_id，缺省回落 account。
// FS 用 mailbox id 作目录名，两者通常一致，但允许在后台分别维护。
func (l *VoicemailLogic) mailboxDirName(id uint64) (string, error) {
	mb, err := l.svcCtx.VoicemailMailboxService.Get(l.ctx, id)
	if err != nil {
		return "", err
	}
	if mb == nil {
		return "", service.ErrNotFound("VoicemailLogic", "信箱不存在")
	}
	if name := strings.TrimSpace(mb.MailboxId); name != "" {
		return name, nil
	}

	return strings.TrimSpace(mb.Account), nil
}

// voicemailContentType 按扩展名返回音频 MIME。
func voicemailContentType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp3":
		return "audio/mpeg"
	case ".ogg":
		return "audio/ogg"
	default:
		return "audio/wav"
	}
}

// voicemailDisposition 生成附件下载头：ASCII 兜底 + RFC 5987 编码。
func voicemailDisposition(name string) string {
	ascii := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}

		return r
	}, name)

	return `attachment; filename="` + ascii + `"; filename*=UTF-8''` + url.PathEscape(name)
}
