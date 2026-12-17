package scene

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

// ClothMaxDistAttribute and ClothBackstopAttribute are the application-specific glTF vertex attributes kiln clothmask writes: the MaxDistance mask (FLOAT SCALAR, metres) and the backstop (FLOAT VEC2: distance to the body surface less the offset, and the backstop sphere radius, metres).
const (
	ClothMaxDistAttribute  = "_CLOTH_MAXDIST"
	ClothBackstopAttribute = "_CLOTH_BACKSTOP"
)

// ClothBackstopRadiusScale is the backstop sphere radius as a multiple of the MaxDistance cap: large enough that, across the reach of a vertex, the sphere's surface stays within a twentieth of the cap of the tangent plane it stands in for.
const ClothBackstopRadiusScale = 10

// ClothMaskSpec configures ComputeClothMask.
type ClothMaskSpec struct {
	// AnchorJoints pins every vertex whose summed skin weight on these joints is at least one half.
	AnchorJoints []string
	// MaxDist caps the MaxDistance mask, in metres.
	MaxDist float64
	// Falloff shapes the rise from the pinned region to the farthest vertex: linear or smooth.
	Falloff VWeightFalloff
	// PinBelow also pins vertices within this distance of the body, or inside it.
	PinBelow float64
	// BackstopOffset is the gap, in metres, the backstop keeps between the cloth and the body surface.
	BackstopOffset float64
}

// ClothMaskPart holds the masks of one visible garment part, in the part's vertex order, which the exported primitive keeps.
type ClothMaskPart struct {
	Drawable *scenemodel.Drawable `json:"-"`
	Part     int                  `json:"part"`
	Object   string               `json:"object,omitempty"`
	Node     string               `json:"node,omitempty"`
	// MaxDist is how far each vertex may move from its skinned position, in metres.
	MaxDist []float32 `json:"-"`
	// Backstop is the distance each vertex may travel into the body along its normal before the backstop sphere stops it, in metres; nil without a body.
	Backstop []float32 `json:"-"`
	Vertices int       `json:"vertices"`
	Pinned   int       `json:"pinned"`
}

// ClothMask is the result of ComputeClothMask.
type ClothMask struct {
	Parts []ClothMaskPart `json:"parts"`
	// MaxDist is the cap the spec set; BackstopRadius the radius of every backstop sphere, 0 without a body.
	MaxDist        float64 `json:"maxDist"`
	BackstopRadius float64 `json:"backstopRadius,omitempty"`
	Vertices       int     `json:"vertices"`
	Pinned         int     `json:"pinned"`
	// Unreached counts vertices no mesh path joins to a pinned vertex; their distance is the straight line to the nearest one.
	Unreached int `json:"unreached,omitempty"`
	// Inside counts vertices inside the body, whose backstop is 0.
	Inside      int     `json:"inside,omitempty"`
	MeanMaxDist float64 `json:"meanMaxDist"`
	MinBackstop float64 `json:"minBackstop,omitempty"`
	MaxBackstop float64 `json:"maxBackstop,omitempty"`
}

