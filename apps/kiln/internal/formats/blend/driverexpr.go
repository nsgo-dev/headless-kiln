package blend

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// The subset of Python driver expressions Blender evaluates itself, without Python, as the manual's Simple Expressions lists it: decimal literals, the variables, frame, pi, True and False; + - * /, comparisons (chained as in Python), and, or, not and the conditional expression; and the functions min, max, radians, degrees, abs, fabs, floor, ceil, trunc, round, int, sin, cos, tan, asin, acos, atan, atan2, exp, log, sqrt, pow, fmod, lerp, clamp and smoothstep. Anything else is an error, which the driver reports.

// exprNode is a parsed expression, evaluated over the variables by name.
type exprNode func(vars map[string]float64) (float64, error)

// parseDriverExpr parses src, a simple driver expression.
func parseDriverExpr(src string) (exprNode, error) {
	toks, err := lexDriverExpr(src)
	if err != nil {
		return nil, err
	}
	p := &exprParse{toks: toks}
	n, err := p.ternary()
	if err != nil {
		return nil, err
	}
	if p.i < len(p.toks) {
		return nil, fmt.Errorf("unexpected %q", p.toks[p.i])
	}
	return n, nil
}

func lexDriverExpr(src string) ([]string, error) {
	var out []string
	for i := 0; i < len(src); {
		c := rune(src[i])
		switch {
		case c == ' ' || c == '\t':
			i++
		case unicode.IsDigit(c) || (c == '.' && i+1 < len(src) && unicode.IsDigit(rune(src[i+1]))):
			j := i
			for j < len(src) && (unicode.IsDigit(rune(src[j])) || src[j] == '.') {
				j++
			}
			if j < len(src) && (src[j] == 'e' || src[j] == 'E') {
				j++
				if j < len(src) && (src[j] == '+' || src[j] == '-') {
					j++
				}
				for j < len(src) && unicode.IsDigit(rune(src[j])) {
					j++
				}
			}
			out = append(out, src[i:j])
			i = j
		case c == '_' || (c < 128 && unicode.IsLetter(c)):
			j := i
			for j < len(src) && (src[j] == '_' || (src[j] < 128 && (unicode.IsLetter(rune(src[j])) || unicode.IsDigit(rune(src[j]))))) {
				j++
			}
			out = append(out, src[i:j])
			i = j
		default:
			two := ""
			if i+1 < len(src) {
				two = src[i : i+2]
			}
			switch two {
			case "==", "!=", "<=", ">=":
				out = append(out, two)
				i += 2
				continue
			case "**", "//":
				return nil, fmt.Errorf("the operator %s is not a simple expression", two)
			}
			if !strings.ContainsRune("+-*/<>(),", c) {
				return nil, fmt.Errorf("%q is not part of a simple expression", c)
			}
			out = append(out, string(c))
			i++
		}
	}
	return out, nil
}

type exprParse struct {
	toks []string
	i    int
}

func (p *exprParse) peek() string {
	if p.i < len(p.toks) {
		return p.toks[p.i]
	}
	return ""
}

func (p *exprParse) eat(t string) bool {
	if p.peek() == t {
		p.i++
		return true
	}
	return false
}

func truth(v float64) float64 {
	if v != 0 {
		return 1
	}
	return 0
}

// ternary parses a conditional expression, Python's "a if cond else b".
func (p *exprParse) ternary() (exprNode, error) {
	a, err := p.or()
	if err != nil || !p.eat("if") {
		return a, err
	}
	cond, err := p.or()
	if err != nil {
		return nil, err
	}
	if !p.eat("else") {
		return nil, fmt.Errorf("a conditional expression needs else")
	}
	b, err := p.ternary()
	if err != nil {
		return nil, err
	}
	return func(v map[string]float64) (float64, error) {
		c, err := cond(v)
		if err != nil {
			return 0, err
		}
		if c != 0 {
			return a(v)
		}
		return b(v)
	}, nil
}

// or and and return the operand that decides, as Python does.
func (p *exprParse) or() (exprNode, error) {
	a, err := p.and()
	for err == nil && p.eat("or") {
		var b exprNode
		if b, err = p.and(); err == nil {
			l := a
			a = func(v map[string]float64) (float64, error) {
				x, err := l(v)
				if err != nil || x != 0 {
					return x, err
				}
				return b(v)
			}
		}
	}
	return a, err
}

