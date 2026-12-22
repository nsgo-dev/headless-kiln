package blend

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Drivers were written from the Blender manual (Animation: Drivers, the Drivers panel and its Simple Expressions) and the behaviour of Blender 5.2 observed through bpy, without reference to Blender's source; the driver fixture in testdata holds them to that behaviour.

// Driver types (Driver.Type), numbered as bpy's Driver.type enum numbers them.
const (
	driverAverage  = 0
	driverScripted = 1
	driverSum      = 2
	driverMin      = 3
	driverMax      = 4
)

// Driver variable types (DriverVar.Type), numbered as bpy's DriverVariable.type enum numbers them.
const (
	varSingleProp = 0
	varRotDiff    = 1
	varLocDiff    = 2
	varTransforms = 3
	varContext    = 4
)

// Transform channels a Transform Channel variable reads (DriverTarget.Channel), numbered as bpy's DriverTarget.transform_type enum numbers them: location, rotation and scale along X, Y and Z, then the average scale and the W rotation.
const (
	chanLocX     = 0
	chanRotX     = 3
	chanScaleX   = 6
	chanScaleAvg = 9
	chanRotW     = 10
)

// Rotation modes a Transform Channel variable reads rotations in (DriverTarget.RotMode), numbered as bpy's DriverTarget.rotation_mode enum numbers them: the target's own, an Euler order (1 to 6, as Transform.RotMode numbers them), a quaternion, or a swing followed by a twist about X, Y or Z.
const (
	rotModeAuto       = 0
	rotModeQuaternion = 7
	rotModeSwingX     = 8
)

// Spaces a Transform Channel or Distance variable reads its targets in (DriverTarget.Space), numbered as bpy's DriverTarget.transform_space enum numbers them.
const (
	spaceWorld     = 0
	spaceTransform = 4
	spaceLocal     = 12
)

// Driver sets the property its F-curve animates from variables: their average, sum, smallest or largest value, or a Python expression over them by name. The F-curve then maps the driver's value through its keys and modifiers, if it has any.
type Driver struct {
	Type       int
	Expression string
	Vars       []DriverVar
}

// DriverVar is one driver variable: a property, a transform channel, or the rotation or distance between two targets.
type DriverVar struct {
	Name    string
	Type    int
	Targets []DriverTarget
}

// DriverTarget is what a driver variable reads: an ID (and, for an armature, one of its bones) and a property path, a transform channel in a space, or a property of the scene or view layer evaluating the driver; Fallback stands in when UseFallback is set and the path does not resolve.
type DriverTarget struct {
	// ID is the target ID's block, IDType its two-letter code.
	ID      *Block
	IDType  string
	Path    string
	Bone    string
	Channel int
	RotMode int
	Space   int
	// Context is 0 for the active scene and 1 for the active view layer.
	Context     int
	UseFallback bool
	Fallback    float64
}

func (r *reader) driver(v Value) *Driver {
	if !v.Valid() {
		return nil
	}
	d := &Driver{Type: int(v.Int("type")), Expression: v.String("expression")}
	for _, dv := range v.List("variables") {
		x := DriverVar{Name: dv.String("name"), Type: int(dv.Int("type"))}
		n := int(dv.Int("num_targets"))
		for i := range n {
			tv := dv.Index(i, "targets")
			if !tv.Valid() {
				break
			}
			// DriverTarget.flag bit 5 uses the fallback value; options holds the space the target is read in.
			const useFallback = 1 << 5
			t := DriverTarget{ID: tv.Deref("id"), IDType: idTypeCode(tv.Int("idtype")), Path: tv.CString("rna_path"), Bone: tv.String("pchan_name"), Channel: int(tv.Int("transChan")), RotMode: int(tv.Int("rotation_mode")), Space: int(tv.Int("flag")) & (spaceTransform | spaceLocal), Context: int(tv.Int("context_property")), UseFallback: tv.Int("flag")&useFallback != 0, Fallback: tv.Float("fallback_value")}
			x.Targets = append(x.Targets, t)
		}
		d.Vars = append(d.Vars, x)
	}
	return d
}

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
