package fetch

import (
	"strings"
	"testing"
)

func resolver(vals map[string]float64) func(string) (float64, bool) {
	return func(name string) (float64, bool) {
		v, ok := vals[name]
		return v, ok
	}
}

func TestEvalExpr(t *testing.T) {
	vars := map[string]float64{
		"四类人员涉及户数": 1234,
		"总户数":      10000,
		"自然增加人数":   350,
		"自然减少人数":   120,
	}
	r := resolver(vars)

	cases := []struct {
		expr string
		want float64
	}{
		{"1 + 2 * 3", 7},
		{"(1 + 2) * 3", 9},
		{"{四类人员涉及户数} / {总户数} * 100", 12.34},
		{"{自然增加人数} - {自然减少人数}", 230},
		{"{总户数} / 1000", 10},
		{"-5 + 10", 5},
		{"2 * (3 + 4) - 1", 13},
		{"  {总户数}  *  2  ", 20000},
	}
	for _, c := range cases {
		got, err := evalExpr(c.expr, r)
		if err != nil {
			t.Errorf("%q 求值失败: %v", c.expr, err)
			continue
		}
		if diff := got - c.want; diff > 1e-9 || diff < -1e-9 {
			t.Errorf("%q = %v, want %v", c.expr, got, c.want)
		}
	}
}

// 字段缺失必须报错，不能当 0 算——0 参与除法会得到看起来正常的错数。
func TestEvalMissingFieldFails(t *testing.T) {
	_, err := evalExpr("{不存在} / {总户数} * 100", resolver(map[string]float64{"总户数": 100}))
	if err == nil {
		t.Fatal("缺失字段应报错，不能静默按 0 计算")
	}
	if !strings.Contains(err.Error(), "不存在") {
		t.Errorf("错误信息应指出缺失字段，实际: %v", err)
	}
}

func TestEvalDivideByZero(t *testing.T) {
	if _, err := evalExpr("{甲} / {乙}", resolver(map[string]float64{"甲": 1, "乙": 0})); err == nil {
		t.Fatal("除以零应报错")
	}
}

func TestEvalSyntaxErrors(t *testing.T) {
	bad := []string{
		"{甲} /",
		"1 + ",
		"(1 + 2",
		"{未闭合",
		"1 & 2",
		"{}",
	}
	for _, expr := range bad {
		if _, err := evalExpr(expr, resolver(map[string]float64{})); err == nil {
			t.Errorf("%q 应报语法错误", expr)
		}
	}
}

func TestEvalTrailingGarbage(t *testing.T) {
	if _, err := evalExpr("1 + 2 3", resolver(nil)); err == nil {
		t.Error("多余内容应报错")
	}
}
