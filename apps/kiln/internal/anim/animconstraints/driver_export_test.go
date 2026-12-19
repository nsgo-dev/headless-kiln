package animconstraints

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/jsonschema"
)

// dexpTestGLB builds Root > UpperArm > Forearm, a Body mesh with morph targets fix, smile and wide and an Anchor, and the clip "flex": UpperArm and Forearm turn through nine seeded rotations about tilted axes, keyed every 0.25 s.
func dexpTestGLB(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	var views, accessors []map[string]any
	add := func(vals []float32, typ string, lo, hi []float32) int {
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": 4 * len(vals)})
		comps := map[string]int{"SCALAR": 1, "VEC3": 3, "VEC4": 4}[typ]
		acc := map[string]any{"bufferView": len(views) - 1, "componentType": 5126, "count": len(vals) / comps, "type": typ}
		if lo != nil {
			acc["min"], acc["max"] = lo, hi
		}
		accessors = append(accessors, acc)
		return len(accessors) - 1
	}
	pos := add([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", []float32{0, 0, 0}, []float32{1, 1, 0})
	var targets []map[string]int
	for k := range 3 {
		d := make([]float32, 9)
		d[k] = 0.1
		targets = append(targets, map[string]int{"POSITION": add(d, "VEC3", nil, nil)})
	}
	const keys = 9
	var times []float32
	for k := range keys {
		times = append(times, float32(k)*0.25)
	}
	in := add(times, "SCALAR", []float32{0}, []float32{times[keys-1]})
	rotKeys := func(axis [3]float64, amp, phase float64) int {
		n := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
		var vals []float32
		for k := range keys {
			a := amp * math.Sin(phase+1.3*float64(k))
			s, c := math.Sincos(a / 2)
			vals = append(vals, float32(s*axis[0]/n), float32(s*axis[1]/n), float32(s*axis[2]/n), float32(c))
		}
		return add(vals, "VEC4", nil, nil)
	}
	upper := rotKeys([3]float64{1, 0.2, 0.4}, 1.1, 0.3)
	fore := rotKeys([3]float64{0.3, 1, 0.8}, 2.4, 1.1)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "Root", "children": []int{1, 3, 4}},
			{"name": "UpperArm", "translation": []float32{0, 1, 0}, "children": []int{2}},
			{"name": "Forearm", "translation": []float32{0, 1, 0}},
			{"name": "Body", "mesh": 0, "extras": map[string]any{"keep": "me"}},
			{"name": "Anchor", "translation": []float32{0.5, 0, 0.2}},
		},
		"meshes": []map[string]any{{
			"weights":    []float32{0, 0, 0},
			"extras":     map[string]any{"targetNames": []string{"fix", "smile", "wide"}},
			"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": pos}, "targets": targets}},
		}},
		"animations": []map[string]any{{
			"name": "flex",
			"samplers": []map[string]any{
				{"input": in, "output": upper, "interpolation": "LINEAR"},
				{"input": in, "output": fore, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 1, "path": "rotation"}},
				{"sampler": 1, "target": map[string]any{"node": 2, "path": "rotation"}},
			},
		}},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": views,
		"accessors":   accessors,
	}
	return asttPackTestGLB(t, doc, bin)
}

// dexpDrivers are a linear-range corrective on the elbow angle, a cone falloff on the forearm's twist scaled by its world pitch, and an average that reads the first driver's output.
var dexpDrivers = []string{
	"Body/morph:fix = clamp(bend / radians(90), 0, 1); bend = rotation_diff:UpperArm,Forearm",
	"Body/morph:smile = max(0, 1 - (tw / radians(60)) ^ 2) * clamp(sw, 0, 1); tw = transform:Forearm/rot_y, space=local, mode=swing_twist_y; sw = transform:Forearm/rot_x",
	"Body/morph:wide = average; a = distance:Forearm,Anchor; b = single_prop:Body/morph:fix",
}

func dexpExport(t *testing.T, glb []byte, rules ...string) ([]byte, animrootmotion.DriverExport) {
	t.Helper()
	out, exp, err := animrootmotion.ExportDrivers(glb, drvRules(t, rules...))
	if err != nil {
		t.Fatal(err)
	}
	return out, exp
}

// dexpStored decodes extras.kiln_drivers of node i the way an engine would, from the JSON chunk alone.
func dexpStored(t *testing.T, glb []byte, i int) (any, animrootmotion.DriverExport) {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	var extras map[string]json.RawMessage
	if err := json.Unmarshal(doc.Nodes[i].Extras, &extras); err != nil {
		t.Fatal(err)
	}
	var generic any
	if err := json.Unmarshal(extras[animrootmotion.DriverExtrasKey], &generic); err != nil {
		t.Fatal(err)
	}
	var exp animrootmotion.DriverExport
	if err := json.Unmarshal(extras[animrootmotion.DriverExtrasKey], &exp); err != nil {
		t.Fatal(err)
	}
	return generic, exp
}

