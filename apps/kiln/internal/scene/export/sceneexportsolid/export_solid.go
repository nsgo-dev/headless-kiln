package sceneexportsolid

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SolidOptions configures Encode3MF, EncodeSTEP, EncodeSTL, EncodeOBJ, EncodeFBX, EncodeUSDA and EncodeUSDZ.
type SolidOptions struct {
	// Unit is the length unit the file declares and writes its coordinates in: m, mm, cm or in. Empty picks the format's default: millimetres for 3MF, which also writes m as millimetres since slicers expect them, and for STL, and metres for STEP, OBJ and FBX.
	Unit string
	// Up is the axis STL, OBJ and PLY write up, y or z; empty picks Z for STL and Y for OBJ and PLY. 3MF and STEP are always Z-up, and FBX and Collada Y-up.
	Up string
	// PLYASCII makes EncodePLY write an ASCII body rather than binary little endian.
	PLYASCII bool
	// MTL names the material library EncodeOBJ writes, without its .mtl extension; empty writes none.
	MTL string
	// MapPrefix names the material map PNGs EncodeFBX writes beside its file, <MapPrefix>_<material>_<map>.png; empty embeds them in the FBX.
	MapPrefix string
	// FBXSmoothing is the smoothing EncodeFBX writes; empty is FBXSmoothingFace.
	FBXSmoothing scenefbx.FBXSmoothing
	// Name names the STEP file in its header.
	Name string
	// MaterialNames names materials by Part.MaterialID; a material without a name is called after its sRGB colour.
	MaterialNames map[uint32]string
	// Surfaces gives the exact curved surfaces under the triangles of some drawables, which EncodeSTEP writes as analytic faces where it can.
	Surfaces map[*scenemodel.Drawable]scenecore.DrawableSurfaces
	// Quads gives, per part, how many leading triangle pairs EncodeOBJ, EncodeUSDA, EncodeUSDC and EncodeUSDZ write as one quad face each: triangle 2k starts with the pair's shared diagonal and 2k+1 runs it backwards, as author.QuadLayout describes.
	Quads map[*scenemodel.Part]int
	// Sidecar names the files EncodeUSDA and EncodeUSDC write beside their layer, Sidecar+"_"+material+"_"+map+".png", and the layer inside EncodeUSDZ's archive, Sidecar+".usdc".
	Sidecar string
	// Animation is the clip EncodeUSDA, EncodeUSDC and EncodeUSDZ write as time samples at FPS time codes per second (30 when FPS is 0); nil writes the scene as it stands.
	Animation *scenemodel.GLBAnimation
	FPS       int
	// Cameras are the cutscene cameras EncodeFBX writes as camera Models keyed in their clip's AnimationStack, and EncodeUSDA and EncodeUSDZ as Camera prims sampled with Animation when it is their clip.
	Cameras []scenecore.ExportCamera
	// USDMaterial is what EncodeUSDA and EncodeUSDZ bind each material to: USDMaterialPreview (or empty) a UsdPreviewSurface on outputs:surface, USDMaterialMaterialX a MaterialX network on outputs:mtlx:surface, USDMaterialBoth both, the preview surface staying the fallback of renderers without MaterialX.
	USDMaterial string
	// MtlxShader is the surface shader of that MaterialX network: MtlxOpenPBR (or empty) or MtlxStandardSurface.
	MtlxShader string
	// USDVariants are written by EncodeUSDA and EncodeUSDZ as the root prim's materialVariant variant set, after a default variant binding the scene's own materials: each variant binds, on every part whose material it switches, the material its scene draws there.
	USDVariants []scenecore.USDVariant
	// USDLODs writes the LOD chains of rigid parts without morph targets (Part.LODs) as the root prim's lod variant set, LOD0 the finest, each level defining the same Mesh prims; without it the finest level alone is written.
	USDLODs bool
	// USDLayers names the parts of the stage EncodeUSDA, EncodeUSDC and EncodeUSDZ write to sublayers of their own, Sidecar+"."+part+".usda", or ".usdc" for binary ones (scene when Sidecar is empty), which the root layer lists in subLayers: USDLayerGeometry (the Xform, Mesh, skeleton and camera prims and the variant sets) and USDLayerMaterials (the Materials scope). What it does not name stays in the root layer.
	USDLayers []string
}

// OneUVSet returns b, and o for it, with every map read at the first UV set as it is, for a format that has only that one.
func (o SolidOptions) OneUVSet(b *scenemodel.Built) (*scenemodel.Built, SolidOptions) {
	return o.on(b, sceneuvsets.OneSet(b, false))
}

