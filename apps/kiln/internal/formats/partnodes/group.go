package partnodes

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// Stage writes plan into glb, which has a node for every part, for Group to find, also after another pass has read and written the file. The nodes that a clip moves are made at once, with their parts below them and the clip, so that the file already moves. No part moves from its place by it.
func Stage(glb []byte, plan *Plan) ([]byte, error) {
	f, err := open(glb)
	if err != nil {
		return nil, err
	}
	leaf := leaves(f.nodes)
	moving := plan.moving()
	// made is the node made for each node of the plan, and at where it stands, as a reader adds the offsets up.
	made, at := make([]int, len(plan.Nodes)), make([][3]float32, len(plan.Nodes))
	carrier := func(n int) int {
		for n >= 0 && !moving[n] {
			n = plan.Nodes[n].Parent
		}
		return n
	}
	targets := map[string]int{}
	var roots []int
	moved := map[int]bool{}
	holder := -1
	for i, n := range plan.Nodes {
		if up := carrier(i); up == i {
			made[i] = len(f.nodes)
			targets[n.Name] = made[i]
			nd := node{Name: n.Name}
			above := carrier(n.Parent)
			var base [3]float32
			if above >= 0 {
				base = at[above]
				f.nodes[made[above]].Children = append(f.nodes[made[above]].Children, made[i])
			} else {
				roots = append(roots, made[i])
			}
			nd.Translation, at[i] = offset(n.Origin, base)
			f.nodes = append(f.nodes, nd)
		}
		for _, p := range n.Parts {
			k, ok := leaf[p]
			if !ok {
				continue
			}
			if holder < 0 {
				holder = k
			}
			if up := carrier(i); up >= 0 {
				moved[k] = true
				f.nodes[k].Translation = []float32{-at[up][0], -at[up][1], -at[up][2]}
				f.nodes[made[up]].Children = append(f.nodes[made[up]].Children, k)
			}
		}
	}
	if holder < 0 {
		return nil, errors.New("the file has none of the parts of the plan")
	}
	extras := map[string]json.RawMessage{}
	if old := f.nodes[holder].Extras; len(old) > 0 {
		if err := json.Unmarshal(old, &extras); err != nil {
			return nil, err
		}
	}
	if extras[planKey], err = json.Marshal(plan); err != nil {
		return nil, err
	}
	if f.nodes[holder].Extras, err = json.Marshal(extras); err != nil {
		return nil, err
	}
	for s := range f.scenes {
		f.scenes[s].Nodes = slices.DeleteFunc(f.scenes[s].Nodes, func(n int) bool { return moved[n] })
		if s == 0 {
			f.scenes[s].Nodes = append(f.scenes[s].Nodes, roots...)
		}
	}
	if err := f.animate(plan.Clips, targets); err != nil {
		return nil, err
	}
	return f.bytes()
}

// offset is the translation from base to p and where a reader then finds p.
func offset(p [3]float64, base [3]float32) (by []float32, at [3]float32) {
	by = make([]float32, 3)
	for a := range by {
		by[a] = float32(p[a]) - base[a]
		at[a] = base[a] + by[a]
	}
	return by, at
}

// leaves are the nodes that draw something, by name.
func leaves(nodes []node) map[string]int {
	out := map[string]int{}
	for i, n := range nodes {
		if n.Mesh == nil {
			continue
		}
		if _, ok := out[n.Name]; !ok {
			out[n.Name] = i
		}
	}
	return out
}

