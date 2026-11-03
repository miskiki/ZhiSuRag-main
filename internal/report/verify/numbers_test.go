package verify

import (
	"math"
	"testing"
)

func TestExtractNumbers(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []Number
	}{
		{
			name: "万户单位",
			text: "全省脱贫人口 12.35 万户 28.71 万人",
			want: []Number{
				{Raw: "12.35", Value: 12.35, Unit: "万户"},
				{Raw: "28.71", Value: 28.71, Unit: "万人"},
			},
		},
		{
			name: "紧贴单位无空格",
			text: "12.35万户",
			want: []Number{{Raw: "12.35", Value: 12.35, Unit: "万户"}},
		},
		{
			name: "千分位",
			text: "销售额 1,250.5 万元",
			want: []Number{{Raw: "1,250.5", Value: 1250.5, Unit: "万元"}},
		},
		{
			name: "全角数字与全角逗号",
			text: "１２３４５户，６７８人",
			want: []Number{
				{Raw: "12345", Value: 12345, Unit: "户"},
				{Raw: "678", Value: 678, Unit: "人"},
			},
		},
		{
			name: "百分号",
			text: "消除率 12%，未消除 88.6％",
			want: []Number{
				{Raw: "12", Value: 12, Unit: "%"},
				{Raw: "88.6", Value: 88.6, Unit: "%"},
			},
		},
		{
			name: "括号负数",
			text: "同比减少（123）人",
			want: []Number{{Raw: "123", Value: -123, Unit: "人"}},
		},
		{
			name: "显式负号",
			text: "同比增长 -3.2%",
			want: []Number{{Raw: "-3.2", Value: -3.2, Unit: "%"}},
		},
		{
			name: "年份豁免",
			text: "2026 年以来",
			want: []Number{{Raw: "2026", Value: 2026, Exempt: true}},
		},
		{
			name: "序数豁免",
			text: "排名前第3位的县区",
			want: []Number{{Raw: "3", Value: 3, Exempt: true}},
		},
		{
			name: "区间豁免",
			text: "6000-8900 元区间",
			want: []Number{{Raw: "6000-8900", Value: 0, Unit: "元", Exempt: true}},
		},
		{
			name: "无单位小数字参与核验",
			text: "涉及 3 个县区",
			want: []Number{{Raw: "3", Value: 3, Unit: ""}},
		},
		{
			name: "无数字返回空",
			text: "总体情况保持平稳",
			want: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ExtractNumbers(tc.text)
			if len(got) != len(tc.want) {
				t.Fatalf("token 数 = %d (%+v), want %d", len(got), got, len(tc.want))
			}
			for i, g := range got {
				w := tc.want[i]
				if g.Raw != w.Raw || g.Unit != w.Unit || g.Exempt != w.Exempt {
					t.Errorf("第 %d 个 token = %+v, want %+v", i, g, w)
					continue
				}
				if math.Abs(g.Value-w.Value) > 1e-9 {
					t.Errorf("第 %d 个 token 值 = %v, want %v", i, g.Value, w.Value)
				}
			}
		})
	}
}

func TestMatchesAny(t *testing.T) {
	cases := []struct {
		name  string
		token Number
		pool  []float64
		want  bool
	}{
		// 百分数：库可能存 0.12，也可能存 12
		{"百分号对小数", Number{Value: 12, Unit: "%"}, []float64{0.12}, true},
		{"百分号对原始值", Number{Value: 12, Unit: "%"}, []float64{12}, true},
		{"百分号不匹配无关值", Number{Value: 12, Unit: "%"}, []float64{0.5}, false},
		// 万元：列可能以万元为单位，也可能换算成元
		{"万元对万元列", Number{Value: 1250.5, Unit: "万元"}, []float64{1250.5}, true},
		{"万元对元列", Number{Value: 1250.5, Unit: "万元"}, []float64{12505000}, true},
		// 万人同理
		{"万人对人数列", Number{Value: 28.71, Unit: "万人"}, []float64{287100}, true},
		// 容差：正文四舍五入后的显示值
		{"容差内的舍入", Number{Value: 12.35, Unit: ""}, []float64{12.348}, true},
		{"容差外的错误", Number{Value: 12.35, Unit: ""}, []float64{15}, false},
		{"空池", Number{Value: 12, Unit: "%"}, nil, false},
		// 豁免的 token 不做匹配
		{"豁免恒匹配", Number{Value: 2026, Exempt: true}, nil, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MatchesAny(tc.token, tc.pool); got != tc.want {
				t.Errorf("MatchesAny(%+v, %v) = %v, want %v", tc.token, tc.pool, got, tc.want)
			}
		})
	}
}
