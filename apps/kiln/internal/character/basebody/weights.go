package basebody

import (
	"fmt"
	"math"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
)

// StandardLandmarks are the template's own skeleton: an anime figure 1.55 m tall in an A-pose, facing +Z with its left toward +X, which the standard weights are bound on.
var StandardLandmarks = map[string]V3{
	"hips": {0, 0.82, 0}, "spine": {0, 0.94, -0.005}, "chest": {0, 1.07, -0.01}, "neck": {0, 1.245, -0.015}, "head": {0, 1.31, -0.01}, "headTop": {0, 1.55, 0},
	"clavicle.L": {0.025, 1.215, 0}, "shoulder.L": {0.125, 1.2, -0.012}, "elbow.L": {0.205, 0.975, -0.025}, "wrist.L": {0.275, 0.765, -0.005}, "handTip.L": {0.315, 0.6, 0.012},
	"clavicle.R": {-0.025, 1.215, 0}, "shoulder.R": {-0.125, 1.2, -0.012}, "elbow.R": {-0.205, 0.975, -0.025}, "wrist.R": {-0.275, 0.765, -0.005}, "handTip.R": {-0.315, 0.6, 0.012},
	"hip.L": {0.072, 0.775, 0}, "knee.L": {0.082, 0.445, 0.012}, "ankle.L": {0.088, 0.08, -0.012}, "toe.L": {0.092, 0.005, 0.135},
	"hip.R": {-0.072, 0.775, 0}, "knee.R": {-0.082, 0.445, 0.012}, "ankle.R": {-0.088, 0.08, -0.012}, "toe.R": {-0.092, 0.005, 0.135},
}

// Influence is a vertex's four strongest joints, by index into the skeleton, and their weights, which sum to 1; unused slots weigh 0.
type Influence struct {
	Joints  [4]int
	Weights [4]float64
}

// standard is the template's weights by joint name, bound once on the standard skeleton.
var standard struct {
	once sync.Once
	w    []map[string]float64
	err  error
}

// StandardWeights binds the template, built on StandardLandmarks, with package autorig's geodesic voxel binding, once per process: the torso, arms and legs as autorig weights them, then split onto the bones autorig lacks (UpperChest, the fingers and the toes) ring by ring and smoothed round and along each ring. Every vertex's weights are by joint name, and the topology never changes, so they hold for every fitted body.
func StandardWeights() ([]map[string]float64, error) {
	standard.once.Do(func() { standard.w, standard.err = bindStandard() })
	return standard.w, standard.err
}

// headStations are an ellipsoid over the neck the binding needs to find the head by; it is not part of the body, whose head is the head template.
func headStations(sk *Skeleton) Tube {
	head, top := sk.Pos("Head"), sk.Pos("Head")
	top[1] = head[1] + 0.24*sk.Height/1.55
	c := add(head, scale(sub(top, head), 0.5))
	ry := (top[1] - head[1]) / 2
	t := Tube{Name: "head", Ring: neckRing}
	for i := range 9 {
		a := -math.Pi/2 + math.Pi*(float64(i)+0.5)/9
		y := c[1] + ry*math.Sin(a)
		r := math.Cos(a)
		t.Stations = append(t.Stations, Station{C: V3{c[0], y, c[2] + 0.01}, A: 0.085 * r, B: 0.1 * r, N: 2})
	}
	frame(t.Stations, func(int) V3 { return V3{0, 0, 1} })
	return t
}