// The reference engine below follows the formulas in docs/public/en/authoring.md, sharing no code with drvPose.
type dq [4]float64

// x, y, z, w

func dqMul(a, b dq) dq {
	return dq{
		a[3]*b[0] + a[0]*b[3] + a[1]*b[2] - a[2]*b[1],
		a[3]*b[1] - a[0]*b[2] + a[1]*b[3] + a[2]*b[0],
		a[3]*b[2] + a[0]*b[1] - a[1]*b[0] + a[2]*b[3],
		a[3]*b[3] - a[0]*b[0] - a[1]*b[1] - a[2]*b[2],
	}
}

func dqRotate(q dq, v [3]float64) [3]float64 {
	r := dqMul(dqMul(q, dq{v[0], v[1], v[2], 0}), dq{-q[0], -q[1], -q[2], q[3]})
	return [3]float64{r[0], r[1], r[2]}
}

// dqEuler decomposes q into the angles of order "ijk": m is its rotation matrix, s the order's parity.
func dqEuler(q dq, order string) [3]float64 {
	x, y, z, w := q[0], q[1], q[2], q[3]
	m := [3][3]float64{
		{1 - 2*(y*y+z*z), 2 * (x*y - w*z), 2 * (x*z + w*y)},
		{2 * (x*y + w*z), 1 - 2*(x*x+z*z), 2 * (y*z - w*x)},
		{2 * (x*z - w*y), 2 * (y*z + w*x), 1 - 2*(x*x+y*y)},
	}
	i, j, k := int(order[0]-'x'), int(order[1]-'x'), int(order[2]-'x')
	s := 1.0
	if (j-i+3)%3 != 1 {
		s = -1
	}
	var e [3]float64
	cy := math.Hypot(m[i][i], m[j][i])
	e[j] = math.Atan2(-s*m[k][i], cy)
	if cy > 1e-9 {
		e[i] = math.Atan2(s*m[k][j], m[k][k])
		e[k] = math.Atan2(s*m[j][i], m[i][i])
	} else {
		e[i] = math.Atan2(-s*m[j][k], m[j][j])
	}
	return e
}

type dexpPose struct {
	parent []int
	t      [][3]float64
	r      []dq
	w      map[int][]float64
}

func (p *dexpPose) world(i int) ([3]float64, dq) {
	if p.parent[i] < 0 {
		return p.t[i], p.r[i]
	}
	pp, pq := p.world(p.parent[i])
	o := dqRotate(pq, p.t[i])
	return [3]float64{pp[0] + o[0], pp[1] + o[1], pp[2] + o[2]}, dqMul(pq, p.r[i])
}

func (p *dexpPose) Variable(t *testing.T, v animrootmotion.ExportedDriverVariable) float64 {
	switch v.Type {
	case "rotation_diff":
		_, a := p.world(v.Nodes[0].Index)
		_, b := p.world(v.Nodes[1].Index)
		d := dqMul(dq{-a[0], -a[1], -a[2], a[3]}, b)
		return 2 * math.Atan2(math.Sqrt(d[0]*d[0]+d[1]*d[1]+d[2]*d[2]), math.Abs(d[3]))
	case "distance":
		a, _ := p.world(v.Nodes[0].Index)
		b, _ := p.world(v.Nodes[1].Index)
		return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
	case "single_prop":
		if v.Path == "weights" {
			return p.w[v.Node.Index][*v.Index]
		}
	case "transform":
		q := p.r[v.Node.Index]
		if v.Space == "world" {
			_, q = p.world(v.Node.Index)
		}
		if v.Path == "rotation" {
			if mode, ok := strings.CutPrefix(v.RotationMode, "swing_twist_"); ok && int(mode[0]-'x') == *v.Index {
				if q[3] < 0 {
					q = dq{-q[0], -q[1], -q[2], -q[3]}
				}
				return 2 * math.Atan2(q[*v.Index], q[3])
			}
			return dqEuler(q, v.RotationMode)[*v.Index]
		}
	}
	t.Fatalf("the reference engine does not read %+v", v)
	return 0
}

