package authormeshislands

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshBooleanOp identifies a two-mesh Blender-style boolean modifier operation.
type MeshBooleanOp string

const (
	MeshBooleanDifference MeshBooleanOp = "difference"
	MeshBooleanUnion      MeshBooleanOp = "union"
	MeshBooleanIntersect  MeshBooleanOp = "intersect"
)

const (
	// DefaultBooleanHardAngleDeg is the default crease angle threshold in degrees
	// above which recalculated normals split hard edges.
	DefaultBooleanHardAngleDeg = 45.0
	// DefaultBooleanUVScale is the default world-scale triplanar UV tiling factor (UV units per metre).
	DefaultBooleanUVScale = 1.0

	boolTagBase   = "base"
	boolTagCutter = "cutter"
)

func isBooleanCutFaceTag(tag string) bool {
	return tag == boolTagCutter || tag == "inner"
}

// ParseMeshBooleanOp validates a boolean operation name. Empty defaults to difference, and subtract is another name for it.
func ParseMeshBooleanOp(s string) (MeshBooleanOp, error) {
	switch MeshBooleanOp(strings.ToLower(strings.TrimSpace(s))) {
	case "", MeshBooleanDifference, "subtract":
		return MeshBooleanDifference, nil
	case MeshBooleanUnion:
		return MeshBooleanUnion, nil
	case MeshBooleanIntersect:
		return MeshBooleanIntersect, nil
	default:
		return "", fmt.Errorf("unknown boolean op %q (want difference, subtract, union or intersect)", s)
	}
}

// MeshBooleanOptions configures ApplyMeshBoolean.
type MeshBooleanOptions struct {
	Op            MeshBooleanOp
	Offset        [3]float64 // cutter translation in metres
	RotDeg        [3]float64 // cutter Euler rotation in degrees (intrinsic Z-Y-X / extrinsic X, Y, Z)
	Scale         [3]float64 // cutter scale; all-zero defaults to [1, 1, 1]
	CutMaterial   string     // optional material slot name for triangles originating from cutter
	CutColor      string     // optional sRGB hex color (#RRGGBB) for cut-face material
	AutoUV        bool       // generate world-scale triplanar UVs on cut faces (and faces without UVs)
	UVScale       float64    // world-scale triplanar UV factor in UV units per metre (default 1.0)
	RecalcNormals bool       // recompute creased outward normals and glTF tangents on the result
	HardAngleDeg  float64    // dihedral crease angle threshold in degrees (0-180, default 45)
	RepairInputs  bool       // weld, orient and close non-watertight input meshes before boolean
	Name          string     // output object name (default "boolean")
}

// MeshBooleanReport summarizes the inputs, result geometry and cut-face attribution.
type MeshBooleanReport struct {
	Op               MeshBooleanOp `json:"op"`
	BaseVertices     int           `json:"baseVertices"`
	BaseTriangles    int           `json:"baseTriangles"`
	CutterVertices   int           `json:"cutterVertices"`
	CutterTriangles  int           `json:"cutterTriangles"`
	ResultVertices   int           `json:"resultVertices"`
	ResultTriangles  int           `json:"resultTriangles"`
	CutFaceTriangles int           `json:"cutFaceTriangles"`
	ResultVolume     float64       `json:"resultVolume"`
	SurfaceArea      float64       `json:"surfaceArea"`
	Watertight       bool          `json:"watertight"`
	// Shells is how many closed parts the result has when an input was no single solid and its parts were cut one by one.
	Shells int `json:"shells,omitempty"`
	// PartsOverlap counts the pairs of the result's closed parts that still share volume because the boolean could not join them; ResultVolume then counts that volume twice and the result is not Watertight.
	PartsOverlap int `json:"partsOverlap,omitempty"`
	// OpenSurfacesLost counts the base's surfaces without volume, such as flat cards, that met the cutter and were left out.
	OpenSurfacesLost int             `json:"openSurfacesLost,omitempty"`
	Materials        []string        `json:"materials,omitempty"`
	Bounds           *scenecore4.Box `json:"bounds,omitempty"`
}

// BooleanWarnings returns the warnings about what the boolean r reports had to leave out or could not make sound, for the base read from file.
func BooleanWarnings(r MeshBooleanReport, file string) []diag.Diagnostic {
	var ds []diag.Diagnostic
	if r.OpenSurfacesLost > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeBooleanSurfaceDropped, Stage: diag.StageMesh, File: file,
			Message: fmt.Sprintf("%d open surfaces of the base have no volume to cut and were left out", r.OpenSurfacesLost),
			Fix:     "give them a thickness with kiln solidify, or make the model one closed mesh with kiln remesh",
		})
	}
	if r.PartsOverlap > 0 {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeBooleanPartsOverlap, Stage: diag.StageMesh, File: file,
			Message: fmt.Sprintf("%d pairs of closed parts share volume and could not be joined, so the result has walls inside it, counts that volume twice and is not watertight", r.PartsOverlap),
			Fix:     "make the model one closed mesh with kiln remesh first",
		})
	}
	return ds
}