func bindStandard() ([]map[string]float64, error) {
	sk, err := NewSkeleton(StandardLandmarks)
	if err != nil {
		return nil, err
	}
	tubes := Layout(sk)
	body, err := Build(tubes)
	if err != nil {
		return nil, err
	}
	head, err := Build([]Tube{headStations(sk)})
	if err != nil {
		return nil, err
	}
	var m autorig.Mesh
	for _, p := range body.Pos {
		m.Positions = append(m.Positions, p)
	}
	for _, t := range body.Triangles() {
		m.Triangles = append(m.Triangles, [3]int32{int32(t[0]), int32(t[1]), int32(t[2])})
	}
	off := int32(len(m.Positions))
	m.Positions = append(m.Positions, head.Pos...)
	for _, t := range head.Triangles() {
		m.Triangles = append(m.Triangles, [3]int32{off + int32(t[0]), off + int32(t[1]), off + int32(t[2])})
	}
	// The tubes overlap without sharing an edge; package autorig takes a part the hand touches but no edge joins to the body for a prop the hand holds, so a sliver triangle joins each tube's first ring to the nearest point of any other tube, and the head to the neck.
	join := func(a int32, other func(v int) bool) {
		best, bd := -1, math.Inf(1)
		for v, p := range m.Positions {
			if !other(v) {
				continue
			}
			if d := length(sub(p, m.Positions[a])); d < bd {
				best, bd = v, d
			}
		}
		if best >= 0 {
			m.Triangles = append(m.Triangles, [3]int32{a, a + 1, int32(best)})
		}
	}
	for ti := range body.Tubes {
		if ti == 0 {
			continue
		}
		join(int32(body.Vertex(ti, 0, 0)), func(v int) bool { return v < len(body.Pos) && body.Tube[v] != ti })
	}
	join(off, func(v int) bool { return v < len(body.Pos) && body.Tubes[body.Tube[v]].Name == TubeNeck })
	lm := map[string][3]float64{}
	for k, v := range StandardLandmarks {
		lm[k] = v
	}
	fit, err := autorig.Fit(autorig.TemplateHumanoid, m, autorig.Options{Landmarks: lm})
	if err != nil {
		return nil, fmt.Errorf("basebody: binding the template: %w", err)
	}
	out := make([]map[string]float64, len(body.Pos))
	for v := range body.Pos {
		w := map[string]float64{}
		in := fit.Influences[v]
		for k, j := range in.Joints {
			if in.Weights[k] > 0 {
				w[fit.Bones[j].Name] += float64(in.Weights[k])
			}
		}
		out[v] = w
	}
	splitUpperChest(body, sk, out)
	ringBones(body, sk, out)
	smoothRings(body, out, 2)
	for v := range out {
		out[v] = top4(out[v])
	}
	return out, nil
}

// splitUpperChest hands the chest's weight to UpperChest by height, from the chest joint to a third of the way from UpperChest to the neck.
func splitUpperChest(b *Body, sk *Skeleton, w []map[string]float64) {
	lo, up, neck := sk.Pos("Chest")[1], sk.Pos("UpperChest")[1], sk.Pos("Neck")[1]
	hi := up + (neck-up)/3
	for v, p := range b.Pos {
		c := w[v]["Chest"]
		if c == 0 {
			continue
		}
		f := smoothstep(lo, hi, p[1])
		w[v]["Chest"] = c * (1 - f)
		w[v]["UpperChest"] += c * f
	}
}

// ringBones weights the fingers and the feet by their rings, which autorig gives to the hand and the foot whole: each ring to the bone it lies on, and the ring just past a joint shared with the bone before it, a finger's first ring, inside the palm, with the hand. The foot stays rigid, the toes bending only at the ball of the foot.
func ringBones(b *Body, sk *Skeleton, w []map[string]float64) {
	for ti, t := range b.Tubes {
		if !isFingerTube(t.Name) && !isFootTube(t.Name) {
			continue
		}
		for v := range b.Pos {
			if b.Tube[v] != ti {
				continue
			}
			s := t.Stations[b.Station[v]]
			bone := sk.Index(s.Bone)
			parent := ""
			if bone >= 0 && sk.Joints[bone].Parent >= 0 {
				parent = sk.Joints[sk.Joints[bone].Parent].Name
			}
			nw := map[string]float64{s.Bone: 1}
			switch {
			case s.T < 0:
				nw = map[string]float64{s.Bone: 0.4, parent: 0.6}
			case s.T <= 0.15 && parent != "" && b.Station[v] > 0 && t.Stations[b.Station[v]-1].Bone != s.Bone:
				nw = map[string]float64{s.Bone: 0.65, parent: 0.35}
			}
			w[v] = nw
		}
	}
}

