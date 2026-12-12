package repoguard

// A2（tellurion-docs:docs/reviews/2026-12-10/backend-test-validity-audit-remediation-plan.md）：
// 测试里不许无范围清表。
//
// 背景：库侧测试的断言几乎都以「表里只有本用例的数据」为前提。一条
// `DELETE FROM x` / `TRUNCATE` / `DROP TABLE` 作用到共享测试库上时，会把别人的
// 数据当成自己的前置状态、再顺手删掉（审计 P0-1；DATA-09 的同类事故）。
// core 侧同名腿在 tellurion/internal/repoguard/test_db_cleanup_scope_test.go，
// 判据与这里逐字节一致（各仓唯一差异是豁免表与自证下限）。
//
// 判据（AST 只看**字符串字面量**，注释与标识符不算）：
//   - `DELETE FROM` 而同一字面量里没有 `WHERE` → 红；
//   - `TRUNCATE` / `DROP TABLE` / `DISABLE TRIGGER` → 红。
//
// 豁免按「文件 + 类别 + 理由」登记，不许整文件豁免。每条豁免都必须回答：
// 为什么这条语句的破坏面被别的东西兜住了（隔离库 / 非执行语义 / 本包独占表）。

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

type cleanupExemption struct {
	delete         bool
	truncate       bool
	dropTable      bool
	disableTrigger bool
	reason         string
}

var unscopedCleanupExemptions = map[string]cleanupExemption{
	"internal/sync/sync_test.go": {
		truncate: true,
		reason: "openLeaseTestPG 先按后缀拒绝非 *_test 库（fail-closed），再 TRUNCATE ingest.sync_jobs；" +
			"该用例要证明「领取结果确定」，前提就是队列表为空。表由本仓独占，DSN 指向 CI 临时库。" +
			"复核条件：若 sync 包与其他用例共用同一测试库并行跑，改成按 id 收窄。",
	},
	"internal/store/reference_write_test.go": {
		delete: true,
		reason: "断言「生产代码执行了带 WHERE 的 DELETE」的字符串匹配夹具（`strings.Contains(execs[0], \"DELETE FROM market.index_constituents\")`），" +
			"这里只比较 SQL 文本，从不执行。",
	},
	"internal/timescale/timescale_test.go": {
		dropTable: true,
		reason: "断言迁移 up/down SQL 契约的字符串匹配夹具（检查 down 里出现 `drop table`），" +
			"这是被测对象本身，从不执行。",
	},
}

var (
	reDeleteFrom     = regexp.MustCompile(`(?is)\bdelete\s+from\b`)
	reWhere          = regexp.MustCompile(`(?is)\bwhere\b`)
	reTruncate       = regexp.MustCompile(`(?i)\btruncate\b`)
	reDropTable      = regexp.MustCompile(`(?is)\bdrop\s+table\b`)
	reDisableTrigger = regexp.MustCompile(`(?is)\bdisable\s+trigger\b`)
)

func TestTestFilesDoNotWipeTablesWithoutScope(t *testing.T) {
	t.Parallel()

	root := cleanupRepoRoot(t)
	fset := token.NewFileSet()

	var (
		scanned       int
		scopedDeletes int
		offenders     []string
	)

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".workbuddy-ai", "node_modules", "vendor", "testdata", "repoguard":
				// repoguard 自身：护栏文件里必然写着这些字面量（含本文件的注释与断言消息），
				// 不能自证其罪；它不连库。
				return fs.SkipDir
			}
			if strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		scanned++
		ex := unscopedCleanupExemptions[rel]

		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, unqErr := strconv.Unquote(lit.Value)
			if unqErr != nil {
				return true
			}
			line := fset.Position(lit.Pos()).Line
			add := func(kind string) {
				offenders = append(offenders, rel+":"+strconv.Itoa(line)+"  "+kind)
			}

			if reDeleteFrom.MatchString(s) {
				if reWhere.MatchString(s) {
					scopedDeletes++
				} else if !ex.delete {
					add("无 WHERE 的 DELETE FROM")
				}
			}
			if reTruncate.MatchString(s) && !ex.truncate {
				add("TRUNCATE")
			}
			if reDropTable.MatchString(s) && !ex.dropTable {
				add("DROP TABLE")
			}
			if reDisableTrigger.MatchString(s) && !ex.disableTrigger {
				add("DISABLE TRIGGER")
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("遍历测试文件失败: %v", err)
	}

	if len(offenders) > 0 {
		t.Fatalf("这些测试里出现了无范围清表（A2：清场只能删本测试创建的数据）：\n%s\n"+
			"改法：DELETE 补 WHERE（按 id / 名 / 幂等键等本用例写入的标识收窄），"+
			"前置状态改成「断言为空，非空则 skip」。确需豁免须在 "+
			"unscopedCleanupExemptions 里按类别登记理由，不许整文件豁免。",
			strings.Join(offenders, "\n"))
	}

	// 自证：真扫到了测试文件，且真识别出了**已收窄**的 DELETE ——
	// 否则「零 offender」可能只是扫描根走偏或判据失效。
	if scanned < 40 {
		t.Fatalf("只扫到 %d 个测试文件（期望 >= 40）—— 扫描根可能走偏，本护栏的「零 offender」不可信", scanned)
	}
	if scopedDeletes < 3 {
		t.Fatalf("只识别出 %d 条带 WHERE 的 DELETE FROM 字面量（期望 >= 3）—— 判据可能失效", scopedDeletes)
	}
	t.Logf("无范围清表守卫：扫描 %d 个测试文件，识别 %d 条带 WHERE 的 DELETE", scanned, scopedDeletes)
}

// cleanupRepoRoot 返回仓根：本文件在 <root>/internal/repoguard/ 下。
func cleanupRepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller 失败，无法定位仓根")
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", ".."))
	if err != nil {
		t.Fatalf("解析仓根失败: %v", err)
	}
	return root
}
