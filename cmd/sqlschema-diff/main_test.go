package main

import (
	"reflect"
	"testing"
)

// 覆盖：反引号/裸标识符、IF NOT EXISTS、KEY 行不被误当列、CREATE ... LIKE 不吞后续行、ALTER ADD 合并。
func TestParseSQL(t *testing.T) {
	content := "CREATE TABLE IF NOT EXISTS `tb_a` (\n" +
		"  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,\n" +
		"  `account` VARCHAR(64) NOT NULL,\n" +
		"  `port` INT NOT NULL DEFAULT 0,\n" +
		"  `flag` TINYINT NOT NULL DEFAULT 1,\n" +
		"  PRIMARY KEY (`id`),\n" +
		"  UNIQUE KEY `uk_account` (`account`),\n" +
		"  KEY `idx_port` (`port`)\n" +
		") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;\n" +
		"CREATE TABLE tb_b (\n" +
		"  id BIGINT NOT NULL,\n" +
		"  name VARCHAR(32) NOT NULL,\n" +
		"  `created_at` DATETIME NOT NULL\n" +
		") ENGINE=InnoDB;\n" +
		"CREATE TABLE `tb_archive` LIKE `tb_a`;\n" +
		"ALTER TABLE `tb_a` ADD COLUMN `toll_allow` VARCHAR(64) NOT NULL DEFAULT '';\n" +
		"ALTER TABLE tb_b ADD limit_max INT NOT NULL DEFAULT 0;\n"

	schema := tableSchema{}
	parseSQL(schema, content)

	want := tableSchema{
		"tb_a": {"id", "account", "port", "flag", "toll_allow"},
		"tb_b": {"id", "name", "created_at", "limit_max"},
	}
	if !reflect.DeepEqual(schema, want) {
		t.Fatalf("解析结果不符\n got: %#v\nwant: %#v", schema, want)
	}
}

// CREATE TABLE ... LIKE 不参与比对（无列定义），且不得吞掉后续建表语句
func TestParseSQLLikeDoesNotSwallow(t *testing.T) {
	content := "CREATE TABLE `a` (\n" +
		"  `id` BIGINT NOT NULL\n" +
		") ENGINE=InnoDB;\n" +
		"CREATE TABLE `a_archive` LIKE `a`;\n" +
		"CREATE TABLE `b` (\n" +
		"  `id` BIGINT NOT NULL,\n" +
		"  `extra` TEXT\n" +
		") ENGINE=InnoDB;\n"

	schema := tableSchema{}
	parseSQL(schema, content)

	if got := schema["b"]; len(got) != 2 || got[0] != "id" || got[1] != "extra" {
		t.Fatalf("b 的列解析错误: %#v", got)
	}
	if _, ok := schema["a_archive"]; ok {
		t.Fatalf("LIKE 建表不应被登记（无列定义）: %#v", schema["a_archive"])
	}
}

// 四段差集：A 缺表、B 内核独有、C 缺列、D 多列
func TestDiff(t *testing.T) {
	deploy := tableSchema{
		"kernel": {"id", "uuid"},
		"shared": {"id", "account"},
		"legacy": {"id", "old_col"},
	}
	scripts := tableSchema{
		"shared":   {"id", "account", "toll_allow", "limit_max"},
		"fs_cdr":   {"id", "uuid"},
		"pbx_user": {"id", "username"},
	}

	res := diff(deploy, scripts)

	if res.DeployTables != 3 || res.ScriptTables != 3 {
		t.Fatalf("表数不符: deploy=%d scripts=%d", res.DeployTables, res.ScriptTables)
	}
	if !reflect.DeepEqual(res.OnlyInScripts, []string{"fs_cdr", "pbx_user"}) {
		t.Fatalf("A 段错误: %#v", res.OnlyInScripts)
	}
	if !reflect.DeepEqual(res.OnlyInDeploy, []string{"kernel", "legacy"}) {
		t.Fatalf("B 段错误: %#v", res.OnlyInDeploy)
	}
	if !reflect.DeepEqual(res.MissingColumns["shared"], []string{"limit_max", "toll_allow"}) {
		t.Fatalf("C 段错误（应按字母序）: %#v", res.MissingColumns["shared"])
	}
	if len(res.MissingColumns) != 1 {
		t.Fatalf("C 段不应包含仅有快照表: %#v", res.MissingColumns)
	}
	if len(res.ExtraColumns) != 0 {
		t.Fatalf("D 段应为空: %#v", res.ExtraColumns)
	}
}

// 一致时不产生任何差异
func TestDiffNoChange(t *testing.T) {
	deploy := tableSchema{"t": {"id", "name"}}
	scripts := tableSchema{"t": {"id", "name"}}

	res := diff(deploy, scripts)
	if len(res.OnlyInScripts)+len(res.OnlyInDeploy)+len(res.MissingColumns)+len(res.ExtraColumns) != 0 {
		t.Fatalf("应无差异: %#v", res)
	}
}
