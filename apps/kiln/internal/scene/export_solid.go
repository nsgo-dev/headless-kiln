package scene

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// SolidOptions configures Encode3MF, EncodeSTEP, EncodeSTL, EncodeOBJ, EncodeFBX, EncodeUSDA and EncodeUSDZ.
type SolidOptions struct {
	// Unit is the length unit the file declares and writes its coordinates in: m, mm, cm or in. Empty picks the format's default: millimetres for 3MF, which also writes m as millimetres since slicers expect them, and for STL, and metres for STEP, OBJ and FBX.
	Unit string
	// Up is the axis STL and OBJ write up, y or z; empty picks Z for STL and Y for OBJ. 3MF and STEP are always Z-up, and FBX Y-up.
	Up string
	// MTL names the material library EncodeOBJ writes, without its .mtl extension; empty writes none.
	MTL string
	// MapPrefix names the material map PNGs EncodeFBX writes beside its file, <MapPrefix>_<material>_<map>.png; empty embeds them in the FBX.
	MapPrefix string
	// FBXSmoothing is the smoothing EncodeFBX writes; empty is FBXSmoothingFace.
	FBXSmoothing FBXSmoothing
	// Name names the STEP file in its header.
	Name string
	// MaterialNames names materials by Part.MaterialID; a material without a name is called after its sRGB colour.
	MaterialNames map[uint32]string
	// Surfaces gives the exact curved surfaces under the triangles of some drawables, which EncodeSTEP writes as analytic faces where it can.
	Surfaces map[*scenemodel.Drawable]DrawableSurfaces
	// Quads gives, per part, how many leading triangle pairs EncodeOBJ, EncodeUSDA and EncodeUSDZ write as one quad face each: triangle 2k starts with the pair's shared diagonal and 2k+1 runs it backwards, as author.QuadLayout describes.
	Quads map[*scenemodel.Part]int
	// Sidecar names the files EncodeUSDA writes beside its layer, Sidecar+"_"+material+"_"+map+".png", and the layer inside EncodeUSDZ's archive, Sidecar+".usda".
	Sidecar string
	// Animation is the clip EncodeUSDA and EncodeUSDZ write as time samples at FPS time codes per second (30 when FPS is 0); nil writes the scene as it stands.
	Animation *scenemodel.GLBAnimation
	FPS       int
	// Cameras are the cutscene cameras EncodeFBX writes as camera Models keyed in their clip's AnimationStack, and EncodeUSDA and EncodeUSDZ as Camera prims sampled with Animation when it is their clip.
	Cameras []ExportCamera
	// USDMaterial is what EncodeUSDA and EncodeUSDZ bind each material to: USDMaterialPreview (or empty) a UsdPreviewSurface on outputs:surface, USDMaterialMaterialX a MaterialX network on outputs:mtlx:surface, USDMaterialBoth both, the preview surface staying the fallback of renderers without MaterialX.
	USDMaterial string
	// MtlxShader is the surface shader of that MaterialX network: MtlxOpenPBR (or empty) or MtlxStandardSurface.
	MtlxShader string
	// USDVariants are written by EncodeUSDA and EncodeUSDZ as the root prim's materialVariant variant set, after a default variant binding the scene's own materials: each variant binds, on every part whose material it switches, the material its scene draws there.
	USDVariants []USDVariant
	// USDLODs writes the LOD chains of rigid parts without morph targets (Part.LODs) as the root prim's lod variant set, LOD0 the finest, each level defining the same Mesh prims; without it the finest level alone is written.
	USDLODs bool
	// USDLayers names the parts of the stage EncodeUSDA and EncodeUSDZ write to sublayers of their own, Sidecar+"."+part+".usda" (scene when Sidecar is empty), which the root layer lists in subLayers: USDLayerGeometry (the Xform, Mesh, skeleton and camera prims and the variant sets) and USDLayerMaterials (the Materials scope). What it does not name stays in the root layer.
	USDLayers []string
}

