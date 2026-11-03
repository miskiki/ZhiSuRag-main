package report_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// forbiddenPrefixes 是 report 模块（含全部子包）禁止 import 的路径前缀。
//
// 这是解耦边界的机器化表达。允许本包被业务层调用，禁止反向依赖业务层，
// 否则报告功能的改动会顺着 import 链扩散到问答主链路，违反"不影响既有功能"。
var forbiddenPrefixes = []string{
	"github.com/Tencent/WeKnora/internal/application",
	"github.com/Tencent/WeKnora/internal/handler",
	"github.com/Tencent/WeKnora/internal/router",
	"github.com/Tencent/WeKnora/internal/container",
	"github.com/Tencent/WeKnora/internal/agent",
}

// TestNoForbiddenImports 扫描 internal/report 下所有 Go 文件，
// 断言没有反向依赖业务层。
//
// 违反时的正确做法是把依赖倒置：在 report 内定义窄接口，由 container 在
// 装配时把业务实现注入进来。直接 import 业务层会在评审时被这条测试拦下。
func TestNoForbiddenImports(t *testing.T) {
	root := "."
	fset := token.NewFileSet()
	scanned := 0

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		scanned++

		file, perr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if perr != nil {
			t.Fatalf("解析 %s 失败: %v", path, perr)
		}
		for _, spec := range file.Imports {
			importPath := strings.Trim(spec.Path.Value, `"`)
			if isForbidden(importPath) {
				t.Errorf("%s:%d 违规 import %q\n"+
					"  report 模块不得依赖业务层。请改为在 report 内定义接口，由 container 注入。",
					path, fset.Position(spec.Pos()).Line, importPath)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历 %s 失败: %v", root, err)
	}

	// 防止测试因目录为空而空转通过：report 模块至少应有 doc.go 与本文件。
	if scanned < 2 {
		t.Fatalf("只扫描到 %d 个 Go 文件，疑似路径错误，测试未真正生效", scanned)
	}
}

// isForbidden 判断一个 import 路径是否落在禁止清单内。
//
// 匹配要求"前缀 + 斜杠"，避免 internal/agentic 之类的近名包被误判。
func isForbidden(importPath string) bool {
	for _, bad := range forbiddenPrefixes {
		if importPath == bad || strings.HasPrefix(importPath, bad+"/") {
			return true
		}
	}
	return false
}

// TestIsForbidden 验证检测逻辑本身。守卫若永不触发，等于没有守卫。
func TestIsForbidden(t *testing.T) {
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"github.com/Tencent/WeKnora/internal/application/service", true},
		{"github.com/Tencent/WeKnora/internal/application/repository", true},
		{"github.com/Tencent/WeKnora/internal/handler/session", true},
		{"github.com/Tencent/WeKnora/internal/router", true},
		{"github.com/Tencent/WeKnora/internal/container", true},
		{"github.com/Tencent/WeKnora/internal/agent/tools", true},
		// 合法依赖
		{"github.com/Tencent/WeKnora/internal/types/interfaces", false},
		{"github.com/Tencent/WeKnora/internal/logger", false},
		{"github.com/Tencent/WeKnora/internal/report/profile", false},
		{"database/sql", false},
		// 近名包不得误判
		{"github.com/Tencent/WeKnora/internal/agentic", false},
		{"github.com/Tencent/WeKnora/internal/application_utils", false},
	} {
		if got := isForbidden(tc.path); got != tc.want {
			t.Errorf("isForbidden(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

// TestProfileHasNoInternalDependency 对判型子包施加更严的约束：
// 它只应依赖标准库，连 internal 下其它包都不引，以便单独演进与复用。
func TestProfileHasNoInternalDependency(t *testing.T) {
	root := filepath.Join(".", "profile")
	fset := token.NewFileSet()
	seen := 0

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		seen++
		file, perr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if perr != nil {
			t.Fatalf("解析 %s 失败: %v", path, perr)
		}
		for _, spec := range file.Imports {
			importPath := strings.Trim(spec.Path.Value, `"`)
			if strings.Contains(importPath, "/internal/") {
				t.Errorf("%s 不应 import %q；profile 包只依赖标准库", path, importPath)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历 %s 失败: %v", root, err)
	}
	if seen == 0 {
		t.Fatal("未扫描到 profile 包源文件，测试未真正生效")
	}
}
