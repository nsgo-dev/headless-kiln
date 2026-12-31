package expr

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Program is an expression compiled once to be evaluated many times, as over the vertices of a mesh. Its grammar is Eval's with the comparisons < <= > >= == !=, which give 1 or 0, &&, ||, ! and the conditional c ? a : b, where any number but 0 is true. An evaluation reports no errors: a division by zero or the square root of a negative number gives an infinite or not-a-number value, which a conditional can leave out, so the caller checks the result.
type Program struct {
	ops  []op
	vars []int
}

// Fn is a function a Program can call beside the built-in ones: between Min and Max arguments, any number from Min up when Max is negative. Eval must not keep args.
type Fn struct {
	Min, Max int
	Eval     func(args []float64) float64
}

// Error is an expression NewProgram refuses: where in it the error is, and what is wrong.
type Error struct {
	Src string
	// Column is the 1-based column of the first character of what is wrong.
	Column int
	Msg    string
	// Unknown is the name an unknown name or function error is about, and Function says that it was called.
	Unknown  string
	Function bool
}

func (e *Error) Error() string { return fmt.Sprintf("column %d: %s", e.Column, e.Msg) }

type opKind uint8

const (
	opNum opKind = iota
	opVar
	opAdd
	opSub
	opMul
	opDiv
	opMod
	opPow
	opNeg
	opNot
	opLess
	opLessEq
	opGreater
	opGreaterEq
	opEq
	opNotEq
	opAnd
	opOr
	opIf
	opCall
)

type op struct {
	kind opKind
	num  float64
	n    int
	fn   func([]float64) float64
}

var opTokens = map[string]opKind{"+": opAdd, "-": opSub, "*": opMul, "/": opDiv, "%": opMod, "^": opPow, "neg": opNeg, "!": opNot, "<": opLess, "<=": opLessEq, ">": opGreater, ">=": opGreaterEq, "==": opEq, "!=": opNotEq, "&&": opAnd, "||": opOr, "?:": opIf}

// builtin evaluates each function of Funcs.
var builtin = map[string]func(a []float64) float64{
	"sin": func(a []float64) float64 { return math.Sin(a[0]) }, "cos": func(a []float64) float64 { return math.Cos(a[0]) }, "tan": func(a []float64) float64 { return math.Tan(a[0]) },
	"asin": func(a []float64) float64 { return math.Asin(a[0]) }, "acos": func(a []float64) float64 { return math.Acos(a[0]) }, "atan": func(a []float64) float64 { return math.Atan(a[0]) },
	"atan2": func(a []float64) float64 { return math.Atan2(a[0], a[1]) }, "sqrt": func(a []float64) float64 { return math.Sqrt(a[0]) }, "abs": func(a []float64) float64 { return math.Abs(a[0]) },
	"floor": func(a []float64) float64 { return math.Floor(a[0]) }, "ceil": func(a []float64) float64 { return math.Ceil(a[0]) }, "round": func(a []float64) float64 { return math.Round(a[0]) },
	"deg": func(a []float64) float64 { return a[0] * math.Pi / 180 }, "rad": func(a []float64) float64 { return a[0] * 180 / math.Pi },
	"pow": func(a []float64) float64 { return math.Pow(a[0], a[1]) }, "hypot": func(a []float64) float64 { return math.Hypot(a[0], a[1]) },
	"clamp": func(a []float64) float64 { return math.Max(a[1], math.Min(a[2], a[0])) },
	"min":   func(a []float64) float64 { return slices.Min(a) }, "max": func(a []float64) float64 { return slices.Max(a) },
}

// NewProgram compiles src over variables named names, whose values Eval takes in the same order, and the functions of funcs. An error is an *Error.
func NewProgram(src string, names []string, funcs map[string]Fn) (*Program, error) {
	vars := make(map[string]float64, len(names))
	index := make(map[string]int, len(names))
	for i, n := range names {
		vars[n], index[n] = 1, i
	}
	call := func(name string, args []float64) (float64, bool, error) {
		f, ok := funcs[name]
		if !ok {
			return 0, false, nil
		}
		if n := len(args); n < f.Min || f.Max >= 0 && n > f.Max {
			want := strconv.Itoa(f.Min)
			switch {
			case f.Max < 0:
				want = "at least " + want
			case f.Max > f.Min:
				want += " to " + strconv.Itoa(f.Max)
			}
			return 0, true, fmt.Errorf("function %s expects %s argument(s), got %d", name, want, n)
		}
		return 1, true, nil
	}
	lead := len(src) - len(strings.TrimLeft(src, " \t\r\n"))
	prog := []any{}
	p := &exprParser{src: strings.TrimSpace(src), vars: vars, funcs: call, check: true, prog: &prog, logic: true}
	fail := func(err error) error {
		e := &Error{Src: src, Column: lead + p.at + 1, Msg: err.Error(), Unknown: p.bad}
		if p.bad != "" {
			e.Function = strings.HasPrefix(e.Msg, "unknown function")
		}
		return e
	}
	if p.src == "" {
		return nil, fail(fmt.Errorf("empty expression"))
	}
	if _, err := p.parse(src); err != nil {
		return nil, fail(err)
	}
	out := &Program{}
	for _, tok := range prog {
		switch t := tok.(type) {
		case float64:
			out.ops = append(out.ops, op{kind: opNum, num: t})
		case string:
			if k, ok := opTokens[t]; ok {
				out.ops = append(out.ops, op{kind: k})
			} else if name, ok := strings.CutPrefix(t, "$"); ok {
				i := index[name]
				out.ops = append(out.ops, op{kind: opVar, n: i})
				if !slices.Contains(out.vars, i) {
					out.vars = append(out.vars, i)
				}
			} else {
				name, count, _ := strings.Cut(t, "/")
				n, _ := strconv.Atoi(count)
				fn := builtin[name]
				if fn == nil {
					fn = funcs[name].Eval
				}
				out.ops = append(out.ops, op{kind: opCall, n: n, fn: fn})
			}
		}
	}
	slices.Sort(out.vars)
	return out, nil
}