// unitScale converts metres to unit u.
func unitScale(u string) (float64, error) {
	switch u {
	case "m":
		return 1, nil
	case "mm":
		return 1000, nil
	case "cm":
		return 100, nil
	case "in":
		return 1 / 0.0254, nil
	}
	return 0, fmt.Errorf("scene: unknown export unit %q (want m, mm, cm or in)", u)
}

// solidMaterial is one base colour an exported solid uses: its name and sRGB colour with alpha.
type solidMaterial struct {
	name string
	rgba [4]uint8
}

// solidObject is one object's visible triangles in its frame over vertices welded by position, the way AnalyzeTopology welds them, with each triangle's index into solids.materials and, when some triangles have one, into surfaces.
type solidObject struct {
	name     string
	key      any
	pos      []math3d.Vec3
	tris     [][3]int32
	mat      []int
	surf     []int32
	surfaces []Surface
}

// solids are the visible objects of a built scene in document order and the materials they use.
type solids struct {
	objects   []solidObject
	materials []solidMaterial
}

// drawableID names the object drawable d belongs to: its object, else its node, else its place in the scene.
func drawableID(d *scenemodel.Drawable, n int) string {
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
func collectSolids(b *scenemodel.Built, names map[uint32]string) (*solids, error) {
	return collectSolidsBy(b, names, nil, func(d *scenemodel.Drawable, n int) (any, string, math3d.Mat4) {
		id := drawableID(d, n)
		return id, id, math3d.Mat4Identity()
	})
}

// collectSolidsBy is collectSolids with place choosing, for each visible drawable, the key of the object it joins, that object's name and the matrix taking the world into the object's frame; n is the number of objects so far. Triangles of drawables in hints keep their surfaces.
func collectSolidsBy(b *scenemodel.Built, names map[uint32]string, hints map[*scenemodel.Drawable]DrawableSurfaces, place func(d *scenemodel.Drawable, n int) (any, string, math3d.Mat4)) (*solids, error) {
	if b == nil {
		return nil, errors.New("scene: nil built scene")
	}
	s := &solids{}
	matIndex := map[solidMaterial]int{}
	objIndex := map[any]int{}
	type weld struct{ verts map[quantVert]int32 }
	welds := []weld{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		key, name, frame := place(d, len(s.objects))
		oi, ok := objIndex[key]
		if !ok {
			oi = len(s.objects)
			objIndex[key] = oi
			s.objects = append(s.objects, solidObject{name: name, key: key})
			welds = append(welds, weld{verts: map[quantVert]int32{}})
		}
		o, w := &s.objects[oi], welds[oi]
		wm := frame.Mul(d.Node.WorldMatrix())
		if wm.ApproxEqual(math3d.Mat4Identity(), 1e-6) {
			// A part placed by its own node's rotation and translation keeps its mesh coordinates, without rounding noise.
			wm = math3d.Mat4Identity()
		}
		flip := mat3Det(wm) < 0
		hint, hinted := hints[d]
		surfBase := int32(len(o.surfaces))
		if hinted {
			for _, sf := range hint.Surfaces {
				o.surfaces = append(o.surfaces, sf.transformed(wm))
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
			if rm, ok := skinnedRestMesh(d, p, jms); ok {
				m, wm, flip, skinned = rm, frame, mat3Det(frame) < 0, true
			}
			mi := s.material(matIndex, p, names)
			intern := func(v math3d.Vec3) int32 {
				wp := wm.TransformPoint(v)
				k := quantizeWorld(wp)
				if i, ok := w.verts[k]; ok {
					return i
				}
				i := int32(len(o.pos))
				w.verts[k] = i
				o.pos = append(o.pos, wp)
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
				o.tris = append(o.tris, [3]int32{v0, v1, v2})
				o.mat = append(o.mat, mi)
				si := int32(-1)
				if partSurf != nil && partSurf[ti] >= 0 && int(partSurf[ti]) < len(hint.Surfaces) {
					si = surfBase + partSurf[ti]
				}
				if si >= 0 && o.surf == nil {
					o.surf = make([]int32, len(o.tris)-1, len(o.tris))
					for i := range o.surf {
						o.surf[i] = -1
					}
				}
				if o.surf != nil {
					o.surf = append(o.surf, si)
				}
			}
		}
	}
	s.objects = slices.DeleteFunc(s.objects, func(o solidObject) bool { return len(o.tris) == 0 })
	if len(s.objects) == 0 {
		return nil, errors.New("scene has no visible triangles to export")
	}
	return s, nil
}

// material interns part p's base colour, named by names or else by its colour, and returns its index.
func (s *solids) material(index map[solidMaterial]int, p *scenemodel.Part, names map[uint32]string) int {
	c := p.Material.BaseColor
	m := solidMaterial{rgba: [4]uint8{
		linearToSRGBByte(float64(c.X)), linearToSRGBByte(float64(c.Y)), linearToSRGBByte(float64(c.Z)),
		uint8(math.Round(math.Max(0, math.Min(1, float64(c.W))) * 255)),
	}}
	m.name = names[p.MaterialID]
	if m.name == "" {
		m.name = fmt.Sprintf("#%02x%02x%02x", m.rgba[0], m.rgba[1], m.rgba[2])
	}
	if i, ok := index[m]; ok {
		return i
	}
	index[m] = len(s.materials)
	s.materials = append(s.materials, m)
	return len(s.materials) - 1
}

// triangles is the number of triangles over every object.
func (s *solids) triangles() int {
	n := 0
	for _, o := range s.objects {
		n += len(o.tris)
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
	Edges             [][2]Vec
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
func (s *solids) issues() []SolidIssue {
	var out []SolidIssue
	for _, o := range s.objects {
		is := SolidIssue{Object: o.name}
		edges := make(map[topoEdge]int, len(o.tris)*3/2)
		directed := make(map[[2]int32]int, len(o.tris)*3)
		for _, t := range o.tris {
			for k := range 3 {
				a, b := t[k], t[(k+1)%3]
				edges[makeTopoEdge(int(a), int(b))]++
				directed[[2]int32{a, b}]++
			}
		}
		var bad []topoEdge
		for e, n := range edges {
			switch {
			case n == 1:
				is.BoundaryEdges++
				bad = append(bad, e)
			case n > 2:
				is.NonManifoldEdges++
				bad = append(bad, e)
			case directed[[2]int32{int32(e.a), int32(e.b)}] != 1:
				is.OrientationErrors++
				bad = append(bad, e)
			}
		}
		if len(bad) == 0 {
			pos := make([][3]float64, len(o.pos))
			for i, p := range o.pos {
				pos[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			}
			shells, shellOf := weldShells(pos, o.tris)
			vol := make([]float64, len(shells))
			for ti, t := range o.tris {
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
		slices.SortFunc(bad, func(x, y topoEdge) int {
			if x.a != y.a {
				return x.a - y.a
			}
			return x.b - y.b
		})
		for _, e := range bad[:min(len(bad), maxIssueEdges)] {
			pa, pb := o.pos[e.a], o.pos[e.b]
			is.Edges = append(is.Edges, [2]Vec{
				{round4Topo(float64(pa.X)), round4Topo(float64(pa.Y)), round4Topo(float64(pa.Z))},
				{round4Topo(float64(pb.X)), round4Topo(float64(pb.Y)), round4Topo(float64(pb.Z))},
			})
		}
		out = append(out, is)
	}
	return out
}

// zUp maps kiln's Y-up world point p to the Z-up frame CAD tools and slicers use, (x, -z, y), and scales it to the file unit; each coordinate is first rounded to the shortest decimal that names its float32 value, so 0.08 m is written as 80 mm and not 79.99999821.
func zUp(p math3d.Vec3, scale float64) [3]float64 {
	c := func(v float32) float64 {
		if v == 0 {
			return 0
		}
		f, _ := strconv.ParseFloat(strconv.FormatFloat(float64(v), 'g', -1, 32), 64)
		return f * scale
	}
	y := c(-p.Z)
	return [3]float64{c(p.X), y, c(p.Y)}
}

// yUp is zUp without the turn: p scaled, in the shortest decimals of its float32 coordinates.
func yUp(p math3d.Vec3, scale float64) [3]float64 {
	return zUp(math3d.Vec3{X: p.X, Y: p.Z, Z: -p.Y}, scale)
}
