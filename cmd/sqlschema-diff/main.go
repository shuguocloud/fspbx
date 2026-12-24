// Command sqlschema-diff 比对「建库快照 SQL」与「迁移脚本目录」的表/列差异。
//
// 背景（台账 D-13）：freeswitch_src/docs/sql/freeswitch_deploy.sql 是内核 + 三模块的
// 结构导出快照，控制面 pbx_* 表与后续列变更都在 fspbx/docs/sql/ 的迁移脚本里。
// 快照会随时间过期，本工具把「哪些表/列只在迁移脚本里」变成一条可复跑的命令。
//
// 用法（在 fspbx 仓库根目录执行）：
//
//	go run ./cmd/sqlschema-diff \
//	  -deploy ../../projects/freeswitch/freeswitch_src/docs/sql/freeswitch_deploy.sql
//
// 参数：
//
//	-deploy  建库快照文件（必填）
//	-dir     迁移脚本目录，默认 docs/sql
//	-fail    A/C 段非空时以退出码 1 结束（供 CI 或发布前卡口使用）
//
// 解析口径：
//   - 识别 CREATE TABLE（含 IF NOT EXISTS，反引号可有可无；`CREATE TABLE ... LIKE` 无列定义，
//     不登记也不吞掉后续语句）；
//   - 列定义靠「标识符 + 类型关键字」识别，避免把 PRIMARY/UNIQUE/KEY/CONSTRAINT 当成列；
//   - 同时合并同一文件/跨文件的 ALTER TABLE ... ADD [COLUMN] 新增列。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// mysqlTypes MySQL 列类型关键字：用作列定义的第二段锚点。
const mysqlTypes = `TINYINT|SMALLINT|MEDIUMINT|BIGINT|INTEGER|INT|DECIMAL|NUMERIC|DOUBLE|FLOAT|REAL|BIT|` +
	`DATETIME|TIMESTAMP|DATE|TIME|YEAR|CHAR|VARCHAR|BINARY|VARBINARY|` +
	`TINYBLOB|MEDIUMBLOB|LONGBLOB|BLOB|TINYTEXT|MEDIUMTEXT|LONGTEXT|TEXT|` +
	`ENUM|SET|JSON|GEOMETRY|POINT|LINESTRING|POLYGON`

var (
	// CREATE TABLE [IF NOT EXISTS] `t` ( —— 必须带左括号，天然排除 CREATE TABLE ... LIKE
	createRe = regexp.MustCompile(`(?i)^\s*CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?` + "`?" + `([A-Za-z0-9_$]+)` + "`?" + `\s*\(`)
	// 列定义：`col` TYPE ... / col TYPE ...（类型关键字兜底，过滤 KEY 类约束行）
	columnRe = regexp.MustCompile(`(?i)^\s*` + "`?" + `([A-Za-z][A-Za-z0-9_$]*)` + "`?" + `\s+(` + mysqlTypes + `)\b`)
	// ALTER TABLE `t` ... ADD [COLUMN] `c` TYPE
	alterRe = regexp.MustCompile(`(?i)^\s*ALTER\s+TABLE\s+` + "`?" + `([A-Za-z0-9_$]+)` + "`?" + `\s+.*?\bADD\s+(?:COLUMN\s+)?` + "`?" + `([A-Za-z][A-Za-z0-9_$]*)` + "`?" + `\s+(` + mysqlTypes + `)\b`)
	// 建表语句结束：行首 ')' 且该行以 ';' 收尾（ENGINE=...; / ;）
	createEndRe = regexp.MustCompile(`^\s*\)\s*[^;]*;`)
)

// tableSchema 表名 → 列名（保持出现顺序，去重）
type tableSchema map[string][]string

func (s tableSchema) addColumn(table, column string) {
	cols := s[table]
	for _, c := range cols {
		if c == column {
			return
		}
	}
	s[table] = append(cols, column)
}

// parseSQL 解析一段 SQL 文本，把建表列与 ALTER ADD 列累加进 schema。
func parseSQL(schema tableSchema, content string) {
	current := ""
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimRight(raw, "\r")
		if current != "" {
			if createEndRe.MatchString(line) {
				current = ""
				continue
			}
			if m := columnRe.FindStringSubmatch(line); m != nil {
				schema.addColumn(current, m[1])
			}
			continue
		}
		if m := createRe.FindStringSubmatch(line); m != nil {
			current = m[1]
			if _, ok := schema[current]; !ok {
				schema[current] = nil
			}
			continue
		}
		if m := alterRe.FindStringSubmatch(line); m != nil {
			schema.addColumn(m[1], m[2])
		}
	}
}

// parseFile 解析单个文件；文件不可读时返回错误。
func parseFile(schema tableSchema, path string) error {
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	parseSQL(schema, string(body))

	return nil
}

// diffResult 比对结果，字段即四段输出。
type diffResult struct {
	DeployTables int
	ScriptTables int
	// A：只在迁移脚本里（快照缺表）
	OnlyInScripts []string
	// B：只在快照里（内核/历史表，正常）
	OnlyInDeploy []string
	// C：共有表但快照缺列
	MissingColumns map[string][]string
	// D：共有表但快照多列（迁移脚本未涉及）
	ExtraColumns map[string][]string
}

