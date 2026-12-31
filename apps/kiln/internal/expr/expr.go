// Package expr evaluates the arithmetic expressions kiln's authoring formats take in place of numbers: CAD params and dimensions, and the params and numbers of sculpt and assembly files.
package expr

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Func evaluates a function the built-in set does not have: ok is false when name is not one of its functions.
type Func func(name string, args []float64) (v float64, ok bool, err error)

// Eval deterministically evaluates an arithmetic expression over vars, with funcs (nil for none) consulted for any function name the built-in set does not have.
// Supported operators: +, -, *, /, %, ^ (right-associative power), unary +/-, parentheses.
// Supported constants: pi, tau, e.
// Supported functions: Funcs.
func Eval(src string, vars map[string]float64, funcs Func) (float64, error) {
	return eval(src, vars, funcs, false, nil)
}

// Check reports the errors Eval would give src over variables named names whatever their values: syntax, unknown names and functions, and argument counts. Errors that depend on the values, such as division by zero or a non-finite result, are left to Eval.
func Check(src string, names []string, funcs Func) error {
	vars := make(map[string]float64, len(names))
	for _, n := range names {
		vars[n] = 1
	}
	_, err := eval(src, vars, funcs, true, nil)
	return err
}

// Compile checks src as Check does and returns it as a postfix program a stack machine evaluates left to right: a number pushes itself, "$name" pushes the variable name, "+", "-", "*", "/", "%" (math.Mod) and "^" pop b then a and push a op b, "neg" negates the top, and "name/n" pops n arguments, the last popped being the first, and pushes the function's value. Constants compile to their values unless a variable shadows them.
func Compile(src string, names []string, funcs Func) ([]any, error) {
	vars := make(map[string]float64, len(names))
	for _, n := range names {
		vars[n] = 1
	}
	prog := []any{}
	if _, err := eval(src, vars, funcs, true, &prog); err != nil {
		return nil, err
	}
	return prog, nil
}

func eval(src string, vars map[string]float64, funcs Func, check bool, prog *[]any) (float64, error) {
	s := strings.TrimSpace(src)
	if s == "" {
		return 0, fmt.Errorf("empty expression")
	}
	p := &exprParser{
		src:   s,
		vars:  vars,
		funcs: funcs,
		check: check,
		prog:  prog,
	}
	return p.parse(src)
}

// parse evaluates the whole of p's source; src is the expression as written, for its errors.
func (p *exprParser) parse(src string) (float64, error) {
	v, err := p.parseExpr(0)
	if err != nil {
		return 0, err
	}
	p.skipWS()
	if p.pos < len(p.src) {
		p.at = p.pos
		rest := p.src[p.pos:]
		if slices.Contains(units, strings.ToLower(strings.TrimSpace(rest))) {
			return 0, fmt.Errorf("%q has a unit and numbers take none: lengths are metres, or what a CAD file's units: says, and angles are radians", src)
		}
		return 0, fmt.Errorf("unexpected token %q in expression %q", rest, src)
	}
	if !p.check && (math.IsNaN(v) || math.IsInf(v, 0)) {
		return 0, fmt.Errorf("expression %q evaluated to non-finite value %v", src, v)
	}
	if v == 0 {
		v = 0 // avoid -0.0
	}
	return v, nil
}

// units are the suffixes other tools write after a number.
var units = []string{"mm", "cm", "m", "in", "inch", "ft", "deg", "°", "rad", "px", "%"}

// Funcs and Consts are the built-in functions and constants, in the order references list them.
var (
	Funcs  = []string{"sin", "cos", "tan", "asin", "acos", "atan", "atan2", "sqrt", "abs", "floor", "ceil", "round", "deg", "rad", "pow", "hypot", "clamp", "min", "max"}
	Consts = []string{"pi", "tau", "e"}
)

// IsIdent reports whether s is a name an expression can refer to.
func IsIdent(s string) bool {
	if s == "" || !isIdentStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isIdentPart(s[i]) {
			return false
		}
	}
	return true
}

const maxExprDepth = 64

type exprParser struct {
	src   string
	pos   int
	vars  map[string]float64
	funcs Func
	// check skips the errors that depend on the values (see Check).
	check bool
	// prog, when set, collects the postfix program Compile returns.
	prog *[]any
	// logic adds comparisons, &&, ||, ! and the conditional c ? a : b to the grammar (see NewProgram).
	logic bool
	// at is where in src the last token read starts, which is where an error is; bad the name an unknown name or function error is about.
	at  int
	bad string
}

func (p *exprParser) emit(tok any) {
	if p.prog != nil {
		*p.prog = append(*p.prog, tok)
	}
}

func (p *exprParser) skipWS() {
	for p.pos < len(p.src) && unicode.IsSpace(rune(p.src[p.pos])) {
		p.pos++
	}
}

// parseExpr parses an expression at the lowest precedence of the grammar.
func (p *exprParser) parseExpr(depth int) (float64, error) {
	if p.logic {
		return p.parseConditional(depth)
	}
	return p.parseAddSub(depth)
}