func (p *exprParse) and() (exprNode, error) {
	a, err := p.not()
	for err == nil && p.eat("and") {
		var b exprNode
		if b, err = p.not(); err == nil {
			l := a
			a = func(v map[string]float64) (float64, error) {
				x, err := l(v)
				if err != nil || x == 0 {
					return x, err
				}
				return b(v)
			}
		}
	}
	return a, err
}

func (p *exprParse) not() (exprNode, error) {
	if !p.eat("not") {
		return p.compare()
	}
	a, err := p.not()
	if err != nil {
		return nil, err
	}
	return func(v map[string]float64) (float64, error) {
		x, err := a(v)
		return 1 - truth(x), err
	}, nil
}

// compare parses comparisons, chained as in Python: a < b < c is a < b and b < c.
func (p *exprParse) compare() (exprNode, error) {
	first, err := p.sum()
	if err != nil {
		return nil, err
	}
	var ops []string
	operands := []exprNode{first}
	for {
		op := p.peek()
		if op != "==" && op != "!=" && op != "<" && op != "<=" && op != ">" && op != ">=" {
			break
		}
		p.i++
		b, err := p.sum()
		if err != nil {
			return nil, err
		}
		ops, operands = append(ops, op), append(operands, b)
	}
	if len(ops) == 0 {
		return first, nil
	}
	return func(v map[string]float64) (float64, error) {
		a, err := operands[0](v)
		if err != nil {
			return 0, err
		}
		for i, op := range ops {
			b, err := operands[i+1](v)
			if err != nil {
				return 0, err
			}
			var ok bool
			switch op {
			case "==":
				ok = a == b
			case "!=":
				ok = a != b
			case "<":
				ok = a < b
			case "<=":
				ok = a <= b
			case ">":
				ok = a > b
			case ">=":
				ok = a >= b
			}
			if !ok {
				return 0, nil
			}
			a = b
		}
		return 1, nil
	}, nil
}

func (p *exprParse) sum() (exprNode, error) {
	a, err := p.product()
	for err == nil && (p.peek() == "+" || p.peek() == "-") {
		op := p.toks[p.i]
		p.i++
		var b exprNode
		if b, err = p.product(); err == nil {
			a = binaryOp(a, b, func(x, y float64) (float64, error) {
				if op == "+" {
					return x + y, nil
				}
				return x - y, nil
			})
		}
	}
	return a, err
}

func (p *exprParse) product() (exprNode, error) {
	a, err := p.unary()
	for err == nil && (p.peek() == "*" || p.peek() == "/") {
		op := p.toks[p.i]
		p.i++
		var b exprNode
		if b, err = p.unary(); err == nil {
			a = binaryOp(a, b, func(x, y float64) (float64, error) {
				if op == "*" {
					return x * y, nil
				}
				if y == 0 {
					return 0, fmt.Errorf("division by zero")
				}
				return x / y, nil
			})
		}
	}
	return a, err
}

func binaryOp(a, b exprNode, f func(x, y float64) (float64, error)) exprNode {
	return func(v map[string]float64) (float64, error) {
		x, err := a(v)
		if err != nil {
			return 0, err
		}
		y, err := b(v)
		if err != nil {
			return 0, err
		}
		return f(x, y)
	}
}

func (p *exprParse) unary() (exprNode, error) {
	switch {
	case p.eat("-"):
		a, err := p.unary()
		if err != nil {
			return nil, err
		}
		return func(v map[string]float64) (float64, error) {
			x, err := a(v)
			return -x, err
		}, nil
	case p.eat("+"):
		return p.unary()
	}
	return p.primary()
}

