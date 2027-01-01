// Package meshformula edits the meshes of a model with formulas: each names what it sets, such as a position, a normal, a texture coordinate, a colour or a skin weight, and computes it per vertex, triangle corner or triangle from what the model has there. Skins, morph targets, detail levels and every part's material survive an edit.
package meshformula

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// Name is a name a formula can read, or a function it can call, and what it is.
type Name struct {
	Name, Doc string
}

// The names every formula can read, in the order help and errors list them. Positions, normals and sizes are in the model's rest pose in world space, in metres with Y up.
var Names = []Name{
	{"x", "position in metres, Y up"}, {"y", ""}, {"z", ""},
	{"nx", "surface normal"}, {"ny", ""}, {"nz", ""},
	{"u", "texture coordinates"}, {"v", ""},
	{"u2", "second texture coordinates"}, {"v2", ""},
	{"r", "vertex colour, linear, 1 without colours"}, {"g", ""}, {"b", ""}, {"a", ""},
	{"h", "height in the model: 0 at the bottom, 1 at the top"},
	{"bx", "place in the model's box, 0 to 1 along each axis"}, {"by", ""}, {"bz", ""},
	{"slope", "degrees between the normal and up: 0 flat ground, 90 a wall, 180 a ceiling"},
	{"cx", "centre of the model's box"}, {"cy", ""}, {"cz", ""},
	{"sx", "size of the model's box"}, {"sy", ""}, {"sz", ""},
	{"minx", "corners of the model's box"}, {"miny", ""}, {"minz", ""}, {"maxx", ""}, {"maxy", ""}, {"maxz", ""},
	{"i", "index of the vertex, triangle corner or triangle"}, {"n", "how many of them there are"},
	{"part", "index of the part, one per mesh and material"},
	{"island", "index of the connected piece"},
	{"dist", "distance to the nearest point of the -to model, in metres"},
	{"tx", "that nearest point"}, {"ty", ""}, {"tz", ""},
	{"face", "index of the triangle (-on corner or face)"},
	{"corner", "0, 1 or 2 within the triangle (-on corner)"},
	{"fx", "centre of the triangle (-on corner or face)"}, {"fy", ""}, {"fz", ""},
	{"fnx", "normal of the triangle (-on corner or face)"}, {"fny", ""}, {"fnz", ""},
	{"area", "area of the triangle in square metres (-on corner or face)"},
}

// The indices of the names of Names among a formula's variables.
const (
	vX = iota
	vY
	vZ
	vNX
	vNY
	vNZ
	vU
	vV
	vU2
	vV2
	vR
	vG
	vB
	vA
	vH
	vBX
	vBY
	vBZ
	vSlope
	vCX
	vCY
	vCZ
	vSX
	vSY
	vSZ
	vMinX
	vMinY
	vMinZ
	vMaxX
	vMaxY
	vMaxZ
	vI
	vN
	vPart
	vIsland
	vDist
	vTX
	vTY
	vTZ
	vFace
	vCorner
	vFX
	vFY
	vFZ
	vFNX
	vFNY
	vFNZ
	vArea
	numVars
)

// Funcs are the functions a formula can call beside the built-in ones of package expr, as help lists them.
var Funcs = []Name{
	{"noise(x,y,z)", "smooth noise from -1 to 1 with features about 1 wide; noise(x,y,z,seed) for another pattern"},
	{"fbm(x,y,z,octaves)", "noise with finer noise added, from about -1 to 1"},
	{"cells(x,y,z)", "distance to the nearest of random points about 1 apart"},
	{"cellid(x,y,z)", "a random number from 0 to 1 per cell of cells"},
	{"random(a,...)", "a random number from 0 to 1 that depends on up to 4 numbers, such as random(island)"},
	{"smoothstep(lo,hi,v)", "0 below lo, 1 above hi and smooth between"},
	{"step(edge,v)", "1 from edge up, else 0"},
	{"mix(p,q,t)", "p at t 0, q at t 1"},
	{"remap(v,lo,hi,lo2,hi2)", "v moved from one range to another, clamped"},
	{"saturate(v)", "v clamped to 0 to 1"},
	{"fract(v)", "v less its floor"},
	{"sign(v)", "-1, 0 or 1"},
	{"exp(v), log(v)", "e to the v, and the natural logarithm"},
}