// Uses returns the indices of the variables p reads, in order.
func (p *Program) Uses() []int { return p.vars }

// Eval evaluates p over vars, in the order of the names p was compiled with. stack is scratch space the caller keeps between calls, which Eval grows as it needs; calls that run at the same time need one each.
func (p *Program) Eval(vars []float64, stack *[]float64) float64 {
	s := (*stack)[:0]
	for i := range p.ops {
		o := &p.ops[i]
		n := len(s)
		switch o.kind {
		case opNum:
			s = append(s, o.num)
			continue
		case opVar:
			s = append(s, vars[o.n])
			continue
		case opNeg:
			s[n-1] = -s[n-1]
			continue
		case opNot:
			s[n-1] = truth(s[n-1] == 0)
			continue
		case opIf:
			if s[n-3] != 0 {
				s[n-3] = s[n-2]
			} else {
				s[n-3] = s[n-1]
			}
			s = s[:n-2]
			continue
		case opCall:
			v := o.fn(s[n-o.n:])
			s = append(s[:n-o.n], v)
			continue
		}
		a, b := s[n-2], s[n-1]
		s = s[:n-1]
		switch o.kind {
		case opAdd:
			a += b
		case opSub:
			a -= b
		case opMul:
			a *= b
		case opDiv:
			a /= b
		case opMod:
			a = math.Mod(a, b)
		case opPow:
			a = math.Pow(a, b)
		default:
			a = compare(o.kind, a, b)
		}
		s[n-2] = a
	}
	*stack = s
	return s[0]
}

func compare(k opKind, a, b float64) float64 {
	switch k {
	case opLess:
		return truth(a < b)
	case opLessEq:
		return truth(a <= b)
	case opGreater:
		return truth(a > b)
	case opGreaterEq:
		return truth(a >= b)
	case opEq:
		return truth(a == b)
	case opNotEq:
		return truth(a != b)
	case opAnd:
		return truth(a != 0 && b != 0)
	}
	return truth(a != 0 || b != 0)
}

func truth(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// parseConditional parses c ? a : b, or what binds tighter.
func (p *exprParser) parseConditional(depth int) (float64, error) {
	if depth > maxExprDepth {
		return 0, fmt.Errorf("expression nesting too deep")
	}
	v, err := p.parseLogic(depth+1, 0)
	if err != nil {
		return 0, err
	}
	p.skipWS()
	if p.pos >= len(p.src) || p.src[p.pos] != '?' {
		return v, nil
	}
	p.pos++
	if _, err := p.parseConditional(depth + 1); err != nil {
		return 0, err
	}
	p.skipWS()
	p.at = p.pos
	if p.pos >= len(p.src) || p.src[p.pos] != ':' {
		return 0, fmt.Errorf("missing ':' of a conditional c ? a : b")
	}
	p.pos++
	if _, err := p.parseConditional(depth + 1); err != nil {
		return 0, err
	}
	p.emit("?:")
	return 1, nil
}

// logicLevels are the operators parseLogic parses, from the ones that bind loosest, each before the ones it starts with.
var logicLevels = [][]string{{"||"}, {"&&"}, {"<=", ">=", "==", "!=", "<", ">"}}

// parseLogic parses the operators of level and those that bind tighter.
func (p *exprParser) parseLogic(depth, level int) (float64, error) {
	if level == len(logicLevels) {
		return p.parseAddSub(depth)
	}
	v, err := p.parseLogic(depth, level+1)
	for err == nil {
		p.skipWS()
		found := ""
		for _, o := range logicLevels[level] {
			if strings.HasPrefix(p.src[p.pos:], o) {
				found = o
				break
			}
		}
		if found == "" {
			if p.pos < len(p.src) && p.src[p.pos] == '=' {
				p.at = p.pos
				return 0, fmt.Errorf("a single '=' in an expression: write == to compare")
			}
			return v, nil
		}
		p.pos += len(found)
		_, err = p.parseLogic(depth, level+1)
		p.emit(found)
		v = 1
	}
	return 0, err
}