func (o *MeshBooleanOptions) Normalize() error {
	op, err := ParseMeshBooleanOp(string(o.Op))
	if err != nil {
		return err
	}
	o.Op = op
	for i, v := range o.Offset {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("boolean: offset component %d must be finite, got %v", i+1, v)
		}
	}
	for i, v := range o.RotDeg {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("boolean: rot component %d must be finite, got %v", i+1, v)
		}
	}
	if o.Scale == [3]float64{} {
		o.Scale = [3]float64{1, 1, 1}
	}
	for i, v := range o.Scale {
		if math.IsNaN(v) || math.IsInf(v, 0) || v == 0 {
			return fmt.Errorf("boolean: scale component %d must be finite and non-zero, got %v", i+1, v)
		}
	}
	o.CutMaterial = strings.TrimSpace(o.CutMaterial)
	o.CutColor = strings.TrimSpace(o.CutColor)
	if o.UVScale == 0 {
		o.UVScale = DefaultBooleanUVScale
	}
	if math.IsNaN(o.UVScale) || math.IsInf(o.UVScale, 0) || o.UVScale <= 0 {
		return fmt.Errorf("boolean: uv-scale must be > 0, got %v", o.UVScale)
	}
	if o.HardAngleDeg == 0 && o.RecalcNormals {
		o.HardAngleDeg = DefaultBooleanHardAngleDeg
	}
	if math.IsNaN(o.HardAngleDeg) || math.IsInf(o.HardAngleDeg, 0) || o.HardAngleDeg < 0 || o.HardAngleDeg > 180 {
		return fmt.Errorf("boolean: hard-angle must be in [0, 180], got %v", o.HardAngleDeg)
	}
	if strings.TrimSpace(o.Name) == "" {
		o.Name = "boolean"
	}
	return nil
}

// ParseBooleanVec3 parses a comma-separated "x,y,z" string into three finite float64 values.
func ParseBooleanVec3(s string) ([3]float64, error) {
	return parseVec3(s)
}

// ParseBooleanScale parses either a single uniform scale float ("0.5") or "sx,sy,sz".
func ParseBooleanScale(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return [3]float64{1, 1, 1}, nil
	}
	if !strings.Contains(raw, ",") {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v == 0 {
			return [3]float64{}, fmt.Errorf("want finite non-zero scale number or sx,sy,sz, got %q", s)
		}
		return [3]float64{v, v, v}, nil
	}
	out, err := parseVec3(raw)
	if err != nil {
		return [3]float64{}, err
	}
	for i, v := range out {
		if v == 0 {
			return [3]float64{}, fmt.Errorf("scale component %d must be non-zero", i+1)
		}
	}
	return out, nil
}

// ParseBooleanHexColor parses an sRGB "#RRGGBB" or "#RGB" color string into linear RGBA.
func ParseBooleanHexColor(s string) (math3d.Vec4, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return math3d.Vec4{}, fmt.Errorf("color must be sRGB '#RRGGBB', got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return math3d.Vec4{}, fmt.Errorf("color must be sRGB '#RRGGBB', got %q", s)
	}
	return math3d.Vec4{
		X: booleanSRGBToLinear(uint8(v >> 16)),
		Y: booleanSRGBToLinear(uint8(v >> 8)),
		Z: booleanSRGBToLinear(uint8(v)),
		W: 1,
	}, nil
}

func booleanSRGBToLinear(c uint8) float32 {
	s := float64(c) / 255.0
	if s <= 0.04045 {
		return float32(s / 12.92)
	}
	return float32(math.Pow((s+0.055)/1.055, 2.4))
}

type extractedMesh struct {
	// poly is the input as one closed solid, nil when it is none and open says why.
	poly      *cadcore.PolyMesh
	open      error
	soup      booleanSoup
	materials map[string]scenemodel.Material
	// colors are the vertex colours at the corners of soup's triangles, nil when the input has none.
	colors [][3]math3d.Vec4
	verts  int
	tris   int
}

// overlappingParts returns the input's closed parts when it is a closed solid as a whole but some of them share volume, which the boolean would count twice, with the pairs that do, and otherwise nil.
func (e *extractedMesh) overlappingParts(tag string) ([]*cadcore.PolyMesh, [][2]int) {
	if e.poly == nil || e.poly.SingleShell() {
		return nil, nil
	}
	parts, _ := e.soup.split(tag)
	pairs := partsOverlap(parts, booleanTouchDepth*e.soup.diag)
	if len(pairs) == 0 {
		return nil, nil
	}
	return parts, pairs
}

