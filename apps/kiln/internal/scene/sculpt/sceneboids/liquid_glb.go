package sceneboids

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/glassvolume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// Water takes waterTint out of white light in the share waterClear of the domain's size, at least waterClearLeast metres, so a tank is blue and a glass of it nearly clear.
const (
	waterClear      = 0.22
	waterClearLeast = 0.25
	// depthSteps is the width of the texture that turns a vertex's u into how deep the water is beneath it.
	depthSteps = 256
	// Depths are averaged over the surface depthPasses times, from directions depthSpread apart.
	depthPasses = 24
	depthSpread = 1.4
	// wallDepth is the share of its depth a wall shows, so that a block of water is as clear from the side as it is from above.
	wallDepth = 0.5
	// glassClear is how much of what is behind it glass that transmits all light shows.
	glassClear = 0.84
)

var waterTint = math3d.Vec3{X: 0.36, Y: 0.68, Z: 0.76}

// liquidShot is what one frame draws.
type liquidShot struct {
	water render3d.Mesh
	foam  []render3d.Mesh
}

// deepest is the depth the depth texture ends at, past which water no longer looks deeper.
func (s *liquidSim) deepest() float64 { return s.h * float64(min(s.nx, s.ny, s.nz)) / 2 }

// deepen gives every vertex of m the depth of the liquid beneath it, straight in from the surface, as its u in the depth texture. Drawing one depth everywhere makes water look like plastic: with its own, a sheet or a drop is clear and a pool is not. The vertices from walls on lie on the walls of the domain.
func (s *liquidSim) deepen(m *render3d.Mesh, walls int) {
	far := s.deepest()
	m.UVs = make([]math3d.Vec2, len(m.Positions))
	depth := make([]float32, len(m.Positions))
	hi := [3]float64{s.lo[0] + float64(s.nx)*s.h, s.lo[1] + float64(s.ny)*s.h, s.lo[2] + float64(s.nz)*s.h}
	parallelBlocks(len(m.Positions), 1024, func(_, lo, end int) {
		for i := lo; i < end; i++ {
			p, n := m.Positions[i], m.Normals[i]
			// Neighbours look in different directions, so that the average over them is over all the water in front of one.
			if i < walls {
				n = n.Add(math3d.Vec3{X: float32(foamRand(1, 0, i, 0)) - 0.5, Y: float32(foamRand(1, 0, i, 1)) - 0.5, Z: float32(foamRand(1, 0, i, 2)) - 0.5}.Scale(depthSpread)).Norm()
			}
			var t, last float64
			before := 0.0
			for t = 0.5 * s.h; t < far; t += s.h {
				q := [3]float64{float64(p.X) - t*float64(n.X), float64(p.Y) - t*float64(n.Y), float64(p.Z) - t*float64(n.Z)}
				out := false
				for c := range 3 {
					out = out || q[c] < s.lo[c] || q[c] > hi[c]
				}
				if out {
					break
				}
				d := s.level.at(q)
				if d >= 0 {
					if d > before {
						t = last + (t-last)*before/(before-d)
					}
					break
				}
				before, last = d, t
			}
			depth[i] = float32(min(max(t, 0)/far, 1))
			if i >= walls {
				depth[i] *= wallDepth
			}
		}
	})
	// A ray leaves the water sooner beside one that misses a hole in it: level such steps.
	sum, n := make([]float32, len(depth)), make([]float32, len(depth))
	for range depthPasses {
		clear(sum)
		clear(n)
		for t := 0; t+2 < len(m.Indices); t += 3 {
			a, b, c := m.Indices[t], m.Indices[t+1], m.Indices[t+2]
			sum[a] += depth[b]
			sum[b] += depth[c]
			sum[c] += depth[a]
			n[a]++
			n[b]++
			n[c]++
		}
		for i, near := range n {
			if near > 0 {
				depth[i] = 0.4*depth[i] + 0.6*sum[i]/near
			}
		}
	}
	for i, d := range depth {
		m.UVs[i] = math3d.Vec2{X: d, Y: 0.5}
	}
}

// waterMaterial is clear water that darkens with depth.
func (s *liquidSim) waterMaterial() scenemodel.Material {
	ramp := image.NewNRGBA(image.Rect(0, 0, depthSteps, 2))
	for y := range 2 {
		for x := range depthSteps {
			ramp.SetNRGBA(x, y, color.NRGBA{G: uint8(x), A: 255})
		}
	}
	size := s.h * math.Cbrt(float64(s.nx)*float64(s.ny)*float64(s.nz))
	clamp := render3d.SamplerOptions{MinFilter: gpu.FilterLinear, MagFilter: gpu.FilterLinear, AddressU: gpu.AddressClampToEdge, AddressV: gpu.AddressClampToEdge}
	tint, clear := glassvolume.Medium(waterTint, max(waterClear*size, waterClearLeast))
	return scenemodel.Material{
		Name:         s.opts.Name + "_water",
		BaseColor:    math3d.Vec4{X: 0.92, Y: 0.97, Z: 1, W: 1},
		Roughness:    0.03,
		Transmission: 1,
		IOR:          1.33,
		Volume: scenemodel.MaterialVolume{
			ThicknessFactor:     float32(s.deepest()),
			AttenuationDistance: clear,
			AttenuationColor:    tint,
		},
		ThicknessTexture: &scenemodel.Texture{Name: s.opts.Name + "_depth", Image: ramp, Sampler: clamp},
	}
}

