// Package profile 判定知识条目的取数类型，决定报告模块用哪条车道取数。
//
// 报告模块只有两条取数车道：表格走 SQL 聚合，其余走检索。走错车道的后果是
// 算错而不是报错——例如把 PDF 里的表格当可聚合数据，模型会把检索到的几行
// 相加，得到一个看起来合理但错误的数字。因此判型必须先于取数，且由后端
// 确定性完成，不交给模型自行试探。
//
// 本包是纯函数包，只依赖标准库，不引用 internal 下任何其它包。调用方负责
// 从知识库、对象存储等处取回原始字段后传入。
package profile

import (
	"path/filepath"
	"strings"
)

// Kind 是文件在报告取数语境下的分类。
type Kind string

const (
	// KindSpreadsheet 表示可用 SQL 聚合的表格文件。
	KindSpreadsheet Kind = "spreadsheet"
	// KindDocument 表示只能通过检索读取的文档。
	KindDocument Kind = "document"
	// KindImage 表示仅有 OCR 文本的图片。
	KindImage Kind = "image"
	// KindAudio 表示经语音转写后成为文档的音频。
	KindAudio Kind = "audio"
	// KindFAQ 表示问答条目，不参与报告分析。
	KindFAQ Kind = "faq"
	// KindUnknown 表示无法判型，调用方应拒绝纳入报告范围。
	KindUnknown Kind = "unknown"
)

// 扩展名分类表。与 internal/application/service/knowledge_util.go 中的
// supportedImportFileExtensions 保持同步：那里是导入白名单，这里是取数分类。
// 白名单新增格式时，本文件必须同步，否则会出现"能导入但无法判型"。
var (
	spreadsheetExts = map[string]struct{}{
		"csv": {}, "xlsx": {}, "xls": {},
	}
	imageExts = map[string]struct{}{
		"png": {}, "jpg": {}, "jpeg": {}, "gif": {},
	}
	audioExts = map[string]struct{}{
		"mp3": {}, "wav": {}, "m4a": {}, "flac": {}, "ogg": {},
	}
	documentExts = map[string]struct{}{
		"pdf": {}, "txt": {}, "docx": {}, "doc": {}, "epub": {},
		"html": {}, "htm": {}, "mhtml": {}, "md": {}, "markdown": {},
		"pptx": {}, "ppt": {}, "json": {},
	}
)

// ChunkTypeTableSummary 是表格摘要分块类型。
//
// 它只在 csv / xlsx / xls 导入完成后由异步任务生成。当一份文件的扩展名不在
// 白名单内、却存在该类型分块时，说明导入时它被当作表格处理过（例如改名后的
// xlsm），据此降级判定为表格。
const ChunkTypeTableSummary = "table_summary"

// Input 是判型所需的原始字段。所有字段都可能为空，调用方无需预判。
type Input struct {
	// KnowledgeType 是知识条目类型，当前取值 manual / faq。
	KnowledgeType string
	// FileType 是扩展名，可能带前导点或大小写混杂，也可能为空。
	FileType string
	// FileName 在 FileType 为空时用于兜底提取扩展名。
	FileName string
	// ChunkTypes 是该条目已生成的分块类型集合。
	ChunkTypes []string
}

// Profile 是判型结果。
type Profile struct {
	// Kind 是最终分类。
	Kind Kind
	// FileType 是归一化后的扩展名；无法确定时为空。
	FileType string
	// HasTableSummary 表示该条目存在表格摘要分块。
	HasTableSummary bool
	// Reason 是判定理由，用于日志与报告中的"资料说明"，不参与逻辑判断。
	Reason string
}

// SupportsSQL 表示该文件应走 SQL 聚合车道。
func (p Profile) SupportsSQL() bool {
	return p.Kind == KindSpreadsheet
}

// Classify 判定一份知识条目的取数类型。
//
// 判定顺序是有意为之：
//  1. 知识类型为 FAQ 时直接归类，不看扩展名——FAQ 条目的 file_type 往往是
//     manual 或原文件扩展名，按扩展名会误判成表格或文档。
//  2. 扩展名落在已知分类表中时按表判定。已知类型不再被分块信号覆盖：
//     一份 PDF 即使带表格摘要分块，它仍然是文档，聚合只能来自文档内的文本。
//  3. 扩展名未知但存在表格摘要分块时，降级判定为表格。
//  4. 其余一律未知。未知不等于文档——把它当文档会静默跳过一份本该参与
//     分析的材料，不如让调用方显式处理。
func Classify(in Input) Profile {
	if strings.EqualFold(strings.TrimSpace(in.KnowledgeType), "faq") {
		return Profile{Kind: KindFAQ, Reason: "知识条目类型为 FAQ，不参与报告分析"}
	}

	hasSummary := hasChunkType(in.ChunkTypes, ChunkTypeTableSummary)
	ext := resolveExt(in)

	if ext == "" {
		if hasSummary {
			return Profile{
				Kind:            KindSpreadsheet,
				HasTableSummary: true,
				Reason:          "无法确定扩展名，但存在表格摘要分块，按表格处理",
			}
		}
		return Profile{Kind: KindUnknown, Reason: "无法确定文件扩展名"}
	}

	p := Profile{FileType: ext, HasTableSummary: hasSummary}

	switch {
	case inSet(spreadsheetExts, ext):
		p.Kind = KindSpreadsheet
		p.Reason = "扩展名 " + ext + " 属于表格格式"
	case inSet(imageExts, ext):
		p.Kind = KindImage
		p.Reason = "扩展名 " + ext + " 属于图片格式，仅有 OCR 文本"
	case inSet(audioExts, ext):
		p.Kind = KindAudio
		p.Reason = "扩展名 " + ext + " 属于音频格式，经转写后按文档读取"
	case inSet(documentExts, ext):
		p.Kind = KindDocument
		p.Reason = "扩展名 " + ext + " 属于文档格式"
	case hasSummary:
		p.Kind = KindSpreadsheet
		p.Reason = "扩展名 " + ext + " 不在已知清单，但存在表格摘要分块，按表格处理"
	default:
		p.Kind = KindUnknown
		p.Reason = "扩展名 " + ext + " 不在支持清单内"
	}

	return p
}

// resolveExt 优先使用 FileType，为空时从 FileName 提取，返回小写无前导点的扩展名。
func resolveExt(in Input) string {
	if ext := normalizeExt(in.FileType); ext != "" && ext != "unknown" {
		return ext
	}
	base := strings.TrimSpace(in.FileName)
	if base == "" {
		return ""
	}
	ext := normalizeExt(filepath.Ext(base))
	if ext == "unknown" {
		return ""
	}
	return ext
}

// normalizeExt 统一扩展名写法：去空格、去前导点、转小写。
func normalizeExt(ext string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
}

func hasChunkType(types []string, want string) bool {
	for _, t := range types {
		if strings.EqualFold(strings.TrimSpace(t), want) {
			return true
		}
	}
	return false
}

func inSet(set map[string]struct{}, key string) bool {
	_, ok := set[key]
	return ok
}
