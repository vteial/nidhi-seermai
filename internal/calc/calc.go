// Package calc evaluates single-line arithmetic expressions for the calculator
// using exact base-10 integer math at six decimal places.
package calc

import (
	"fmt"
	"math/big"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vteial/nidhi-seermai/internal/money"
)

const (
	decimalPlaces = 6
	scale         = 1_000_000
	paiseScale    = 10_000
	pctScale      = 100
	maxLineChars  = 200
	maxParenDepth = 20
)

var (
	bigOne         = big.NewInt(1)
	bigScale       = big.NewInt(scale)
	bigPaiseScale  = big.NewInt(paiseScale)
	bigPctScale    = big.NewInt(pctScale)
	bigPctMulScale = big.NewInt(pctScale * scale)
	maxScaled      = new(big.Int).Mul(big.NewInt(money.MaxMinor), bigPaiseScale)
)

// Code identifies a calculator evaluation error.
type Code string

const (
	CodeSyntax     Code = "syntax"
	CodeDivideZero Code = "divide_zero"
	CodeTooLarge   Code = "too_large"
)

// Error is returned by Eval when an expression cannot be evaluated.
// It never contains the raw expression text.
type Error struct {
	Code   Code
	Detail string
}

// Error returns a developer-facing message containing only the code and detail.
func (e *Error) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("calc: %s (%s)", e.Code, e.Detail)
	}
	return fmt.Sprintf("calc: %s", e.Code)
}

// Is allows matching calculator errors by Code with errors.Is.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	if !ok {
		return false
	}
	return e.Code == t.Code
}

func syntaxErr(detail string) error {
	return &Error{Code: CodeSyntax, Detail: detail}
}

func divZeroErr() error {
	return &Error{Code: CodeDivideZero, Detail: "division by zero"}
}

func tooLargeErr() error {
	return &Error{Code: CodeTooLarge, Detail: "value exceeds maximum"}
}

// Result holds the final rounded value of an evaluated line in integer paise.
type Result struct {
	Minor int64
}

// Eval parses and evaluates a single expression line with exact six-decimal
// integer arithmetic, rounding products, quotients, and additive percent steps
// half away from zero at the sixth place and rounding the final result half
// away from zero to paise. ans is the optional previous result in paise.
func Eval(expr string, ans *int64) (Result, error) {
	if !utf8.ValidString(expr) {
		return Result{}, syntaxErr("invalid utf-8")
	}
	if utf8.RuneCountInString(expr) > maxLineChars {
		return Result{}, syntaxErr("line too long")
	}

	tokens, err := tokenize(expr)
	if err != nil {
		return Result{}, err
	}
	if len(tokens) == 0 {
		return Result{}, syntaxErr("empty expression")
	}

	root, err := parse(tokens, ans != nil)
	if err != nil {
		return Result{}, err
	}

	val, err := evalNode(root, ans)
	if err != nil {
		return Result{}, err
	}

	minorBig, err := divRoundHalfAway(val, bigPaiseScale)
	if err != nil {
		return Result{}, err
	}
	if !minorBig.IsInt64() {
		return Result{}, tooLargeErr()
	}
	minor := minorBig.Int64()
	if minor < -money.MaxMinor || minor > money.MaxMinor {
		return Result{}, tooLargeErr()
	}
	return Result{Minor: minor}, nil
}

func checkLimit(v *big.Int) error {
	abs := new(big.Int).Abs(v)
	if abs.Cmp(maxScaled) > 0 {
		return tooLargeErr()
	}
	return nil
}

func divRoundHalfAway(num, den *big.Int) (*big.Int, error) {
	if den.Sign() == 0 {
		return nil, divZeroErr()
	}
	neg := (num.Sign() < 0) != (den.Sign() < 0)
	absNum := new(big.Int).Abs(num)
	absDen := new(big.Int).Abs(den)
	q, r := new(big.Int).QuoRem(absNum, absDen, new(big.Int))
	twoR := new(big.Int).Lsh(r, 1)
	if twoR.Cmp(absDen) >= 0 {
		q.Add(q, bigOne)
	}
	if neg && q.Sign() != 0 {
		q.Neg(q)
	}
	return q, nil
}

type tokKind int