// extractBooleanInput reads sc as one input of a boolean and numbers its triangles in from.
func extractBooleanInput(sc *sceneclothedit1.Scene, tag string, repair bool, from *booleanOrigins) (*extractedMesh, error) {
	if sc == nil || sc.Built == nil {
		return nil, fmt.Errorf("boolean: %s scene is empty", tag)
	}
	var rawVerts [][3]float64
	var rawTris [][3]int32
	var rawMats []string
	var rawUVs [][3]math3d.Vec2
	var hasUVs []bool
	var rawFaces []int // the polygon of each triangle from 1 on, 0 in a mesh that keeps none
	var rawColors [][3]math3d.Vec4
	polygons, coloured := 0, false
	mats := make(map[string]scenemodel.Material)

	for _, d := range sc.Built.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		wm := d.Node.WorldMatrix()
		flip := skinBindMat3Det(wm) < 0
		for pi := range d.Parts {
			p := d.Parts[pi]
			m := p.Mesh
			if len(m.Positions) == 0 {
				continue
			}
			matName := ""
			if sc.MaterialNames != nil {
				matName = strings.TrimSpace(sc.MaterialNames[p.MaterialID])
			}
			if matName == "" {
				matName = strings.TrimSpace(p.Material.Name)
			}
			if matName == "" {
				if p.MaterialID > 0 {
					matName = fmt.Sprintf("%s_mat_%d", tag, p.MaterialID)
				} else {
					matName = cadcompile.DefaultMaterialName
				}
			}
			if _, ok := mats[matName]; !ok {
				mats[matName] = p.Material
			}

			baseIdx := int32(len(rawVerts))
			hasUV := len(m.UVs) == len(m.Positions)
			for _, pos := range m.Positions {
				wp := wm.TransformPoint(pos)
				rawVerts = append(rawVerts, [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)})
			}

			var faceOf []int32
			if kept := meshfaces.Read(&m); kept.Polygons > 0 {
				faceOf = kept.Of
			}
			colors, hasColor := scenemesh.ReadPartLinearColors(&p, &m)
			coloured = coloured || hasColor
			triCount := len(m.Positions) / 3
			if len(m.Indices) >= 3 {
				triCount = len(m.Indices) / 3
			}
			for t := range triCount {
				i0, i1, i2 := t*3, t*3+1, t*3+2
				if len(m.Indices) >= 3 {
					i0, i1, i2 = int(m.Indices[t*3]), int(m.Indices[t*3+1]), int(m.Indices[t*3+2])
				}
				if i0 >= len(m.Positions) || i1 >= len(m.Positions) || i2 >= len(m.Positions) {
					continue
				}
				if flip {
					i1, i2 = i2, i1
				}
				v0, v1, v2 := baseIdx+int32(i0), baseIdx+int32(i1), baseIdx+int32(i2)
				rawTris = append(rawTris, [3]int32{v0, v1, v2})
				rawMats = append(rawMats, matName)
				var uv [3]math3d.Vec2
				if hasUV {
					uv = [3]math3d.Vec2{m.UVs[i0], m.UVs[i1], m.UVs[i2]}
				}
				rawUVs = append(rawUVs, uv)
				hasUVs = append(hasUVs, hasUV)
				face := 0
				if faceOf != nil {
					face = polygons + int(faceOf[t]) + 1
				}
				rawFaces = append(rawFaces, face)
				col := [3]math3d.Vec4{booleanWhite, booleanWhite, booleanWhite}
				if hasColor {
					col = [3]math3d.Vec4{colors[i0], colors[i1], colors[i2]}
				}
				rawColors = append(rawColors, col)
			}
			if faceOf != nil {
				polygons += int(faceOf[len(faceOf)-1]) + 1
			}
		}
	}
	if len(rawTris) == 0 {
		return nil, fmt.Errorf("boolean: %s mesh has no visible triangles", tag)
	}

	// Snap float32 round-trip noise (matching scene.LoadMeshTriangles) so exact coplanar/flush faces align cleanly.
	lo, hi := rawVerts[0], rawVerts[0]
	for _, v := range rawVerts {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], v[k]), max(hi[k], v[k])
		}
	}
	diagLen := math.Sqrt((hi[0]-lo[0])*(hi[0]-lo[0]) + (hi[1]-lo[1])*(hi[1]-lo[1]) + (hi[2]-lo[2])*(hi[2]-lo[2]))
	if diagLen > 0 {
		inv := math.Pow(10, -math.Round(math.Log10(1e-6*diagLen)))
		for i := range rawVerts {
			for k := range 3 {
				rawVerts[i][k] = math.Round(rawVerts[i][k]*inv) / inv
			}
		}
	}

	if polygons == 0 {
		rawFaces = nil
	}
	charts, chartOf := uvCharts(rawVerts, rawTris, rawUVs, hasUVs, diagLen)
	origins := from.number(charts, chartOf, rawFaces)
	ext := &extractedMesh{materials: mats, soup: booleanSoup{verts: rawVerts, tris: rawTris, mats: rawMats, origins: origins, diag: diagLen}}
	if coloured {
		ext.colors = rawColors
	}
	solid := func(t cadcore.TopologyReport) bool {
		return t.Watertight && t.NonManifoldEdges == 0 && t.OrientationErrors == 0 && t.Volume > 0
	}
	poly := buildTaggedPolyMesh(rawVerts, rawTris, rawMats, origins, tag)
	topo := poly.CheckTopology()
	if topo.Watertight && topo.NonManifoldEdges == 0 && topo.OrientationErrors == 0 && topo.Volume < 0 {
		poly.FlipWinding()
		topo = poly.CheckTopology()
	}
	if !solid(topo) && repair {
		res := meshrepair.Repair(rawVerts, rawTris, meshrepair.Tolerance(diagLen))
		poly = buildTaggedPolyMesh(res.Verts, repairedTris(res), repairedMats(res, rawMats), repairedOrigins(res, origins), tag)
		topo = poly.CheckTopology()
	}
	ext.verts, ext.tris = topo.Vertices, topo.Triangles
	if solid(topo) {
		ext.poly = poly
		return ext, nil
	}
	ext.open = fmt.Errorf("boolean: %s is not a closed outward solid (boundary=%d, nonManifold=%d, orientErr=%d, volume=%.6g)",
		tag, topo.BoundaryEdges, topo.NonManifoldEdges, topo.OrientationErrors, topo.Volume)
	if !repair {
		return nil, fmt.Errorf("%w; leave out -repair=false to have it closed", ext.open)
	}
	return ext, nil
}

