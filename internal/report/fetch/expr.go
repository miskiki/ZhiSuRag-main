package fetch

import (
	"fmt"
	"strconv"
	"strings"
)

// 派生字段的计算式语法：
//
//	{四类人员涉及户数} / {总户数} * 100
//
// 字段引用用花括号包起来——中文字段名与普通文本没有词边界，
// 不加定界符就无法判断「总户数」到哪里结束。
// 支持 + - * / 与括号，按常规优先级求值。

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokNum
	tokField
	tokOp
)

type token struct {
	kind tokenKind
	num  float64
	text string // 字段名或运算符
}

type lexer struct {
	src string
	pos int
}

func (l *lexer) next() (token, error) {
	for l.pos < len(l.src) && (l.src[l.pos] == ' ' || l.src[l.pos] == '\t') {
		l.pos++
	}
	if l.pos >= len(l.src) {
		return token{kind: tokEOF}, nil
	}

	c := l.src[l.pos]

	if c == '{' {
		end := strings.IndexByte(l.src[l.pos:], '}')
		if end < 0 {
			return token{}, fmt.Errorf("计算式缺少右花括号: %q", l.src[l.pos:])
		}
		name := strings.TrimSpace(l.src[l.pos+1 : l.pos+end])
		if name == "" {
			return token{}, fmt.Errorf("计算式存在空字段引用")
		}
		l.pos += end + 1
		return token{kind: tokField, text: name}, nil
	}

	if strings.ContainsRune("+-*/()", rune(c)) {
		l.pos++
		return token{kind: tokOp, text: string(c)}, nil
	}

	start := l.pos
	for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '.') {
		l.pos++
	}
	if start == l.pos {
		return token{}, fmt.Errorf("计算式含无法识别的字符 %q（位置 %d）", string(c), start)
	}
	v, err := strconv.ParseFloat(l.src[start:l.pos], 64)
	if err != nil {
		return token{}, fmt.Errorf("计算式数字 %q 非法: %w", l.src[start:l.pos], err)
	}
	return token{kind: tokNum, num: v}, nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// parser 是递归下降求值器，边解析边计算，不建语法树。
type parser struct {
	lex     lexer
	tok     token
	resolve func(string) (float64, bool)
}

// evalExpr 计算表达式。resolve 负责把字段名解析成数值，
// 返回 false 表示该字段缺失——缺失会沿表达式向上传播为错误，
// 而不是当成 0 参与计算（那会产出看起来合理的错数）。
func evalExpr(expr string, resolve func(string) (float64, bool)) (float64, error) {
	p := &parser{lex: lexer{src: expr}, resolve: resolve}
	if err := p.advance(); err != nil {
		return 0, err
	}
	v, err := p.expr()
	if err != nil {
		return 0, err
	}
	if p.tok.kind != tokEOF {
		return 0, fmt.Errorf("计算式存在多余内容: %q", p.tok.text)
	}
	return v, nil
}

func (p *parser) advance() error {
	t, err := p.lex.next()
	if err != nil {
		return err
	}
	p.tok = t
	return nil
}

func (p *parser) expr() (float64, error) {
	left, err := p.term()
	if err != nil {
		return 0, err
	}
	for p.tok.kind == tokOp && (p.tok.text == "+" || p.tok.text == "-") {
		op := p.tok.text
		if err := p.advance(); err != nil {
			return 0, err
		}
		right, err := p.term()
		if err != nil {
			return 0, err
		}
		if op == "+" {
			left += right
		} else {
			left -= right
		}
	}
	return left, nil
}

func (p *parser) term() (float64, error) {
	left, err := p.factor()
	if err != nil {
		return 0, err
	}
	for p.tok.kind == tokOp && (p.tok.text == "*" || p.tok.text == "/") {
		op := p.tok.text
		if err := p.advance(); err != nil {
			return 0, err
		}
		right, err := p.factor()
		if err != nil {
			return 0, err
		}
		if op == "*" {
			left *= right
			continue
		}
		if right == 0 {
			return 0, fmt.Errorf("计算式出现除以零")
		}
		left /= right
	}
	return left, nil
}

func (p *parser) factor() (float64, error) {
	switch p.tok.kind {
	case tokNum:
		v := p.tok.num
		return v, p.advance()

	case tokField:
		name := p.tok.text
		v, ok := p.resolve(name)
		if !ok {
			return 0, fmt.Errorf("字段 %q 没有取到值", name)
		}
		return v, p.advance()

	case tokOp:
		switch p.tok.text {
		case "(":
			if err := p.advance(); err != nil {
				return 0, err
			}
			v, err := p.expr()
			if err != nil {
				return 0, err
			}
			if p.tok.kind != tokOp || p.tok.text != ")" {
				return 0, fmt.Errorf("计算式缺少右括号")
			}
			return v, p.advance()
		case "-":
			if err := p.advance(); err != nil {
				return 0, err
			}
			v, err := p.factor()
			return -v, err
		}
	}
	return 0, fmt.Errorf("计算式在此处不完整: %q", p.tok.text)
}
