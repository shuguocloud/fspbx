// Package cdrcsv 把 FreeSWITCH mod_cdr_csv 产出的话单文件增量导入 MySQL cdr 表。
//
// 背景（BUG-BE-079）：目标 FreeSWITCH 安装没有 mod_cdr_mysql，cdr 表没有任何写入者，
// 导致话单列表/日报/ACD 报表恒为空。本包直接解析 mod_cdr_csv 的 CSV 文件补上这条链路，
// 不修改 FreeSWITCH 配置、不需要重启 FS。
//
// 约定：
//   - CSV 采用 mod_cdr_csv 的默认模板（example），字段顺序为
//     caller_id_name, caller_id_number, destination_number, context,
//     start_stamp, answer_stamp, end_stamp, duration, billsec, hangup_cause, uuid, ...
//   - Master.csv 与 per-account 文件（如 5001.csv）内容重复，按 uuid 去重后只入库一次；
//   - 写入使用 INSERT IGNORE，主键 (uuid, end_stamp) 天然幂等，重复导入不影响数据；
//   - end_stamp 为 NOT NULL 且是主键的一部分，缺失该字段的行直接跳过并计数。
package cdrcsv

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

const (
	// cdrTimeLayout FreeSWITCH CSV 中的时间格式（本地时区）。
	cdrTimeLayout = "2006-01-02 15:04:05"
	// insertBatchSize 单条 INSERT 语句携带的行数。
	insertBatchSize = 200
	// stateFileName 记录每个文件已读取字节数的状态文件。
	stateFileName = ".cdr-import-state.json"
)

// Row 一条话单（只保留 cdr 表需要的列）。
type Row struct {
	UUID              string
	CallerIDName      string
	CallerIDNumber    string
	DestinationNumber string
	Context           string
	StartStamp        time.Time
	AnswerStamp       *time.Time
	EndStamp          time.Time
	Duration          int64
	Billsec           int64
	HangupCause       string
}

// Result 一次导入的统计结果。
type Result struct {
	Files      int   `json:"files"`
	Scanned    int   `json:"scanned"`
	Inserted   int   `json:"inserted"`
	Duplicated int   `json:"duplicated"`
	Skipped    int   `json:"skipped"`
	LastError  string `json:"lastError,omitempty"`
}

// ParseRecord 解析单条 CSV 记录（已由 encoding/csv 拆好列）。
// 字段不足或关键字段非法时返回 ok=false。
func ParseRecord(rec []string) (Row, bool) {
	if len(rec) < 11 {
		return Row{}, false
	}
	row := Row{
		CallerIDName:      strings.TrimSpace(rec[0]),
		CallerIDNumber:    strings.TrimSpace(rec[1]),
		DestinationNumber: strings.TrimSpace(rec[2]),
		Context:           strings.TrimSpace(rec[3]),
		HangupCause:       strings.TrimSpace(rec[9]),
		UUID:              strings.TrimSpace(rec[10]),
	}
	if row.UUID == "" {
		return Row{}, false
	}

	start, err := parseTime(rec[4])
	if err != nil {
		return Row{}, false
	}
	row.StartStamp = start

	// answer_stamp 为空表示未接通
	if v := strings.TrimSpace(rec[5]); v != "" {
		if ans, err := parseTime(v); err == nil {
			row.AnswerStamp = &ans
		}
	}

	end, err := parseTime(rec[6])
	if err != nil {
		return Row{}, false
	}
	row.EndStamp = end

	row.Duration = parseInt(rec[7])
	row.Billsec = parseInt(rec[8])

	return row, true
}

func parseTime(v string) (time.Time, error) {
	return time.ParseInLocation(cdrTimeLayout, strings.TrimSpace(v), time.Local)
}