// ComputeClothMask derives the engine cloth masks of garment's visible parts at rest. MaxDistance is 0 on pinned vertices (skinned mostly to an anchor joint, or within spec.PinBelow of body) and rises with geodesic distance from them over the garment's welded edges, through spec.Falloff, to spec.MaxDist at the farthest vertex. With body (any closed mesh at rest, nil for none) each vertex also gets its backstop: its signed distance to the body surface less spec.BackstopOffset, never negative, so a backstop sphere placed that far behind the vertex keeps the cloth out of the body.
func ComputeClothMask(garment, body *scenemodel.Built, spec ClothMaskSpec) (ClothMask, error) {
	cm := ClothMask{MaxDist: spec.MaxDist}
	if garment == nil {
		return cm, errors.New("garment is not built")
	}
	if math.IsNaN(spec.MaxDist) || math.IsInf(spec.MaxDist, 0) || spec.MaxDist <= 0 {
		return cm, fmt.Errorf("maxDist must be finite and > 0, got %v", spec.MaxDist)
	}
	for name, v := range map[string]float64{"pinBelow": spec.PinBelow, "backstopOffset": spec.BackstopOffset} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return cm, fmt.Errorf("%s must be finite and >= 0, got %v", name, v)
		}
	}
	switch spec.Falloff {
	case "":
		spec.Falloff = VWeightLinear
	case VWeightLinear, VWeightSmooth:
	default:
		return cm, fmt.Errorf("falloff must be linear or smooth, got %q", spec.Falloff)
	}

	// Anchor weight per vertex, summed over the anchor joints.
	anchor := map[*scenemodel.Part][]float64{}
	for _, j := range spec.AnchorJoints {
		ws, err := VertexChannelWeights(garment, "joint:"+j)
		if err != nil {
			return cm, err
		}
		for p, w := range ws {
			if anchor[p] == nil {
				anchor[p] = make([]float64, len(w))
			}
			for v := range w {
				anchor[p][v] += w[v]
			}
		}
	}

	// Rest world positions of every visible garment vertex, concatenated in drawable and part order.
	var wpos [][3]float64
	offs := map[*scenemodel.Part]int{}
	forEachRestWorldVertex(garment, func(d *scenemodel.Drawable, part, vertex int, wp math3d.Vec3, _ math3d.Mat4) {
		p := &d.Parts[part]
		if vertex == 0 {
			offs[p] = len(wpos)
			cm.Parts = append(cm.Parts, ClothMaskPart{Drawable: d, Part: part, Object: d.Object, Node: d.Node.Name, Vertices: len(p.Mesh.Positions)})
		}
		wpos = append(wpos, [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)})
	})
	if len(wpos) == 0 {
		return cm, errors.New("garment has no visible vertices")
	}
	cm.Vertices = len(wpos)

	// Signed distance to the body: negative inside it.
	var signed []float64
	if body != nil {
		tris := restWorldTriangles(body)
		if len(tris) == 0 {
			return cm, errors.New("backstop body has no visible triangles")
		}
		signed = signedSurfaceDistances(newSurfaceBVH(tris), wpos)
		cm.BackstopRadius = ClothBackstopRadiusScale * spec.MaxDist
	}

	// Weld coincident vertices so seams and split normals neither cut the mesh graph nor let one copy of a vertex move while another stays pinned.
	weld := weldPoints(wpos)
	pinned := make([]bool, len(wpos))
	for _, cp := range cm.Parts {
		p := &cp.Drawable.Parts[cp.Part]
		off, aw := offs[p], anchor[p]
		for v := range cp.Vertices {
			i := off + v
			if (v < len(aw) && aw[v] >= 0.5) || (signed != nil && signed[i] <= spec.PinBelow) {
				pinned[weld[i]] = true
			}
		}
	}
	var seeds []int
	for i, r := range weld {
		if i == r && pinned[r] {
			seeds = append(seeds, r)
		}
	}
	if len(seeds) == 0 {
		return cm, errors.New("no vertex is pinned: no vertex is skinned mostly to the anchor joints or lies within the pin distance of the body")
	}

	adj := map[int][]adjEdge{}
	seen := map[[2]int]bool{}
	for _, cp := range cm.Parts {
		p := &cp.Drawable.Parts[cp.Part]
		off := offs[p]
		forEachTriangle(p.Mesh, func(i0, i1, i2 int) {
			for _, e := range [3][2]int{{i0, i1}, {i1, i2}, {i2, i0}} {
				a, b := weld[off+e[0]], weld[off+e[1]]
				if a == b {
					continue
				}
				k := [2]int{min(a, b), max(a, b)}
				if seen[k] {
					continue
				}
				seen[k] = true
				c := max(norm3(sub3(wpos[a], wpos[b])), 1e-12)
				adj[a] = append(adj[a], adjEdge{to: b, cost: c})
				adj[b] = append(adj[b], adjEdge{to: a, cost: c})
			}
		})
	}
	geo, _ := runDijkstra(adj, seeds)
	dist := make([]float64, len(wpos))
	dmax := 0.0
	for i, r := range weld {
		if i != r {
			continue
		}
		d, ok := geo[r]
		if !ok {
			cm.Unreached++
			d = math.Inf(1)
			for _, s := range seeds {
				d = min(d, norm3(sub3(wpos[r], wpos[s])))
			}
		}
		dist[r] = d
		dmax = max(dmax, d)
	}

	var sum float64
	cm.MinBackstop = math.Inf(1)
	for k := range cm.Parts {
		cp := &cm.Parts[k]
		off := offs[&cp.Drawable.Parts[cp.Part]]
		cp.MaxDist = make([]float32, cp.Vertices)
		if signed != nil {
			cp.Backstop = make([]float32, cp.Vertices)
		}
		for v := range cp.Vertices {
			i := off + v
			r := weld[i]
			if pinned[r] {
				cp.Pinned++
			} else if dmax > 0 {
				x := vwFalloff(spec.Falloff, media.ToneCurve{}, false, vwDistanceWeight(dist[r], 0, dmax), 0)
				cp.MaxDist[v] = float32(spec.MaxDist * x)
			}
			sum += float64(cp.MaxDist[v])
			if signed != nil {
				s := signed[r]
				if s < 0 {
					cm.Inside++
				}
				cp.Backstop[v] = float32(max(s-spec.BackstopOffset, 0))
				cm.MinBackstop = min(cm.MinBackstop, float64(cp.Backstop[v]))
				cm.MaxBackstop = max(cm.MaxBackstop, float64(cp.Backstop[v]))
			}
		}
		cm.Pinned += cp.Pinned
	}
	if signed == nil {
		cm.MinBackstop = 0
	}
	cm.MeanMaxDist = sum / float64(cm.Vertices)
	return cm, nil
}

