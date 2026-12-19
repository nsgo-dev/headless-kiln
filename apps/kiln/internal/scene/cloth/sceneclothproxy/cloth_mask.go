package sceneclothproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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
	Falloff scenevertex.VWeightFalloff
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
		spec.Falloff = scenevertex.VWeightLinear
	case scenevertex.VWeightLinear, scenevertex.VWeightSmooth:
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
	scenemesh.ForEachRestWorldVertex(garment, func(d *scenemodel.Drawable, part, vertex int, wp math3d.Vec3, _ math3d.Mat4) {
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
		tris := scenemesh.RestWorldTriangles(body)
		if len(tris) == 0 {
			return cm, errors.New("backstop body has no visible triangles")
		}
		signed = signedSurfaceDistances(scenecore8.NewSurfaceBVH(tris), wpos)
		cm.BackstopRadius = ClothBackstopRadiusScale * spec.MaxDist
	}

	// Weld coincident vertices so seams and split normals neither cut the mesh graph nor let one copy of a vertex move while another stays pinned.
	weld := sceneassembly.WeldPoints(wpos)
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

	adj := map[int][]sceneuvlscm.AdjEdge{}
	seen := map[[2]int]bool{}
	for _, cp := range cm.Parts {
		p := &cp.Drawable.Parts[cp.Part]
		off := offs[p]
		scenecore2.ForEachTriangle(p.Mesh, func(i0, i1, i2 int) {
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
				c := max(scenesculpt.Norm3(scenecore3.Sub3(wpos[a], wpos[b])), 1e-12)
				adj[a] = append(adj[a], sceneuvlscm.AdjEdge{To: b, Cost: c})
				adj[b] = append(adj[b], sceneuvlscm.AdjEdge{To: a, Cost: c})
			}
		})
	}
	geo, _ := sceneuvlscm.RunDijkstra(adj, seeds)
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
				d = min(d, scenesculpt.Norm3(scenecore3.Sub3(wpos[r], wpos[s])))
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
				x := scenevertex.VwFalloff(spec.Falloff, mediatexdelight.ToneCurve{}, false, scenevertex.VwDistanceWeight(dist[r], 0, dmax), 0)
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
func signedSurfaceDistances(bvh *scenecore7.SurfaceBVH, pts [][3]float64) []float64 {
	out := make([]float64, len(pts))
	for i, p := range pts {
		_, d := bvh.Closest(p, nil)
		odd := 0
		for _, dir := range scenemesh.InsideDirs {
			if bvh.Crossings(p, dir)%2 == 1 {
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

// ExportClothMaskGLB exports garment, with clips anims, as a GLB carrying cm's masks as the attribute maxAttr (ClothMaxDistAttribute when empty) and, when cm has a backstop, ClothBackstopAttribute, on every primitive in its vertex order. pack names the mask each COLOR_0 channel takes (see ParseClothMaskPack), divided by cm.MaxDist and clamped to [0, 1]; the other channels keep the part's colour, or 0 (1 for alpha) where it has none. Every masked part gets geometry of its own, so no exported primitive is shared between parts.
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
	var mm scenemesh.MeshMutator
	for _, d := range garment.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			mm.Next = max(mm.Next, d.Parts[pi].MeshID+1)
		}
	}
	for _, cp := range cm.Parts {
		p := &cp.Drawable.Parts[cp.Part]
		m := p.Mesh
		vc := p.VertexColors
		if packs {
			old, had := scenemesh.ReadPartLinearColors(p, &p.Mesh)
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
		m.Custom = scenecore1.WithCustomAttribute(m.Custom, maxAttr, 1, cp.MaxDist)
		if cp.Backstop != nil {
			bs := make([]float32, 0, 2*len(cp.Backstop))
			for _, b := range cp.Backstop {
				bs = append(bs, b, float32(cm.BackstopRadius))
			}
			m.Custom = scenecore1.WithCustomAttribute(m.Custom, ClothBackstopAttribute, 2, bs)
		}
		if err := mm.Set(cp.Drawable, cp.Part, m, vc, p.Skin, "clothmask"); err != nil {
			return nil, scenemodel.ExportReport{}, err
		}
	}
	return sceneexportglb.ExportGLB(garment, anims)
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
	ed, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		return nil, 0, err
	}
	var out [][]float32
	width := 0
	for mi, mesh := range ed.Meshes {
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
			vals, w, err := ed.ReadFloatAccessor(acc)
			if err != nil {
				return nil, 0, fmt.Errorf("mesh %d primitive %d: %s: %w", mi, pi, name, err)
			}
			out = append(out, vals)
			width = w
		}
	}
	return out, width, nil
}