func isFingerTube(name string) bool {
	if len(name) < 2 {
		return false
	}
	return slices.Contains([]string{"thumb", "index", "middle", "ring", "little"}, name[:len(name)-1])
}

func isFootTube(name string) bool { return name == "footL" || name == "footR" }

// smoothRings averages each vertex's weights with its neighbours round its ring and along its tube, n times, half each time, leaving the fingers' and feet's ring cuts as they are.
func smoothRings(b *Body, w []map[string]float64, n int) {
	for range n {
		next := make([]map[string]float64, len(w))
		for v := range b.Pos {
			t := b.Tubes[b.Tube[v]]
			if isFingerTube(t.Name) || isFootTube(t.Name) || b.K[v] == t.Ring {
				next[v] = w[v]
				continue
			}
			si, k := b.Station[v], b.K[v]
			var nb []int
			nb = append(nb, b.Vertex(b.Tube[v], si, (k+1)%t.Ring), b.Vertex(b.Tube[v], si, (k+t.Ring-1)%t.Ring))
			if si > 0 {
				nb = append(nb, b.Vertex(b.Tube[v], si-1, k))
			}
			if si+1 < len(t.Stations) {
				nb = append(nb, b.Vertex(b.Tube[v], si+1, k))
			}
			m := map[string]float64{}
			for name, x := range w[v] {
				m[name] += 0.5 * x
			}
			for _, u := range nb {
				for name, x := range w[u] {
					m[name] += 0.5 * x / float64(len(nb))
				}
			}
			next[v] = m
		}
		// The seam's copy takes its ring's first point's weights.
		for v := range b.Pos {
			if b.K[v] == b.Tubes[b.Tube[v]].Ring {
				next[v] = next[b.weld(v)]
			}
		}
		copy(w, next)
	}
}

// top4 keeps a vertex's four heaviest joints, ties broken by name, and scales them to sum to 1.
func top4(w map[string]float64) map[string]float64 {
	type jw struct {
		name string
		w    float64
	}
	var all []jw
	for n, x := range w {
		if x > 1e-6 && n != "" {
			all = append(all, jw{n, x})
		}
	}
	slices.SortFunc(all, func(a, b jw) int {
		if a.w != b.w {
			if a.w > b.w {
				return -1
			}
			return 1
		}
		if a.name < b.name {
			return -1
		}
		if a.name > b.name {
			return 1
		}
		return 0
	})
	if len(all) > 4 {
		all = all[:4]
	}
	sum := 0.0
	for _, x := range all {
		sum += x.w
	}
	out := map[string]float64{}
	for _, x := range all {
		out[x.name] = x.w / sum
	}
	return out
}

// Weights is the body's influences on skeleton sk: the standard weights, by name, on sk's joints. b must be built from Layout, whose topology the standard weights are bound on.
func Weights(b *Body, sk *Skeleton) ([]Influence, error) {
	if len(b.Pos) == 0 {
		return nil, errNoBody
	}
	std, err := StandardWeights()
	if err != nil {
		return nil, err
	}
	if len(std) != len(b.Pos) {
		return nil, fmt.Errorf("basebody: the body has %d vertices, the template %d", len(b.Pos), len(std))
	}
	out := make([]Influence, len(b.Pos))
	for v, w := range std {
		type jw struct {
			j int
			w float64
		}
		var all []jw
		for name, x := range w {
			j := sk.Index(name)
			if j < 0 {
				return nil, fmt.Errorf("basebody: the skeleton has no %s joint", name)
			}
			all = append(all, jw{j, x})
		}
		slices.SortFunc(all, func(a, b jw) int {
			if a.w != b.w {
				if a.w > b.w {
					return -1
				}
				return 1
			}
			return a.j - b.j
		})
		for k, x := range all {
			out[v].Joints[k], out[v].Weights[k] = x.j, x.w
		}
	}
	return out, nil
}