// signedSurfaceDistances is each point's distance to the closest triangle of bvh, negative inside the closed surface they make: inside when at least two of three rays from it cross the surface an odd number of times.
func signedSurfaceDistances(bvh *surfaceBVH, pts [][3]float64) []float64 {
	out := make([]float64, len(pts))
	for i, p := range pts {
		_, d := bvh.closest(p, nil)
		odd := 0
		for _, dir := range insideDirs {
			if bvh.crossings(p, dir)%2 == 1 {
				odd++
			}
		}
		if odd >= 2 {
			d = -d
		}
		out[i] = d
	}
	return out
}

// ClothMaskVertexColorSources are the masks -pack-vcolor can put in a COLOR_0 channel.
var ClothMaskVertexColorSources = []string{"maxdist", "backstop"}

// ParseClothMaskPack parses a COLOR_0 packing such as r=maxdist,g=backstop into the source of each of the r, g, b and a channels ("" leaves a channel as it was).
func ParseClothMaskPack(s string) ([4]string, error) {
	var out [4]string
	for _, item := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(item), "=")
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.ToLower(strings.TrimSpace(v))
		c := strings.Index("rgba", k)
		if !ok || len(k) != 1 || c < 0 {
			return out, fmt.Errorf("want channel=mask pairs such as r=maxdist,g=backstop, got %q", item)
		}
		if v != "maxdist" && v != "backstop" {
			return out, fmt.Errorf("channel %s: mask must be maxdist or backstop, got %q", k, v)
		}
		if out[c] != "" {
			return out, fmt.Errorf("channel %s is set twice", k)
		}
		out[c] = v
	}
	return out, nil
}

