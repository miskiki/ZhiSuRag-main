package pdf

import (
	"testing"
	"unicode/utf8"
)

// fixedW 返回每字符等宽的测宽函数，让断行结果可预测。
func fixedW(w float64) func(string) float64 {
	return func(s string) float64 {
		return float64(utf8.RuneCountInString(s)) * w
	}
}

func eqLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestWrapBasic(t *testing.T) {
	got := wrap(fixedW(10), "abcdefg", 50)
	want := []string{"abcde", "fg"}
	if !eqLines(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestWrapFitsNoBreak(t *testing.T) {
	got := wrap(fixedW(10), "abc", 50)
	want := []string{"abc"}
	if !eqLines(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestWrapEmpty(t *testing.T) {
	if got := wrap(fixedW(10), "", 50); len(got) != 0 {
		t.Errorf("空文本应返回空，实际 %q", got)
	}
}

// 行首禁则：逗号不得落在行首，须把前一字符一并带到下一行。
func TestWrapNoLineStartPunct(t *testing.T) {
	// 每字 16pt，行宽 64pt 即 4 字
	got := wrap(fixedW(16), "你好世界，再见", 64)
	want := []string{"你好世", "界，再见"}
	if !eqLines(got, want) {
		t.Errorf("发 现行首标点未回溯: got %q, want %q", got, want)
	}
	for _, ln := range got {
		if r := []rune(ln); len(r) > 0 && containsRune(noLineStart, r[0]) {
			t.Errorf("行 %q 以禁则字符开头", ln)
		}
	}
}

// 行尾禁则：开括号不得留在行末。
func TestWrapNoLineEndBracket(t *testing.T) {
	got := wrap(fixedW(16), "总体情况（含监测对象）", 64)
	for _, ln := range got {
		if r := []rune(ln); len(r) > 0 && containsRune(noLineEnd, r[len(r)-1]) {
			t.Errorf("行 %q 以开括号结尾", ln)
		}
	}
}

// 数字连同其后的量词是不可分单元：「12.35万户」不能拆成「12.35」与「万户」，
// 更不能拆成「12.3」与「5万户」。
func TestWrapNumberNotSplit(t *testing.T) {
	// 每字 16pt；"共"=16，"12.35万户"=112，行宽 112 时数字整体换行
	got := wrap(fixedW(16), "共12.35万户", 112)
	want := []string{"共", "12.35万户"}
	if !eqLines(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	// 真实材料里的六位数指标
	got = wrap(fixedW(16), "共765446户", 112)
	want = []string{"共", "765446户"}
	if !eqLines(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// 行首空格必须丢弃：断行后若下一个字符是空格，它不能成为新行首字符。
func TestWrapLeadingSpaceDropped(t *testing.T) {
	// 每字 10pt，行宽 30pt 即 3 字
	got := wrap(fixedW(10), "abc def", 30)
	for _, ln := range got {
		if r := []rune(ln); len(r) > 0 && r[0] == ' ' {
			t.Errorf("行 %q 以空格开头", ln)
		}
	}
}

// 单个 token 超过整行宽度时必须按字符强拆，且不能死循环。
func TestWrapOversizeToken(t *testing.T) {
	got := wrap(fixedW(10), "12.35", 20)
	want := []string{"12", ".3", "5"}
	if !eqLines(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// 单字符比整行还宽：不得无限循环，至少要产出一行。
func TestWrapCharWiderThanLine(t *testing.T) {
	got := wrap(fixedW(100), "ab", 10)
	if len(got) == 0 {
		t.Fatal("应至少产出一行")
	}
	if len(got) > 2 {
		t.Errorf("不应产生多余空行: %q", got)
	}
}

func TestTokenizeNumbers(t *testing.T) {
	// 数字连同其后的量词应合成一个 token，否则六位数会在行尾断裂
	got := tokenize("共12.35万户，占3.2%")
	want := []string{"共", "12.35万户", "，", "占", "3.2%"}
	if !eqLines(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	// 真实材料里的长数字
	got = tokenize("765446户、2651998人")
	want = []string{"765446户", "、", "2651998人"}
	if !eqLines(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func containsRune(s string, r rune) bool {
	for _, c := range s {
		if c == r {
			return true
		}
	}
	return false
}