func buildTaggedPolyMesh(verts [][3]float64, tris [][3]int32, mats []string, origins []int, tag string) *cadcore.PolyMesh {
	m := cadcore.NewPolyMesh()
	m.Verts = make([]cadcore.Vec3, len(verts))
	for i, v := range verts {
		m.Verts[i] = cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]}
	}
	m.Faces = make([]cadcore.Face, 0, len(tris))
	corners := make([]int, 3*len(tris))
	for i, t := range tris {
		if t[0] == t[1] || t[1] == t[2] || t[2] == t[0] {
			continue
		}
		vs := corners[3*i : 3*i+3 : 3*i+3]
		vs[0], vs[1], vs[2] = int(t[0]), int(t[1]), int(t[2])
		f := cadcore.Face{Verts: vs, Tag: tag}
		if i < len(mats) {
			f.Material = mats[i]
		}
		if i < len(origins) {
			f.Origin = origins[i]
		}
		m.Faces = append(m.Faces, f)
	}
	return m
}

// ApplyMeshBoolean executes a Blender-style two-mesh boolean modifier (difference, union or intersect)
// between base and cutter, optionally transforming the cutter in place, transferring or overriding
// cut-face materials, generating world-scale triplanar UVs on cut faces, and recomputing creased
// outward normals and glTF tangents.
func ApplyMeshBoolean(base, cutter *sceneclothedit1.Scene, opts MeshBooleanOptions) (*sceneclothedit1.Scene, MeshBooleanReport, error) {
	if err := opts.Normalize(); err != nil {
		return nil, MeshBooleanReport{}, err
	}

	var cutColorVec math3d.Vec4
	hasCutColor := false
	if opts.CutColor != "" {
		col, err := ParseBooleanHexColor(opts.CutColor)
		if err != nil {
			return nil, MeshBooleanReport{}, diag.Usagef("-cut-color: %v", err)
		}
		cutColorVec = col
		hasCutColor = true
	}

	origins := &booleanOrigins{}
	baseExt, err := extractBooleanInput(base, boolTagBase, opts.RepairInputs, origins)
	if err != nil {
		return nil, MeshBooleanReport{}, err
	}
	origins.base = len(origins.of)
	baseCharts := len(origins.charts)
	cutterExt, err := extractBooleanInput(cutter, boolTagCutter, opts.RepairInputs, origins)
	if err != nil {
		return nil, MeshBooleanReport{}, err
	}

	// Apply cutter TRS placement (scale -> rotate -> translate).
	cutterMat := cadcore.Mat4Translate(cadcore.Vec3{X: opts.Offset[0], Y: opts.Offset[1], Z: opts.Offset[2]}).
		Mul(cadcore.Mat4RotateEuler(cadcore.Vec3{
			X: opts.RotDeg[0] * math.Pi / 180.0,
			Y: opts.RotDeg[1] * math.Pi / 180.0,
			Z: opts.RotDeg[2] * math.Pi / 180.0,
		})).
		Mul(cadcore.Mat4Scale(cadcore.Vec3{X: opts.Scale[0], Y: opts.Scale[1], Z: opts.Scale[2]}))

	if cutterMat != cadcore.Mat4Identity() {
		for i := baseCharts; i < len(origins.charts); i++ {
			c := &origins.charts[i]
			for k, p := range c.p {
				c.p[k] = cutterMat.TransformPoint(p)
			}
		}
	}

	// Build unified material table preserving base materials and transferring or overriding cutter materials.
	matTable := make(map[string]scenemodel.Material, len(baseExt.materials)+len(cutterExt.materials)+1)
	for name, mat := range baseExt.materials {
		matTable[name] = mat
	}

	var cutFaceMaterial func(string) string
	if opts.CutMaterial != "" || hasCutColor {
		cutName := opts.CutMaterial
		if cutName == "" {
			cutName = "cut"
		}
		cutMat := scenemodel.Material{
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.72, Z: 0.72, W: 1.0},
			Roughness: 0.65,
		}
		if existing, ok := cutterExt.materials[cutName]; ok {
			cutMat = existing
		} else if existing, ok := matTable[cutName]; ok {
			cutMat = existing
		}
		if hasCutColor {
			cutMat.BaseColor = cutColorVec
		}
		matTable[cutName] = cutMat
		cutFaceMaterial = func(string) string { return cutName }
	} else {
		// Transfer cutter materials; disambiguate names that collide with a different base material.
		rename := make(map[string]string, len(cutterExt.materials))
		for name, mat := range cutterExt.materials {
			if baseMat, exists := matTable[name]; exists && baseMat != mat {
				alt := name + "_cutter"
				for suffix := 2; ; suffix++ {
					if _, taken := matTable[alt]; !taken {
						break
					}
					alt = fmt.Sprintf("%s_cutter_%d", name, suffix)
				}
				rename[name] = alt
				matTable[alt] = mat
			} else {
				matTable[name] = mat
			}
		}
		cutFaceMaterial = func(name string) string {
			if alt, ok := rename[name]; ok {
				return alt
			}
			return name
		}
	}
	// place puts a cutter mesh where the options say and gives its faces their material in the result.
	place := func(m *cadcore.PolyMesh) {
		if cutterMat != cadcore.Mat4Identity() {
			m.Transform(cutterMat)
		}
		for i := range m.Faces {
			m.Faces[i].Material = cutFaceMaterial(m.Faces[i].Material)
		}
	}

	var cadOp cadcore.BooleanOp
	switch opts.Op {
	case MeshBooleanDifference:
		cadOp = cadcore.BoolSubtract
	case MeshBooleanUnion:
		cadOp = cadcore.BoolUnion
	case MeshBooleanIntersect:
		cadOp = cadcore.BoolIntersect
	}

	var resPoly *cadcore.PolyMesh
	parts, dropped, closed, overlaps := 0, 0, false, 0
	baseParts, basePairs := baseExt.overlappingParts(boolTagBase)
	cutParts, cutPairs := cutterExt.overlappingParts(boolTagCutter)
	if !opts.RepairInputs && (baseParts != nil || cutParts != nil) {
		tag := boolTagBase
		if baseParts == nil {
			tag = boolTagCutter
		}
		return nil, MeshBooleanReport{}, fmt.Errorf("boolean: closed parts of the %s overlap; leave out -repair=false to have them joined first", tag)
	}
	if baseExt.poly != nil && cutterExt.poly != nil && baseParts == nil && cutParts == nil {
		place(cutterExt.poly)
		resPoly, err = cadcore.Boolean(baseExt.poly, cutterExt.poly, cadOp)
		if empty := (*cadcore.EmptyBooleanError)(nil); errors.As(err, &empty) || err != nil && !opts.RepairInputs {
			return nil, MeshBooleanReport{}, err
		}
	}
	whole := resPoly != nil
	if !whole {
		// The parts of such a mesh touch or overlap, so it is no single solid; its shells are.
		var sheets []*cadcore.PolyMesh
		if baseParts == nil {
			baseParts, sheets = baseExt.soup.split(boolTagBase)
			basePairs = partsOverlap(baseParts, booleanTouchDepth*baseExt.soup.diag)
		}
		if cutParts == nil {
			cutParts, _ = cutterExt.soup.split(boolTagCutter)
			cutPairs = partsOverlap(cutParts, booleanTouchDepth*cutterExt.soup.diag)
		}
		for _, in := range []struct {
			ext    *extractedMesh
			shells []*cadcore.PolyMesh
		}{{baseExt, baseParts}, {cutterExt, cutParts}} {
			if len(in.shells) == 0 {
				if in.ext.open == nil {
					return nil, MeshBooleanReport{}, err
				}
				return nil, MeshBooleanReport{}, fmt.Errorf("%w; kiln remesh makes a closed copy of a model to use instead", in.ext.open)
			}
		}
		for _, m := range cutParts {
			place(m)
		}
		// The cutter's parts lie as placed by now, so how deep they may touch shrinks and grows with them.
		placedScale := min(math.Abs(opts.Scale[0]), math.Abs(opts.Scale[1]), math.Abs(opts.Scale[2]))
		joinedBase, joinedCut, left := baseParts, cutParts, 0
		if opts.Op != MeshBooleanUnion {
			var inBase, inCutter int
			joinedBase, inBase = uniteOverlapping(baseParts, basePairs, booleanTouchDepth*baseExt.soup.diag)
			joinedCut, inCutter = uniteOverlapping(cutParts, cutPairs, booleanTouchDepth*cutterExt.soup.diag*placedScale)
			left = inBase + inCutter
		}
		resPoly, parts, dropped, overlaps, err = booleanShells(joinedBase, joinedCut, sheets, opts.Op, left > 0)
		if err != nil && opts.Op != MeshBooleanUnion && len(basePairs)+len(cutPairs) > 0 {
			// Joined, the parts can have a seam right where the cutter grazes them, which the parts do not. What the operation leaves of each is joined instead.
			resPoly, parts, dropped, overlaps, err = booleanShells(baseParts, cutParts, sheets, opts.Op, true)
		}
		if err != nil {
			return nil, MeshBooleanReport{}, fmt.Errorf("%w; kiln remesh makes a closed copy of a model to use instead", err)
		}
		closed = dropped == len(sheets)
	}

	topo := resPoly.CheckTopology()
	if whole && topo.Watertight && topo.Volume < 0 {
		resPoly.FlipWinding()
		topo = resPoly.CheckTopology()
	}
	looks := booleanLooks{origins: origins}
	if baseExt.colors != nil {
		looks.colors[0] = newBooleanColors(baseExt.soup.verts, baseExt.soup.tris, baseExt.colors, cadcore.Mat4Identity())
	}
	if cutterExt.colors != nil {
		looks.colors[1] = newBooleanColors(cutterExt.soup.verts, cutterExt.soup.tris, cutterExt.colors, cutterMat)
	}
	if origins.polygons {
		looks.joined = joinPolygons(resPoly, origins, 1e-6*baseExt.soup.diag)
	}
	outScene, matNames, resVerts, resTris, cutTris, err := buildBooleanResultScene(opts.Name, resPoly, matTable, looks, opts)
	if err != nil {
		return nil, MeshBooleanReport{}, err
	}

	rep := MeshBooleanReport{
		Op:               opts.Op,
		BaseVertices:     baseExt.verts,
		BaseTriangles:    baseExt.tris,
		CutterVertices:   cutterExt.verts,
		CutterTriangles:  cutterExt.tris,
		ResultVertices:   resVerts,
		ResultTriangles:  resTris,
		CutFaceTriangles: cutTris,
		ResultVolume:     roundSig6(topo.Volume),
		SurfaceArea:      roundSig6(topo.SurfaceArea),
		Watertight:       (topo.Watertight || parts > 0 && closed) && overlaps == 0,
		Shells:           parts,
		PartsOverlap:     overlaps,
		OpenSurfacesLost: dropped,
		Materials:        matNames,
	}
	if bb := resPoly.Bounds(); !bb.IsEmpty() {
		rep.Bounds = &scenecore4.Box{
			Min: [3]float64{roundSig6(bb.Min.X), roundSig6(bb.Min.Y), roundSig6(bb.Min.Z)},
			Max: [3]float64{roundSig6(bb.Max.X), roundSig6(bb.Max.Y), roundSig6(bb.Max.Z)},
		}
	}
	return outScene, rep, nil
}