func (p *exprParse) primary() (exprNode, error) {
	t := p.peek()
	if t == "" {
		return nil, fmt.Errorf("the expression ends early")
	}
	p.i++
	if t == "(" {
		a, err := p.ternary()
		if err != nil {
			return nil, err
		}
		if !p.eat(")") {
			return nil, fmt.Errorf("missing )")
		}
		return a, nil
	}
	if c := t[0]; c >= '0' && c <= '9' || c == '.' {
		x, err := strconv.ParseFloat(t, 64)
		if err != nil {
			return nil, fmt.Errorf("bad number %q", t)
		}
		return func(map[string]float64) (float64, error) { return x, nil }, nil
	}
	if !p.eat("(") {
		switch t {
		case "pi":
			return func(map[string]float64) (float64, error) { return math.Pi, nil }, nil
		case "True", "False":
			x := 1.0
			if t == "False" {
				x = 0
			}
			return func(map[string]float64) (float64, error) { return x, nil }, nil
		}
		return func(v map[string]float64) (float64, error) {
			x, ok := v[t]
			if !ok {
				return 0, fmt.Errorf("unknown name %s", t)
			}
			return x, nil
		}, nil
	}
	var args []exprNode
	for !p.eat(")") {
		if len(args) > 0 && !p.eat(",") {
			return nil, fmt.Errorf("missing , or ) in a call of %s", t)
		}
		a, err := p.ternary()
		if err != nil {
			return nil, err
		}
		args = append(args, a)
	}
	f, err := exprFunc(t, len(args))
	if err != nil {
		return nil, err
	}
	return func(v map[string]float64) (float64, error) {
		xs := make([]float64, len(args))
		for i, a := range args {
			x, err := a(v)
			if err != nil {
				return 0, err
			}
			xs[i] = x
		}
		return f(xs)
	}, nil
}

// exprFunc returns the simple expression function name called with n arguments.
func exprFunc(name string, n int) (func([]float64) (float64, error), error) {
	one := map[string]func(float64) float64{
		"radians": func(x float64) float64 { return x * math.Pi / 180 }, "degrees": func(x float64) float64 { return x * 180 / math.Pi },
		"abs": math.Abs, "fabs": math.Abs, "floor": math.Floor, "ceil": math.Ceil, "trunc": math.Trunc, "int": math.Trunc,
		"round": math.RoundToEven, "sin": math.Sin, "cos": math.Cos, "tan": math.Tan, "asin": math.Asin, "acos": math.Acos, "atan": math.Atan,
		"exp": math.Exp, "sqrt": math.Sqrt,
	}
	if f, ok := one[name]; ok {
		if n != 1 {
			return nil, fmt.Errorf("%s takes 1 argument, not %d", name, n)
		}
		return func(x []float64) (float64, error) { return domain(name, f(x[0])) }, nil
	}
	arity := func(lo, hi int) error {
		if n < lo || n > hi {
			return fmt.Errorf("%s takes %d to %d arguments, not %d", name, lo, hi, n)
		}
		return nil
	}
	switch name {
	case "min", "max":
		if n == 0 {
			return nil, fmt.Errorf("%s needs an argument", name)
		}
		return func(x []float64) (float64, error) {
			v := x[0]
			for _, y := range x[1:] {
				if (name == "min") == (y < v) {
					v = y
				}
			}
			return v, nil
		}, nil
	case "log":
		return func(x []float64) (float64, error) {
			if len(x) == 2 {
				return domain(name, math.Log(x[0])/math.Log(x[1]))
			}
			return domain(name, math.Log(x[0]))
		}, arity(1, 2)
	case "atan2", "pow", "fmod":
		f := map[string]func(a, b float64) float64{"atan2": math.Atan2, "pow": math.Pow, "fmod": math.Mod}[name]
		return func(x []float64) (float64, error) { return domain(name, f(x[0], x[1])) }, arity(2, 2)
	case "lerp":
		return func(x []float64) (float64, error) { return x[0] + (x[1]-x[0])*x[2], nil }, arity(3, 3)
	case "clamp":
		return func(x []float64) (float64, error) {
			lo, hi := 0.0, 1.0
			if len(x) > 1 {
				lo = x[1]
			}
			if len(x) > 2 {
				hi = x[2]
			}
			return min(max(x[0], lo), hi), nil
		}, arity(1, 3)
	case "smoothstep":
		return func(x []float64) (float64, error) {
			if x[1] == x[0] {
				return truth(math.Max(0, x[2]-x[0])), nil
			}
			t := min(max((x[2]-x[0])/(x[1]-x[0]), 0), 1)
			return t * t * (3 - 2*t), nil
		}, arity(3, 3)
	}
	return nil, fmt.Errorf("%s is not a simple expression function", name)
}

// domain turns a math error, which Python raises, into one.
func domain(name string, v float64) (float64, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%s is out of its domain", name)
	}
	return v, nil
}