// ExportClothMaskGLB exports garment, with clips anims, as a GLB carrying cm's masks as the attribute maxAttr (ClothMaxDistAttribute when empty) and, when cm has a backstop, ClothBackstopAttribute, on every primitive in its vertex order. pack names the mask each COLOR_0 channel takes (see ParseClothMaskPack), divided by cm.MaxDist and clamped to [0, 1]; the other channels keep the part's colour, or 0 (1 for alpha) where it has none. Every masked part gets geometry of its own, so no exported primitive is shared between parts. The attributes are added to the exported file because NSGo Game's scenemodel export writes only standard attributes (https://github.com/nsgo-dev/nsgo-game/issues/4030).
func ExportClothMaskGLB(garment *scenemodel.Built, anims []scenemodel.GLBAnimation, cm ClothMask, maxAttr string, pack [4]string) ([]byte, scenemodel.ExportReport, error) {
	if garment == nil {
		return nil, scenemodel.ExportReport{}, errors.New("garment is not built")
	}
	if maxAttr == "" {
		maxAttr = ClothMaxDistAttribute
	}
	if !strings.HasPrefix(maxAttr, "_") || len(maxAttr) < 2 || maxAttr == ClothBackstopAttribute {
		return nil, scenemodel.ExportReport{}, fmt.Errorf("attribute %q must start with an underscore, name something and differ from %s", maxAttr, ClothBackstopAttribute)
	}
	packs := pack != [4]string{}
	for _, src := range pack {
		if src == "backstop" && cm.Parts[0].Backstop == nil {
			return nil, scenemodel.ExportReport{}, errors.New("cannot pack the backstop into COLOR_0 without a backstop body")
		}
	}
	var mm meshMutator
	for _, d := range garment.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			mm.next = max(mm.next, d.Parts[pi].MeshID+1)
		}
	}
	attrs := make([]glbPartAttributes, len(cm.Parts))
	for k, cp := range cm.Parts {
		p := &cp.Drawable.Parts[cp.Part]
		m := p.Mesh
		vc := p.VertexColors
		if packs {
			old, had := readPartLinearColors(p, &p.Mesh)
			vc = make([]math3d.Vec4, cp.Vertices)
			for v := range vc {
				c := [4]float32{0, 0, 0, 1}
				if had {
					c = [4]float32{old[v].X, old[v].Y, old[v].Z, old[v].W}
				}
				for ch, src := range pack {
					switch src {
					case "maxdist":
						c[ch] = float32(min(max(float64(cp.MaxDist[v])/cm.MaxDist, 0), 1))
					case "backstop":
						c[ch] = float32(min(max(float64(cp.Backstop[v])/cm.MaxDist, 0), 1))
					}
				}
				vc[v] = math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: c[3]}
			}
			m.LinearColors = nil
			m.Colors = nil
		}
		if err := mm.set(cp.Drawable, cp.Part, m, vc, p.Skin, "clothmask"); err != nil {
			return nil, scenemodel.ExportReport{}, err
		}
		pa := glbPartAttributes{positions: m.Positions, attrs: []glbVertexAttribute{{name: maxAttr, width: 1, values: cp.MaxDist}}}
		if cp.Backstop != nil {
			bs := make([]float32, 0, 2*len(cp.Backstop))
			for _, b := range cp.Backstop {
				bs = append(bs, b, float32(cm.BackstopRadius))
			}
			pa.attrs = append(pa.attrs, glbVertexAttribute{name: ClothBackstopAttribute, width: 2, values: bs})
		}
		attrs[k] = pa
	}
	glb, report, err := ExportGLB(garment, anims)
	if err != nil {
		return nil, report, err
	}
	out, err := setPartAttributesGLB(glb, attrs)
	if err != nil {
		return nil, report, fmt.Errorf("scene: cloth mask attributes: %w", err)
	}
	return out, report, nil
}

// glbVertexAttribute is one FLOAT vertex attribute of width components (1 to 4) per vertex, values holding width floats per vertex.
type glbVertexAttribute struct {
	name   string
	width  int
	values []float32
}

// glbPartAttributes are the attributes of the exported primitive whose POSITION is positions.
type glbPartAttributes struct {
	positions []math3d.Vec3
	attrs     []glbVertexAttribute
}

