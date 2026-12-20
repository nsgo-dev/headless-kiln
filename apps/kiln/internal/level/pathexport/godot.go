package pathexport

import (
	"fmt"
	"strconv"
	"strings"
)

// Engines are the engines Files writes for, in order.
var Engines = []string{"godot", "unity", "unreal", "nsgo"}

// File is one output file, named relative to the output directory.
type File struct {
	Name string
	Data []byte
}

// Files returns set's files for engine, named after set.Name: Godot <name>.paths.tscn, Unity <name>.paths.unity.json and its editor script <name>.paths.unity.cs, Unreal <name>.paths.unreal.json and its editor script <name>.paths.unreal.py, NSGo Game <name>.paths.scene.yaml.
func Files(set *Set, engine string) ([]File, error) {
	if err := set.Validate(); err != nil {
		return nil, err
	}
	stem := set.Name + ".paths"
	switch engine {
	case "godot":
		return []File{{Name: stem + ".tscn", Data: godotScene(set)}}, nil
	case "unity":
		return unityFiles(set, stem)
	case "unreal":
		return unrealFiles(set, stem)
	case "nsgo":
		data, err := nsgoScene(set)
		if err != nil {
			return nil, err
		}
		return []File{{Name: stem + ".scene.yaml", Data: data}}, nil
	}
	return nil, fmt.Errorf("pathexport: unknown engine %q, want %s", engine, strings.Join(Engines, ", "))
}

// godotScene is a Godot 4 scene of one Path3D per path under a Node3D, in glTF's axes and units, which Godot shares. Each Curve3D packs its points as Curve3D::_get_data does (scene/resources/curve.cpp:2096-2117 in Godot 4.3): "points" holds in, out and position for each point, handles relative to the position, and "tilts" each point's tilt in radians. Godot 4.3's Curve3D has no closed flag, so a closed path repeats its first point at the end. Per-point width, scale, look-at targets and data are Path3D metadata arrays indexed by curve point (point_width, point_<key>); the path's attributes are string metadata.
func godotScene(set *Set) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "[gd_scene load_steps=%d format=3]\n", len(set.Paths)+1)
	for i := range set.Paths {
		p := &set.Paths[i]
		tilts := godotTilts(p)
		idx := godotIndices(p)
		fmt.Fprintf(&b, "\n[sub_resource type=\"Curve3D\" id=\"Curve3D_%d\"]\n_data = {\n\"points\": PackedVector3Array(", i+1)
		var nums []string
		for _, k := range idx {
			pt := p.Points[k]
			for _, v := range [][3]float64{pt.In, pt.Out, pt.Pos} {
				nums = append(nums, fnum(v[0]), fnum(v[1]), fnum(v[2]))
			}
		}
		b.WriteString(strings.Join(nums, ", "))
		b.WriteString("),\n\"tilts\": PackedFloat32Array(")
		b.WriteString(joinNums(tilts))
		fmt.Fprintf(&b, ")\n}\npoint_count = %d\n", len(idx))
	}
	fmt.Fprintf(&b, "\n[node name=%q type=\"Node3D\"]\n", godotName(set.Name)+"_paths")
	names := uniqueNames(set, godotName)
	for i := range set.Paths {
		p := &set.Paths[i]
		idx := godotIndices(p)
		fmt.Fprintf(&b, "\n[node name=%q type=\"Path3D\" parent=\".\"]\ncurve = SubResource(\"Curve3D_%d\")\n", names[i], i+1)
		fmt.Fprintf(&b, "metadata/closed = %t\n", p.Closed)
		for _, k := range p.AttrKeys() {
			fmt.Fprintf(&b, "metadata/%s = %s\n", identifier(k), strconv.Quote(p.Attrs[k]))
		}
		floats := func(key string, get func(Point) float64) {
			vals := make([]float64, len(idx))
			for j, k := range idx {
				vals[j] = get(p.Points[k])
			}
			fmt.Fprintf(&b, "metadata/point_%s = PackedFloat32Array(%s)\n", identifier(key), joinNums(vals))
		}
		if p.HasWidth() {
			floats("width", func(pt Point) float64 { return pt.Width })
		}
		floats("scale", func(pt Point) float64 { return scaleOf(pt) })
		if p.HasTarget() {
			var nums []string
			for _, k := range idx {
				t := targetOf(p.Points[k])
				nums = append(nums, fnum(t[0]), fnum(t[1]), fnum(t[2]))
			}
			fmt.Fprintf(&b, "metadata/point_target = PackedVector3Array(%s)\n", strings.Join(nums, ", "))
		}
		for _, key := range p.DataKeys() {
			floats(key, func(pt Point) float64 { return pt.Data[key] })
		}
	}
	return []byte(b.String())
}

// godotIndices are the points a Godot curve lists: every point, and the first again on a closed path.
func godotIndices(p *Path) []int {
	idx := make([]int, 0, len(p.Points)+1)
	for i := range p.Points {
		idx = append(idx, i)
	}
	if p.Closed {
		idx = append(idx, 0)
	}
	return idx
}

// godotName replaces the characters a Godot node name may not hold (. : @ / " %) with '_'.
func godotName(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(".:@/\"%", r) {
			return '_'
		}
		return r
	}, s)
}

// identifier replaces every character but ASCII letters, digits and '_' with '_', and prefixes '_' to a leading digit.
func identifier(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			b[i] = '_'
		}
	}
	if len(b) == 0 || b[0] >= '0' && b[0] <= '9' {
		b = append([]byte{'_'}, b...)
	}
	return string(b)
}