func (p *exprParser) parseAddSub(depth int) (float64, error) {
	if depth > maxExprDepth {
		return 0, fmt.Errorf("expression nesting too deep")
	}
	left, err := p.parseMulDiv(depth + 1)
	if err != nil {
		return 0, err
	}
	for {
		p.skipWS()
		if p.pos >= len(p.src) {
			return left, nil
		}
		op := p.src[p.pos]
		if op != '+' && op != '-' {
			return left, nil
		}
		p.pos++
		right, err := p.parseMulDiv(depth + 1)
		if err != nil {
			return 0, err
		}
		p.emit(string(op))
		if op == '+' {
			left += right
		} else {
			left -= right
		}
	}
}

func (p *exprParser) parseMulDiv(depth int) (float64, error) {
	left, err := p.parsePower(depth + 1)
	if err != nil {
		return 0, err
	}
	for {
		p.skipWS()
		if p.pos >= len(p.src) {
			return left, nil
		}
		op := p.src[p.pos]
		if op != '*' && op != '/' && op != '%' {
			return left, nil
		}
		p.pos++
		right, err := p.parsePower(depth + 1)
		if err != nil {
			return 0, err
		}
		p.emit(string(op))
		switch op {
		case '*':
			left *= right
		case '/':
			if right == 0 && !p.check {
				return 0, fmt.Errorf("division by zero")
			}
			left /= right
		case '%':
			if right == 0 && !p.check {
				return 0, fmt.Errorf("modulo by zero")
			}
			left = math.Mod(left, right)
		}
	}
}

func (p *exprParser) parsePower(depth int) (float64, error) {
	base, err := p.parseUnary(depth + 1)
	if err != nil {
		return 0, err
	}
	p.skipWS()
	if p.pos < len(p.src) && p.src[p.pos] == '^' {
		p.pos++
		exp, err := p.parsePower(depth + 1)
		if err != nil {
			return 0, err
		}
		p.emit("^")
		return math.Pow(base, exp), nil
	}
	return base, nil
}

func (p *exprParser) parseUnary(depth int) (float64, error) {
	if depth > maxExprDepth {
		return 0, fmt.Errorf("expression nesting too deep")
	}
	p.skipWS()
	p.at = p.pos
	if p.pos >= len(p.src) {
		return 0, fmt.Errorf("unexpected end of expression")
	}
	switch p.src[p.pos] {
	case '!':
		if p.logic {
			p.pos++
			v, err := p.parseUnary(depth + 1)
			p.emit("!")
			return truth(v == 0), err
		}
	case '+':
		p.pos++
		return p.parseUnary(depth + 1)
	case '-':
		p.pos++
		v, err := p.parseUnary(depth + 1)
		p.emit("neg")
		return -v, err
	}
	return p.parsePrimary(depth + 1)
}

func (p *exprParser) parsePrimary(depth int) (float64, error) {
	p.skipWS()
	p.at = p.pos
	if p.pos >= len(p.src) {
		return 0, fmt.Errorf("unexpected end of expression")
	}
	ch := p.src[p.pos]
	if ch == '(' {
		p.pos++
		v, err := p.parseExpr(depth + 1)
		if err != nil {
			return 0, err
		}
		p.skipWS()
		p.at = p.pos
		if p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return 0, fmt.Errorf("missing closing ')'")
		}
		p.pos++
		return v, nil
	}
	if ch == '.' || (ch >= '0' && ch <= '9') {
		return p.parseNumber()
	}
	if isIdentStart(ch) {
		ident := p.parseIdent()
		p.skipWS()
		if p.pos < len(p.src) && p.src[p.pos] == '(' {
			return p.parseFuncCall(ident, depth+1)
		}
		if p.vars != nil {
			if v, ok := p.vars[ident]; ok {
				p.emit("$" + ident)
				return v, nil
			}
		}
		switch ident {
		case "pi", "PI":
			p.emit(math.Pi)
			return math.Pi, nil
		case "tau", "TAU":
			p.emit(2 * math.Pi)
			return 2 * math.Pi, nil
		case "e", "E":
			p.emit(math.E)
			return math.E, nil
		}
		p.bad = ident
		return 0, fmt.Errorf("unknown parameter %q", ident)
	}
	return 0, fmt.Errorf("unexpected character %q", ch)
}

func (p *exprParser) parseNumber() (float64, error) {
	start := p.pos
	for p.pos < len(p.src) && (p.src[p.pos] >= '0' && p.src[p.pos] <= '9') {
		p.pos++
	}
	if p.pos < len(p.src) && p.src[p.pos] == '.' {
		p.pos++
		for p.pos < len(p.src) && (p.src[p.pos] >= '0' && p.src[p.pos] <= '9') {
			p.pos++
		}
	}
	if p.pos < len(p.src) && (p.src[p.pos] == 'e' || p.src[p.pos] == 'E') {
		p.pos++
		if p.pos < len(p.src) && (p.src[p.pos] == '+' || p.src[p.pos] == '-') {
			p.pos++
		}
		expStart := p.pos
		for p.pos < len(p.src) && (p.src[p.pos] >= '0' && p.src[p.pos] <= '9') {
			p.pos++
		}
		if p.pos == expStart {
			return 0, fmt.Errorf("invalid exponent in %q", p.src[start:p.pos])
		}
	}
	tok := p.src[start:p.pos]
	v, err := strconv.ParseFloat(tok, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid number %q", tok)
	}
	p.emit(v)
	return v, nil
}