func roundSig6(v float64) float64 {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1e6) / 1e6
}

// booleanLooks is what the result takes from the inputs.
type booleanLooks struct {
	origins *booleanOrigins
	// colors are those of the base, at 0, and the cutter, at 1.
	colors [2]*booleanColors
	// joined is what joinPolygons returned when an input kept its polygons, so the result names its faces.
	joined []*joinedFace
}

func buildBooleanResultScene(
	name string,
	m *cadcore.PolyMesh,
	matTable map[string]scenemodel.Material,
	looks booleanLooks,
	opts MeshBooleanOptions,
) (*sceneclothedit1.Scene, []string, int, int, int, error) {
	nFaces := len(m.Faces)
	if nFaces == 0 {
		return nil, nil, 0, 0, 0, fmt.Errorf("boolean: result mesh has no faces")
	}

	faceUnitNorm, cornerNormal := booleanNormals(m, opts)
	corner := 0 // where the corners of the face at hand start in cornerNormal

	type cornerKey struct {
		vi         int32
		nx, ny, nz int32
		u, v       int32
		mat        int32
		hasUV      bool
		color      uint32
	}
	// Every distinct corner of a material becomes one vertex. slots has 1 + the corner last added for each hash of a key.
	type cornerEntry struct {
		key       cornerKey
		out, next int32
	}
	entries := make([]cornerEntry, 0, len(m.Verts))
	slots := make([]int32, 1<<bits.Len(uint(max(len(cornerNormal)/2, 16))))
	slotOf := func(k *cornerKey) uint64 {
		h := uint64(uint32(k.vi))<<32 | uint64(uint32(k.mat))
		h = (h ^ h>>29 ^ uint64(uint32(k.nx))<<32 ^ uint64(uint32(k.ny))) * 0x9e3779b97f4a7c15
		h = (h ^ h>>31 ^ uint64(uint32(k.nz))<<32 ^ uint64(uint32(k.u))) * 0xc2b2ae3d27d4eb4f
		h = (h ^ h>>30 ^ uint64(uint32(k.v)) ^ uint64(^k.color)<<32) * 0x165667b19e3779f9
		return (h ^ h>>32) & uint64(len(slots)-1)
	}

	type matBucket struct {
		name      string
		id        int32
		positions []math3d.Vec3
		normals   []math3d.Vec3
		uvs       []math3d.Vec2
		hasUV     bool
		colors    []math3d.Vec4
		coloured  bool
		indices   []uint32
		faces     []uint32
	}
	var buckets []*matBucket
	byMat := make(map[string]*matBucket)
	var last *matBucket
	cutTris := 0

	var one [1][3]int
	for fi, f := range m.Faces {
		matName := f.Material
		if matName == "" {
			matName = cadcompile.DefaultMaterialName
		}
		if last == nil || last.name != matName {
			last = byMat[matName]
		}
		b := last
		if b == nil {
			b = &matBucket{name: matName, id: int32(len(buckets))}
			byMat[matName] = b
			buckets = append(buckets, b)
			last = b
		}

		tris := one[:]
		var whole *joinedFace
		if looks.joined != nil {
			whole = looks.joined[fi]
		}
		switch {
		case len(f.Verts) == 3:
			one[0] = [3]int(f.Verts)
		case whole != nil && whole.tris != nil:
			tris = whole.tris
		case looks.origins.polygons:
			tris = splitPolyFace(m, f.Verts)
		default:
			tris = triangulatePolyFace(m, f.Verts)
		}
		if looks.origins.polygons {
			b.faces = append(b.faces, uint32(len(tris)+2))
		}
		isCut := looks.origins.cut(&f)
		if isCut {
			cutTris += len(tris)
		}

		fn := faceUnitNorm[fi]
		from := 0
		if isCut {
			from = 1
		}
		colors := looks.colors[from]
		b.coloured = b.coloured || colors != nil
		for _, t := range tris {
			var triUV [3]math3d.Vec2
			triHasUV := false

			if isCut && opts.AutoUV {
				// Newly cut / cutter faces receive clean world-scale triplanar UVs.
				for k := range 3 {
					triUV[k] = triplanarUV(m.Verts[t[k]], fn, opts.UVScale)
				}
				triHasUV = true
			} else {
				// The face keeps the texture mapping of the input face it was cut from.
				triHasUV = true
				for k := range 3 {
					origin := f.Origin
					if whole != nil {
						origin = whole.origins[slices.Index(f.Verts, t[k])]
					}
					chart := looks.origins.chart(origin)
					if chart == nil {
						triHasUV = false
						break
					}
					triUV[k] = chart.at(m.Verts[t[k]])
				}
				if !triHasUV && opts.AutoUV {
					for k := range 3 {
						triUV[k] = triplanarUV(m.Verts[t[k]], fn, opts.UVScale)
					}
					triHasUV = true
				}
			}

			if triHasUV && !b.hasUV {
				// Backfill zero UVs for any earlier vertices in this bucket if mixed.
				b.uvs = make([]math3d.Vec2, len(b.positions))
				b.hasUV = true
			}

			for k := range 3 {
				vi := t[k]
				n := cornerNormal[corner+slices.Index(f.Verts, vi)]
				if n.LenSq() == 0 {
					n = fn
				}
				uv := triUV[k]
				color := booleanWhite
				if colors != nil {
					color = colors.at([3]cadcore.Vec3{m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]}, k, fn)
				}
				ck := cornerKey{
					vi:    int32(vi),
					nx:    int32(math.Round(n.X * 1e4)),
					ny:    int32(math.Round(n.Y * 1e4)),
					nz:    int32(math.Round(n.Z * 1e4)),
					mat:   b.id,
					hasUV: b.hasUV,
					color: uint32(scenemesh.PackLinearColor(color)),
				}
				if b.hasUV {
					ck.u = int32(math.Round(float64(uv.X) * 1e4))
					ck.v = int32(math.Round(float64(uv.Y) * 1e4))
				}
				slot := slotOf(&ck)
				at := slots[slot]
				for at != 0 && entries[at-1].key != ck {
					at = entries[at-1].next
				}
				var outIdx uint32
				if at != 0 {
					outIdx = uint32(entries[at-1].out)
				} else {
					outIdx = uint32(len(b.positions))
					entries = append(entries, cornerEntry{key: ck, out: int32(outIdx), next: slots[slot]})
					slots[slot] = int32(len(entries))
					p := m.Verts[vi]
					b.positions = append(b.positions, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
					b.normals = append(b.normals, math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)})
					if b.hasUV {
						b.uvs = append(b.uvs, uv)
					}
					b.colors = append(b.colors, color)
				}
				b.indices = append(b.indices, outIdx)
			}
		}
		corner += len(f.Verts)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode(name)
	_ = root.AddChild(node)

	defaultMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1.0},
		Roughness: 0.5,
	}

	d := &scenemodel.Drawable{
		Node:   node,
		Object: name,
		Parts:  make([]scenemodel.Part, 0, len(buckets)),
	}
	matNamesMap := make(map[uint32]string, len(buckets))
	matNamesList := make([]string, 0, len(buckets))
	totalVerts := 0
	totalTris := 0

	for _, b := range buckets {
		if len(b.indices) == 0 {
			continue
		}
		rm := render3d.Mesh{
			Positions: b.positions,
			Normals:   b.normals,
			Indices:   b.indices,
		}
		if b.hasUV {
			rm.UVs = b.uvs
		}
		var colors []math3d.Vec4
		if b.coloured {
			rm.LinearColors, colors = b.colors, b.colors
		}
		if slices.ContainsFunc(b.faces, func(n uint32) bool { return n > 3 }) {
			rm.Faces = b.faces
		}
		if opts.RecalcNormals && len(rm.UVs) == len(rm.Positions) {
			if err := authorcore.GenerateGLTFAwareTangents(&rm); err != nil {
				return nil, nil, 0, 0, 0, fmt.Errorf("boolean: generate tangents for material %q: %w", b.name, err)
			}
		}
		mat, ok := matTable[b.name]
		if !ok {
			mat = defaultMat
		}
		mat.Name = b.name
		matID := uint32(len(d.Parts) + 1)
		d.Parts = append(d.Parts, scenemodel.Part{
			Mesh:         rm,
			VertexColors: colors,
			MeshID:       matID,
			Material:     mat,
			MaterialID:   matID,
		})
		matNamesMap[matID] = b.name
		matNamesList = append(matNamesList, b.name)
		totalVerts += len(rm.Positions)
		totalTris += len(rm.Indices) / 3
	}

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(d.Parts),
		Materials: len(d.Parts),
	}
	outScene := &sceneclothedit1.Scene{
		Path:          name + ".glb",
		Built:         built,
		MaterialNames: matNamesMap,
	}
	return outScene, matNamesList, totalVerts, totalTris, cutTris, nil
}

