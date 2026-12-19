// Package animwarptest builds small animated glTF binaries with known root motion for the tests of kiln warpwin.
package animwarptest

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
)

// Node is one node of a synthetic model: its parent (-1 for a scene root), and optionally its translation and yaw at each of the clip's times, in its parent's frame.
type Node struct {
	Name        string
	Parent      int
	Rest        [3]float64
	Translation [][3]float64
	Yaw         []float64
}

// Clip is one animation over Times seconds.
type Clip struct {
	Name  string
	Times []float64
	Nodes []Node
}

// Times are n+1 evenly spaced times from 0 to dur.
func Times(dur float64, n int) []float64 {
	out := make([]float64, n+1)
	for i := range out {
		out[i] = dur * float64(i) / float64(n)
	}
	return out
}

// GLB packs a model whose nodes are clip.Nodes, with one animation that drives every node that has samples, linearly.
func GLB(clip Clip) []byte {
	var bin bytes.Buffer
	var views, accessors []map[string]any
	add := func(vals []float32, typ string, minmax bool) int {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
		off := bin.Len()
		for _, v := range vals {
			_ = binary.Write(&bin, binary.LittleEndian, v)
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": 4 * len(vals)})
		comps := map[string]int{"SCALAR": 1, "VEC3": 3, "VEC4": 4}[typ]
		acc := map[string]any{"bufferView": len(views) - 1, "componentType": 5126, "count": len(vals) / comps, "type": typ}
		if minmax {
			lo, hi := vals[0], vals[0]
			for _, v := range vals {
				lo, hi = min(lo, v), max(hi, v)
			}
			acc["min"], acc["max"] = []float32{lo}, []float32{hi}
		}
		accessors = append(accessors, acc)
		return len(accessors) - 1
	}
	times := make([]float32, len(clip.Times))
	for i, t := range clip.Times {
		times[i] = float32(t)
	}
	input := add(times, "SCALAR", true)
	nodes := make([]map[string]any, len(clip.Nodes))
	var roots []int
	var samplers, channels []map[string]any
	for i, n := range clip.Nodes {
		nodes[i] = map[string]any{"name": n.Name, "translation": []float64{n.Rest[0], n.Rest[1], n.Rest[2]}}
		if n.Parent < 0 {
			roots = append(roots, i)
		} else {
			kids, _ := nodes[n.Parent]["children"].([]int)
			nodes[n.Parent]["children"] = append(kids, i)
		}
		if len(n.Translation) > 0 {
			vals := make([]float32, 0, 3*len(n.Translation))
			for _, p := range n.Translation {
				vals = append(vals, float32(p[0]), float32(p[1]), float32(p[2]))
			}
			samplers = append(samplers, map[string]any{"input": input, "output": add(vals, "VEC3", false), "interpolation": "LINEAR"})
			channels = append(channels, map[string]any{"sampler": len(samplers) - 1, "target": map[string]any{"node": i, "path": "translation"}})
		}
		if len(n.Yaw) > 0 {
			vals := make([]float32, 0, 4*len(n.Yaw))
			for _, y := range n.Yaw {
				vals = append(vals, 0, float32(math.Sin(y/2)), 0, float32(math.Cos(y/2)))
			}
			samplers = append(samplers, map[string]any{"input": input, "output": add(vals, "VEC4", false), "interpolation": "LINEAR"})
			channels = append(channels, map[string]any{"sampler": len(samplers) - 1, "target": map[string]any{"node": i, "path": "rotation"}})
		}
	}
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []map[string]any{{"nodes": roots}},
		"nodes":       nodes,
		"buffers":     []map[string]any{{"byteLength": bin.Len()}},
		"bufferViews": views,
		"accessors":   accessors,
		"animations":  []map[string]any{{"name": clip.Name, "samplers": samplers, "channels": channels}},
	}
	js, err := json.Marshal(doc)
	if err != nil {
		panic(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	var out bytes.Buffer
	total := 12 + 8 + len(js) + 8 + bin.Len()
	for _, v := range []uint32{0x46546C67, 2, uint32(total), uint32(len(js)), 0x4E4F534A} {
		_ = binary.Write(&out, binary.LittleEndian, v)
	}
	out.Write(js)
	for _, v := range []uint32{uint32(bin.Len()), 0x004E4942} {
		_ = binary.Write(&out, binary.LittleEndian, v)
	}
	out.Write(bin.Bytes())
	return out.Bytes()
}

// Vault is a 1.6 s vault over a 1 m box whose near face is 2 m ahead: the root runs forward, its hands plant on the box top at 0.6 s and stay there while the body rises over it until 0.95 s, then the root lands 3.4 m ahead and runs out. The hands are children of the root, so their planted world points are fixed by solving their local translations.
func Vault() Clip {
	times := Times(1.6, 96)
	root := Node{Name: "Hips", Parent: -1}
	lh := Node{Name: "LeftHand", Parent: 0}
	rh := Node{Name: "RightHand", Parent: 0}
	lf := Node{Name: "LeftFoot", Parent: 0}
	rf := Node{Name: "RightFoot", Parent: 0}
	plantL, plantR := [3]float64{0.2, 1.0, 2.1}, [3]float64{-0.2, 1.0, 2.1}
	for _, t := range times {
		z := 3.5 * t
		y := 0.95
		if t > 0.6 && t < 1.2 {
			y = 0.95 + 0.55*math.Sin(math.Pi*(t-0.6)/0.6)
		}
		p := [3]float64{0, y, z}
		root.Translation = append(root.Translation, p)
		var hl, hr [3]float64
		if t >= 0.6 && t <= 0.95 {
			hl, hr = sub(plantL, p), sub(plantR, p)
		} else {
			swing := 0.25 * math.Sin(2*math.Pi*t*1.6)
			hl, hr = [3]float64{0.25, 0.05, swing}, [3]float64{-0.25, 0.05, -swing}
		}
		lh.Translation, rh.Translation = append(lh.Translation, hl), append(rh.Translation, hr)
		stride := 0.15 * math.Sin(2*math.Pi*t*1.6)
		lf.Translation = append(lf.Translation, [3]float64{0.12, -0.9 + 0.1*math.Max(0, math.Sin(2*math.Pi*t*1.6)), stride})
		rf.Translation = append(rf.Translation, [3]float64{-0.12, -0.9 + 0.1*math.Max(0, -math.Sin(2*math.Pi*t*1.6)), -stride})
	}
	return Clip{Name: "vault", Times: times, Nodes: []Node{root, lh, rh, lf, rf}}
}

// Lunge is a 1.2 s attack: the root idles at 0.3 m/s, lunges along its heading at up to 4 m/s between 0.3 s and 0.7 s, turning 20 degrees left, and slows back to 0.3 m/s on impact.
func Lunge() Clip {
	times := Times(1.2, 72)
	root := Node{Name: "Root", Parent: -1}
	hand := Node{Name: "RightHand", Parent: 0, Rest: [3]float64{-0.3, 1.3, 0.4}}
	x, z, yaw := 0.0, 0.0, 0.0
	for i, t := range times {
		if i > 0 {
			dt := t - times[i-1]
			mid := (t + times[i-1]) / 2
			v := 0.3
			if mid > 0.3 && mid < 0.7 {
				bump := math.Pow(math.Sin(math.Pi*(mid-0.3)/0.4), 2)
				v += 3.7 * bump
				yaw += (20 * math.Pi / 180) * dt / 0.4 * 2 * bump
			}
			x += v * dt * math.Sin(yaw)
			z += v * dt * math.Cos(yaw)
		}
		root.Translation = append(root.Translation, [3]float64{x, 0, z})
		root.Yaw = append(root.Yaw, yaw)
	}
	return Clip{Name: "lunge", Times: times, Nodes: []Node{root, hand}}
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