// UVSets returns b, and o for it, with the texture coordinates of each part as f writes them (sceneuvsets.InFile), for a format that has both UV sets and a place for each map.
func (o SolidOptions) UVSets(b *scenemodel.Built, f sceneuvsets.File) (*scenemodel.Built, SolidOptions) {
	variants := make([]*scenemodel.Built, len(o.USDVariants))
	for i, v := range o.USDVariants {
		variants[i] = v.Built
	}
	out, variants := sceneuvsets.InFile(b, variants, f)
	o.USDVariants = slices.Clone(o.USDVariants)
	for i, v := range variants {
		o.USDVariants[i].Built = v
	}
	return o.on(b, out)
}

// on returns out, which is b with parts of its own, and o for it.
func (o SolidOptions) on(b, out *scenemodel.Built) (*scenemodel.Built, SolidOptions) {
	if out == b || len(o.Quads) == 0 {
		return out, o
	}
	quads := make(map[*scenemodel.Part]int, len(o.Quads))
	for i, d := range b.Drawables {
		for pi := 0; d != nil && pi < len(d.Parts); pi++ {
			if n, ok := o.Quads[&d.Parts[pi]]; ok {
				quads[&out.Drawables[i].Parts[pi]] = n
			}
		}
	}
	o.Quads = quads
	return out, o
}

// solidMaterial is one base colour an exported solid uses: its name and sRGB colour with alpha.
type solidMaterial struct {
	Name string   `json:"-" yaml:"-" xml:"-"`
	Rgba [4]uint8 `json:"-" yaml:"-" xml:"-"`
}

// solidObject is one object's visible triangles in its frame over vertices welded by position, the way AnalyzeTopology welds them, with each triangle's index into solids.materials and, when some triangles have one, into surfaces.
type SolidObject struct {
	Name     string `json:"-" yaml:"-" xml:"-"`
	Key      any    `json:"-" yaml:"-" xml:"-"`
	Pos      []math3d.Vec3
	Tris     [][3]int32
	Mat      []int   `json:"-" yaml:"-" xml:"-"`
	Surf     []int32 `json:"-" yaml:"-" xml:"-"`
	Surfaces []scenecore.Surface
}

// solids are the visible objects of a built scene in document order and the materials they use.
type Solids struct {
	Objects   []SolidObject   `json:"-" yaml:"-" xml:"-"`
	Materials []solidMaterial `json:"-" yaml:"-" xml:"-"`
}

// drawableID names the object drawable d belongs to: its object, else its node, else its place in the scene.
func DrawableID(d *scenemodel.Drawable, n int) string {
	id := d.Object
	if id == "" {
		id = d.Node.Name
	}
	if id == "" {
		id = "object" + strconv.Itoa(n+1)
	}
	return id
}

// collectSolids gathers every visible drawable of b by object, in world space; skinned parts are taken at their rest pose, as EncodeSTL does, and triangles a weld collapses are dropped.
func CollectSolids(b *scenemodel.Built, names map[uint32]string) (*Solids, error) {
	return CollectSolidsBy(b, names, nil, func(d *scenemodel.Drawable, n int) (any, string, math3d.Mat4) {
		id := DrawableID(d, n)
		return id, id, math3d.Mat4Identity()
	})
}