// liquidBook writes the frames of a liquid as flipbooks.
type liquidBook struct {
	name   string
	built  *scenemodel.Built
	still  []*rigidNode
	moving []*movingObstacle
	pose   func(t float64)
	fps    int
	water  scenemodel.Material
}

// glb writes the frames of shots, which it empties unless only picks some: one child node per frame under a root node, the frame's meshes on a node beneath it, and a STEP scale clip that shows only the current frame's node, so any glTF player flips through the baked surfaces however their topology changes. At rest only the first shows. only, when not nil, is the frames to write, each shown for a second; else all are, at the book's rate. obstacles adds the obstacles, those that move in every frame's node.
func (k *liquidBook) glb(shots []liquidShot, only []int, obstacles bool) ([]byte, error) {
	root := scene3d.NewNode("main")
	top := scene3d.NewNode(k.name)
	if err := root.AddChild(top); err != nil {
		return nil, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{k.name: top},
	}
	foam := scenemodel.Material{Name: k.name + "_foam", BaseColor: math3d.Vec4{X: 0.93, Y: 0.96, Z: 0.98, W: 1}, Roughness: 0.7}
	add := func(nd *scene3d.Node, parts []scenemodel.Part) {
		if len(parts) == 0 {
			return
		}
		for i := range parts {
			built.Meshes++
			parts[i].MeshID = uint32(built.Meshes)
		}
		built.Drawables = append(built.Drawables, &scenemodel.Drawable{Node: nd, Object: nd.Name, Parts: parts})
	}
	// Materials 1 and 2 are the water's and the foam's.
	ids := map[uint32]uint32{}
	own := func(parts []scenemodel.Part) []scenemodel.Part {
		for i := range parts {
			id, ok := ids[parts[i].MaterialID]
			if !ok {
				id = uint32(len(ids) + 3)
				ids[parts[i].MaterialID] = id
			}
			parts[i].MaterialID = id
			parts[i].Material = clearGlass(parts[i].Material)
		}
		return parts
	}
	frames := only
	if only == nil {
		for f := range shots {
			frames = append(frames, f)
		}
	}
	if obstacles {
		for _, rn := range k.still {
			nd := scene3d.NewNode(rn.name)
			if err := root.AddChild(nd); err != nil {
				return nil, err
			}
			built.Objects[rn.name] = nd
			add(nd, own(worldParts(k.built, rn.node)))
		}
	}
	names := make([]string, len(frames))
	for i, f := range frames {
		names[i] = liquidFrameName(k.name, f)
		nd := scene3d.NewNode(names[i])
		if i > 0 {
			nd.SetScale(math3d.Vec3{})
		}
		if err := top.AddChild(nd); err != nil {
			return nil, err
		}
		built.Objects[names[i]] = nd
		var parts []scenemodel.Part
		if len(shots[f].water.Indices) > 0 {
			parts = append(parts, scenemodel.Part{Mesh: shots[f].water, MaterialID: 1, Material: k.water})
		}
		for _, m := range shots[f].foam {
			parts = append(parts, scenemodel.Part{Mesh: m, MaterialID: 2, Material: foam})
		}
		if only == nil {
			shots[f] = liquidShot{}
		}
		if obstacles && len(k.moving) > 0 {
			k.pose(float64(f) / float64(k.fps))
			for _, m := range k.moving {
				parts = append(parts, own(worldParts(k.built, m.node.node))...)
			}
		}
		if len(parts) > 0 {
			// Positions are written as 16-bit integers, which the transform of a node that is not animated makes metres again.
			mesh := scene3d.NewNode(names[i] + "_mesh")
			if err := nd.AddChild(mesh); err != nil {
				return nil, err
			}
			built.Objects[mesh.Name] = mesh
			add(mesh, parts)
		}
	}
	if obstacles && len(k.moving) > 0 {
		k.pose(0)
	}
	if built.Meshes > 0 {
		built.Materials = 2 + len(ids)
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	built = nil
	if err != nil {
		return nil, fmt.Errorf("liquidsim: export glb: %w", err)
	}
	if glb, _, err = scenecore8.QuantizeGLB(glb); err != nil {
		return nil, fmt.Errorf("liquidsim: quantize glb: %w", err)
	}
	if len(frames) < 2 {
		return glb, nil
	}
	idx, err := glbNodeIndices(glb)
	if err != nil {
		return nil, fmt.Errorf("liquidsim: %w", err)
	}
	keys := len(frames)
	rate := float64(k.fps)
	if only != nil {
		// The last one is held too.
		keys++
		rate = 1
	}
	times := make([]float32, keys)
	for f := range times {
		times[f] = frameTime(f, rate)
	}
	anim := scenecore4.GLBNodeAnimation{Name: "liquidsim", Times: times}
	for f, nm := range names {
		ni, ok := idx[nm]
		if !ok {
			return nil, fmt.Errorf("liquidsim: exported GLB lost node %q", nm)
		}
		vals := make([]float32, 3*keys)
		for key := f; key < keys && (key == f || f == len(frames)-1); key++ {
			vals[3*key], vals[3*key+1], vals[3*key+2] = 1, 1, 1
		}
		anim.Channels = append(anim.Channels, scenecore2.GLBNodeChannel{Node: ni, Path: "scale", Values: vals, Interpolation: "STEP"})
	}
	glb, _, err = scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{anim})
	if err != nil {
		return nil, fmt.Errorf("liquidsim: append clip: %w", err)
	}
	return glb, nil
}

