package body

import (
	"regexp"
	"strings"
)

var reportGenerationRE = regexp.MustCompile(`(?i)(生成|撰写|编写|编制|起草|出具|形成|做.{0,8}(报告|分析)|(?:写|做|来|给我|输出|整理)(?:出)?[一两]份.{0,32}报告|报告.{0,4}(做|写|来)一份|帮.{0,8}写|写.{0,8}(报告|分析)|write|generate|draft|prepare|create)`)
var reportNounRE = regexp.MustCompile(`(?i)(报告|report)`)
var reportNegativeRE = regexp.MustCompile(`(?i)(不要|别|无需|不需要|不用|勿|do not|don't|without).{0,12}(生成|写|编制|报告|report|generate|write)`)
var reportConceptRE = regexp.MustCompile(`(?i)(是什么|什么意思|有什么区别|有哪些区别|what is|difference|^(请|请你|麻烦你)?\s*(解释|说明.{0,8}(含义|定义)|explain))`)
var reportQuotedRE = regexp.MustCompile("“[^”]*”|\"[^\"]*\"|‘[^’]*’|'[^'\\r\\n]*'|「[^」]*」|『[^』]*』")
var reportFencedRE = regexp.MustCompile("(?s)```.*?```|~~~.*?~~~")
var reportClauseRE = regexp.MustCompile(`[，。；！？\n,;.!?]+`)

// IsReportRequest is shared by live routing and conservative history hydration.
func IsReportRequest(query string) bool {
	clean := reportFencedRE.ReplaceAllString(query, "")
	clean = reportQuotedRE.ReplaceAllStringFunc(clean, func(quoted string) string {
		if reportGenerationRE.MatchString(quoted) {
			return ""
		}
		return quoted
	})
	for _, clause := range reportClauseRE.Split(clean, -1) {
		clause = strings.TrimSpace(clause)
		if reportNegativeRE.MatchString(clause) || reportConceptRE.MatchString(clause) {
			continue
		}
		if reportNounRE.MatchString(clause) && reportGenerationRE.MatchString(clause) {
			return true
		}
	}
	return false
}
