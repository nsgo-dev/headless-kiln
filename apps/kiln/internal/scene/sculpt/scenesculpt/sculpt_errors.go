package scenesculpt

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// SculptNote is a warning a sculpt's compile leaves about one key of one primitive: the key at Field, called Key in every primitive, and what makes it do nothing or do something else than it seems.
type SculptNote struct {
	// Src is the index of the authored primitive, whose copies share its keys.
	Src                        int
	Code, Field, Key, Why, Fix string
}

// NoteDiagnostics are the notes as warnings on their keys' lines. The notes of one code and key, as a script that writes hundreds of primitives makes them, come as one warning, on the first primitive's line, that counts the others.
func NoteDiagnostics(file string, data []byte, notes []SculptNote, tag func(path string) string) []diag.Diagnostic {
	type kind struct{ code, key string }
	at := map[kind]int{}
	seen := map[kind]map[int]bool{}
	var out []diag.Diagnostic
	for _, n := range notes {
		k := kind{n.Code, n.Key}
		if seen[k][n.Src] {
			continue
		}
		if seen[k] == nil {
			seen[k] = map[int]bool{}
			at[k] = len(out)
			line, col := SculptFindField(data, n.Field)
			out = append(out, diag.Diagnostic{Severity: diag.Warning, Code: n.Code, Stage: diag.StageBuild, File: file, Line: line, Column: col, Field: n.Field, Message: tag(n.Field) + ": " + n.Why, Fix: n.Fix})
		}
		seen[k][n.Src] = true
	}
	for k, i := range at {
		if more := len(seen[k]) - 1; more > 0 {
			s := "s"
			if more == 1 {
				s = ""
			}
			out[i].Message += fmt.Sprintf(" (and so for %d more primitive%s)", more, s)
		}
	}
	return out
}

// SculptMaxErrors is the most errors of one file SculptErrorDiagnostics looks for.
const SculptMaxErrors = 20

// SculptErrorDiagnostics are the diagnostics of doc, read from file's data, whose compile failed with err, in the order of their lines. A compile stops at its first error, so each one's place is replaced by something harmless in a copy of doc and compile runs again for the next, up to SculptMaxErrors: a file written by a script then shows all its mistakes at once. What an error may have caused is left out: once a primitive is replaced, the ones snapped to the solid built before them may miss it.
func SculptErrorDiagnostics(file string, data []byte, doc *SculptDoc, err error, compile func(*SculptDoc) error) []diag.Diagnostic {
	out := []diag.Diagnostic{SculptDiagnostic(file, data, err)}
	if doc == nil {
		return out
	}
	d := *doc
	replaced := map[string]int{}
	stubs := 0
	for range 4 * SculptMaxErrors {
		var fe *SculptFieldError
		if !errors.As(err, &fe) || !replaceFailed(&d, fe.Field, replaced, &stubs) {
			break
		}
		if err = compile(&d); err == nil {
			break
		}
		if !errors.As(err, &fe) || caused(doc, fe.Field, stubs) {
			continue
		}
		next := SculptDiagnostic(file, data, err)
		if slices.ContainsFunc(out, func(o diag.Diagnostic) bool { return o.Field == next.Field && o.Message == next.Message }) {
			break
		}
		if len(out) == SculptMaxErrors {
			out[len(out)-1].Message += fmt.Sprintf(" (more errors follow; kiln lists the first %d)", SculptMaxErrors)
			break
		}
		out = append(out, next)
	}
	slices.SortStableFunc(out, func(a, b diag.Diagnostic) int { return a.Line - b.Line })
	return out
}

// failedPath splits a field path into its first key, the index after it, and the key after that.
var failedPath = regexp.MustCompile(`^([A-Za-z]+)(?:\[(\d+)\])?(?:#\d+)?(?:\.([A-Za-z]+))?`)

// caused reports whether the error at field may come from one of the stubs in place of other primitives, since the primitive there takes its place from the solid before it.
func caused(doc *SculptDoc, field string, stubs int) bool {
	m := failedPath.FindStringSubmatch(field)
	if stubs == 0 || m == nil || m[1] != "primitives" || m[2] == "" {
		return false
	}
	i, _ := strconv.Atoi(m[2])
	if i >= len(doc.Primitives) {
		return false
	}
	p := &doc.Primitives[i]
	return p.Snap != nil || p.Conform != nil || p.Locks != nil || p.Cover != nil || p.On != "" || slices.ContainsFunc(p.Points, func(q SculptTubePoint) bool { return q.Snap != nil })
}

// replaceFailed changes the entry of d the error at field is about to one that compiles, a primitive to a small ball and anything else to itself without the key, and reports false when there is nothing left to change. done counts what it has changed before.
func replaceFailed(d *SculptDoc, field string, done map[string]int, stubs *int) bool {
	m := failedPath.FindStringSubmatch(field)
	if m == nil {
		return false
	}
	if m[1] == "primitives" {
		i, err := strconv.Atoi(m[2])
		at := "primitives" + m[2]
		if err != nil || i >= len(d.Primitives) || done[at] == 2 {
			return false
		}
		p := &d.Primitives[i]
		stub := SculptPrimitive{Name: p.Name, Shape: "sphere", Radius: 0.01, Pos: p.Pos, Group: p.Group, Mirror: p.Mirror}
		for _, v := range p.Pos {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				stub.Pos = [3]float64{}
			}
		}
		if done[at] == 1 {
			// Its group or its name failed too.
			stub.Name, stub.Group = "", ""
		}
		d.Primitives = slices.Clone(d.Primitives)
		d.Primitives[i] = stub
		done[at]++
		*stubs++
		return true
	}
	if done[field] > 0 {
		return false
	}
	done[field]++
	v := reflect.ValueOf(d).Elem()
	top, ok := yamlField(v, m[1])
	if !ok {
		return false
	}
	if m[2] == "" || top.Kind() != reflect.Slice || m[3] == "" {
		if m[3] == "" && m[2] == "" && top.Kind() == reflect.Slice && m[1] != "coats" && m[1] != "detail" && m[1] != "deform" {
			// The list as a whole is wrong, such as too long.
			return false
		}
		top.SetZero()
		if m[1] == "poses" {
			d.Pose = ""
		}
		return true
	}
	i, err := strconv.Atoi(m[2])
	if err != nil || i >= top.Len() || top.Type().Elem().Kind() != reflect.Struct {
		return false
	}
	own := reflect.MakeSlice(top.Type(), top.Len(), top.Len())
	reflect.Copy(own, top)
	top.Set(own)
	key, ok := yamlField(own.Index(i), m[3])
	if !ok {
		return false
	}
	switch {
	case m[3] == "name":
		key.SetString(fmt.Sprintf("unnamed-%s-%d", m[1], i))
	case m[1] == "bones" && m[3] == "tail":
		b := &d.Bones[i]
		b.Tail = [3]float64{b.Head[0], b.Head[1] + 1, b.Head[2]}
	default:
		key.SetZero()
	}
	return true
}

// yamlField is the field of the struct v whose yaml key is key.
func yamlField(v reflect.Value, key string) (reflect.Value, bool) {
	t := v.Type()
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ",")
		if name == key && t.Field(i).IsExported() {
			return v.Field(i), true
		}
	}
	return reflect.Value{}, false
}
