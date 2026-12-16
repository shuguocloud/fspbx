package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// IvrMenuQuery IVR 菜单列表查询条件，零值不参与过滤。
type IvrMenuQuery struct {
	// Keyword 菜单号或名称模糊匹配
	Keyword string
	Enabled *int64
	Offset  int64
	Limit   int64
}

// IvrSubmenuEdge 子菜单引用关系（menu_no → target），用于循环检测。
type IvrSubmenuEdge struct {
	MenuNo string `db:"menu_no"`
	Target string `db:"target"`
}

// IvrRepo IVR 语音菜单数据访问（pbx_ivr_menu / pbx_ivr_menu_item）。
type IvrRepo struct {
	conn sqlx.SqlConn
}

func NewIvrRepo(conn sqlx.SqlConn) *IvrRepo {
	return &IvrRepo{conn: conn}
}

const ivrMenuColumns = "id, menu_no, name, welcome_prompt, invalid_prompt, timeout_ms, max_retries, enabled, remark, updated_at"

const ivrItemColumns = "id, menu_no, digit, action_type, target, sort, updated_at"

// List 分页查询菜单。
func (r *IvrRepo) List(ctx context.Context, q IvrMenuQuery) ([]model.PbxIvrMenu, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		where = append(where, "(menu_no LIKE ? OR name LIKE ?)")
		like := "%" + kw + "%"
		args = append(args, like, like)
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_ivr_menu"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxIvrMenu
	listSQL := "SELECT " + ivrMenuColumns + " FROM pbx_ivr_menu" + cond +
		" ORDER BY menu_no ASC, id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// FindByMenuNo 按菜单号查询，不存在返回 sqlx.ErrNotFound。
func (r *IvrRepo) FindByMenuNo(ctx context.Context, menuNo string) (*model.PbxIvrMenu, error) {
	var row model.PbxIvrMenu
	if err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+ivrMenuColumns+" FROM pbx_ivr_menu WHERE menu_no = ? LIMIT 1", menuNo); err != nil {
		return nil, err
	}

	return &row, nil
}

// ListItems 查询菜单下全部按键动作，按 sort、按键排序。
func (r *IvrRepo) ListItems(ctx context.Context, menuNo string) ([]model.PbxIvrMenuItem, error) {
	var rows []model.PbxIvrMenuItem
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+ivrItemColumns+" FROM pbx_ivr_menu_item WHERE menu_no = ?"+
			" ORDER BY sort ASC, digit ASC, id ASC", menuNo); err != nil {
		return nil, err
	}

	return rows, nil
}

// CountItemsByMenuNos 批量统计菜单的按键数量，避免列表接口 N+1 查询。
func (r *IvrRepo) CountItemsByMenuNos(ctx context.Context, menuNos []string) (map[string]int64, error) {
	out := make(map[string]int64, len(menuNos))
	if len(menuNos) == 0 {
		return out, nil
	}

	placeholders := make([]string, 0, len(menuNos))
	args := make([]interface{}, 0, len(menuNos))
	for _, no := range menuNos {
		placeholders = append(placeholders, "?")
		args = append(args, no)
	}

	var rows []struct {
		MenuNo string `db:"menu_no"`
		Total  int64  `db:"total"`
	}
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT menu_no, COUNT(*) AS total FROM pbx_ivr_menu_item WHERE menu_no IN ("+
			strings.Join(placeholders, ", ")+") GROUP BY menu_no", args...); err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.MenuNo] = row.Total
	}

	return out, nil
}

// ListMenuNos 返回全部菜单号，用于子菜单目标存在性校验。
func (r *IvrRepo) ListMenuNos(ctx context.Context) ([]string, error) {
	var rows []struct {
		MenuNo string `db:"menu_no"`
	}
	if err := r.conn.QueryRowsCtx(ctx, &rows, "SELECT menu_no FROM pbx_ivr_menu"); err != nil {
		return nil, err
	}

	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.MenuNo)
	}

	return out, nil
}

// ListSubmenuEdges 返回全部「子菜单」引用关系，用于循环检测。
func (r *IvrRepo) ListSubmenuEdges(ctx context.Context) ([]IvrSubmenuEdge, error) {
	return r.listSubmenuEdges(ctx, r.conn)
}

// ListSubmenuEdgesTx 在给定事务内读取子菜单引用关系（循环检测与写入同事务，审计 072）。
func (r *IvrRepo) ListSubmenuEdgesTx(ctx context.Context, session sqlx.Session) ([]IvrSubmenuEdge, error) {
	return r.listSubmenuEdges(ctx, session)
}

// submenuEdgeConn 查询连接（sqlx.SqlConn 与 sqlx.Session 的公共方法集由调用方各自传入）。
type submenuEdgeConn interface {
	QueryRowsCtx(ctx context.Context, v interface{}, q string, args ...interface{}) error
}

func (r *IvrRepo) listSubmenuEdges(ctx context.Context, conn submenuEdgeConn) ([]IvrSubmenuEdge, error) {
	var rows []IvrSubmenuEdge
	if err := conn.QueryRowsCtx(ctx, &rows,
		"SELECT menu_no, target FROM pbx_ivr_menu_item WHERE action_type = 'submenu'"); err != nil {
		return nil, err
	}

	return rows, nil
}

// IvrTxCheck 事务内校验回调，在写入前执行（同一事务内读取快照 + 写入，审计 072）。
type IvrTxCheck func(ctx context.Context, session sqlx.Session) error