const (
	tokNum tokKind = iota
	tokAns
	tokPlus
	tokMinus
	tokMul
	tokDiv
	tokLParen
	tokRParen
	tokPercent
)

type token struct {
	kind tokKind
	val  *big.Int
}

func tokenize(expr string) ([]token, error) {
	var tokens []token
	i := 0
	for i < len(expr) {
		r, size := utf8.DecodeRuneInString(expr[i:])
		if unicode.IsSpace(r) {
			i += size
			continue
		}
		switch r {
		case '+':
			tokens = append(tokens, token{kind: tokPlus})
			i += size
		case '-', '−':
			tokens = append(tokens, token{kind: tokMinus})
			i += size
		case '*', '×':
			tokens = append(tokens, token{kind: tokMul})
			i += size
		case '/', '÷':
			tokens = append(tokens, token{kind: tokDiv})
			i += size
		case '(':
			tokens = append(tokens, token{kind: tokLParen})
			i += size
		case ')':
			tokens = append(tokens, token{kind: tokRParen})
			i += size
		case '%':
			tokens = append(tokens, token{kind: tokPercent})
			i += size
		case '₹':
			i += size
			for i < len(expr) {
				nr, nsize := utf8.DecodeRuneInString(expr[i:])
				if !unicode.IsSpace(nr) {
					break
				}
				i += nsize
			}
			if i >= len(expr) || !isNumStart(expr[i]) {
				return nil, syntaxErr("rupee sign without number")
			}
			val, next, err := scanNumber(expr, i)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, token{kind: tokNum, val: val})
			i = next
		default:
			if r < utf8.RuneSelf && isNumStart(byte(r)) {
				val, next, err := scanNumber(expr, i)
				if err != nil {
					return nil, err
				}
				tokens = append(tokens, token{kind: tokNum, val: val})
				i = next
			} else if isASCIILetter(r) {
				start := i
				for i < len(expr) && isASCIILetter(rune(expr[i])) {
					i++
				}
				word := expr[start:i]
				if word != "ans" {
					return nil, syntaxErr("unexpected identifier")
				}
				tokens = append(tokens, token{kind: tokAns})
			} else {
				return nil, syntaxErr("unexpected character")
			}
		}
	}
	return tokens, nil
}

func isNumStart(b byte) bool {
	return (b >= '0' && b <= '9') || b == '.'
}

func isNumChar(b byte) bool {
	return (b >= '0' && b <= '9') || b == '.' || b == ','
}

func isASCIILetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func scanNumber(s string, start int) (*big.Int, int, error) {
	i := start
	for i < len(s) && isNumChar(s[i]) {
		i++
	}
	val, err := parseNumber(s[start:i])
	if err != nil {
		return nil, 0, err
	}
	return val, i, nil
}

func parseNumber(raw string) (*big.Int, error) {
	dotIdx := strings.IndexByte(raw, '.')
	if dotIdx >= 0 && strings.IndexByte(raw[dotIdx+1:], '.') >= 0 {
		return nil, syntaxErr("multiple decimal points")
	}

	intPart := raw
	fracPart := ""
	if dotIdx >= 0 {
		intPart = raw[:dotIdx]
		fracPart = raw[dotIdx+1:]
	}

	if strings.ContainsRune(fracPart, ',') {
		return nil, syntaxErr("comma in fractional part")
	}
	if len(fracPart) > decimalPlaces {
		return nil, syntaxErr("more than six decimal places")
	}

	if strings.ContainsRune(intPart, ',') {
		if !validCommaGrouping(intPart) {
			return nil, syntaxErr("invalid comma grouping")
		}
	}

	var digits strings.Builder
	digits.Grow(len(intPart) + decimalPlaces)
	for i := 0; i < len(intPart); i++ {
		ch := intPart[i]
		if ch == ',' {
			continue
		}
		digits.WriteByte(ch)
	}
	intDigits := digits.String()
	if len(intDigits) == 0 && len(fracPart) == 0 {
		return nil, syntaxErr("number without digits")
	}

	intDigits = strings.TrimLeft(intDigits, "0")
	var scaled strings.Builder
	scaled.Grow(len(intDigits) + decimalPlaces)
	scaled.WriteString(intDigits)
	scaled.WriteString(fracPart)
	for i := len(fracPart); i < decimalPlaces; i++ {
		scaled.WriteByte('0')
	}
	out := strings.TrimLeft(scaled.String(), "0")
	if out == "" {
		return new(big.Int), nil
	}
	val, ok := new(big.Int).SetString(out, 10)
	if !ok {
		return nil, syntaxErr("invalid number")
	}
	return val, nil
}