func dexpRun(t *testing.T, prog []any, vars map[string]float64) float64 {
	t.Helper()
	var st []float64
	pop := func() float64 { v := st[len(st)-1]; st = st[:len(st)-1]; return v }
	for _, tok := range prog {
		if x, ok := tok.(float64); ok {
			st = append(st, x)
			continue
		}
		s := tok.(string)
		if name, ok := strings.CutPrefix(s, "$"); ok {
			st = append(st, vars[name])
			continue
		}
		if fn, n, ok := strings.Cut(s, "/"); ok && fn != "" {
			args := make([]float64, 0)
			for range int(n[0] - '0') {
				args = append([]float64{pop()}, args...)
			}
			switch fn {
			case "clamp":
				st = append(st, math.Max(args[1], math.Min(args[2], args[0])))
			case "max":
				st = append(st, math.Max(args[0], args[1]))
			case "radians":
				st = append(st, args[0]*math.Pi/180)
			default:
				t.Fatalf("function %s", fn)
			}
			continue
		}
		if s == "neg" {
			st = append(st, -pop())
			continue
		}
		b, a := pop(), pop()
		switch s {
		case "+":
			st = append(st, a+b)
		case "-":
			st = append(st, a-b)
		case "*":
			st = append(st, a*b)
		case "/":
			st = append(st, a/b)
		case "^":
			st = append(st, math.Pow(a, b))
		default:
			t.Fatalf("operator %s", s)
		}
	}
	if len(st) != 1 {
		t.Fatalf("program leaves %d values", len(st))
	}
	return st[0]
}