// triplanarUV projects world-space point p onto the dominant cardinal plane of face normal n
// with uniform world-scale tiling (uvScale UV units per metre), reading unmirrored from outside with V down in the image.
func triplanarUV(p, n cadcore.Vec3, uvScale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n.X), math.Abs(n.Y), math.Abs(n.Z)
	var u, v float64
	switch {
	case ax >= ay && ax >= az:
		if n.X >= 0 {
			u, v = -p.Z, -p.Y
		} else {
			u, v = p.Z, -p.Y
		}
	case ay >= ax && ay >= az:
		if n.Y >= 0 {
			u, v = p.X, p.Z
		} else {
			u, v = p.X, -p.Z
		}
	default:
		if n.Z >= 0 {
			u, v = p.X, -p.Y
		} else {
			u, v = -p.X, -p.Y
		}
	}
	return math3d.Vec2{X: float32(u * uvScale), Y: float32(v * uvScale)}
}

func polyFaceNormalArea(m *cadcore.PolyMesh, verts []int) cadcore.Vec3 {
	n := len(verts)
	if n < 3 {
		return cadcore.Vec3{}
	}
	if n == 3 {
		p0, p1, p2 := m.Verts[verts[0]], m.Verts[verts[1]], m.Verts[verts[2]]
		return p1.Sub(p0).Cross(p2.Sub(p0))
	}
	var nx, ny, nz float64
	for i := range n {
		c := m.Verts[verts[i]]
		nxp := m.Verts[verts[(i+1)%n]]
		nx += (c.Y - nxp.Y) * (c.Z + nxp.Z)
		ny += (c.Z - nxp.Z) * (c.X + nxp.X)
		nz += (c.X - nxp.X) * (c.Y + nxp.Y)
	}
	return cadcore.Vec3{X: nx, Y: ny, Z: nz}
}