// uniqueNames are the paths' names through clean, numbered _2, _3 where two clean to the same name.
func uniqueNames(set *Set, clean func(string) string) []string {
	seen := map[string]int{}
	out := make([]string, len(set.Paths))
	for i, p := range set.Paths {
		n := clean(p.Name)
		seen[n]++
		if c := seen[n]; c > 1 {
			n += "_" + strconv.Itoa(c)
		}
		out[i] = n
	}
	return out
}

func scaleOf(pt Point) float64 {
	if pt.Scale == 0 {
		return 1
	}
	return pt.Scale
}

// targetOf is a point's look-at target, its own position when it has none.
func targetOf(pt Point) [3]float64 {
	if pt.Target != nil {
		return *pt.Target
	}
	return pt.Pos
}

func fnum(v float64) string { return strconv.FormatFloat(round6(v), 'g', -1, 64) }

func joinNums(vs []float64) string {
	s := make([]string, len(vs))
	for i, v := range vs {
		s[i] = fnum(v)
	}
	return strings.Join(s, ", ")
}

// godotFollowScript is the built-in script of the PathFollow2D nodes godotScene2D writes: Godot's PathFollow2D has a progress but no speed, so the script advances it each frame, and with ping_pong (its loop off, so that progress stops at the ends) turns back at either end.
const godotFollowScript = `extends PathFollow2D

@export var speed := 0.0
@export var ping_pong := false
var _dir := 1.0

func _process(delta: float) -> void:
	progress += speed * delta * _dir
	if ping_pong and (progress_ratio >= 1.0 or progress_ratio <= 0.0):
		_dir = -_dir
`

// godotScene2D is a Godot 4 scene of one Path2D per path under a Node2D, in Godot's 2D pixels, y down, which Tiled and NSGo Game share. Each Curve2D packs its points as Curve2D::_get_data does (scene/resources/curve.cpp in Godot 4.3): "points" holds in, out and position for each point, handles relative to the position. Godot 4.3's Curve2D has no closed flag, so a closed path repeats its first point at the end. Per-point widths and data are Path2D metadata arrays indexed by curve point (point_width, point_<key>); the path's attributes are string metadata. With follow, each Path2D has a PathFollow2D child named follower running the built-in script godotFollowScript.
func godotScene2D(set *Set, follow *Follower) []byte {
	var b strings.Builder
	steps := len(set.Paths) + 1
	if follow != nil {
		steps++
	}
	fmt.Fprintf(&b, "[gd_scene load_steps=%d format=3]\n", steps)
	for i := range set.Paths {
		p := &set.Paths[i]
		idx := godotIndices(p)
		fmt.Fprintf(&b, "\n[sub_resource type=\"Curve2D\" id=\"Curve2D_%d\"]\n_data = {\n\"points\": PackedVector2Array(", i+1)
		var nums []string
		for _, k := range idx {
			pt := p.Points[k]
			for _, v := range [][3]float64{pt.In, pt.Out, pt.Pos} {
				nums = append(nums, fnum(v[0]), fnum(v[1]))
			}
		}
		b.WriteString(strings.Join(nums, ", "))
		fmt.Fprintf(&b, ")\n}\npoint_count = %d\n", len(idx))
	}
	if follow != nil {
		fmt.Fprintf(&b, "\n[sub_resource type=\"GDScript\" id=\"GDScript_follow\"]\nscript/source = %q\n", godotFollowScript)
	}
	fmt.Fprintf(&b, "\n[node name=%q type=\"Node2D\"]\n", godotName(set.Name)+"_paths2d")
	names := uniqueNames(set, godotName)
	for i := range set.Paths {
		p := &set.Paths[i]
		idx := godotIndices(p)
		fmt.Fprintf(&b, "\n[node name=%q type=\"Path2D\" parent=\".\"]\ncurve = SubResource(\"Curve2D_%d\")\n", names[i], i+1)
		fmt.Fprintf(&b, "metadata/closed = %t\n", p.Closed)
		for _, k := range p.AttrKeys() {
			fmt.Fprintf(&b, "metadata/%s = %s\n", identifier(k), strconv.Quote(p.Attrs[k]))
		}
		floats := func(key string, get func(Point) float64) {
			vals := make([]float64, len(idx))
			for j, k := range idx {
				vals[j] = get(p.Points[k])
			}
			fmt.Fprintf(&b, "metadata/point_%s = PackedFloat32Array(%s)\n", identifier(key), joinNums(vals))
		}
		if p.HasWidth() {
			floats("width", func(pt Point) float64 { return pt.Width })
		}
		for _, key := range p.DataKeys() {
			floats(key, func(pt Point) float64 { return pt.Data[key] })
		}
		if follow != nil {
			fmt.Fprintf(&b, "\n[node name=\"follower\" type=\"PathFollow2D\" parent=%q]\n", names[i])
			fmt.Fprintf(&b, "rotates = %t\nloop = %t\nscript = SubResource(\"GDScript_follow\")\nspeed = %s\nping_pong = %t\n", follow.Rotates, follow.Mode == "loop", godotFloat(follow.Speed), follow.Mode == "pingpong")
		}
	}
	return []byte(b.String())
}

// godotFloat is v as a Godot float literal, with a decimal point when it is whole.
func godotFloat(v float64) string {
	s := fnum(v)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}