// Reference lists what formulas set, read and call, for the command's help.
func Reference() string {
	var b strings.Builder
	list := func(head string, names []Name) {
		b.WriteString(head)
		for i, n := range names {
			b.WriteString(n.Name)
			switch {
			case i+1 < len(names) && names[i+1].Doc == "":
				b.WriteByte(' ')
			case i+1 < len(names):
				fmt.Fprintf(&b, " %s; ", doc(names[:i+1]))
			default:
				fmt.Fprintf(&b, " %s.\n", doc(names))
			}
		}
	}
	b.WriteString("Sets: x y z, nx ny nz, u v, u2 v2, r g b a, weight:<joint>, an attribute such as _MASK, and delete, which removes where it is above 0.5. Every formula reads the model as it was; let t = <value> names a value for the formulas after it.\n")
	list("Reads: those and ", Names[vH:vArea+1])
	list("Calls: "+strings.Join(expr.Funcs, ", ")+" (angles in radians, deg(30) is 30 degrees), ", Funcs)
	b.WriteString("Operators: + - * / % ^, < <= > >= == != && || !, a ? b : c.")
	return b.String()
}

// doc is the text of the last of names that has one.
func doc(names []Name) string {
	for i := len(names) - 1; i >= 0; i-- {
		if names[i].Doc != "" {
			return "(" + names[i].Doc + ")"
		}
	}
	return ""
}

func fn(n int, f func(a []float64) float64) expr.Fn { return expr.Fn{Min: n, Max: n, Eval: f} }

