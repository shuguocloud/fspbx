package repo

import (
	"context"
	"database/sql"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// ExtensionQuery 分机列表查询条件，字段为零值时不参与过滤。
type ExtensionQuery struct {
	Account string
	Status  *int64
	Offset  int64
	Limit   int64
}

// ExtensionRepo 基于 FS 库 tb_sip_account 的分机数据访问。
type ExtensionRepo struct {
	conn sqlx.SqlConn
}

func NewExtensionRepo(conn sqlx.SqlConn) *ExtensionRepo {
	return &ExtensionRepo{conn: conn}
}

// sipAccountColumns 与 model.SipAccount 字段一一对应（sqlx 逐列扫描，列数必须一致）。
// 注意：这里**不含 domain**，因为存量库未必执行过 38_multi_domain.sql；
// 按域查询走 FindForDomain 自己的列清单，避免升级顺序问题导致目录查询整体失败。
const sipAccountColumns = "id, account, password, status, toll_allow, limit_max, callgroup"

// sipAccountColumnsWithDomain 含 domain 的列清单，供按域查询使用（需 38_multi_domain.sql）。
const sipAccountColumnsWithDomain = "id, account, domain, password, status, toll_allow, limit_max, callgroup"

// FindByAccount 按账号查询，不存在返回 sqlx.ErrNotFound。
func (r *ExtensionRepo) FindByAccount(ctx context.Context, account string) (*model.SipAccount, error) {
	var row model.SipAccount
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+sipAccountColumns+" FROM tb_sip_account WHERE account = ? LIMIT 1", account)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// FindForDomain 按 (账号, 域) 查询目录行（M3.2 多域）。
// 取值优先级：精确域 &gt; domain=” 通配。存量账号 domain 为空，因此升级后行为不变；
// 只有显式给账号配了域，才要求注册请求来自同一域。
func (r *ExtensionRepo) FindForDomain(ctx context.Context, account, domain string) (*model.SipAccount, error) {
	var row model.SipAccount
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+sipAccountColumnsWithDomain+" FROM tb_sip_account"+
			" WHERE account = ? AND (domain = ? OR domain = '')"+
			" ORDER BY (domain = '') ASC LIMIT 1", account, domain)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// UpdateDomain 设置分机注册域（M3.2）。domain 为空表示通配。
// 需要先执行 38_multi_domain.sql；未执行时该 UPDATE 会报 1054 Unknown column。
func (r *ExtensionRepo) UpdateDomain(ctx context.Context, account, domain string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "UPDATE tb_sip_account SET domain = ? WHERE account = ?", domain, account)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// List 分页查询分机，返回当页数据与总数。
func (r *ExtensionRepo) List(ctx context.Context, q ExtensionQuery) ([]model.SipAccount, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.Account != "" {
		where = append(where, "account = ?")
		args = append(args, q.Account)
	}
	if q.Status != nil {
		where = append(where, "status = ?")
		args = append(args, *q.Status)
	}

	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM tb_sip_account"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.SipAccount
	// 必须与 model.SipAccount 的字段数一致（sqlx 逐列扫描，少一列会报 not matching destination to scan）；
	// 明文口令不外泄由结构体的 json:"-" 保证（审计 004）
	listSQL := "SELECT " + sipAccountColumns + " FROM tb_sip_account" + cond +
		" ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// Insert 新增分机，返回自增主键。
// 呼叫策略（toll_allow/limit_max/callgroup）随分机一并写入（C1）：
// 早期只写 account/password/status，策略只能靠直接改库，控制面无法下发。
func (r *ExtensionRepo) Insert(ctx context.Context, m *model.SipAccount) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO tb_sip_account (account, password, status, toll_allow, limit_max, callgroup) VALUES (?, ?, ?, ?, ?, ?)",
		m.Account, m.Password, m.Status, m.TollAllow, m.LimitMax, m.CallGroup)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// Update 按账号更新密码、状态与呼叫策略。
func (r *ExtensionRepo) Update(ctx context.Context, m *model.SipAccount) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE tb_sip_account SET password = ?, status = ?, toll_allow = ?, limit_max = ?, callgroup = ? WHERE account = ?",
		m.Password, m.Status, m.TollAllow, m.LimitMax, m.CallGroup, m.Account)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// ExtensionRefs 分机的被引用计数，用于删除前拦截悬空引用（审计 020）。
type ExtensionRefs struct {
	// Agents 绑定该分机的坐席数量（pbx_agent.extension）
	Agents int64
	// Devices 绑定该分机的终端设备数量（pbx_device.extension）
	Devices int64
}

// CountRefs 统计坐席与终端设备对分机的引用数量。
func (r *ExtensionRepo) CountRefs(ctx context.Context, account string) (ExtensionRefs, error) {
	var refs ExtensionRefs
	if err := r.conn.QueryRowCtx(ctx, &refs.Agents,
		"SELECT COUNT(*) FROM pbx_agent WHERE extension = ?", account); err != nil {
		return refs, err
	}
	if err := r.conn.QueryRowCtx(ctx, &refs.Devices,
		"SELECT COUNT(*) FROM pbx_device WHERE extension = ?", account); err != nil {
		return refs, err
	}

	return refs, nil
}

// Delete 按账号删除。
func (r *ExtensionRepo) Delete(ctx context.Context, account string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM tb_sip_account WHERE account = ?", account)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// IsNotFound 判断是否为记录不存在。
func IsNotFound(err error) bool {
	return err == sql.ErrNoRows || err == sqlx.ErrNotFound
}