func parseInt(v string) int64 {
	if v == "" {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// Importer 增量导入器。
type Importer struct {
	conn sqlx.SqlConn
	dir  string
}

// New 创建导入器。conn 为 freeswitch 库连接，dir 为 cdr-csv 目录。
func New(conn sqlx.SqlConn, dir string) *Importer {
	return &Importer{conn: conn, dir: dir}
}

// Import 扫描目录下所有 CSV 文件并增量入库。
func (i *Importer) Import(ctx context.Context) (*Result, error) {
	state, err := loadState(i.statePath())
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(i.dir)
	if err != nil {
		return nil, err
	}

	result := &Result{}
	seen := make(map[string]struct{})
	var pending []Row

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".csv") {
			continue
		}
		result.Files++

		rows, nextOffset, err := readFrom(i.dir, e.Name(), state[stateKey(e.Name())], result)
		if err != nil {
			result.LastError = e.Name() + ": " + err.Error()
			continue
		}

		for _, r := range rows {
			if _, dup := seen[r.UUID]; dup {
				continue
			}
			seen[r.UUID] = struct{}{}
			pending = append(pending, r)
		}

		for len(pending) >= insertBatchSize {
			n, err := i.insert(ctx, pending[:insertBatchSize])
			if err != nil {
				return result, err
			}
			result.Inserted += n
			pending = pending[insertBatchSize:]
		}

		state[stateKey(e.Name())] = nextOffset
	}

	if len(pending) > 0 {
		n, err := i.insert(ctx, pending)
		if err != nil {
			return result, err
		}
		result.Inserted += n
	}

	if err := saveState(i.statePath(), state); err != nil {
		return result, err
	}

	return result, nil
}

func stateKey(name string) string {
	return strings.ToLower(name)
}

func (i *Importer) statePath() string {
	return filepath.Join(i.dir, stateFileName)
}

// readFrom 从指定偏移开始读取一个 CSV 文件，返回解析出的行与新偏移。
// 只推进到最后一个「换行结尾」的完整记录，避免把写了一半的行算进来。
func readFrom(dir, name string, offset int64, result *Result) ([]Row, int64, error) {
	path := filepath.Join(dir, name)
	info, err := os.Stat(path)
	if err != nil {
		return nil, offset, err
	}
	// 文件被轮转（变小）或首次读取时从头开始
	if info.Size() < offset {
		offset = 0
	}
	if info.Size() == offset {
		return nil, offset, nil
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, offset, err
	}
	defer f.Close()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, offset, err
	}

	var rows []Row
	var consumed int64
	reader := bufio.NewReader(f)

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			// 文件末尾没有换行的残行：不消费，留待下次写入完整后处理
			break
		}
		consumed += int64(len(line))

		result.Scanned++
		row, ok := parseLine(line)
		if !ok {
			result.Skipped++
			continue
		}
		rows = append(rows, row)
	}

	return rows, offset + consumed, nil
}

// parseLine 解析单行 CSV 文本。
func parseLine(line string) (Row, bool) {
	line = strings.TrimRight(line, "\r\n")
	if strings.TrimSpace(line) == "" {
		return Row{}, false
	}
	rec, err := csv.NewReader(strings.NewReader(line)).Read()
	if err != nil {
		return Row{}, false
	}
	return ParseRecord(rec)
}

// insert 批量插入，返回实际写入行数（重复行不计）。
func (i *Importer) insert(ctx context.Context, rows []Row) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}

	const cols = "(uuid, caller_id_name, caller_id_number, destination_number, context, " +
		"start_stamp, answer_stamp, end_stamp, duration, billsec, hangup_cause)"

	placeholders := make([]string, 0, len(rows))
	args := make([]interface{}, 0, len(rows)*11)
	for _, r := range rows {
		placeholders = append(placeholders, "(?,?,?,?,?,?,?,?,?,?,?)")
		// AnswerStamp 为 *time.Time，直接放进 interface{} 会变成「非 nil 接口包着 nil 指针」，
		// sqlx 取值时会解引用空指针崩溃，这里显式转换成 nil / time.Time。
		var answer interface{}
		if r.AnswerStamp != nil {
			answer = *r.AnswerStamp
		}
		args = append(args,
			r.UUID, r.CallerIDName, r.CallerIDNumber, r.DestinationNumber, r.Context,
			r.StartStamp, answer, r.EndStamp, r.Duration, r.Billsec, r.HangupCause,
		)
	}

	query := "INSERT IGNORE INTO fs_cdr " + cols + " VALUES " + strings.Join(placeholders, ",")
	res, err := i.conn.ExecCtx(ctx, query, args...)
	if err != nil {
		return 0, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return 0, nil
	}
	return int(affected), nil
}

func loadState(path string) (map[string]int64, error) {
	state := make(map[string]int64)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return state, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return state, nil
	}
	if err := json.Unmarshal(data, &state); err != nil {
		// 状态文件损坏时按全量重读处理（INSERT IGNORE 保证幂等）
		return make(map[string]int64), nil
	}
	return state, nil
}

func saveState(path string, state map[string]int64) error {
	keys := make([]string, 0, len(state))
	for k := range state {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	ordered := make(map[string]int64, len(state))
	for _, k := range keys {
		ordered[k] = state[k]
	}

	data, err := json.Marshal(ordered)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