func isIdentStart(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

func isIdentPart(ch byte) bool {
	return isIdentStart(ch) || (ch >= '0' && ch <= '9')
}

func (p *exprParser) parseIdent() string {
	start := p.pos
	for p.pos < len(p.src) && isIdentPart(p.src[p.pos]) {
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *exprParser) parseFuncCall(name string, depth int) (float64, error) {
	start := p.at
	p.pos++ // consume '('
	var args []float64
	p.skipWS()
	if p.pos < len(p.src) && p.src[p.pos] == ')' {
		p.pos++
	} else {
		for {
			v, err := p.parseExpr(depth + 1)
			if err != nil {
				return 0, err
			}
			args = append(args, v)
			p.skipWS()
			p.at = p.pos
			if p.pos >= len(p.src) {
				return 0, fmt.Errorf("missing ')' in call to %s", name)
			}
			if p.src[p.pos] == ')' {
				p.pos++
				break
			}
			if p.src[p.pos] != ',' {
				return 0, fmt.Errorf("expected ',' or ')' in call to %s, got %q", name, p.src[p.pos])
			}
			p.pos++
		}
	}
	p.at = start
	p.emit(name + "/" + strconv.Itoa(len(args)))

	need := func(n int) error {
		if len(args) != n {
			return fmt.Errorf("function %s expects %d argument(s), got %d", name, n, len(args))
		}
		return nil
	}

	switch name {
	case "sin":
		if err := need(1); err != nil {
			return 0, err
		}
		return math.Sin(args[0]), nil
	case "cos":
		if err := need(1); err != nil {
			return 0, err
		}
		return math.Cos(args[0]), nil
	case "tan":
		if err := need(1); err != nil {
			return 0, err
		}
		return math.Tan(args[0]), nil
	case "asin":
		if err := need(1); err != nil {
			return 0, err
		}
		if (args[0] < -1 || args[0] > 1) && !p.check {
			return 0, fmt.Errorf("asin argument %g out of [-1, 1]", args[0])
		}
		return math.Asin(args[0]), nil
	case "acos":
		if err := need(1); err != nil {
			return 0, err
		}
		if (args[0] < -1 || args[0] > 1) && !p.check {
			return 0, fmt.Errorf("acos argument %g out of [-1, 1]", args[0])
		}
		return math.Acos(args[0]), nil
	case "atan":
		if err := need(1); err != nil {
			return 0, err
		}
		return math.Atan(args[0]), nil
	case "atan2":
		if err := need(2); err != nil {
			return 0, err
		}
		return math.Atan2(args[0], args[1]), nil
	case "sqrt":
		if err := need(1); err != nil {
			return 0, err
		}
		if args[0] < 0 && !p.check {
			return 0, fmt.Errorf("sqrt of negative number %g", args[0])
		}
		return math.Sqrt(args[0]), nil
	case "abs":
		if err := need(1); err != nil {
			return 0, err
		}
		return math.Abs(args[0]), nil
	case "floor":
		if err := need(1); err != nil {
			return 0, err
		}
		return math.Floor(args[0]), nil
	case "ceil":
		if err := need(1); err != nil {
			return 0, err
		}
		return math.Ceil(args[0]), nil
	case "round":
		if err := need(1); err != nil {
			return 0, err
		}
		return math.Round(args[0]), nil
	case "deg":
		if err := need(1); err != nil {
			return 0, err
		}
		return args[0] * math.Pi / 180.0, nil
	case "rad":
		if err := need(1); err != nil {
			return 0, err
		}
		return args[0] * 180.0 / math.Pi, nil
	case "pow":
		if err := need(2); err != nil {
			return 0, err
		}
		return math.Pow(args[0], args[1]), nil
	case "hypot":
		if err := need(2); err != nil {
			return 0, err
		}
		return math.Hypot(args[0], args[1]), nil
	case "clamp":
		if err := need(3); err != nil {
			return 0, err
		}
		return math.Max(args[1], math.Min(args[2], args[0])), nil
	case "min":
		if len(args) < 1 {
			return 0, fmt.Errorf("function min expects at least 1 argument")
		}
		best := args[0]
		for _, a := range args[1:] {
			if a < best {
				best = a
			}
		}
		return best, nil
	case "max":
		if len(args) < 1 {
			return 0, fmt.Errorf("function max expects at least 1 argument")
		}
		best := args[0]
		for _, a := range args[1:] {
			if a > best {
				best = a
			}
		}
		return best, nil
	default:
		if p.funcs != nil {
			v, ok, err := p.funcs(name, args)
			if ok || err != nil {
				return v, err
			}
		}
		p.bad = name
		return 0, fmt.Errorf("unknown function %q", name)
	}
}