func triangulatePolyFace(m *cadcore.PolyMesh, verts []int) [][3]int {
	n := len(verts)
	if n < 3 {
		return nil
	}
	if n == 3 {
		return [][3]int{{verts[0], verts[1], verts[2]}}
	}
	if n == 4 {
		p0, p1, p2, p3 := m.Verts[verts[0]], m.Verts[verts[1]], m.Verts[verts[2]], m.Verts[verts[3]]
		fn := polyFaceNormalArea(m, verts)
		nA1 := p1.Sub(p0).Cross(p2.Sub(p0)).Dot(fn)
		nA2 := p2.Sub(p0).Cross(p3.Sub(p0)).Dot(fn)
		if nA1 >= 0 && nA2 >= 0 {
			return [][3]int{
				{verts[0], verts[1], verts[2]},
				{verts[0], verts[2], verts[3]},
			}
		}
		return [][3]int{
			{verts[0], verts[1], verts[3]},
			{verts[1], verts[2], verts[3]},
		}
	}

	// Project polygon onto best 2D plane perpendicular to face normal and ear-clip.
	fn := polyFaceNormalArea(m, verts)
	ax, ay, az := math.Abs(fn.X), math.Abs(fn.Y), math.Abs(fn.Z)
	pts2 := make([]cadcore.Vec2, n)
	for i, vi := range verts {
		p := m.Verts[vi]
		switch {
		case ax >= ay && ax >= az:
			if fn.X >= 0 {
				pts2[i] = cadcore.Vec2{X: p.Y, Y: p.Z}
			} else {
				pts2[i] = cadcore.Vec2{X: p.Z, Y: p.Y}
			}
		case ay >= ax && ay >= az:
			if fn.Y >= 0 {
				pts2[i] = cadcore.Vec2{X: p.Z, Y: p.X}
			} else {
				pts2[i] = cadcore.Vec2{X: p.X, Y: p.Z}
			}
		default:
			if fn.Z >= 0 {
				pts2[i] = cadcore.Vec2{X: p.X, Y: p.Y}
			} else {
				pts2[i] = cadcore.Vec2{X: p.Y, Y: p.X}
			}
		}
	}
	localTris := earClip2DBoolean(pts2)
	if len(localTris) == 0 {
		out := make([][3]int, 0, n-2)
		for i := 1; i+1 < n; i++ {
			out = append(out, [3]int{verts[0], verts[i], verts[i+1]})
		}
		return out
	}
	out := make([][3]int, len(localTris))
	for i, t := range localTris {
		out[i] = [3]int{verts[t[0]], verts[t[1]], verts[t[2]]}
	}
	return out
}

