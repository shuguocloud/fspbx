package service

import (
	"context"
	"encoding/xml"
	"io"
	"regexp"
	"strconv"
	"strings"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/xmlcurl"
)

var (
	// xmlSectionPattern XML section/tag 允许的字符，避免写入非法 XML 节点名。
	xmlSectionPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	// xmlKeyPattern xml_curl 查找键允许的字符（账号、域名、配置名等）。
	xmlKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_.@:-]{1,255}$`)
)

// XmlConfigService fs_xml_config 配置模板管理，对应 mod_xml_mysql。
// 任何写操作成功后都会触发 reloadxml，让 FreeSWITCH 侧立即生效（审计 005）。
type XmlConfigService struct {
	repo *repo.XmlConfigRepo
	esl  *esl.Client
}

// NewXmlConfigService 创建 XmlConfigService。eslClient 可传 nil（离线降级，不影响 CRUD 本身）。
func NewXmlConfigService(r *repo.XmlConfigRepo, eslClient *esl.Client) *XmlConfigService {
	return &XmlConfigService{repo: r, esl: eslClient}
}

// List 分页查询配置。
func (s *XmlConfigService) List(ctx context.Context, q repo.XmlConfigQuery) ([]model.FsXmlConfig, int64, error) {
	return s.repo.List(ctx, q)
}

// Get 按主键查询配置。
func (s *XmlConfigService) Get(ctx context.Context, id uint64) (*model.FsXmlConfig, error) {
	if id == 0 {
		return nil, ErrParam("XmlConfigService.Get", "id 不能为空")
	}

	cfg, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("XmlConfigService.Get", "id 不存在")
		}
		return nil, err
	}

	return cfg, nil
}

// Create 新增配置，并按唯一键 (section, tag, key) 做冲突检测。
func (s *XmlConfigService) Create(ctx context.Context, cfg *model.FsXmlConfig) (*model.FsXmlConfig, error) {
	if err := normalizeXmlConfig(cfg); err != nil {
		return nil, err
	}

	if _, err := s.repo.FindByKey(ctx, cfg.CfgSection, cfg.CfgTag, cfg.CfgKey); err == nil {
		return nil, ErrConflict("XmlConfigService.Create", "section/tag/key 已存在")
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.repo.Insert(ctx, cfg)
	if err != nil {
		return nil, err
	}

	ReloadXmlIfDirty(ctx, s.esl, "xmlconfig.Create", xmlConfigTarget(cfg.CfgSection, cfg.CfgTag, cfg.CfgKey))
	return s.repo.FindById(ctx, uint64(id))
}

// Update 按主键更新配置。key 变更时需重新做冲突检测。
func (s *XmlConfigService) Update(ctx context.Context, cfg *model.FsXmlConfig) (*model.FsXmlConfig, error) {
	if cfg.Id == 0 {
		return nil, ErrParam("XmlConfigService.Update", "id 不能为空")
	}
	if err := normalizeXmlConfig(cfg); err != nil {
		return nil, err
	}

	if existing, err := s.repo.FindByKey(ctx, cfg.CfgSection, cfg.CfgTag, cfg.CfgKey); err == nil {
		if existing.Id != cfg.Id {
			return nil, ErrConflict("XmlConfigService.Update", "section/tag/key 已存在")
		}
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	affected, err := s.repo.Update(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		// affected==0 既可能是 id 不存在，也可能是内容与原值一致（MySQL 不更新同值行）：
		// 回查主键区分，后者按幂等保存处理（审计 052）
		if _, ferr := s.repo.FindById(ctx, cfg.Id); ferr != nil {
			if repo.IsNotFound(ferr) {
				return nil, ErrNotFound("XmlConfigService.Update", "id 不存在")
			}
			return nil, ferr
		}
	}

	ReloadXmlIfDirty(ctx, s.esl, "xmlconfig.Update", xmlConfigTarget(cfg.CfgSection, cfg.CfgTag, cfg.CfgKey))
	return s.repo.FindById(ctx, cfg.Id)
}

// Delete 按主键删除配置。
func (s *XmlConfigService) Delete(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrParam("XmlConfigService.Delete", "id 不能为空")
	}

	affected, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("XmlConfigService.Delete", "id 不存在")
	}

	ReloadXmlIfDirty(ctx, s.esl, "xmlconfig.Delete", "id="+strconv.FormatUint(id, 10))
	return nil
}

// xmlConfigTarget 拼 reloadxml 日志/marker 的目标描述。
func xmlConfigTarget(section, tag, key string) string {
	return section + "/" + tag + "/" + key
}

// Resolve 按 (section, tag, key) 查询启用中的配置，供 xml_curl 探测与 dialplan 预览复用。
func (s *XmlConfigService) Resolve(ctx context.Context, section, tag, key string) (*model.FsXmlConfig, bool, error) {
	section, tag, key = Trimmed(section), Trimmed(tag), Trimmed(key)
	if section == "" || tag == "" || key == "" {
		return nil, false, ErrParam("XmlConfigService.Resolve", "section/tag/key 均不能为空")
	}

	cfg, err := s.repo.Find(ctx, section, tag, key)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}

	return cfg, true, nil
}

// normalizeXmlConfig 校验并归一化配置字段，xml_data 根节点必须等于 cfg_tag。
func normalizeXmlConfig(cfg *model.FsXmlConfig) error {
	cfg.CfgSection = Trimmed(cfg.CfgSection)
	if !xmlSectionPattern.MatchString(cfg.CfgSection) {
		return ErrParam("XmlConfigService", "section 仅允许字母、数字、下划线和中划线，长度 1~64")
	}

	cfg.CfgTag = Trimmed(cfg.CfgTag)
	if !xmlSectionPattern.MatchString(cfg.CfgTag) {
		return ErrParam("XmlConfigService", "tag 仅允许字母、数字、下划线和中划线，长度 1~64")
	}

	cfg.CfgKey = Trimmed(cfg.CfgKey)
	if !xmlKeyPattern.MatchString(cfg.CfgKey) {
		return ErrParam("XmlConfigService", "key 仅允许字母、数字、下划线、点、@、冒号和中划线，长度 1~255")
	}

	cfg.XmlData = strings.TrimSpace(cfg.XmlData)
	if err := validateXmlRoot(cfg.XmlData, cfg.CfgTag); err != nil {
		return err
	}
	// dialplan 会被 FreeSWITCH 直接执行，写入前先过 action data 白名单（方案 §7），
	// 避免 system/exec 类 application 或 ${system(...)} 注入进运行态。
	if cfg.CfgSection == "dialplan" {
		if err := xmlcurl.ValidateDialplanXml(cfg.XmlData); err != nil {
			return ErrParam("XmlConfigService", "dialplan 内容未通过安全校验: "+err.Error())
		}
	}

	if cfg.Enabled != 0 && cfg.Enabled != 1 {
		return ErrParam("XmlConfigService", "enabled 只能为 0 或 1")
	}

	return nil
}

// validateXmlRoot 校验 XML 合法性并要求根节点与 cfg_tag 一致。
func validateXmlRoot(xmlData, wantRoot string) error {
	if xmlData == "" {
		return ErrParam("XmlConfigService", "xml_data 不能为空")
	}

	decoder := xml.NewDecoder(strings.NewReader(xmlData))
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return ErrParam("XmlConfigService", "xml_data 不是合法 XML: "+err.Error())
		}

		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if start.Name.Local != wantRoot {
			return ErrParam("XmlConfigService",
				"xml_data 根节点必须为 <"+wantRoot+">，实际为 <"+start.Name.Local+">")
		}

		return nil
	}

	return ErrParam("XmlConfigService", "xml_data 缺少根节点")
}
