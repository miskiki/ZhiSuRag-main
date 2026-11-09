package docx

import "github.com/Tencent/WeKnora/internal/report/render"

// Style 是报告版式参数，定义在 render 包，与 PDF 渲染器共用同一份。
//
// 此处用类型别名而非独立定义，保证「改版式」只有一处入口——
// 若各自定义，Word 与 PDF 的版式迟早会漂移。
type Style = render.Style

// DefaultStyle 是版式规范 v1 的取值。
var DefaultStyle = render.DefaultStyle
