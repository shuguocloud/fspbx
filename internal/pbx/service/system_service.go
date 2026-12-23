package service

import (
	"context"
	"unicode/utf8"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// SystemParamService 系统参数管理。
type SystemParamService struct {
	repo *repo.SystemParamRepo
	esl  *esl.Client
}

func NewSystemParamService(r *repo.SystemParamRepo, eslClient *esl.Client) *SystemParamService {
	return &SystemParamService{repo: r, esl: eslClient}
}

func (s *SystemParamService) Upsert(ctx context.Context, p *model.PbxSystemParam) error {
	p.ParamKey = Trimmed(p.ParamKey)
	if p.ParamKey == "" {
		return ErrParam("SystemParamService", "param_key 不能为空")
	}
	if utf8.RuneCountInString(p.ParamKey) > 64 {
		return ErrParam("SystemParamService", "param_key 长度不能超过 64")
	}
	if utf8.RuneCountInString(p.ParamValue) > 1024 {
		return ErrParam("SystemParamService", "param_value 长度不能超过 1024")
	}
	if err := s.repo.Upsert(ctx, p); err != nil {
		return err
	}
	ReloadXmlIfDirty(ctx, s.esl, "systemParam.Upsert", "key="+p.ParamKey)
	return nil
}

func (s *SystemParamService) List(ctx context.Context) ([]model.PbxSystemParam, error) {
	return s.repo.ListAll(ctx)
}

func (s *SystemParamService) Delete(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrParam("SystemParamService.Delete", "id 不能为空")
	}
	affected, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("SystemParamService.Delete", "id 不存在")
	}
	return nil
}

// RecordingMetaService 录音元数据管理。
type RecordingMetaService struct {
	repo *repo.RecordingMetaRepo
}

func NewRecordingMetaService(r *repo.RecordingMetaRepo) *RecordingMetaService {
	return &RecordingMetaService{repo: r}
}

func (s *RecordingMetaService) ListByAccount(ctx context.Context, account string, limit, offset int64) ([]model.PbxRecordingMeta, int64, error) {
	account = Trimmed(account)
	if account == "" {
		return nil, 0, ErrParam("RecordingMetaService.List", "account 不能为空")
	}
	return s.repo.ListByAccount(ctx, account, limit, offset)
}
