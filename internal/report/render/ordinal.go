package render

import "fmt"

// ChineseNumeral 把 1-99 转成中文数字，用于一级/二级标题序号。
//
// 超出 99 返回阿拉伯数字，避免渲染出空串——宁可序号不规范，
// 也不能让标题变成「、总体情况」。
func ChineseNumeral(n int) string {
	if n <= 0 || n > 99 {
		return fmt.Sprintf("%d", n)
	}
	digits := []string{"", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
	switch {
	case n < 10:
		return digits[n]
	case n == 10:
		return "十"
	case n < 20:
		return "十" + digits[n-10]
	default:
		tens, ones := n/10, n%10
		s := digits[tens] + "十"
		if ones > 0 {
			s += digits[ones]
		}
		return s
	}
}

// HeadingOrdinal 返回指定层级的标题序号前缀。
//
// 层级规则：一级「一、」、二级「（一）」、三级「1.」。
// 序号由渲染器生成而非模型书写——契约 V8 禁止标题里带手写序号，
// 两处都写会渲染成「一、一、总体情况」。
func HeadingOrdinal(level, n int) string {
	switch level {
	case 1:
		return ChineseNumeral(n) + "、"
	case 2:
		return "（" + ChineseNumeral(n) + "）"
	case 3:
		return fmt.Sprintf("%d.", n)
	default:
		return ""
	}
}