// diff 计算两份 schema 的差异；输出按表名排序，保证可复现。
func diff(deploy, scripts tableSchema) diffResult {
	res := diffResult{
		DeployTables:   len(deploy),
		ScriptTables:   len(scripts),
		MissingColumns: map[string][]string{},
		ExtraColumns:   map[string][]string{},
	}
	for t := range scripts {
		if _, ok := deploy[t]; !ok {
			res.OnlyInScripts = append(res.OnlyInScripts, t)
		}
	}
	for t := range deploy {
		if _, ok := scripts[t]; !ok {
			res.OnlyInDeploy = append(res.OnlyInDeploy, t)
		}
	}
	for t, scriptCols := range scripts {
		deployCols, ok := deploy[t]
		if !ok {
			continue
		}
		for _, c := range scriptCols {
			if !contains(deployCols, c) {
				res.MissingColumns[t] = append(res.MissingColumns[t], c)
			}
		}
		for _, c := range deployCols {
			if !contains(scriptCols, c) {
				res.ExtraColumns[t] = append(res.ExtraColumns[t], c)
			}
		}
	}
	sort.Strings(res.OnlyInScripts)
	sort.Strings(res.OnlyInDeploy)
	for t := range res.MissingColumns {
		sort.Strings(res.MissingColumns[t])
	}
	for t := range res.ExtraColumns {
		sort.Strings(res.ExtraColumns[t])
	}

	return res
}

func contains(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}

	return false
}

func main() {
	deployPath := flag.String("deploy", "", "建库快照 SQL 路径（必填），如 ../../projects/freeswitch/freeswitch_src/docs/sql/freeswitch_deploy.sql")
	dir := flag.String("dir", "docs/sql", "迁移脚本目录")
	failOnDiff := flag.Bool("fail", false, "A/C 段非空时以退出码 1 结束")
	flag.Parse()

	if *deployPath == "" {
		fmt.Fprintln(os.Stderr, "缺少 -deploy 参数")
		flag.Usage()
		os.Exit(2)
	}

	deploySchema := tableSchema{}
	if err := parseFile(deploySchema, *deployPath); err != nil {
		fmt.Fprintf(os.Stderr, "读取快照失败: %v\n", err)
		os.Exit(1)
	}

	files, err := filepath.Glob(filepath.Join(*dir, "*.sql"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "扫描 %s 失败: %v\n", *dir, err)
		os.Exit(1)
	}
	if len(files) == 0 {
		fmt.Fprintf(os.Stderr, "%s 下没有 .sql 文件\n", *dir)
		os.Exit(1)
	}
	sort.Strings(files)

	scriptSchema := tableSchema{}
	for _, f := range files {
		if err := parseFile(scriptSchema, f); err != nil {
			fmt.Fprintf(os.Stderr, "读取 %s 失败: %v\n", f, err)
			os.Exit(1)
		}
	}

	res := diff(deploySchema, scriptSchema)

	fmt.Printf("deploy tables = %d\nscripts tables = %d\n\n", res.DeployTables, res.ScriptTables)

	fmt.Printf("=== A. 只在迁移脚本中（快照缺表）: %d ===\n", len(res.OnlyInScripts))
	for _, t := range res.OnlyInScripts {
		fmt.Printf("  %-34s cols=%d\n", t, len(scriptSchema[t]))
	}

	fmt.Printf("\n=== B. 只在快照中（内核/历史表，正常）: %d ===\n", len(res.OnlyInDeploy))
	for _, t := range res.OnlyInDeploy {
		fmt.Printf("  %-34s cols=%d\n", t, len(deploySchema[t]))
	}

	fmt.Printf("\n=== C. 共有表：快照缺列: %d ===\n", len(res.MissingColumns))
	for _, t := range sortedKeys(res.MissingColumns) {
		fmt.Printf("  %-34s 缺: %s\n", t, strings.Join(res.MissingColumns[t], ", "))
	}

	fmt.Printf("\n=== D. 共有表：快照多列（脚本未涉及）: %d ===\n", len(res.ExtraColumns))
	for _, t := range sortedKeys(res.ExtraColumns) {
		fmt.Printf("  %-34s 多: %s\n", t, strings.Join(res.ExtraColumns[t], ", "))
	}

	if *failOnDiff && (len(res.OnlyInScripts) > 0 || len(res.MissingColumns) > 0) {
		fmt.Println("\n结论: 快照落后于迁移脚本（A/C 非空）")
		os.Exit(1)
	}
	if len(res.OnlyInScripts) == 0 && len(res.MissingColumns) == 0 && len(res.ExtraColumns) == 0 {
		fmt.Println("\n结论: 快照与迁移脚本一致")
		return
	}
	fmt.Println("\n结论: 差异见上（B 段为内核表，属预期）")
}

func sortedKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	return keys
}
