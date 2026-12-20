package calc

import (
	"errors"
	"fmt"
	"math/big"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/vteial/nidhi-seermai/internal/money"
)

// refEvaluator is an independent reference evaluator built on *big.Rat.
// It applies the same rounding rules: products and quotients rounded half away
// from zero at six decimal places, final value rounded half away from zero at
// two decimal places, and magnitude limited to money.MaxMinor paise at each step.
type refEvaluator struct {
	s   string
	pos int
}

var (
	refMax = big.NewRat(money.MaxMinor, 100)
	ref1e6 = big.NewInt(1_000_000)
	ref1e2 = big.NewInt(100)
)

func refEval(expr string) (int64, Code, error) {
	re := &refEvaluator{s: expr}
	val, code, err := re.parseAddSub(true)
	if err != nil {
		return 0, code, err
	}
	re.skipSpaces()
	if re.pos != len(re.s) {
		return 0, CodeSyntax, errors.New("trailing input")
	}
	paise := ratRoundHalfAwayInt(val, ref1e2)
	if !paise.IsInt64() {
		return 0, CodeTooLarge, errors.New("overflow")
	}
	minor := paise.Int64()
	if minor < -money.MaxMinor || minor > money.MaxMinor {
		return 0, CodeTooLarge, errors.New("too large")
	}
	return minor, "", nil
}

func refEvalExactAddSub(expr string) (int64, Code, error) {
	re := &refEvaluator{s: expr}
	val, code, err := re.parseAddSub(false)
	if err != nil {
		return 0, code, err
	}
	re.skipSpaces()
	if re.pos != len(re.s) {
		return 0, CodeSyntax, errors.New("trailing input")
	}
	paise := ratRoundHalfAwayInt(val, ref1e2)
	if !paise.IsInt64() {
		return 0, CodeTooLarge, errors.New("overflow")
	}
	minor := paise.Int64()
	if minor < -money.MaxMinor || minor > money.MaxMinor {
		return 0, CodeTooLarge, errors.New("too large")
	}
	return minor, "", nil
}

func refCheckLimit(v *big.Rat) (Code, error) {
	abs := new(big.Rat).Abs(v)
	if abs.Cmp(refMax) > 0 {
		return CodeTooLarge, errors.New("too large")
	}
	return "", nil
}

func ratRoundHalfAwayInt(r *big.Rat, factor *big.Int) *big.Int {
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(factor))
	num := new(big.Int).Set(scaled.Num())
	den := new(big.Int).Set(scaled.Denom())
	neg := num.Sign() < 0
	if neg {
		num.Neg(num)
	}
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	if new(big.Int).Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg && q.Sign() != 0 {
		q.Neg(q)
	}
	return q
}

func ratRoundHalfAway6(r *big.Rat) *big.Rat {
	rounded := ratRoundHalfAwayInt(r, ref1e6)
	return new(big.Rat).SetFrac(rounded, ref1e6)
}

func (r *refEvaluator) skipSpaces() {
	for r.pos < len(r.s) && r.s[r.pos] == ' ' {
		r.pos++
	}
}

func (r *refEvaluator) parseAddSub(checkLimits bool) (*big.Rat, Code, error) {
	left, code, err := r.parseMulDiv(checkLimits)
	if err != nil {
		return nil, code, err
	}
	for {
		r.skipSpaces()
		if r.pos >= len(r.s) {
			break
		}
		op := r.s[r.pos]
		if op != '+' && op != '-' {
			break
		}
		r.pos++
		right, code, err := r.parseMulDiv(checkLimits)
		if err != nil {
			return nil, code, err
		}
		if op == '+' {
			left = new(big.Rat).Add(left, right)
		} else {
			left = new(big.Rat).Sub(left, right)
		}
		if checkLimits {
			if code, err := refCheckLimit(left); err != nil {
				return nil, code, err
			}
		}
	}
	return left, "", nil
}

func (r *refEvaluator) parseMulDiv(checkLimits bool) (*big.Rat, Code, error) {
	left, code, err := r.parseAtom(checkLimits)
	if err != nil {
		return nil, code, err
	}
	for {
		r.skipSpaces()
		if r.pos >= len(r.s) {
			break
		}
		op := r.s[r.pos]
		if op != '*' && op != '/' {
			break
		}
		r.pos++
		right, code, err := r.parseAtom(checkLimits)
		if err != nil {
			return nil, code, err
		}
		if op == '*' {
			left = ratRoundHalfAway6(new(big.Rat).Mul(left, right))
		} else {
			if right.Sign() == 0 {
				return nil, CodeDivideZero, errors.New("divide zero")
			}
			left = ratRoundHalfAway6(new(big.Rat).Quo(left, right))
		}
		if checkLimits {
			if code, err := refCheckLimit(left); err != nil {
				return nil, code, err
			}
		}
	}
	return left, "", nil
}

