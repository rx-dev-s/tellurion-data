package repoguard

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestNoCrossSchemaWritesInProductionSQL 是本仓的**静态边界护栏**（G2 ③②）：
// 生产代码里出现写语句指向仓外 schema 即红。README/文档里的示例不在扫描面内
// （只扫 Go 字符串常量，不扫注释与 Markdown）。
func TestNoCrossSchemaWritesInProductionSQL(t *testing.T) {
	root := repoRoot(t)
	findings, err := Scan(root)
	if err != nil {
		t.Fatalf("scan %s: %v", root, err)
	}
	for _, f := range findings {
		t.Errorf("跨 schema 写：%s", f)
	}
	if len(findings) > 0 {
		t.Fatalf("本仓只允许写 market. / ingest. / pg_catalog / information_schema / 临时表；发现 %d 处越界写", len(findings))
	}
}

// TestWritesInSQL_ClassifiesTargets 钉住检测器本身：写语句按 schema 分类，
// 只读 SELECT 不拦。
func TestWritesInSQL_ClassifiesTargets(t *testing.T) {
	public := "pub" + "lic"
	quant := "qu" + "ant"
	ai := "a" + "i"
	run := "r" + "un"

	cases := []struct {
		name string
		sql  string
		want bool
	}{
		{"insert quant", "INSERT INTO " + quant + ".foo (a) VALUES (1)", true},
		{"insert public", "INSERT INTO " + public + ".ohlcv_daily_qfq (symbol) VALUES ('x')", true},
		{"update ai", "UPDATE " + ai + ".factor_hypothesis SET x = 1", true},
		{"delete public", "DELETE FROM " + public + ".stocks WHERE symbol = $1", true},
		{"alter public", "ALTER TABLE IF EXISTS " + public + ".stocks ADD COLUMN x INT", true},
		{"drop run", "DROP TABLE " + run + ".batch_runs", true},
		{"truncate strategy", "TRUNCATE TABLE strategy.definitions", true},
		{"create schema risk", "CREATE SCHEMA IF NOT EXISTS risk", true},
		{"unknown schema", "INSERT INTO research.note (a) VALUES (1)", true},
		{"create index on public", "CREATE INDEX IF NOT EXISTS idx ON " + public + ".stocks (symbol)", true},
		{"market insert", "INSERT INTO market.stocks (symbol) VALUES ($1)", false},
		{"ingest create", "CREATE TABLE IF NOT EXISTS ingest.raw (content_hash TEXT)", false},
		{"ingest delete", "DELETE FROM ingest.raw WHERE content_hash = $1", false},
		{"create market schema", "CREATE SCHEMA IF NOT EXISTS market", false},
		{"update unqualified", "UPDATE sync_jobs SET status = $2 WHERE id = $1", false},
		{"insert unqualified", "INSERT INTO data_migrations (name) VALUES ($1)", false},
		{"upsert clause", "INSERT INTO market.sectors (a) VALUES (1) ON CONFLICT (a) DO UPDATE SET a = EXCLUDED.a", false},
		{"for update", "SELECT id FROM market.stocks FOR UPDATE SKIP LOCKED", false},
		{"select public", "SELECT * FROM " + public + ".stocks", false},
		{"select quant", "SELECT * FROM " + quant + ".macro_series", false},
		{"dynamic target", "INSERT INTO " + "%s" + ".ohlcv_daily_qfq (symbol) VALUES ($1)", false},
		{"visible_at transition DDL", "ALTER TABLE IF EXISTS " + public + ".", false},
		{"other public alter", "ALTER TABLE IF EXISTS " + public + ".stocks ADD COLUMN x INT", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := writesInSQL(tc.sql)
			if tc.want && len(got) == 0 {
				t.Fatalf("应判为越界写：%s", tc.sql)
			}
			if !tc.want && len(got) > 0 {
				t.Fatalf("不应判为越界写：%s ⇒ %+v", tc.sql, got)
			}
		})
	}
}

// repoModule 是本仓的稳定标识：go.mod 的 module 行。
// 判据不绑检出目录名——本地并行会话 / Agent 沙箱会用 `tellurion-data-<hash>`
// 这类目录，目录名不构成仓身份，而 module 名跨目录稳定。
const repoModule = "tellurion-data"

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller 失败，无法定位仓库根")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..")
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatalf("abs %s: %v", root, err)
	}
	if err := checkRepoRoot(abs); err != nil {
		t.Fatalf("%v", err)
	}
	return abs
}

// checkRepoRoot 判定 root 是否本仓根：必须在 data 仓内运行，别的仓或
// 任意目录一律拒绝——读 `<root>/go.mod` 的 module 行，必须逐字等于
// `tellurion-data`。缺 go.mod 或 module 不符即报错。
func checkRepoRoot(root string) error {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return fmt.Errorf("仓库根不在 data 仓（读 %s/go.mod 失败）：%w", root, err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[0] != "module" {
			continue
		}
		if fields[1] != repoModule {
			return fmt.Errorf("仓库根不是 data 仓（go.mod module = %q，期望 %q）：%s", fields[1], repoModule, root)
		}
		return nil
	}
	return fmt.Errorf("仓库根不是 data 仓（%s/go.mod 无 module 行）", root)
}

// TestRepoRootGuardUsesModuleIdentity 钉住仓根判据本身：目录名不参与判定
// （带哈希后缀的检出也能跑），但「必须在本仓内」的强度不降——别的 module
// 与没有 go.mod 的目录都拒。
func TestRepoRootGuardUsesModuleIdentity(t *testing.T) {
	if err := checkRepoRoot(repoRoot(t)); err != nil {
		t.Fatalf("本仓根应通过：%v", err)
	}

	foreign := t.TempDir()
	if err := os.WriteFile(filepath.Join(foreign, "go.mod"), []byte("module tellurion-core\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatalf("写 foreign go.mod: %v", err)
	}
	if err := checkRepoRoot(foreign); err == nil {
		t.Fatalf("别的仓（module tellurion-core）应被拒：%s", foreign)
	}

	if err := checkRepoRoot(t.TempDir()); err == nil {
		t.Fatal("没有 go.mod 的目录应被拒")
	}
}