// collectSolidsBy is collectSolids with place choosing, for each visible drawable, the key of the object it joins, that object's name and the matrix taking the world into the object's frame; n is the number of objects so far. Triangles of drawables in hints keep their surfaces.
func CollectSolidsBy(b *scenemodel.Built, names map[uint32]string, hints map[*scenemodel.Drawable]scenecore.DrawableSurfaces, place func(d *scenemodel.Drawable, n int) (any, string, math3d.Mat4)) (*Solids, error) {
	if b == nil {
		return nil, errors.New("scene: nil built scene")
	}
	s := &Solids{}
	matIndex := map[solidMaterial]int{}
	objIndex := map[any]int{}
	type weld struct {
		verts map[scenecore3.QuantVert]int32
	}
	welds := []weld{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		key, name, frame := place(d, len(s.Objects))
		oi, ok := objIndex[key]
		if !ok {
			oi = len(s.Objects)
			objIndex[key] = oi
			s.Objects = append(s.Objects, SolidObject{Name: name, Key: key})
			welds = append(welds, weld{verts: map[scenecore3.QuantVert]int32{}})
		}
		o, w := &s.Objects[oi], welds[oi]
		wm := frame.Mul(d.Node.WorldMatrix())
		if wm.ApproxEqual(math3d.Mat4Identity(), 1e-6) {
			// A part placed by its own node's rotation and translation keeps its mesh coordinates, without rounding noise.
			wm = math3d.Mat4Identity()
		}
		flip := scenecore1.Mat3Det(wm) < 0
		hint, hinted := hints[d]
		surfBase := int32(len(o.Surfaces))
		if hinted {
			for _, sf := range hint.Surfaces {
				o.Surfaces = append(o.Surfaces, sf.Transformed(wm))
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := p.Mesh
			if len(m.Positions) < 3 {
				continue
			}
			wm, flip := wm, flip
			skinned := false
			if rm, ok := scenecore.SkinnedRestMesh(d, p, jms); ok {
				m, wm, flip, skinned = rm, frame, scenecore1.Mat3Det(frame) < 0, true
			}
			mi := s.Material(matIndex, p, names)
			intern := func(v math3d.Vec3) int32 {
				wp := wm.TransformPoint(v)
				k := scenecore5.QuantizeWorld(wp)
				if i, ok := w.verts[k]; ok {
					return i
				}
				i := int32(len(o.Pos))
				w.verts[k] = i
				o.Pos = append(o.Pos, wp)
				return i
			}
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			var partSurf []int32
			if hinted && !skinned && pi < len(hint.Parts) && len(hint.Parts[pi]) == triCount {
				partSurf = hint.Parts[pi]
			}
			for ti := range triCount {
				i0, i1, i2 := ti*3, ti*3+1, ti*3+2
				if indexed {
					i0, i1, i2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
				}
				if i0 >= len(m.Positions) || i1 >= len(m.Positions) || i2 >= len(m.Positions) {
					continue
				}
				if flip {
					i1, i2 = i2, i1
				}
				v0, v1, v2 := intern(m.Positions[i0]), intern(m.Positions[i1]), intern(m.Positions[i2])
				if v0 == v1 || v1 == v2 || v2 == v0 {
					continue
				}
				o.Tris = append(o.Tris, [3]int32{v0, v1, v2})
				o.Mat = append(o.Mat, mi)
				si := int32(-1)
				if partSurf != nil && partSurf[ti] >= 0 && int(partSurf[ti]) < len(hint.Surfaces) {
					si = surfBase + partSurf[ti]
				}
				if si >= 0 && o.Surf == nil {
					o.Surf = make([]int32, len(o.Tris)-1, len(o.Tris))
					for i := range o.Surf {
						o.Surf[i] = -1
					}
				}
				if o.Surf != nil {
					o.Surf = append(o.Surf, si)
				}
			}
		}
	}
	s.Objects = slices.DeleteFunc(s.Objects, func(o SolidObject) bool { return len(o.Tris) == 0 })
	if len(s.Objects) == 0 {
		return nil, errors.New("scene has no visible triangles to export")
	}
	return s, nil
}

// material interns part p's base colour, named by names or else by its colour, and returns its index.
func (s *Solids) Material(index map[solidMaterial]int, p *scenemodel.Part, names map[uint32]string) int {
	c := p.Material.BaseColor
	m := solidMaterial{Rgba: [4]uint8{
		scenesculpt.LinearToSRGBByte(float64(c.X)), scenesculpt.LinearToSRGBByte(float64(c.Y)), scenesculpt.LinearToSRGBByte(float64(c.Z)),
		uint8(math.Round(math.Max(0, math.Min(1, float64(c.W))) * 255)),
	}}
	m.Name = names[p.MaterialID]
	if m.Name == "" {
		m.Name = fmt.Sprintf("#%02x%02x%02x", m.Rgba[0], m.Rgba[1], m.Rgba[2])
	}
	if i, ok := index[m]; ok {
		return i
	}
	index[m] = len(s.Materials)
	s.Materials = append(s.Materials, m)
	return len(s.Materials) - 1
}

// triangles is the number of triangles over every object.
func (s *Solids) Triangles() int {
	n := 0
	for _, o := range s.Objects {
		n += len(o.Tris)
	}
	return n
}

// SolidIssue says why one object is not a closed, consistently oriented manifold solid, with up to maxIssueEdges of its open or non-manifold edges in world space.
type SolidIssue struct {
	Object            string
	BoundaryEdges     int
	NonManifoldEdges  int
	OrientationErrors int
	InvertedShells    int
	Edges             [][2]scenecore2.Vec
	// Omitted says Encode3MF left the object out because it has fewer triangles than a 3MF mesh object may.
	Omitted bool
}

const maxIssueEdges = 4

func (i SolidIssue) String() string {
	var parts []string
	add := func(n int, what string) {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, what))
		}
	}
	add(i.BoundaryEdges, "open (boundary) edges")
	add(i.NonManifoldEdges, "non-manifold edges")
	add(i.OrientationErrors, "edges with inconsistent winding")
	add(i.InvertedShells, "inside-out shells")
	msg := fmt.Sprintf("object %q is not a closed manifold solid: %s", i.Object, strings.Join(parts, ", "))
	if len(i.Edges) > 0 {
		es := make([]string, len(i.Edges))
		for k, e := range i.Edges {
			es[k] = fmt.Sprintf("(%g, %g, %g)-(%g, %g, %g)", e[0][0], e[0][1], e[0][2], e[1][0], e[1][1], e[1][2])
		}
		msg += "; first at " + strings.Join(es, ", ") + " (world metres)"
	}
	if i.Omitted {
		msg += "; left out of the 3MF, which needs at least 4 triangles per object"
	}
	return msg
}