func (r *refEvaluator) parseAtom(checkLimits bool) (*big.Rat, Code, error) {
	r.skipSpaces()
	if r.pos >= len(r.s) {
		return nil, CodeSyntax, errors.New("eof")
	}
	if r.s[r.pos] == '(' {
		r.pos++
		val, code, err := r.parseAddSub(checkLimits)
		if err != nil {
			return nil, code, err
		}
		r.skipSpaces()
		if r.pos >= len(r.s) || r.s[r.pos] != ')' {
			return nil, CodeSyntax, errors.New("missing )")
		}
		r.pos++
		return val, "", nil
	}
	start := r.pos
	for r.pos < len(r.s) && ((r.s[r.pos] >= '0' && r.s[r.pos] <= '9') || r.s[r.pos] == '.') {
		r.pos++
	}
	if r.pos == start {
		return nil, CodeSyntax, errors.New("expected number")
	}
	v, ok := new(big.Rat).SetString(r.s[start:r.pos])
	if !ok {
		return nil, CodeSyntax, errors.New("bad rat")
	}
	if checkLimits {
		if code, err := refCheckLimit(v); err != nil {
			return nil, code, err
		}
	}
	return v, "", nil
}

func randomOperand(rng *rand.Rand) string {
	whole := rng.IntN(10000)
	decs := rng.IntN(5) // 0..4 decimal places
	if decs == 0 {
		return fmt.Sprintf("%d", whole)
	}
	mod := 1
	for range decs {
		mod *= 10
	}
	frac := rng.IntN(mod)
	return fmt.Sprintf("%d.%0*d", whole, decs, frac)
}

func randomExpr(rng *rand.Rand, ops []byte, depth, maxDepth int) string {
	if depth >= maxDepth || rng.IntN(3) == 0 {
		return randomOperand(rng)
	}
	terms := 2 + rng.IntN(3) // 2..4 terms per level
	var b strings.Builder
	for i := range terms {
		if i > 0 {
			b.WriteByte(' ')
			b.WriteByte(ops[rng.IntN(len(ops))])
			b.WriteByte(' ')
		}
		if depth+1 < maxDepth && rng.IntN(4) == 0 {
			b.WriteByte('(')
			b.WriteString(randomExpr(rng, ops, depth+1, maxDepth))
			b.WriteByte(')')
		} else {
			b.WriteString(randomOperand(rng))
		}
	}
	return b.String()
}

func TestEvalMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261220, 100))
	ops := []byte{'+', '-', '*', '/'}

	const targetOK = 5000
	checkedOK := 0
	checkedTooLarge := 0

	for checkedOK < targetOK {
		expr := randomExpr(rng, ops, 0, 3)
		if len(expr) > maxLineChars {
			continue
		}
		want, wantCode, refErr := refEval(expr)
		if refErr != nil && wantCode == CodeDivideZero {
			continue
		}
		got, err := Eval(expr, nil)
		if refErr != nil {
			if wantCode == CodeTooLarge {
				var ce *Error
				if !errors.As(err, &ce) || ce.Code != CodeTooLarge {
					t.Fatalf("expr %q: got (%d, %v), want %q", expr, got.Minor, err, CodeTooLarge)
				}
				checkedTooLarge++
				continue
			}
			t.Fatalf("reference error for generated expr %q: %q %v", expr, wantCode, refErr)
		}
		if err != nil {
			t.Fatalf("expr %q: unexpected error %v (ref=%d)", expr, err, want)
		}
		if got.Minor != want {
			t.Fatalf("expr %q: Eval=%d != ref=%d", expr, got.Minor, want)
		}
		checkedOK++
	}
	t.Logf("matched %d ok expressions and %d too_large expressions", checkedOK, checkedTooLarge)
}

func TestEvalAddSubExactRat(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261220, 200))
	ops := []byte{'+', '-'}

	const target = 1000
	checked := 0
	for checked < target {
		expr := randomExpr(rng, ops, 0, 3)
		if len(expr) > maxLineChars {
			continue
		}
		want, wantCode, refErr := refEvalExactAddSub(expr)
		if refErr != nil {
			if wantCode == CodeTooLarge {
				continue
			}
			t.Fatalf("reference error for add/sub expr %q: %q %v", expr, wantCode, refErr)
		}
		got, err := Eval(expr, nil)
		if err != nil {
			t.Fatalf("add/sub expr %q: unexpected error %v (ref=%d)", expr, err, want)
		}
		if got.Minor != want {
			t.Fatalf("add/sub expr %q: Eval=%d != exact=%d", expr, got.Minor, want)
		}
		checked++
	}
	t.Logf("matched %d add/sub expressions against exact big.Rat", checked)
}

func FuzzEval(f *testing.F) {
	for _, tc := range evalTableCases {
		f.Add(tc.expr, tc.hasAns, tc.ans)
	}
	f.Fuzz(func(t *testing.T, expr string, hasAns bool, ans int64) {
		var ansPtr *int64
		if hasAns {
			ansPtr = &ans
		}
		res, err := Eval(expr, ansPtr)
		if err == nil {
			if res.Minor < -money.MaxMinor || res.Minor > money.MaxMinor {
				t.Fatalf("Eval(%q, hasAns=%v, ans=%d) out of range: %d", expr, hasAns, ans, res.Minor)
			}
			return
		}
		var ce *Error
		if !errors.As(err, &ce) {
			t.Fatalf("Eval(%q) returned non-*calc.Error: %T (%v)", expr, err, err)
		}
		switch ce.Code {
		case CodeSyntax, CodeDivideZero, CodeTooLarge:
		default:
			t.Fatalf("Eval(%q) returned unknown error code %q", expr, ce.Code)
		}
	})
}
