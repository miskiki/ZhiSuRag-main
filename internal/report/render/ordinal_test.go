package render

import "testing"

func TestChineseNumeral(t *testing.T) {
	cases := map[int]string{
		1: "一", 2: "二", 9: "九", 10: "十", 11: "十一", 19: "十九",
		20: "二十", 21: "二十一", 99: "九十九",
		// 越界必须返回阿拉伯数字，不能返回空串
		0: "0", 100: "100", -1: "-1",
	}
	for n, want := range cases {
		if got := ChineseNumeral(n); got != want {
			t.Errorf("ChineseNumeral(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestHeadingOrdinal(t *testing.T) {
	cases := []struct {
		level, n int
		want     string
	}{
		{1, 1, "一、"},
		{1, 12, "十二、"},
		{2, 3, "（三）"},
		{3, 4, "4."},
		{4, 1, ""}, // 未定义层级不加序号
	}
	for _, c := range cases {
		if got := HeadingOrdinal(c.level, c.n); got != c.want {
			t.Errorf("HeadingOrdinal(%d,%d) = %q, want %q", c.level, c.n, got, c.want)
		}
	}
}

func TestStyleDerivedUnits(t *testing.T) {
	s := DefaultStyle
	if got := s.BodySizePt(); got != 16 {
		t.Errorf("BodySizePt = %v, want 16", got)
	}
	if got := s.LineHeightPt(); got != 30 {
		t.Errorf("LineHeightPt = %v, want 30", got)
	}
	if got := s.FirstLineTwips(); got != 640 {
		t.Errorf("FirstLineTwips = %v, want 640", got)
	}
	// A4 版心 = 11906 - 1800*2 = 8306 twips
	if got := s.UsableWidth(); got != 8306 {
		t.Errorf("UsableWidth = %v, want 8306", got)
	}
}