// NotSolidError reports the objects EncodeSTEP refused because a STEP solid must be a closed, consistently oriented manifold.
type NotSolidError struct {
	Issues []SolidIssue
}

func (e *NotSolidError) Error() string {
	msgs := make([]string, len(e.Issues))
	for i, is := range e.Issues {
		msgs[i] = is.String()
	}
	return strings.Join(msgs, "; ")
}

// issues checks every object with the edge counts AnalyzeTopology uses: each welded edge must join exactly two triangles that run it in opposite directions, and no shell may enclose negative volume.
func (s *Solids) Issues() []SolidIssue {
	var out []SolidIssue
	for _, o := range s.Objects {
		is := SolidIssue{Object: o.Name}
		edges := make(map[scenecore3.TopoEdge]int, len(o.Tris)*3/2)
		directed := make(map[[2]int32]int, len(o.Tris)*3)
		for _, t := range o.Tris {
			for k := range 3 {
				a, b := t[k], t[(k+1)%3]
				edges[scenecore5.MakeTopoEdge(int(a), int(b))]++
				directed[[2]int32{a, b}]++
			}
		}
		var bad []scenecore3.TopoEdge
		for e, n := range edges {
			switch {
			case n == 1:
				is.BoundaryEdges++
				bad = append(bad, e)
			case n > 2:
				is.NonManifoldEdges++
				bad = append(bad, e)
			case directed[[2]int32{int32(e.A), int32(e.B)}] != 1:
				is.OrientationErrors++
				bad = append(bad, e)
			}
		}
		if len(bad) == 0 {
			pos := make([][3]float64, len(o.Pos))
			for i, p := range o.Pos {
				pos[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			}
			shells, shellOf := scenetopology.WeldShells(pos, o.Tris)
			vol := make([]float64, len(shells))
			for ti, t := range o.Tris {
				a, b, c := pos[t[0]], pos[t[1]], pos[t[2]]
				vol[shellOf[ti]] += (a[0]*(b[1]*c[2]-b[2]*c[1]) + a[1]*(b[2]*c[0]-b[0]*c[2]) + a[2]*(b[0]*c[1]-b[1]*c[0])) / 6
			}
			for _, v := range vol {
				if v <= 0 {
					is.InvertedShells++
				}
			}
			if is.InvertedShells == 0 {
				continue
			}
		}
		slices.SortFunc(bad, func(x, y scenecore3.TopoEdge) int {
			if x.A != y.A {
				return x.A - y.A
			}
			return x.B - y.B
		})
		for _, e := range bad[:min(len(bad), maxIssueEdges)] {
			pa, pb := o.Pos[e.A], o.Pos[e.B]
			is.Edges = append(is.Edges, [2]scenecore2.Vec{
				{scenecore3.Round4Topo(float64(pa.X)), scenecore3.Round4Topo(float64(pa.Y)), scenecore3.Round4Topo(float64(pa.Z))},
				{scenecore3.Round4Topo(float64(pb.X)), scenecore3.Round4Topo(float64(pb.Y)), scenecore3.Round4Topo(float64(pb.Z))},
			})
		}
		out = append(out, is)
	}
	return out
}