// Group makes the nodes of the plan that Stage wrote into glb out of its parts: each has one primitive for every material in it, its origin where the plan says, and the names of its parts in its extras. It reports false, with glb as it is, for a file without a plan or with something in it that the plan does not know.
func Group(glb []byte) ([]byte, bool, error) {
	f, err := open(glb)
	if err != nil {
		return nil, false, err
	}
	plan, ok := planOf(f.nodes)
	if !ok {
		return glb, false, nil
	}
	var meshes []mesh
	b := &buffer{from: f.bin}
	if err := errors.Join(f.get("meshes", &meshes), f.get("accessors", &b.accessors), f.get("bufferViews", &b.views)); err != nil {
		return nil, false, err
	}
	leaf := leaves(f.nodes)
	known := map[int]bool{}
	for _, n := range plan.Nodes {
		for _, p := range n.Parts {
			if k, ok := leaf[p]; ok {
				known[k] = true
			}
		}
	}
	for i, n := range f.nodes {
		if n.Mesh != nil && (!known[i] || *n.Mesh < 0 || *n.Mesh >= len(meshes)) || n.Skin != nil || n.Camera != nil {
			return glb, false, nil
		}
	}
	var nodes []node
	var out []mesh
	var roots []int
	targets := map[string]int{}
	at := make([][3]float32, len(plan.Nodes))
	for i, n := range plan.Nodes {
		var base [3]float32
		if n.Parent >= 0 {
			base = at[n.Parent]
			nodes[n.Parent].Children = append(nodes[n.Parent].Children, i)
		} else {
			roots = append(roots, i)
		}
		nd := node{Name: n.Name}
		nd.Translation, at[i] = offset(n.Origin, base)
		if nd.Translation[0] == 0 && nd.Translation[1] == 0 && nd.Translation[2] == 0 {
			nd.Translation = nil
		}
		targets[n.Name] = i
		m := mesh{Name: n.Name}
		var groups [][]primitive
		index := map[string]int{}
		var inside []Part
		for _, name := range n.Parts {
			k, ok := leaf[name]
			if !ok {
				continue
			}
			part := Part{Name: name, Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
			for _, p := range meshes[*f.nodes[k].Mesh].Primitives {
				key, err := b.kind(&p)
				if err != nil {
					return nil, false, err
				}
				pos := b.accessors[p.Attributes["POSITION"]]
				if len(pos.Min) != 3 || len(pos.Max) != 3 {
					return nil, false, fmt.Errorf("the positions of %s have no bounds", name)
				}
				for a := range 3 {
					part.Min[a], part.Max[a] = min(part.Min[a], round(pos.Min[a]-at[i][a])), max(part.Max[a], round(pos.Max[a]-at[i][a]))
				}
				g, ok := index[key]
				if !ok {
					g = len(groups)
					index[key], groups = g, append(groups, nil)
				}
				groups[g] = append(groups[g], p)
			}
			if part.Min[0] <= part.Max[0] {
				inside = append(inside, part)
			}
		}
		for _, g := range groups {
			p, err := b.merge(g, at[i])
			if err != nil {
				return nil, false, fmt.Errorf("%s: %w", n.Name, err)
			}
			m.Primitives = append(m.Primitives, p)
		}
		if len(m.Primitives) > 0 {
			k := len(out)
			nd.Mesh, out = &k, append(out, m)
		}
		extras := map[string]any{}
		if len(inside) > 1 || len(inside) == 1 && inside[0].Name != n.Name {
			extras[PartsKey] = inside
		}
		if len(n.Warp) > 0 && len(inside) > 0 {
			extras[WarpKey] = n.Warp.Moved(1, cadcore.Vec3{X: -float64(at[i][0]), Y: -float64(at[i][1]), Z: -float64(at[i][2])})
		}
		if len(extras) > 0 {
			if nd.Extras, err = json.Marshal(extras); err != nil {
				return nil, false, err
			}
		}
		nodes = append(nodes, nd)
	}
	var images []map[string]json.RawMessage
	if err := f.get("images", &images); err != nil {
		return nil, false, err
	}
	for _, img := range images {
		var v int
		if img["bufferView"] == nil {
			continue
		}
		if err := json.Unmarshal(img["bufferView"], &v); err != nil {
			return nil, false, err
		}
		if v, err = b.keep(v); err != nil {
			return nil, false, err
		}
		if img["bufferView"], err = json.Marshal(v); err != nil {
			return nil, false, err
		}
	}
	f.nodes, f.bin = nodes, b.to
	first := scene{Nodes: roots}
	if len(f.scenes) > 0 {
		first.Name = f.scenes[0].Name
	}
	f.scenes = []scene{first}
	delete(f.doc, "animations")
	if err := errors.Join(f.set("images", images, len(images)), f.set("meshes", out, len(out)), f.set("accessors", b.accessed, len(b.accessed)), f.set("bufferViews", b.viewed, len(b.viewed)), f.set("scene", 0, 1)); err != nil {
		return nil, false, err
	}
	if err := f.animate(plan.Clips, targets); err != nil {
		return nil, false, err
	}
	raw, err := f.bytes()
	return raw, err == nil, err
}

// round is a bound to a hundredth of a millimetre, which is enough to find a part by.
func round(x float32) float64 { return math.Round(float64(x)*1e5) / 1e5 }

// kind is what the primitives have in common that Group makes one of.
func (b *buffer) kind(p *primitive) (string, error) {
	pos, ok := p.Attributes["POSITION"]
	if !ok || p.Targets != nil || p.Mode != nil && *p.Mode != 4 {
		return "", errors.New("a part is not made of plain triangles")
	}
	if pos < 0 || pos >= len(b.accessors) || b.accessors[pos].ComponentType != typeFloat {
		return "", errors.New("the positions of a part are not plain floats")
	}
	_, rest := facesOf(p.Extras)
	var s strings.Builder
	if p.Material != nil {
		fmt.Fprintf(&s, "%d", *p.Material)
	}
	fmt.Fprintf(&s, "|%s|%s", p.Extensions, rest)
	for _, name := range slices.Sorted(maps.Keys(p.Attributes)) {
		i := p.Attributes[name]
		if i < 0 || i >= len(b.accessors) {
			return "", fmt.Errorf("there is no accessor %d", i)
		}
		a := &b.accessors[i]
		fmt.Fprintf(&s, "|%s %s %d %t", name, a.Type, a.ComponentType, a.Normalized)
	}
	return s.String(), nil
}

// Animate adds clips to glb, whose tracks name nodes of it. A node turns about its own origin and along its own axes.
func Animate(glb []byte, clips []Clip) ([]byte, error) {
	f, err := open(glb)
	if err != nil {
		return nil, err
	}
	targets := map[string]int{}
	for i, n := range f.nodes {
		if _, ok := targets[n.Name]; !ok {
			targets[n.Name] = i
		}
	}
	if err := f.animate(clips, targets); err != nil {
		return nil, err
	}
	return f.bytes()
}

type animation struct {
	Name     string             `json:"name,omitempty"`
	Channels []animationChannel `json:"channels"`
	Samplers []animationSampler `json:"samplers"`
}

type animationChannel struct {
	Sampler int             `json:"sampler"`
	Target  animationTarget `json:"target"`
}

type animationTarget struct {
	Node int    `json:"node"`
	Path string `json:"path"`
}

type animationSampler struct {
	Input         int    `json:"input"`
	Interpolation string `json:"interpolation"`
	Output        int    `json:"output"`
}

// animate adds the clips, whose tracks move the nodes that targets gives.
func (f *file) animate(clips []Clip, targets map[string]int) error {
	if len(clips) == 0 {
		return nil
	}
	b := &buffer{to: slices.Clone(f.bin)}
	var raw []json.RawMessage
	if err := errors.Join(f.get("accessors", &b.accessed), f.get("bufferViews", &b.viewed), f.get("animations", &raw)); err != nil {
		return err
	}
	for i := range clips {
		c := &clips[i]
		if err := c.Check(); err != nil {
			return fmt.Errorf("motion %s: %w", c.Name, err)
		}
		a := animation{Name: c.Name}
		inputs := map[string]int{}
		for t := range c.Tracks {
			track := &c.Tracks[t]
			n, ok := targets[track.Node]
			if !ok {
				return fmt.Errorf("motion %s: there is no node %s", c.Name, track.Node)
			}
			at, by := c.course(track)
			stamps, key := make([][]float32, len(at)), ""
			for k, s := range at {
				stamps[k] = []float32{float32(s)}
				key += fmt.Sprintf("%x,", math.Float32bits(float32(s)))
			}
			input, ok := inputs[key]
			if !ok {
				input = b.writeFloats("SCALAR", stamps, true)
				inputs[key] = input
			}
			if len(f.nodes[n].Matrix) > 0 || f.nodes[n].Skin != nil {
				return fmt.Errorf("motion %s: %s is skinned or sheared, so it has no place of its own to move from: give the clip to its bones with kiln clip", c.Name, track.Node)
			}
			path, typ, rows := f.nodes[n].course(track, by)
			a.Channels = append(a.Channels, animationChannel{len(a.Samplers), animationTarget{n, path}})
			a.Samplers = append(a.Samplers, animationSampler{input, "LINEAR", b.writeFloats(typ, rows, false)})
		}
		r, err := json.Marshal(a)
		if err != nil {
			return err
		}
		raw = append(raw, r)
	}
	f.bin = b.to
	return errors.Join(f.set("accessors", b.accessed, len(b.accessed)), f.set("bufferViews", b.viewed, len(b.viewed)), f.set("animations", raw, len(raw)))
}

// course is the property of n that the track changes and its value at each key, where the track has gone as far as by says.
func (n *node) course(t *Track, by []float64) (path, typ string, rows [][]float32) {
	rest := [4]float64{3: 1}
	if len(n.Rotation) == 4 {
		for a := range rest {
			rest[a] = float64(n.Rotation[a])
		}
	}
	if t.Rotates() {
		for _, deg := range by {
			s, c := math.Sincos(deg * math.Pi / 360)
			q := times(rest, [4]float64{s * t.Axis[0], s * t.Axis[1], s * t.Axis[2], c})
			l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
			rows = append(rows, []float32{float32(q[0] / l), float32(q[1] / l), float32(q[2] / l), float32(q[3] / l)})
		}
		return "rotation", "VEC4", rows
	}
	var from [3]float64
	if len(n.Translation) == 3 {
		for a := range from {
			from[a] = float64(n.Translation[a])
		}
	}
	// The axis turns with the node.
	q := times(times(rest, [4]float64{t.Axis[0], t.Axis[1], t.Axis[2], 0}), [4]float64{-rest[0], -rest[1], -rest[2], rest[3]})
	for _, d := range by {
		rows = append(rows, []float32{float32(from[0] + d*q[0]), float32(from[1] + d*q[1]), float32(from[2] + d*q[2])})
	}
	return "translation", "VEC3", rows
}

// times is the quaternion that turns by b and then by a.
func times(a, b [4]float64) [4]float64 {
	return [4]float64{
		a[3]*b[0] + a[0]*b[3] + a[1]*b[2] - a[2]*b[1],
		a[3]*b[1] - a[0]*b[2] + a[1]*b[3] + a[2]*b[0],
		a[3]*b[2] + a[0]*b[1] - a[1]*b[0] + a[2]*b[3],
		a[3]*b[3] - a[0]*b[0] - a[1]*b[1] - a[2]*b[2],
	}
}
