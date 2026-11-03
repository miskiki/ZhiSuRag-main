package profile

import "testing"

// TestClassify 覆盖文件画像的判定规则。
// 规则来源：specs/2026-11-02-analysis-report-design.md 4.2 节。
func TestClassify(t *testing.T) {
	cases := []struct {
		name     string
		in       Input
		wantKind Kind
	}{
		// —— 知识类型优先于扩展名 ——
		{
			name:     "FAQ 类型优先于表格扩展名",
			in:       Input{KnowledgeType: "faq", FileType: "xlsx", FileName: "问答.xlsx"},
			wantKind: KindFAQ,
		},
		{
			name:     "FAQ 类型优先于文档扩展名",
			in:       Input{KnowledgeType: "faq", FileType: "pdf", FileName: "问答.pdf"},
			wantKind: KindFAQ,
		},

		// —— 表格型：与 dataTableFileExtensions 保持一致 ——
		{name: "xlsx 是表格", in: Input{FileType: "xlsx"}, wantKind: KindSpreadsheet},
		{name: "xls 是表格", in: Input{FileType: "xls"}, wantKind: KindSpreadsheet},
		{name: "csv 是表格", in: Input{FileType: "csv"}, wantKind: KindSpreadsheet},
		{name: "大写扩展名归一化", in: Input{FileType: ".XLSX"}, wantKind: KindSpreadsheet},
		{name: "扩展名带前导点", in: Input{FileType: ".csv"}, wantKind: KindSpreadsheet},

		// —— 文档型 ——
		{name: "pdf 是文档", in: Input{FileType: "pdf"}, wantKind: KindDocument},
		{name: "docx 是文档", in: Input{FileType: "docx"}, wantKind: KindDocument},
		{name: "doc 是文档", in: Input{FileType: "doc"}, wantKind: KindDocument},
		{name: "md 是文档", in: Input{FileType: "md"}, wantKind: KindDocument},
		{name: "markdown 是文档", in: Input{FileType: "markdown"}, wantKind: KindDocument},
		{name: "html 是文档", in: Input{FileType: "html"}, wantKind: KindDocument},
		{name: "htm 是文档", in: Input{FileType: "htm"}, wantKind: KindDocument},
		{name: "mhtml 是文档", in: Input{FileType: "mhtml"}, wantKind: KindDocument},
		{name: "epub 是文档", in: Input{FileType: "epub"}, wantKind: KindDocument},
		{name: "txt 是文档", in: Input{FileType: "txt"}, wantKind: KindDocument},
		{name: "pptx 是文档", in: Input{FileType: "pptx"}, wantKind: KindDocument},
		{name: "ppt 是文档", in: Input{FileType: "ppt"}, wantKind: KindDocument},
		{name: "json 是文档", in: Input{FileType: "json"}, wantKind: KindDocument},

		// —— 图片型 ——
		{name: "png 是图片", in: Input{FileType: "png"}, wantKind: KindImage},
		{name: "jpg 是图片", in: Input{FileType: "jpg"}, wantKind: KindImage},
		{name: "jpeg 是图片", in: Input{FileType: "jpeg"}, wantKind: KindImage},
		{name: "gif 是图片", in: Input{FileType: "gif"}, wantKind: KindImage},

		// —— 音频型 ——
		{name: "mp3 是音频", in: Input{FileType: "mp3"}, wantKind: KindAudio},
		{name: "wav 是音频", in: Input{FileType: "wav"}, wantKind: KindAudio},

		// —— 扩展名缺失时回落到文件名 ——
		{
			name:     "扩展名为空时取文件名后缀",
			in:       Input{FileName: "2026年第31期数据材料.xlsx"},
			wantKind: KindSpreadsheet,
		},
		{
			name:     "文件名含多个点",
			in:       Input{FileName: "第31期.数据材料.XLSX"},
			wantKind: KindSpreadsheet,
		},
		{
			name:     "文件名无扩展名判定为未知",
			in:       Input{FileName: "无扩展名文件"},
			wantKind: KindUnknown,
		},
		{
			name:     "文件名与类型均为空判定为未知",
			in:       Input{},
			wantKind: KindUnknown,
		},
		{
			name:     "扩展名为 unknown 判定为未知",
			in:       Input{FileType: "unknown", FileName: "x.unknown"},
			wantKind: KindUnknown,
		},
		{
			name:     "未支持的扩展名判定为未知",
			in:       Input{FileType: "xlsm", FileName: "a.xlsm"},
			wantKind: KindUnknown,
		},

		// —— 表格摘要分块作为兜底信号 ——
		{
			name:     "未支持扩展名但有表摘要分块，降级判定为表格",
			in:       Input{FileType: "xlsm", ChunkTypes: []string{"text", "table_summary"}},
			wantKind: KindSpreadsheet,
		},
		{
			name:     "已知文档扩展名不被表摘要分块覆盖",
			in:       Input{FileType: "pdf", ChunkTypes: []string{"table_summary"}},
			wantKind: KindDocument,
		},
		{
			name:     "只有 table_column 分块不足以判定为表格",
			in:       Input{FileType: "xlsm", ChunkTypes: []string{"table_column"}},
			wantKind: KindUnknown,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Classify(tc.in)
			if got.Kind != tc.wantKind {
				t.Fatalf("Classify(%+v).Kind = %q, want %q (reason: %s)",
					tc.in, got.Kind, tc.wantKind, got.Reason)
			}
			if got.Reason == "" {
				t.Fatalf("Classify(%+v) 未给出判定理由", tc.in)
			}
		})
	}
}

// TestClassifySupportsSQL 明确"哪些文件的取数必须走 SQL 车道"。
func TestClassifySupportsSQL(t *testing.T) {
	for _, tc := range []struct {
		fileType string
		want     bool
	}{
		{"xlsx", true},
		{"xls", true},
		{"csv", true},
		{"pdf", false},
		{"docx", false},
		{"png", false},
	} {
		if got := Classify(Input{FileType: tc.fileType}).SupportsSQL(); got != tc.want {
			t.Errorf("%s.SupportsSQL() = %v, want %v", tc.fileType, got, tc.want)
		}
	}
}

// TestClassifyEverySupportedExtension 保证系统支持的扩展名都有明确归类，
// 不出现"支持导入但无法判型"的情况。
func TestClassifyEverySupportedExtension(t *testing.T) {
	// 与 internal/application/service/knowledge_util.go 的
	// supportedImportFileExtensions 保持一致。这里刻意复制一份，
	// 该清单变更时本测试会失败，提醒同步画像规则。
	supported := []string{
		"pdf", "txt", "docx", "doc", "epub",
		"html", "htm", "mhtml", "md", "markdown",
		"png", "jpg", "jpeg", "gif",
		"csv", "xlsx", "xls", "pptx", "ppt", "json",
		"mp3", "wav", "m4a", "flac", "ogg",
	}
	for _, ext := range supported {
		got := Classify(Input{FileType: ext})
		if got.Kind == KindUnknown {
			t.Errorf("支持的扩展名 %q 被判为未知", ext)
		}
	}
}