func validCommaGrouping(intPart string) bool {
	groups := strings.Split(intPart, ",")
	if len(groups) < 2 {
		return true
	}
	for _, g := range groups {
		if len(g) == 0 {
			return false
		}
	}
	return validWesternGrouping(groups) || validIndianGrouping(groups)
}

func validWesternGrouping(groups []string) bool {
	if len(groups[0]) < 1 || len(groups[0]) > 3 {
		return false
	}
	for _, g := range groups[1:] {
		if len(g) != 3 {
			return false
		}
	}
	return true
}

func validIndianGrouping(groups []string) bool {
	last := len(groups) - 1
	if len(groups[0]) < 1 || len(groups[0]) > 2 {
		return false
	}
	for _, g := range groups[1:last] {
		if len(g) != 2 {
			return false
		}
	}
	return len(groups[last]) == 3
}

type exprNode interface {
	isExprNode()
}

type numNode struct{ val *big.Int }
type ansNode struct{}
type groupNode struct{ inner exprNode }
type negNode struct{ inner exprNode }
type pctNode struct{ inner exprNode }
type binNode struct {
	op    tokKind
	left  exprNode
	right exprNode
}

func (*numNode) isExprNode()   {}
func (*ansNode) isExprNode()   {}
func (*groupNode) isExprNode() {}
func (*negNode) isExprNode()   {}
func (*pctNode) isExprNode()   {}
func (*binNode) isExprNode()   {}

type parser struct {
	tokens []token
	pos    int
	depth  int
	hasAns bool
}

func opPrecedence(k tokKind) int {
	switch k {
	case tokPlus, tokMinus:
		return 1
	case tokMul, tokDiv:
		return 2
	default:
		return 0
	}
}

func parse(tokens []token, hasAns bool) (exprNode, error) {
	if len(tokens) == 0 {
		return nil, syntaxErr("empty expression")
	}
	p := &parser{tokens: tokens, hasAns: hasAns}

	var root exprNode
	var err error
	first := tokens[0].kind
	if opPrecedence(first) > 0 {
		if hasAns {
			root, err = p.parsePrecedence(&ansNode{}, 1)
		} else if first == tokMinus {
			root, err = p.parseExpr(1, true)
		} else {
			return nil, syntaxErr("leading operator without ans")
		}
	} else {
		root, err = p.parseExpr(1, true)
	}
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.tokens) {
		return nil, syntaxErr("unexpected trailing token")
	}
	return root, nil
}

func (p *parser) parseExpr(minPrec int, allowUnaryMinus bool) (exprNode, error) {
	left, err := p.parseUnary(allowUnaryMinus)
	if err != nil {
		return nil, err
	}
	return p.parsePrecedence(left, minPrec)
}

func (p *parser) parsePrecedence(left exprNode, minPrec int) (exprNode, error) {
	for p.pos < len(p.tokens) {
		op := p.tokens[p.pos].kind
		prec := opPrecedence(op)
		if prec < minPrec || prec == 0 {
			break
		}
		p.pos++
		allowNeg := op == tokMul || op == tokDiv
		right, err := p.parseUnary(allowNeg)
		if err != nil {
			return nil, err
		}
		for p.pos < len(p.tokens) && opPrecedence(p.tokens[p.pos].kind) > prec {
			right, err = p.parsePrecedence(right, prec+1)
			if err != nil {
				return nil, err
			}
		}
		left = &binNode{op: op, left: left, right: right}
	}
	return left, nil
}

func (p *parser) parseUnary(allowUnaryMinus bool) (exprNode, error) {
	if p.pos < len(p.tokens) && p.tokens[p.pos].kind == tokMinus {
		if !allowUnaryMinus {
			return nil, syntaxErr("unexpected unary minus")
		}
		p.pos++
		inner, err := p.parsePostfix()
		if err != nil {
			return nil, err
		}
		return &negNode{inner: inner}, nil
	}
	return p.parsePostfix()
}