func vec(a []float64) blendfunc.Vec3 {
	return blendfunc.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func seed(a []float64, i int) float32 {
	if len(a) > i {
		return float32(a[i])
	}
	return 0
}

func voronoi(a []float64) blendfunc.VoronoiResult {
	return blendfunc.VoronoiTexture(blendfunc.VoronoiParams{Dimensions: 4, Scale: 1, Lacunarity: 2, Exponent: 2, Randomness: 1}, vec(a), seed(a, 3))
}

func saturate(v float64) float64 { return math.Max(0, math.Min(1, v)) }

var funcs = map[string]expr.Fn{
	"noise": {Min: 3, Max: 4, Eval: func(a []float64) float64 {
		return float64(blendfunc.SignedNoise4(vec(a), seed(a, 3)))
	}},
	"fbm": {Min: 4, Max: 5, Eval: func(a []float64) float64 {
		n := int(math.Max(1, math.Min(12, math.Round(a[3]))))
		sum, amp, total, f := 0.0, 1.0, 0.0, 1.0
		for range n {
			sum += amp * float64(blendfunc.SignedNoise4(blendfunc.Vec3{X: float32(a[0] * f), Y: float32(a[1] * f), Z: float32(a[2] * f)}, seed(a, 4)))
			total += amp
			amp /= 2
			f *= 2
		}
		return sum / total
	}},
	"cells":  {Min: 3, Max: 4, Eval: func(a []float64) float64 { return float64(voronoi(a).Distance) }},
	"cellid": {Min: 3, Max: 4, Eval: func(a []float64) float64 { return float64(voronoi(a).Color.X) }},
	"random": {Min: 1, Max: 4, Eval: func(a []float64) float64 {
		var p [4]float64
		copy(p[:], a)
		v, _ := blendfunc.WhiteNoiseTexture(4, vec(p[:]), float32(p[3]))
		return float64(v)
	}},
	"smoothstep": fn(3, func(a []float64) float64 {
		if a[0] == a[1] {
			return btof(a[2] >= a[0])
		}
		t := saturate((a[2] - a[0]) / (a[1] - a[0]))
		return t * t * (3 - 2*t)
	}),
	"step": fn(2, func(a []float64) float64 { return btof(a[1] >= a[0]) }),
	"mix":  fn(3, func(a []float64) float64 { return a[0] + (a[1]-a[0])*a[2] }),
	"remap": fn(5, func(a []float64) float64 {
		if a[1] == a[2] {
			return a[3]
		}
		return a[3] + (a[4]-a[3])*saturate((a[0]-a[1])/(a[2]-a[1]))
	}),
	"saturate": fn(1, func(a []float64) float64 { return saturate(a[0]) }),
	"fract":    fn(1, func(a []float64) float64 { return a[0] - math.Floor(a[0]) }),
	"sign":     fn(1, func(a []float64) float64 { return btof(a[0] > 0) - btof(a[0] < 0) }),
	"exp":      fn(1, func(a []float64) float64 { return math.Exp(a[0]) }),
	"log":      fn(1, func(a []float64) float64 { return math.Log(a[0]) }),
}

func btof(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// Error is a formula the engine refuses: where in it the error is, what is wrong and what the names are.
type Error struct {
	Formula string
	// Column is the 1-based column of what is wrong, 0 when it is the whole formula.
	Column int
	Msg    string
}

func (e *Error) Error() string {
	if e.Column < 1 {
		return fmt.Sprintf("formula %q: %s", e.Formula, e.Msg)
	}
	msg, more, _ := strings.Cut(e.Msg, "\n")
	if more != "" {
		more = "\n" + more
	}
	before := []rune(e.Formula[:min(e.Column-1, len(e.Formula))])
	return fmt.Sprintf("formula column %d: %s\n  %s\n  %s^%s", e.Column, msg, strings.ReplaceAll(e.Formula, "\t", " "), strings.Repeat(" ", len(before)), more)
}

// target is what a formula sets.
type target int

const (
	tX target = iota
	tY
	tZ
	tNX
	tNY
	tNZ
	tU
	tV
	tU2
	tV2
	tR
	tG
	tB
	tA
	tDelete
	// tJoint is the weight of the joint whose index among scope.joints is the value less tJoint; the custom attributes follow the joints.
	tJoint
)

var targetNames = []string{"x", "y", "z", "nx", "ny", "nz", "u", "v", "u2", "v2", "r", "g", "b", "a", "delete"}

// rule sets targets to the value of prog, combined by op ('+', '-', '*' or '/', 0 to replace) with what they hold.
type rule struct {
	src     string
	targets []target
	op      byte
	prog    *expr.Program
}

// let is a name a formula of the run gives a value.
type let struct {
	src  string
	at   int
	prog *expr.Program
}

// scope is what the formulas of a run can name in the model they edit.
type scope struct {
	// joints are the joints' node names, and jointVars the names that read their weights.
	joints, jointVars []string
	// custom are the custom vertex attributes of one component, such as _WIND, in name order; the ones the formulas add follow the model's.
	custom []string
	// components counts the numbers per vertex of each attribute of the model.
	components map[string]int
	hasTo      bool
	on         Domain
}

// read adds to s the joints and attributes surface f has.
func (s *scope) read(f *surface) {
	if s.components == nil {
		s.components = map[string]int{}
	}
	for name, a := range f.mesh.Custom {
		s.components[name] = max(s.components[name], a.Components)
	}
	if f.skin == nil || f.d.Skin == nil || f.level > 0 {
		return
	}
	for _, j := range f.d.Skin.Joints {
		if j != nil && !slices.Contains(s.joints, j.Name) {
			s.joints = append(s.joints, j.Name)
		}
	}
}

// name gives what read found the names formulas use.
func (s *scope) name() {
	for name, n := range s.components {
		if n == 1 {
			s.custom = append(s.custom, name)
		}
	}
	slices.Sort(s.custom)
	s.jointVars = jointVarNames(s.joints)
}

func (s *scope) jointAt(j int) int  { return int(numVars) + j }
func (s *scope) customAt(c int) int { return int(numVars) + len(s.joints) + c }
func (s *scope) letAt(l int) int    { return int(numVars) + len(s.joints) + len(s.custom) + l }

// program is a compiled run.
type program struct {
	scope *scope
	lets  []let
	rules []rule
	where *expr.Program
	// whereSrc is where as written.
	whereSrc string
	uses     []bool
	size     int
}

// statement is a formula split at its sign, before it is compiled.
type statement struct {
	src     string
	isLet   bool
	left    []string
	leftAt  []int
	op      byte
	right   string
	rightAt int
}

// split parses "name[, name...] = formula", with +=, -=, *= and /= for =, and "let name = formula".
func split(src string) (statement, error) {
	st := statement{src: src}
	eq := -1
	for i := 0; i < len(src); i++ {
		if src[i] == '=' {
			eq = i
			break
		}
	}
	if eq < 0 || eq+1 < len(src) && src[eq+1] == '=' || eq > 0 && strings.IndexByte("<>!", src[eq-1]) >= 0 {
		return st, &Error{Formula: src, Column: 1, Msg: "a formula sets something: write what it sets, = and the value, such as 'y = y + 0.1*sin(x)'"}
	}
	st.right, st.rightAt = src[eq+1:], eq+1
	left := src[:eq]
	if eq > 0 && strings.IndexByte("+-*/", src[eq-1]) >= 0 {
		st.op = src[eq-1]
		left = src[:eq-1]
	}
	at := 0
	if t := strings.TrimLeft(left, " \t"); strings.HasPrefix(t, "let ") || strings.HasPrefix(t, "let\t") {
		st.isLet = true
		at = len(left) - len(t) + 4
	}
	for _, name := range strings.Split(left[at:], ",") {
		trimmed := strings.TrimSpace(name)
		col := at + len(name) - len(strings.TrimLeft(name, " \t"))
		if trimmed == "" {
			return st, &Error{Formula: src, Column: at + 1, Msg: "the name of what the formula sets is missing before the ="}
		}
		st.left, st.leftAt = append(st.left, trimmed), append(st.leftAt, col)
		at += len(name) + 1
	}
	if strings.TrimSpace(st.right) == "" {
		return st, &Error{Formula: src, Column: len(src) + 1, Msg: "the value after the = is missing"}
	}
	return st, nil
}

const jointPrefix = "weight:"

// apart is formulas with each of those that hold several, parted by semicolons or new lines, as as many formulas.
func apart(formulas []string) []string {
	var out []string
	for _, src := range formulas {
		if !strings.ContainsAny(src, ";\n") {
			out = append(out, src)
			continue
		}
		for one := range strings.FieldsFuncSeq(src, func(r rune) bool { return r == ';' || r == '\n' }) {
			if one = strings.TrimSpace(one); one != "" {
				out = append(out, one)
			}
		}
	}
	return out
}

// compile compiles formulas and where over s, adding to s.custom the attributes they create.
func compile(formulas []string, where string, s *scope) (*program, error) {
	p := &program{scope: s, whereSrc: where}
	var sts []statement
	for _, src := range apart(formulas) {
		st, err := split(src)
		if err != nil {
			return nil, err
		}
		sts = append(sts, st)
	}
	for _, st := range sts {
		for _, name := range st.left {
			if !st.isLet && strings.HasPrefix(name, "_") && expr.IsIdent(name) && !slices.Contains(s.custom, name) {
				s.custom = append(s.custom, name)
			}
		}
	}
	names := make([]string, 0, int(numVars)+len(s.joints)+len(s.custom))
	for _, n := range Names {
		names = append(names, n.Name)
	}
	names = append(names, s.jointVars...)
	names = append(names, s.custom...)
	var letNames []string
	prog := func(src string, offset int, full string) (*expr.Program, error) {
		pr, err := expr.NewProgram(src, append(slices.Clip(names), letNames...), funcs)
		if err != nil {
			return nil, s.explain(err, full, offset, letNames)
		}
		for _, v := range pr.Uses() {
			if msg := s.missing(v); msg != "" {
				return nil, &Error{Formula: full, Column: offset + identColumn(src, names[v]), Msg: msg}
			}
		}
		return pr, nil
	}
	set := map[target]string{}
	for _, st := range sts {
		if st.isLet {
			name := st.left[0]
			switch {
			case len(st.left) > 1 || st.op != 0:
				return nil, &Error{Formula: st.src, Column: st.leftAt[0] + 1, Msg: "let names one value: write let name = formula"}
			case !expr.IsIdent(name):
				return nil, &Error{Formula: st.src, Column: st.leftAt[0] + 1, Msg: fmt.Sprintf("%q is not a name: use letters, digits and _", name)}
			case slices.Contains(names, name) || slices.Contains(expr.Funcs, name) || slices.Contains(expr.Consts, name) || funcs[name].Eval != nil:
				return nil, &Error{Formula: st.src, Column: st.leftAt[0] + 1, Msg: fmt.Sprintf("%s already means something in a formula: give the value another name", name)}
			case slices.Contains(letNames, name):
				return nil, &Error{Formula: st.src, Column: st.leftAt[0] + 1, Msg: fmt.Sprintf("let %s is given twice", name)}
			}
			pr, err := prog(st.right, st.rightAt, st.src)
			if err != nil {
				return nil, err
			}
			p.lets = append(p.lets, let{src: st.src, at: len(names) + len(letNames), prog: pr})
			letNames = append(letNames, name)
			continue
		}
		r := rule{src: st.src, op: st.op}
		for k, name := range st.left {
			t, err := s.target(name)
			if err != nil {
				return nil, &Error{Formula: st.src, Column: st.leftAt[k] + 1, Msg: err.Error()}
			}
			if other, ok := set[t]; ok {
				return nil, &Error{Formula: st.src, Column: st.leftAt[k] + 1, Msg: fmt.Sprintf("%s is already set by %q: every formula reads the model as it was, so put both in one", name, other)}
			}
			set[t] = st.src
			r.targets = append(r.targets, t)
		}
		pr, err := prog(st.right, st.rightAt, st.src)
		if err != nil {
			return nil, err
		}
		r.prog = pr
		p.rules = append(p.rules, r)
	}
	if len(p.rules) == 0 {
		return nil, errors.New("give at least one formula, such as 'y = y + 0.1*sin(6*x)'")
	}
	if strings.TrimSpace(where) != "" {
		if i := strings.IndexByte(where, '='); i > 0 && i+1 < len(where) && where[i+1] != '=' && strings.IndexByte("<>=!", where[i-1]) < 0 {
			return nil, &Error{Formula: where, Column: i + 1, Msg: "-where is a condition: write == to compare"}
		}
		pr, err := prog(where, 0, where)
		if err != nil {
			return nil, err
		}
		p.where = pr
	}
	p.size = len(names) + len(letNames)
	p.uses = make([]bool, p.size)
	mark := func(pr *expr.Program) {
		if pr != nil {
			for _, v := range pr.Uses() {
				p.uses[v] = true
			}
		}
	}
	mark(p.where)
	for i := range p.lets {
		mark(p.lets[i].prog)
	}
	for i := range p.rules {
		mark(p.rules[i].prog)
	}
	return p, nil
}

// identColumn is the 1-based column of the first use of name in src.
func identColumn(src, name string) int {
	word := func(i int) bool {
		return i >= 0 && i < len(src) && (src[i] == '_' || src[i] >= '0' && src[i] <= '9' || src[i]|0x20 >= 'a' && src[i]|0x20 <= 'z')
	}
	for i := 0; i+len(name) <= len(src); i++ {
		if src[i:i+len(name)] == name && !word(i-1) && !word(i+len(name)) {
			return i + 1
		}
	}
	return 1
}

// missing is why variable v has no value in s, or "".
func (s *scope) missing(v int) string {
	switch {
	case v >= vDist && v <= vTZ && !s.hasTo:
		return Names[v].Name + " measures to another model: name it with -to <model>"
	case v == vCorner && s.on != Corner:
		return "corner has a value with -on corner only"
	case v >= vFace && v <= vArea && s.on == Vertex:
		return Names[v].Name + " belongs to a triangle: run with -on corner or -on face"
	}
	return ""
}

// target returns what name names on the left of a formula.
func (s *scope) target(name string) (target, error) {
	if i := slices.Index(targetNames, name); i >= 0 {
		return target(i), nil
	}
	if i := slices.Index(s.custom, name); i >= 0 {
		return tJoint + target(len(s.joints)+i), nil
	}
	if joint, ok := strings.CutPrefix(name, jointPrefix); ok || strings.HasPrefix(name, "w_") {
		if len(s.joints) == 0 {
			return 0, fmt.Errorf("the model has no skin to weight: rig it first (kiln help rig), or keep the value in a colour or an attribute such as _MASK")
		}
		if i := slices.Index(s.joints, strings.TrimSpace(joint)); ok && i >= 0 {
			return tJoint + target(i), nil
		}
		if i := slices.Index(s.jointVars, name); i >= 0 {
			return tJoint + target(i), nil
		}
		msg := fmt.Sprintf("the skin has no joint %q", strings.TrimPrefix(strings.TrimSpace(joint), "w_"))
		if near := formspec.Nearest(strings.TrimSpace(joint), s.joints); near != "" {
			msg += fmt.Sprintf("; did you mean %q?", near)
		}
		return 0, errors.New(msg + "\njoints: " + list(s.joints, 60))
	}
	msg := fmt.Sprintf("a formula cannot set %q", name)
	if near := formspec.Nearest(name, targetNames); near != "" {
		msg += fmt.Sprintf("; did you mean %q?", near)
	}
	msg += "\na formula sets: " + strings.Join(targetNames, ", ") + ", an attribute such as _MASK"
	if len(s.joints) > 0 {
		msg += ", " + jointPrefix + "<joint>"
	}
	return 0, errors.New(msg)
}

// list joins names, the first max of them.
func list(names []string, max int) string {
	if len(names) > max {
		return strings.Join(names[:max], ", ") + fmt.Sprintf(", ... (%d more)", len(names)-max)
	}
	return strings.Join(names, ", ")
}

// explain turns an error of package expr into an *Error on the whole formula, listing the names it may use when it uses an unknown one.
func (s *scope) explain(err error, src string, offset int, lets []string) error {
	var e *expr.Error
	if !errors.As(err, &e) {
		return err
	}
	out := &Error{Formula: src, Column: offset + e.Column, Msg: e.Msg}
	if e.Unknown == "" {
		return out
	}
	fns := slices.Clone(expr.Funcs)
	for _, f := range Funcs {
		for _, one := range strings.Split(f.Name, "), ") {
			fns = append(fns, one[:strings.IndexByte(one, '(')])
		}
	}
	if e.Function {
		out.Msg = fmt.Sprintf("unknown function %q", e.Unknown)
		if near := formspec.Nearest(e.Unknown, fns); near != "" {
			out.Msg += fmt.Sprintf("; did you mean %q?", near)
		}
		out.Msg += "\nfunctions: " + strings.Join(fns, ", ")
		return out
	}
	var known []string
	for v, n := range Names {
		if s.missing(v) == "" {
			known = append(known, n.Name)
		}
	}
	known = append(known, expr.Consts...)
	known = append(known, s.custom...)
	known = append(known, lets...)
	all := append(slices.Clone(known), s.jointVars...)
	out.Msg = fmt.Sprintf("unknown name %q", e.Unknown)
	if near := formspec.Nearest(e.Unknown, all); near != "" {
		out.Msg += fmt.Sprintf("; did you mean %q?", near)
	}
	out.Msg += "\nnames: " + strings.Join(known, ", ")
	if len(s.jointVars) > 0 {
		out.Msg += "\njoint weights: " + list(s.jointVars, 60)
	}
	return out
}

// jointVarNames returns the names that read the weights of joints: w_ and the joint's name with _ for each character a name cannot have.
func jointVarNames(joints []string) []string {
	out := make([]string, len(joints))
	seen := map[string]bool{}
	for i, j := range joints {
		b := []byte("w_" + j)
		for k, c := range b {
			if !(c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
				b[k] = '_'
			}
		}
		name := string(b)
		for k := 2; seen[name]; k++ {
			name = fmt.Sprintf("%s_%d", b, k)
		}
		seen[name] = true
		out[i] = name
	}
	return out
}
