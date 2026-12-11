package service

import (
	"context"

	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

const (
	// DialplanSection dialplan 配置固定落在 fs_xml_config.cfg_section。
	DialplanSection = "dialplan"
	// DialplanTag dialplan 配置固定以 context 为根节点。
	DialplanTag = "context"
)

// DialplanService 拨号计划管理，薄封装 fs_xml_config：
// section=dialplan、tag=context、key=context 名称。
type DialplanService struct {
	configs *XmlConfigService
}

func NewDialplanService(configs *XmlConfigService) *DialplanService {
	return &DialplanService{configs: configs}
}

// List 分页查询 dialplan context。
func (s *DialplanService) List(ctx context.Context, name string, enabled *int64,
	offset, limit int64) ([]model.FsXmlConfig, int64, error) {

	return s.configs.List(ctx, repo.XmlConfigQuery{
		CfgSection: DialplanSection,
		CfgTag:     DialplanTag,
		CfgKey:     Trimmed(name),
		Enabled:    enabled,
		Offset:     offset,
		Limit:      limit,
	})
}

// Create 新增 dialplan context，xml_data 根节点必须为 <context>。
func (s *DialplanService) Create(ctx context.Context, name, xmlData string, enabled int64) (*model.FsXmlConfig, error) {
	return s.configs.Create(ctx, &model.FsXmlConfig{
		CfgSection: DialplanSection,
		CfgTag:     DialplanTag,
		CfgKey:     name,
		XmlData:    xmlData,
		Enabled:    enabled,
	})
}

// Get 按主键查询 dialplan context。
func (s *DialplanService) Get(ctx context.Context, id uint64) (*model.FsXmlConfig, error) {
	return s.load(ctx, id, "DialplanService.Get")
}

// Update 按主键更新 dialplan context。
func (s *DialplanService) Update(ctx context.Context, id uint64, name, xmlData string,
	enabled int64) (*model.FsXmlConfig, error) {

	if _, err := s.load(ctx, id, "DialplanService.Update"); err != nil {
		return nil, err
	}

	return s.configs.Update(ctx, &model.FsXmlConfig{
		Id:         id,
		CfgSection: DialplanSection,
		CfgTag:     DialplanTag,
		CfgKey:     name,
		XmlData:    xmlData,
		Enabled:    enabled,
	})
}

// Delete 按主键删除 dialplan context。
func (s *DialplanService) Delete(ctx context.Context, id uint64) error {
	if _, err := s.load(ctx, id, "DialplanService.Delete"); err != nil {
		return err
	}

	return s.configs.Delete(ctx, id)
}

// Preview 返回启用中的 context XML，供前端或运维核对下发给 FreeSWITCH 的内容。
func (s *DialplanService) Preview(ctx context.Context, name string) (*model.FsXmlConfig, error) {
	name = Trimmed(name)
	if name == "" {
		return nil, ErrParam("DialplanService.Preview", "context 不能为空")
	}

	cfg, ok, err := s.configs.Resolve(ctx, DialplanSection, DialplanTag, name)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound("DialplanService.Preview", "context="+name)
	}

	return cfg, nil
}

// load 读取记录并确认属于 dialplan/context，避免误改其它 section 的配置。
func (s *DialplanService) load(ctx context.Context, id uint64, where string) (*model.FsXmlConfig, error) {
	current, err := s.configs.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if current.CfgSection != DialplanSection || current.CfgTag != DialplanTag {
		return nil, ErrParam(where, "id 不是 dialplan 配置（section/tag 不匹配）")
	}

	return current, nil
}
