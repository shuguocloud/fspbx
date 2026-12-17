package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// XmlConfigQuery fs_xml_config 列表查询条件。
type XmlConfigQuery struct {
	CfgSection string
	CfgTag     string
	CfgKey     string
	Enabled    *int64
	Offset     int64
	Limit      int64
}

// XmlConfigRepo 基于 mod_xml_mysql 的 fs_xml_config 表。
type XmlConfigRepo struct {
	conn sqlx.SqlConn
}

func NewXmlConfigRepo(conn sqlx.SqlConn) *XmlConfigRepo {
	return &XmlConfigRepo{conn: conn}
}

// Find 按 (section, tag, key) 精确查询启用的配置。
// 多租户优先使用 user@domain 作为 key，查不到时调用方再退化到纯号码。
func (r *XmlConfigRepo) Find(ctx context.Context, section, tag, key string) (*model.FsXmlConfig, error) {
	var row model.FsXmlConfig
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT id, cfg_section, cfg_tag, cfg_key, xml_data, enabled, updated_at FROM fs_xml_config"+
			" WHERE cfg_section = ? AND cfg_tag = ? AND cfg_key = ? AND enabled = 1 LIMIT 1",
		section, tag, key)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// ListBySectionTag 取某个 section/tag 下全部启用模板（预热批量加载用）。
// 预热 2 万分机时逐账号查询会把 DB 打满，这里一次拉全量在内存里查。
func (r *XmlConfigRepo) ListBySectionTag(ctx context.Context, section, tag string) ([]model.FsXmlConfig, error) {
	var rows []model.FsXmlConfig
	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+xmlConfigColumns+" FROM fs_xml_config"+
			" WHERE cfg_section = ? AND cfg_tag = ? AND enabled = 1", section, tag)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

const xmlConfigColumns = "id, cfg_section, cfg_tag, cfg_key, xml_data, enabled, updated_at"

// Insert 新增配置，返回自增主键。
func (r *XmlConfigRepo) Insert(ctx context.Context, cfg *model.FsXmlConfig) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO fs_xml_config (cfg_section, cfg_tag, cfg_key, xml_data, enabled) VALUES (?, ?, ?, ?, ?)",
		cfg.CfgSection, cfg.CfgTag, cfg.CfgKey, cfg.XmlData, cfg.Enabled)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// FindById 按主键查询配置，不过滤 enabled。
func (r *XmlConfigRepo) FindById(ctx context.Context, id uint64) (*model.FsXmlConfig, error) {
	var row model.FsXmlConfig
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+xmlConfigColumns+" FROM fs_xml_config WHERE id = ? LIMIT 1", id)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// FindByKey 按唯一键查询配置，不过滤 enabled，用于唯一性冲突检测。
func (r *XmlConfigRepo) FindByKey(ctx context.Context, section, tag, key string) (*model.FsXmlConfig, error) {
	var row model.FsXmlConfig
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+xmlConfigColumns+" FROM fs_xml_config"+
			" WHERE cfg_section = ? AND cfg_tag = ? AND cfg_key = ? LIMIT 1",
		section, tag, key)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// Update 按主键更新配置。
func (r *XmlConfigRepo) Update(ctx context.Context, cfg *model.FsXmlConfig) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE fs_xml_config SET cfg_section = ?, cfg_tag = ?, cfg_key = ?, xml_data = ?, enabled = ?"+
			" WHERE id = ?",
		cfg.CfgSection, cfg.CfgTag, cfg.CfgKey, cfg.XmlData, cfg.Enabled, cfg.Id)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// Delete 按主键删除配置。
func (r *XmlConfigRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM fs_xml_config WHERE id = ?", id)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// List 分页查询配置。
func (r *XmlConfigRepo) List(ctx context.Context, q XmlConfigQuery) ([]model.FsXmlConfig, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.CfgSection != "" {
		where = append(where, "cfg_section = ?")
		args = append(args, q.CfgSection)
	}
	if q.CfgTag != "" {
		where = append(where, "cfg_tag = ?")
		args = append(args, q.CfgTag)
	}
	if q.CfgKey != "" {
		where = append(where, "cfg_key = ?")
		args = append(args, q.CfgKey)
	}
	if q.Enabled != nil {
		where = append(where, "enabled = ?")
		args = append(args, *q.Enabled)
	}

	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM fs_xml_config"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.FsXmlConfig
	listSQL := "SELECT id, cfg_section, cfg_tag, cfg_key, xml_data, enabled, updated_at FROM fs_xml_config" +
		cond + " ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}