// setPartAttributesGLB writes each part's attributes into the primitive of glb whose POSITION accessor holds exactly the part's positions, taking parts with identical positions in order, and fails if a part finds no primitive.
func setPartAttributesGLB(glb []byte, parts []glbPartAttributes) ([]byte, error) {
	ed, err := newGLBEditor(glb)
	if err != nil {
		return nil, err
	}
	used := make([]bool, len(parts))
	for mi, mesh := range ed.meshes {
		raw, ok := mesh["primitives"]
		if !ok {
			continue
		}
		var prims []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &prims); err != nil {
			return nil, fmt.Errorf("mesh %d: primitives: %w", mi, err)
		}
		for pi, prim := range prims {
			var attrs map[string]int
			if err := json.Unmarshal(prim["attributes"], &attrs); err != nil {
				return nil, fmt.Errorf("mesh %d primitive %d: attributes: %w", mi, pi, err)
			}
			posAcc, ok := attrs["POSITION"]
			if !ok {
				continue
			}
			got, err := ed.readVec3FloatAccessor(posAcc)
			if err != nil {
				return nil, fmt.Errorf("mesh %d primitive %d: POSITION: %w", mi, pi, err)
			}
			k := -1
			for j, p := range parts {
				if !used[j] && equalPositions(got, p.positions) {
					k = j
					break
				}
			}
			if k < 0 {
				continue
			}
			used[k] = true
			for _, a := range parts[k].attrs {
				n := len(got)
				if len(a.values) != n*a.width {
					return nil, fmt.Errorf("attribute %s has %d values for %d vertices of width %d", a.name, len(a.values), n, a.width)
				}
				buf := make([]byte, 0, 4*len(a.values))
				lo, hi := make([]float32, a.width), make([]float32, a.width)
				for c := range a.width {
					lo[c], hi[c] = float32(math.Inf(1)), float32(math.Inf(-1))
				}
				for i, x := range a.values {
					c := i % a.width
					lo[c], hi[c] = min(lo[c], x), max(hi[c], x)
					buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(x))
				}
				typ := [...]string{"SCALAR", "VEC2", "VEC3", "VEC4"}[a.width-1]
				acc := ed.appendAccessorBytes(buf, 5126, typ, n)
				if n > 0 {
					ed.accessors[acc]["min"], _ = json.Marshal(lo)
					ed.accessors[acc]["max"], _ = json.Marshal(hi)
				}
				attrs[a.name] = acc
			}
			prim["attributes"], _ = json.Marshal(attrs)
		}
		mesh["primitives"], _ = json.Marshal(prims)
	}
	for j, u := range used {
		if !u {
			return nil, fmt.Errorf("no exported primitive holds the %d vertices of part %d", len(parts[j].positions), j)
		}
	}
	return ed.pack()
}

func equalPositions(a, b []math3d.Vec3) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ReadVertexAttributeGLB returns the FLOAT vertex attribute name of every primitive of glb that has it, in mesh and primitive order, with its component count.
func ReadVertexAttributeGLB(glb []byte, name string) ([][]float32, int, error) {
	ed, err := newGLBEditor(glb)
	if err != nil {
		return nil, 0, err
	}
	var out [][]float32
	width := 0
	for mi, mesh := range ed.meshes {
		var prims []map[string]json.RawMessage
		if err := json.Unmarshal(mesh["primitives"], &prims); err != nil {
			return nil, 0, fmt.Errorf("mesh %d: primitives: %w", mi, err)
		}
		for pi, prim := range prims {
			var attrs map[string]int
			if err := json.Unmarshal(prim["attributes"], &attrs); err != nil {
				return nil, 0, fmt.Errorf("mesh %d primitive %d: attributes: %w", mi, pi, err)
			}
			acc, ok := attrs[name]
			if !ok {
				continue
			}
			vals, w, err := ed.readFloatAccessor(acc)
			if err != nil {
				return nil, 0, fmt.Errorf("mesh %d primitive %d: %s: %w", mi, pi, name, err)
			}
			out = append(out, vals)
			width = w
		}
	}
	return out, width, nil
}

// readFloatAccessor returns the values of a FLOAT SCALAR or VEC accessor and its component count.
func (ed *glbEditor) readFloatAccessor(acc int) ([]float32, int, error) {
	if acc < 0 || acc >= len(ed.accessors) {
		return nil, 0, fmt.Errorf("accessor %d out of range", acc)
	}
	var typ string
	_ = json.Unmarshal(ed.accessors[acc]["type"], &typ)
	w := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[typ]
	off, stride, count, compType, err := ed.accessorLayout(acc)
	if err != nil {
		return nil, 0, err
	}
	if compType != 5126 || w == 0 {
		return nil, 0, errors.New("not a FLOAT SCALAR or VEC")
	}
	if stride == 0 {
		stride = 4 * w
	}
	if count > 0 && off+(count-1)*stride+4*w > len(ed.bin) {
		return nil, 0, errors.New("accessor exceeds BIN chunk")
	}
	vals := make([]float32, 0, count*w)
	for i := range count {
		for c := range w {
			p := off + i*stride + 4*c
			vals = append(vals, math.Float32frombits(binary.LittleEndian.Uint32(ed.bin[p:p+4])))
		}
	}
	return vals, w, nil
}