// frameTime is when frame f of a clip at rate frames a second starts, never rounded up: a player that asks for that very moment would find the frame before still held.
func frameTime(f int, rate float64) float32 {
	at := float64(f) / rate
	t := float32(at)
	if float64(t) > at {
		t = math.Nextafter32(t, 0)
	}
	return t
}

// clearGlass is a see-through material that shows the liquid behind it: real-time renderers draw what transmits light, as the liquid does, after a picture of everything else, and so leave it out behind glass that transmits light too. Blended glass comes after both.
func clearGlass(m scenemodel.Material) scenemodel.Material {
	if m.Transmission <= 0 {
		return m
	}
	m.BaseColor = glassvolume.Tint(&m)
	m.BaseColor.W *= 1 - glassClear*m.Transmission
	m.AlphaMode = render3d.AlphaBlend
	m.Transmission, m.TransmissionTexture = 0, nil
	m.Volume, m.ThicknessTexture = scenemodel.MaterialVolume{}, nil
	return m
}

// worldParts are the parts drawn at and beneath node as they stand now, in world space.
func worldParts(b *scenemodel.Built, node *scene3d.Node) []scenemodel.Part {
	var out []scenemodel.Part
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !(d.Node == node || d.Node.IsDescendantOf(node)) || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		var joints []math3d.Mat4
		world := d.Node.WorldMatrix()
		x, y, z := world.TransformDir(math3d.Vec3{X: 1}), world.TransformDir(math3d.Vec3{Y: 1}), world.TransformDir(math3d.Vec3{Z: 1})
		mirrored := x.Cross(y).Dot(z) < 0
		for pi := range d.Parts {
			p := d.Parts[pi]
			m := p.Mesh
			rest := m.Normals
			m.Positions = scenecore6.PartWorldPositions(d, pi, &joints)
			m.Normals = make([]math3d.Vec3, len(m.Positions))
			m.Indices = append([]uint32(nil), m.Indices...)
			if len(m.Indices) == 0 {
				for i := range m.Positions {
					m.Indices = append(m.Indices, uint32(i))
				}
			}
			rigid := d.Skin == nil || p.Skin == nil
			for t := 0; t+2 < len(m.Indices); t += 3 {
				if rigid && mirrored {
					m.Indices[t+1], m.Indices[t+2] = m.Indices[t+2], m.Indices[t+1]
				}
				u, v, w := m.Indices[t], m.Indices[t+1], m.Indices[t+2]
				n := m.Positions[v].Sub(m.Positions[u]).Cross(m.Positions[w].Sub(m.Positions[u]))
				for _, c := range [3]uint32{u, v, w} {
					m.Normals[c] = m.Normals[c].Add(n)
				}
			}
			for i, n := range m.Normals {
				if rigid && len(rest) == len(m.Normals) {
					r := rest[i]
					n = y.Cross(z).Scale(r.X).Add(z.Cross(x).Scale(r.Y)).Add(x.Cross(y).Scale(r.Z))
					if mirrored {
						n = n.Neg()
					}
				}
				m.Normals[i] = n.Norm()
			}
			if rigid {
				m.Tangents = append([]math3d.Vec4(nil), m.Tangents...)
				for i, t := range m.Tangents {
					q := world.TransformDir(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z}).Norm()
					m.Tangents[i] = math3d.Vec4{X: q.X, Y: q.Y, Z: q.Z, W: t.W}
				}
			}
			m.Faces = nil
			out = append(out, scenemodel.Part{Mesh: m, VertexColors: p.VertexColors, Material: p.Material, MaterialID: p.MaterialID})
		}
	}
	return out
}

// liquidFrameName names the node of frame f.
func liquidFrameName(name string, f int) string { return fmt.Sprintf("%s_%03d", name, f) }

// glbNodeIndices maps the node names of a binary glTF to their indices.
func glbNodeIndices(glb []byte) (map[string]int, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated GLB JSON chunk")
	}
	var doc struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, err
	}
	out := make(map[string]int, len(doc.Nodes))
	for i, n := range doc.Nodes {
		out[n.Name] = i
	}
	return out, nil
}