func TestExportedDriversReproduceBakedWeights(t *testing.T) {
	src := dexpTestGLB(t)
	baked, _, err := ApplyDrivers(src, DriverOptions{Drivers: drvRules(t, dexpDrivers...)})
	if err != nil {
		t.Fatal(err)
	}
	out, _ := dexpExport(t, baked, dexpDrivers...)
	_, exp := dexpStored(t, out, 3)
	if len(exp.Drivers) != 3 {
		t.Fatalf("%d stored drivers, want 3", len(exp.Drivers))
	}

	doc, err := gltf.Load(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	clip := doc.Animations[0]
	weights := drvChannelOf(t, out, 3, gltf.PathWeights)
	var hit [3]bool
	for k := range clip.Channels[0].Times {
		p := &dexpPose{w: map[int][]float64{3: {0, 0, 0}}}
		for _, n := range doc.Nodes {
			p.parent = append(p.parent, n.Parent)
			p.t = append(p.t, [3]float64{float64(n.Translation.X), float64(n.Translation.Y), float64(n.Translation.Z)})
			p.r = append(p.r, dq{float64(n.Rotation.X), float64(n.Rotation.Y), float64(n.Rotation.Z), float64(n.Rotation.W)})
		}
		for _, ch := range clip.Channels {
			v := ch.Values[4*k:]
			q := dq{float64(v[0]), float64(v[1]), float64(v[2]), float64(v[3])}
			n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
			p.r[ch.TargetNode] = dq{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
		}
		for _, d := range exp.Drivers {
			vars := map[string]float64{}
			var sum float64
			for _, v := range d.Variables {
				vars[v.Name] = p.Variable(t, v)
				sum += vars[v.Name]
			}
			var y float64
			switch d.Type {
			case "scripted":
				y = dexpRun(t, d.Program, vars)
			case "average":
				y = sum / float64(len(d.Variables))
			}
			p.w[d.Node.Index][d.Index] = y
			if got := float64(weights.Values[3*k+d.Index]); math.Abs(got-y) > 1e-4 {
				t.Errorf("key %d %s: engine %.6f, baked %.6f", k, d.Channel, y, got)
			}
			if y > 0.05 && y < 0.95 {
				hit[d.Index] = true
			}
		}
	}
	if !hit[0] || !hit[1] {
		t.Errorf("the poses leave a driver saturated: %v", hit)
	}
}

func dexpJSONField(f reflect.StructField) jsonschema.Field {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return jsonschema.Field{Name: name, Skip: name == "-"}
}

func TestExportedDriversMatchSchema(t *testing.T) {
	schema, err := jsonschema.Reflect(reflect.TypeFor[animrootmotion.DriverExport](), jsonschema.Options{FieldName: dexpJSONField})
	if err != nil {
		t.Fatal(err)
	}
	out, _ := dexpExport(t, dexpTestGLB(t), dexpDrivers...)
	stored, exp := dexpStored(t, out, 3)
	if err := schema.Validate(stored); err != nil {
		t.Fatal(err)
	}
	fix := exp.Drivers[0]
	if fix.Path != "weights" || fix.Index != 0 || fix.Channel != "morph:fix" || fix.Node != (animrootmotion.DriverNodeRef{Index: 3, Name: "Body"}) {
		t.Errorf("fix target %+v", fix)
	}
	if got := fmt.Sprint(fix.Program); got != "[$bend 90 radians/1 / 0 1 clamp/3]" {
		t.Errorf("fix program %s", got)
	}
	v := fix.Variables[0]
	if v.Nodes[0] != (animrootmotion.DriverNodeRef{Index: 1, Name: "UpperArm"}) || v.Nodes[1] != (animrootmotion.DriverNodeRef{Index: 2, Name: "Forearm"}) || v.Rest == nil || *v.Rest != 0 || fix.Rest == nil || *fix.Rest != 0 {
		t.Errorf("fix variable %+v rest %v", v, fix.Rest)
	}
	if got := *exp.Drivers[2].Variables[0].Rest; math.Abs(got-math.Sqrt(0.25+4+0.04)) > 1e-6 {
		t.Errorf("distance at rest %v", got)
	}
	bad := map[string]any{"version": 1.0, "drivers": []any{map[string]any{"order": 0.0, "node": map[string]any{"index": 3.0}, "channel": "morph:fix", "path": "color", "index": 0.0, "type": "scripted", "variables": []any{}}}}
	if schema.Validate(bad) == nil {
		t.Error("the schema accepts path color")
	}
}

func TestExportedDriversRoundTrip(t *testing.T) {
	src := dexpTestGLB(t)
	out, exp := dexpExport(t, src, dexpDrivers...)
	read, err := animrootmotion.ReadDrivers(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(read) != 3 {
		t.Fatalf("read %d drivers", len(read))
	}
	for i, d := range read {
		if d.Target.Node != "Body" || d.Expression != drvRules(t, dexpDrivers[i])[0].Expression || len(d.Variables) != len(exp.Drivers[i].Variables) {
			t.Errorf("drivers[%d] read back as %+v", i, d)
		}
	}
	again, _, err := animrootmotion.ExportDrivers(out, read)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, out) {
		t.Error("exporting the drivers read back changes the file")
	}
	doc, _ := gltf.Load(out, nil)
	if !strings.Contains(string(doc.Nodes[3].Extras), `"keep":"me"`) {
		t.Errorf("node extras lost: %s", doc.Nodes[3].Extras)
	}

	// Baking from the stored drivers matches baking from the rules, and the bake keeps them.
	explicit, _, err := ApplyDrivers(src, DriverOptions{Drivers: drvRules(t, dexpDrivers...)})
	if err != nil {
		t.Fatal(err)
	}
	stored, _, err := ApplyDrivers(out, DriverOptions{Drivers: read})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := drvChannelOf(t, explicit, 3, gltf.PathWeights), drvChannelOf(t, stored, 3, gltf.PathWeights); !reflect.DeepEqual(a.Values, b.Values) {
		t.Error("stored drivers bake other weights")
	}
	if kept, err := animrootmotion.ReadDrivers(stored); err != nil || len(kept) != 3 {
		t.Errorf("the bake keeps %d stored drivers (%v)", len(kept), err)
	}

	// A new driver replaces the stored one writing the same target and runs after the others.
	re, exp2 := dexpExport(t, out, "Body/morph:fix = bend / pi; bend = rotation_diff:UpperArm,Forearm")
	if len(exp2.Drivers) != 3 || exp2.Drivers[2].Channel != "morph:fix" || exp2.Drivers[2].Expression != "bend / pi" || exp2.Drivers[0].Channel != "morph:smile" {
		t.Errorf("merged drivers %+v", exp2.Drivers)
	}
	if r, _ := animrootmotion.ReadDrivers(re); len(r) != 3 || r[2].Expression != "bend / pi" {
		t.Errorf("merged drivers read back %+v", r)
	}
}

func TestExportedDriversMoveWithRenumberedNodes(t *testing.T) {
	out, _ := dexpExport(t, dexpTestGLB(t), dexpDrivers[0])
	// Rename so the stored index of UpperArm holds another name and UpperArm names another node; the reader follows the name.
	out, err := animcore.RenameGLBNodes(out, map[int]string{1: "Shoulder", 4: "UpperArm"})
	if err != nil {
		t.Fatal(err)
	}
	read, err := animrootmotion.ReadDrivers(out)
	if err != nil {
		t.Fatal(err)
	}
	if got := read[0].Variables[0].Nodes; got[0] != "UpperArm" {
		t.Errorf("nodes %v", got)
	}
}

func TestDriversWithoutExportLeaveNoExtras(t *testing.T) {
	src := dexpTestGLB(t)
	baked, _, err := ApplyDrivers(src, DriverOptions{Drivers: drvRules(t, dexpDrivers...)})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(baked, []byte(animrootmotion.DriverExtrasKey)) {
		t.Error("a bake without -export stores drivers")
	}
	if d, err := animrootmotion.ReadDrivers(baked); err != nil || len(d) != 0 {
		t.Errorf("read %v, %v", d, err)
	}
}