func (p *parser) parsePostfix() (exprNode, error) {
	atom, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	if p.pos < len(p.tokens) && p.tokens[p.pos].kind == tokPercent {
		p.pos++
		return &pctNode{inner: atom}, nil
	}
	return atom, nil
}

func (p *parser) parseAtom() (exprNode, error) {
	if p.pos >= len(p.tokens) {
		return nil, syntaxErr("unexpected end of expression")
	}
	tok := p.tokens[p.pos]
	switch tok.kind {
	case tokNum:
		p.pos++
		return &numNode{val: tok.val}, nil
	case tokAns:
		if !p.hasAns {
			return nil, syntaxErr("ans without previous result")
		}
		p.pos++
		return &ansNode{}, nil
	case tokLParen:
		p.pos++
		p.depth++
		if p.depth > maxParenDepth {
			return nil, syntaxErr("parenthesis nesting too deep")
		}
		inner, err := p.parseExpr(1, true)
		if err != nil {
			return nil, err
		}
		if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != tokRParen {
			return nil, syntaxErr("missing closing parenthesis")
		}
		p.pos++
		p.depth--
		return &groupNode{inner: inner}, nil
	default:
		return nil, syntaxErr("expected number or group")
	}
}

func evalNode(n exprNode, ans *int64) (*big.Int, error) {
	switch node := n.(type) {
	case *numNode:
		v := new(big.Int).Set(node.val)
		if err := checkLimit(v); err != nil {
			return nil, err
		}
		return v, nil
	case *ansNode:
		v := new(big.Int).Mul(big.NewInt(*ans), bigPaiseScale)
		if err := checkLimit(v); err != nil {
			return nil, err
		}
		return v, nil
	case *groupNode:
		return evalNode(node.inner, ans)
	case *negNode:
		v, err := evalNode(node.inner, ans)
		if err != nil {
			return nil, err
		}
		v.Neg(v)
		if err := checkLimit(v); err != nil {
			return nil, err
		}
		return v, nil
	case *pctNode:
		v, err := evalNode(node.inner, ans)
		if err != nil {
			return nil, err
		}
		res, err := divRoundHalfAway(v, bigPctScale)
		if err != nil {
			return nil, err
		}
		if err := checkLimit(res); err != nil {
			return nil, err
		}
		return res, nil
	case *binNode:
		a, err := evalNode(node.left, ans)
		if err != nil {
			return nil, err
		}
		if node.op == tokPlus || node.op == tokMinus {
			if pn, ok := node.right.(*pctNode); ok {
				b, err := evalNode(pn.inner, ans)
				if err != nil {
					return nil, err
				}
				prod := new(big.Int).Mul(a, b)
				delta, err := divRoundHalfAway(prod, bigPctMulScale)
				if err != nil {
					return nil, err
				}
				if err := checkLimit(delta); err != nil {
					return nil, err
				}
				var res *big.Int
				if node.op == tokPlus {
					res = new(big.Int).Add(a, delta)
				} else {
					res = new(big.Int).Sub(a, delta)
				}
				if err := checkLimit(res); err != nil {
					return nil, err
				}
				return res, nil
			}
		}
		b, err := evalNode(node.right, ans)
		if err != nil {
			return nil, err
		}
		var res *big.Int
		switch node.op {
		case tokPlus:
			res = new(big.Int).Add(a, b)
		case tokMinus:
			res = new(big.Int).Sub(a, b)
		case tokMul:
			res, err = divRoundHalfAway(new(big.Int).Mul(a, b), bigScale)
			if err != nil {
				return nil, err
			}
		case tokDiv:
			if b.Sign() == 0 {
				return nil, divZeroErr()
			}
			res, err = divRoundHalfAway(new(big.Int).Mul(a, bigScale), b)
			if err != nil {
				return nil, err
			}
		default:
			return nil, syntaxErr("unknown operator")
		}
		if err := checkLimit(res); err != nil {
			return nil, err
		}
		return res, nil
	default:
		return nil, syntaxErr("unknown node")
	}
}