// Insert 新增菜单与按键动作（同一事务）；check 非空时在写入前于事务内执行。
func (r *IvrRepo) Insert(ctx context.Context, m *model.PbxIvrMenu, items []model.PbxIvrMenuItem,
	check IvrTxCheck) (int64, error) {

	var id int64
	err := r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if check != nil {
			// 对全部菜单行加写锁，串行化并发菜单写入，缩小「互相改指」同时通过循环检测的窗口（审计 072）
			if err := lockIvrMenus(ctx, session); err != nil {
				return err
			}
			if err := check(ctx, session); err != nil {
				return err
			}
		}

		res, err := session.ExecCtx(ctx,
			"INSERT INTO pbx_ivr_menu (menu_no, name, welcome_prompt, invalid_prompt, timeout_ms, max_retries, enabled, remark)"+
				" VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			m.MenuNo, m.Name, m.WelcomePrompt, m.InvalidPrompt, m.TimeoutMs, m.MaxRetries, m.Enabled, m.Remark)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		if err != nil {
			return err
		}

		return insertIvrItems(ctx, session, m.MenuNo, items)
	})

	return id, err
}

// Update 更新菜单并整体替换按键动作（同一事务）；check 非空时在写入前于事务内执行。
func (r *IvrRepo) Update(ctx context.Context, m *model.PbxIvrMenu, items []model.PbxIvrMenuItem,
	check IvrTxCheck) (int64, error) {

	var affected int64
	err := r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if check != nil {
			if err := lockIvrMenus(ctx, session); err != nil {
				return err
			}
			if err := check(ctx, session); err != nil {
				return err
			}
		}

		res, err := session.ExecCtx(ctx,
			"UPDATE pbx_ivr_menu SET name = ?, welcome_prompt = ?, invalid_prompt = ?, timeout_ms = ?,"+
				" max_retries = ?, enabled = ?, remark = ?, updated_at = NOW() WHERE menu_no = ?",
			m.Name, m.WelcomePrompt, m.InvalidPrompt, m.TimeoutMs, m.MaxRetries, m.Enabled, m.Remark, m.MenuNo)
		if err != nil {
			return err
		}
		affected, err = res.RowsAffected()
		if err != nil {
			return err
		}

		if _, err := session.ExecCtx(ctx, "DELETE FROM pbx_ivr_menu_item WHERE menu_no = ?", m.MenuNo); err != nil {
			return err
		}

		return insertIvrItems(ctx, session, m.MenuNo, items)
	})

	return affected, err
}

// IvrRefs IVR 菜单的被引用计数，用于删除前拦截悬空引用（审计 020）。
type IvrRefs struct {
	// Submenus 其它菜单中指向本菜单的「子菜单」按键数量（pbx_ivr_menu_item.action_type=submenu）
	Submenus int64
	// Overflows 以本菜单为目标的队列溢出规则数量（pbx_queue_overflow_rule.target_type=ivr）
	Overflows int64
}

// CountRefs 统计子菜单跳转与队列溢出规则对菜单的引用数量。
func (r *IvrRepo) CountRefs(ctx context.Context, menuNo string) (IvrRefs, error) {
	var refs IvrRefs
	if err := r.conn.QueryRowCtx(ctx, &refs.Submenus,
		"SELECT COUNT(*) FROM pbx_ivr_menu_item WHERE action_type = 'submenu' AND target = ?", menuNo); err != nil {
		return refs, err
	}
	if err := r.conn.QueryRowCtx(ctx, &refs.Overflows,
		"SELECT COUNT(*) FROM pbx_queue_overflow_rule WHERE target_type = 'ivr' AND target_no = ?", menuNo); err != nil {
		return refs, err
	}

	return refs, nil
}

// Delete 删除菜单与按键动作（同一事务）。
func (r *IvrRepo) Delete(ctx context.Context, menuNo string) (int64, error) {
	var affected int64
	err := r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if _, err := session.ExecCtx(ctx, "DELETE FROM pbx_ivr_menu_item WHERE menu_no = ?", menuNo); err != nil {
			return err
		}

		res, err := session.ExecCtx(ctx, "DELETE FROM pbx_ivr_menu WHERE menu_no = ?", menuNo)
		if err != nil {
			return err
		}
		affected, err = res.RowsAffected()

		return err
	})

	return affected, err
}

// SetEnabled 切换菜单启停。
func (r *IvrRepo) SetEnabled(ctx context.Context, menuNo string, enabled int64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_ivr_menu SET enabled = ?, updated_at = NOW() WHERE menu_no = ?", enabled, menuNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// lockIvrMenus 在事务内对全部菜单行加写锁，串行化并发菜单写入（审计 072）。
// 加锁顺序固定为主键顺序，避免两个事务互等造成死锁。
func lockIvrMenus(ctx context.Context, session sqlx.Session) error {
	var rows []struct {
		MenuNo string `db:"menu_no"`
	}

	return session.QueryRowsCtx(ctx, &rows, "SELECT menu_no FROM pbx_ivr_menu ORDER BY id FOR UPDATE")
}

// insertIvrItems 批量写入按键动作；空切片直接返回。
func insertIvrItems(ctx context.Context, session sqlx.Session, menuNo string, items []model.PbxIvrMenuItem) error {
	for i := range items {
		item := items[i]
		if _, err := session.ExecCtx(ctx,
			"INSERT INTO pbx_ivr_menu_item (menu_no, digit, action_type, target, sort) VALUES (?, ?, ?, ?, ?)",
			menuNo, item.Digit, item.ActionType, item.Target, item.Sort); err != nil {
			return err
		}
	}

	return nil
}
