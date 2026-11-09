package pdf

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Fonts 指定要嵌入 PDF 的字体文件。
//
// 必须是 TTF。gopdf 解析的是 TrueType 表结构，无法读取 TTC 字体集合
// （Linux 上多数中文字体包提供的是 .ttc），遇到 .ttc 需先用 fonttools 提取。
type Fonts struct {
	// Body 正文字体文件路径。
	Body string
	// Head 标题与强调字体文件路径。
	Head string
}

// 环境变量，便于容器或客户环境覆盖，无需重新编译。
const (
	envBodyFont = "REPORT_FONT_BODY"
	envHeadFont = "REPORT_FONT_HEAD"
)

// ResolveFonts 按「显式配置 → 环境变量 → 系统常见路径」解析字体。
//
// 刻意不内嵌字体：仿宋_GB2312 与 SimHei 是商业字体，随镜像分发有版权风险。
// 部署时由镜像安装开源字体或客户挂载，本函数只负责找到它。
func ResolveFonts(f Fonts) (Fonts, error) {
	body, err := pickFont(f.Body, envBodyFont, bodyCandidates())
	if err != nil {
		return Fonts{}, fmt.Errorf("pdf: 正文字体不可用: %w（请设置 %s 指向 TTF 文件）", err, envBodyFont)
	}
	head, err := pickFont(f.Head, envHeadFont, headCandidates())
	if err != nil {
		return Fonts{}, fmt.Errorf("pdf: 标题字体不可用: %w（请设置 %s 指向 TTF 文件）", err, envHeadFont)
	}
	return Fonts{Body: body, Head: head}, nil
}

func pickFont(explicit, env string, candidates []string) (string, error) {
	if explicit != "" {
		return mustExist(explicit)
	}
	if v := os.Getenv(env); v != "" {
		return mustExist(v)
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	return "", fmt.Errorf("在以下位置均未找到: %v", candidates)
}

func mustExist(p string) (string, error) {
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("%s 不存在或不可读", p)
	}
	if ext := filepath.Ext(p); ext != ".ttf" && ext != ".TTF" {
		return "", fmt.Errorf("%s 不是 TTF（扩展名 %s）；TTC/OTF 需先转换为 TTF", p, ext)
	}
	return p, nil
}

// bodyCandidates 正文（仿宋类）候选项。
func bodyCandidates() []string {
	var c []string
	if runtime.GOOS == "windows" {
		win := os.Getenv("WINDIR")
		if win == "" {
			win = `C:\Windows`
		}
		c = append(c,
			filepath.Join(win, "Fonts", "simfang.ttf"),
			filepath.Join(win, "Fonts", "simsun.ttf"),
		)
	}
	return append(c,
		// 应用目录下自备字体（容器部署最常用）
		"fonts/simfang.ttf",
		"/app/fonts/simfang.ttf",
		// 开源替代
		"/usr/share/fonts/truetype/wqy/wqy-microhei.ttf",
		"/usr/share/fonts/truetype/arphic/uming.ttf",
		"/app/fonts/NotoSansSC-Regular.ttf",
	)
}

// headCandidates 标题（黑体类）候选项。
func headCandidates() []string {
	var c []string
	if runtime.GOOS == "windows" {
		win := os.Getenv("WINDIR")
		if win == "" {
			win = `C:\Windows`
		}
		c = append(c,
			filepath.Join(win, "Fonts", "simhei.ttf"),
			filepath.Join(win, "Fonts", "msyh.ttf"),
		)
	}
	return append(c,
		"fonts/simhei.ttf",
		"/app/fonts/simhei.ttf",
		"/usr/share/fonts/truetype/wqy/wqy-microhei.ttf",
		"/app/fonts/NotoSansSC-Bold.ttf",
	)
}