func earClip2DBoolean(pts []cadcore.Vec2) [][3]int {
	n := len(pts)
	if n < 3 {
		return nil
	}
	if n == 3 {
		return [][3]int{{0, 1, 2}}
	}
	idx := make([]int, n)
	for i := range n {
		idx[i] = i
	}
	var area float64
	for i := range n {
		a, b := pts[i], pts[(i+1)%n]
		area += a.X*b.Y - b.X*a.Y
	}
	reversed := false
	if area < 0 {
		slices.Reverse(idx)
		reversed = true
	}

	pointInTri := func(p, a, b, c cadcore.Vec2) bool {
		const eps = 1e-12
		c1 := b.Sub(a).Cross(p.Sub(a))
		c2 := c.Sub(b).Cross(p.Sub(b))
		c3 := a.Sub(c).Cross(p.Sub(c))
		return c1 >= -eps && c2 >= -eps && c3 >= -eps
	}

	tris := make([][3]int, 0, n-2)
	for len(idx) > 3 {
		m := len(idx)
		clipped := false
		for i := range m {
			prev := idx[(i+m-1)%m]
			curr := idx[i]
			next := idx[(i+1)%m]
			a, b, c := pts[prev], pts[curr], pts[next]
			if b.Sub(a).Cross(c.Sub(a)) <= 1e-12 {
				continue
			}
			inside := false
			for j := range m {
				v := idx[j]
				if v == prev || v == curr || v == next {
					continue
				}
				pv := pts[v]
				if pv.Sub(a).LenSq() < 1e-20 || pv.Sub(b).LenSq() < 1e-20 || pv.Sub(c).LenSq() < 1e-20 {
					continue
				}
				if pointInTri(pv, a, b, c) {
					inside = true
					break
				}
			}
			if !inside {
				if reversed {
					tris = append(tris, [3]int{prev, next, curr})
				} else {
					tris = append(tris, [3]int{prev, curr, next})
				}
				idx = slices.Delete(idx, i, i+1)
				clipped = true
				break
			}
		}
		if !clipped {
			bestI := -1
			bestCross := -math.Inf(1)
			for i := range m {
				prev := idx[(i+m-1)%m]
				curr := idx[i]
				next := idx[(i+1)%m]
				cr := pts[curr].Sub(pts[prev]).Cross(pts[next].Sub(pts[prev]))
				if cr > bestCross {
					bestCross = cr
					bestI = i
				}
			}
			if bestI < 0 {
				break
			}
			prev := idx[(bestI+m-1)%m]
			curr := idx[bestI]
			next := idx[(bestI+1)%m]
			if reversed {
				tris = append(tris, [3]int{prev, next, curr})
			} else {
				tris = append(tris, [3]int{prev, curr, next})
			}
			idx = slices.Delete(idx, bestI, bestI+1)
		}
	}
	if len(idx) == 3 {
		if reversed {
			tris = append(tris, [3]int{idx[0], idx[2], idx[1]})
		} else {
			tris = append(tris, [3]int{idx[0], idx[1], idx[2]})
		}
	}
	return tris
}
