package authormorph

import (
	"errors"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultInsetThickness is the default centroid inset factor in [0.02, 0.95].
	DefaultInsetThickness = 0.2
	// MinInsetThickness is the minimum allowed centroid inset factor.
	MinInsetThickness = 0.02
	// MaxInsetThickness is the maximum allowed centroid inset factor.
	MaxInsetThickness = 0.95
	// DefaultInsetDepth is the default normal offset of the inner face in metres.
	DefaultInsetDepth = 0.0
	// DefaultInsetMaterialIndex selects all primitives when negative.
	DefaultInsetMaterialIndex = -1
)

// InsetOptions configures InsetMesh, InsetBuilt, and InsetGLB.
type InsetOptions struct {
	// Thickness interpolates each triangle vertex toward its centroid: v_in = lerp(v, centroid, Thickness).
	// Valid range is [0.02, 0.95]; defaults to 0.2 when ThicknessSet is false and Thickness is 0.
	Thickness    float64
	ThicknessSet bool
	// Depth offsets the inner triangle along its geometric face normal in metres
	// (positive = raised panel, negative = recessed cavity, default 0).
	Depth float64
	// OpenInner omits the inner triangle, leaving a hollow 6-triangle rim frame per input triangle.
	OpenInner bool
	// MaterialIndex restricts inset to parts with this material index when >= 0; -1 insets all parts.
	MaterialIndex    int
	MaterialIndexSet bool
	// RecalcTangents recomputes glTF tangents after inset (defaults to true).
	RecalcTangents    bool
	RecalcTangentsSet bool
}

// DefaultInsetOptions returns the default face inset settings.
func DefaultInsetOptions() InsetOptions {
	return InsetOptions{
		Thickness:         DefaultInsetThickness,
		ThicknessSet:      true,
		Depth:             DefaultInsetDepth,
		OpenInner:         false,
		MaterialIndex:     DefaultInsetMaterialIndex,
		MaterialIndexSet:  true,
		RecalcTangents:    true,
		RecalcTangentsSet: true,
	}
}

func (o *InsetOptions) minsNormalize() error {
	if !o.ThicknessSet && o.Thickness == 0 {
		o.Thickness = DefaultInsetThickness
	}
	if math.IsNaN(o.Thickness) || math.IsInf(o.Thickness, 0) ||
		o.Thickness < MinInsetThickness || o.Thickness > MaxInsetThickness {
		return fmt.Errorf("inset: thickness must be in [%.2f, %.2f], got %v", MinInsetThickness, MaxInsetThickness, o.Thickness)
	}
	if math.IsNaN(o.Depth) || math.IsInf(o.Depth, 0) {
		return fmt.Errorf("inset: depth must be finite, got %v", o.Depth)
	}
	if !o.MaterialIndexSet && o.MaterialIndex == 0 {
		o.MaterialIndex = DefaultInsetMaterialIndex
	}
	if o.MaterialIndex < -1 {
		return fmt.Errorf("inset: material index must be >= -1, got %d", o.MaterialIndex)
	}
	if !o.RecalcTangentsSet {
		o.RecalcTangents = true
	}
	return nil
}

// InsetReport summarizes the geometry produced by InsetMesh, InsetBuilt, or InsetGLB.
type InsetReport struct {
	// Warnings name the clips that lost their shape keys.
	Warnings        []diag.Diagnostic `json:"-" yaml:"-" xml:"-"`
	Input           string            `json:"input,omitempty"`
	Output          string            `json:"output,omitempty"`
	Thickness       float64           `json:"thickness"`
	Depth           float64           `json:"depth"`
	OpenInner       bool              `json:"openInner"`
	VerticesBefore  int               `json:"verticesBefore"`
	VerticesAfter   int               `json:"verticesAfter"`
	TrianglesBefore int               `json:"trianglesBefore"`
	TrianglesAfter  int               `json:"trianglesAfter"`
	BoundsMin       [3]float64        `json:"boundsMin"`
	BoundsMax       [3]float64        `json:"boundsMax"`
}

type minsPartStats struct {
	verticesBefore  int
	verticesAfter   int
	trianglesBefore int
	trianglesAfter  int
}

type minsAttrFlags struct {
	hasNorm   bool
	hasUV     bool
	hasUV2    bool
	hasCol    bool
	hasLinCol bool
	hasTan    bool
	hasVCol   bool
	hasSkin   bool
}

type minsVertexData struct {
	pos    math3d.Vec3
	norm   math3d.Vec3
	uv     math3d.Vec2
	uv2    math3d.Vec2
	col    core.Color
	linCol math3d.Vec4
	tan    math3d.Vec4
	vcol   math3d.Vec4
	joints [4]uint16
	weight math3d.Vec4
}

// InsetGLB loads a .glb file, insets its faces according to opts, and writes the resulting .glb atomically to outPath.
func InsetGLB(inPath, outPath string, opts InsetOptions) (InsetReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return InsetReport{}, errors.New("inset: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return InsetReport{}, errors.New("inset: output path is required")
	}
	if err := opts.minsNormalize(); err != nil {
		return InsetReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return InsetReport{}, fmt.Errorf("inset: %w", err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return InsetReport{}, fmt.Errorf("inset: %w", err)
	}

	mDir := filepath.Dir(absIn)
	mStem := minsSanitizeStem(strings.TrimSuffix(filepath.Base(absIn), filepath.Ext(absIn)))
	wrapper := filepath.Join(mDir, "_kiln_inset_wrapper.scene.yaml")
	sc, _, err := sceneclothedit1.LoadWrappedModel(wrapper, inPath, scenecore8.WrapModelYAML(mStem, mStem, filepath.Base(absIn)), scenecore2.LoadOptions{
		FS:                os.DirFS(mDir),
		SkipAutoLightmaps: true,
	})
	if err != nil {
		return InsetReport{}, fmt.Errorf("inset: load %s: %w", inPath, err)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := InsetBuilt(sc.Built, opts)
	if err != nil {
		return InsetReport{}, err
	}

	rep.Warnings = scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "inset")
	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return InsetReport{}, fmt.Errorf("inset: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return InsetReport{}, fmt.Errorf("inset: mkdir: %w", err)
	}
	if err := minsWriteFileAtomic(outPath, glbBytes); err != nil {
		return InsetReport{}, fmt.Errorf("inset: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// InsetMesh applies individual-face inset and optional depth extrusion to a single render3d.Mesh.
func InsetMesh(m render3d.Mesh, opts InsetOptions) (render3d.Mesh, InsetReport, error) {
	if err := opts.minsNormalize(); err != nil {
		return render3d.Mesh{}, InsetReport{}, err
	}
	out := minsCloneMesh(m)
	var vc []math3d.Vec4
	var skin *scenemodel.PartSkin
	stats := minsInsetPart(&out, &vc, &skin, opts)

	var bMin, bMax [3]float64
	hasBounds := false
	minsAccumulateBounds(out.Positions, nil, &bMin, &bMax, &hasBounds)

	return out, InsetReport{
		Thickness:       opts.Thickness,
		Depth:           opts.Depth,
		OpenInner:       opts.OpenInner,
		VerticesBefore:  stats.verticesBefore,
		VerticesAfter:   stats.verticesAfter,
		TrianglesBefore: stats.trianglesBefore,
		TrianglesAfter:  stats.trianglesAfter,
		BoundsMin:       bMin,
		BoundsMax:       bMax,
	}, nil
}

// InsetBuilt applies individual-face inset and optional depth extrusion across matching drawable parts of b in place.
func InsetBuilt(b *scenemodel.Built, opts InsetOptions) (InsetReport, error) {
	if b == nil {
		return InsetReport{}, errors.New("inset: nil built scene")
	}
	if err := opts.minsNormalize(); err != nil {
		return InsetReport{}, err
	}

	rep := InsetReport{
		Thickness: opts.Thickness,
		Depth:     opts.Depth,
		OpenInner: opts.OpenInner,
	}

	var bMin, bMax [3]float64
	hasBounds := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm *math3d.Mat4
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			wm = &m
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			origN := len(p.Mesh.Positions)
			if origN == 0 {
				continue
			}

			if opts.MaterialIndex >= 0 && int(p.MaterialID) != opts.MaterialIndex {
				tris := minsExtractTriangles(&p.Mesh)
				rep.VerticesBefore += origN
				rep.VerticesAfter += origN
				rep.TrianglesBefore += len(tris)
				rep.TrianglesAfter += len(tris)
				minsAccumulateBounds(p.Mesh.Positions, wm, &bMin, &bMax, &hasBounds)
				continue
			}

			stats := minsInsetPart(&p.Mesh, &p.VertexColors, &p.Skin, opts)
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
				p.Mesh.LinearColors = p.VertexColors
			}
			if targets := d.MorphTargets(pi); len(targets) > 0 && len(p.Mesh.Positions) != origN {
				_ = d.SetMorphTargets(pi, nil)
			}

			rep.VerticesBefore += stats.verticesBefore
			rep.VerticesAfter += stats.verticesAfter
			rep.TrianglesBefore += stats.trianglesBefore
			rep.TrianglesAfter += stats.trianglesAfter

			minsAccumulateBounds(p.Mesh.Positions, wm, &bMin, &bMax, &hasBounds)

			for li := range p.LODs {
				lod := &p.LODs[li]
				lodN := len(lod.Mesh.Positions)
				if lodN == 0 {
					continue
				}
				minsInsetPart(&lod.Mesh, &lod.VertexColors, &lod.Skin, opts)
				// A coarser level's own targets no longer fit its mesh once the inset adds vertices, so they are dropped as the part's are.
				if li > 0 && len(lod.Mesh.Positions) != lodN && len(d.LODMorphTargets(pi, li)) > 0 {
					if err := d.SetLODMorphTargets(pi, li, nil); err != nil {
						return rep, err
					}
				}
				if len(lod.VertexColors) == len(lod.Mesh.Positions) && len(lod.Mesh.LinearColors) == len(lod.Mesh.Positions) {
					lod.Mesh.LinearColors = lod.VertexColors
				}
				lod.Vertices = uint32(len(lod.Mesh.Positions))
				lod.Triangles = uint32(len(lod.Mesh.Indices) / 3)
			}
		}
	}

	if hasBounds {
		rep.BoundsMin = bMin
		rep.BoundsMax = bMax
	}
	return rep, nil
}

func minsInsetPart(m *render3d.Mesh, vertexColors *[]math3d.Vec4, skin **scenemodel.PartSkin, opts InsetOptions) minsPartStats {
	origN := len(m.Positions)
	if origN == 0 {
		return minsPartStats{}
	}
	tris := minsExtractTriangles(m)
	stats := minsPartStats{
		verticesBefore:  origN,
		trianglesBefore: len(tris),
	}
	if len(tris) == 0 {
		stats.verticesAfter = origN
		return stats
	}

	flags := minsAttrFlags{
		hasNorm:   len(m.Normals) == origN,
		hasUV:     len(m.UVs) == origN,
		hasUV2:    len(m.UV2s) == origN,
		hasCol:    len(m.Colors) == origN,
		hasLinCol: len(m.LinearColors) == origN,
		hasTan:    len(m.Tangents) == origN,
		hasVCol:   vertexColors != nil && len(*vertexColors) == origN,
		hasSkin:   skin != nil && *skin != nil && len((*skin).Joints) == origN && len((*skin).Weights) == origN,
	}

	vertsPerTri := 15
	if opts.OpenInner {
		vertsPerTri = 12
	}
	outVertCap := len(tris) * vertsPerTri

	outPos := make([]math3d.Vec3, 0, outVertCap)
	outNorm := make([]math3d.Vec3, 0, outVertCap)
	var outUVs, outUV2s []math3d.Vec2
	if flags.hasUV {
		outUVs = make([]math3d.Vec2, 0, outVertCap)
	}
	if flags.hasUV2 {
		outUV2s = make([]math3d.Vec2, 0, outVertCap)
	}
	var outCols []core.Color
	if flags.hasCol {
		outCols = make([]core.Color, 0, outVertCap)
	}
	var outLinCols, outTans, outVCols []math3d.Vec4
	if flags.hasLinCol {
		outLinCols = make([]math3d.Vec4, 0, outVertCap)
	}
	if flags.hasTan && !opts.RecalcTangents {
		outTans = make([]math3d.Vec4, 0, outVertCap)
	}
	if flags.hasVCol {
		outVCols = make([]math3d.Vec4, 0, outVertCap)
	}
	var outJoints [][4]uint16
	var outWeights []math3d.Vec4
	if flags.hasSkin {
		outJoints = make([][4]uint16, 0, outVertCap)
		outWeights = make([]math3d.Vec4, 0, outVertCap)
	}

	appendVert := func(v minsVertexData, n math3d.Vec3) uint32 {
		idx := uint32(len(outPos))
		outPos = append(outPos, v.pos)
		outNorm = append(outNorm, n)
		if flags.hasUV {
			outUVs = append(outUVs, v.uv)
		}
		if flags.hasUV2 {
			outUV2s = append(outUV2s, v.uv2)
		}
		if flags.hasCol {
			outCols = append(outCols, v.col)
		}
		if flags.hasLinCol {
			outLinCols = append(outLinCols, v.linCol)
		}
		if flags.hasTan && !opts.RecalcTangents {
			outTans = append(outTans, v.tan)
		}
		if flags.hasVCol {
			outVCols = append(outVCols, v.vcol)
		}
		if flags.hasSkin {
			outJoints = append(outJoints, v.joints)
			outWeights = append(outWeights, v.weight)
		}
		return idx
	}

	t := opts.Thickness
	depth := opts.Depth

	var srcSkin *scenemodel.PartSkin
	if flags.hasSkin {
		srcSkin = *skin
	}
	var srcVCol []math3d.Vec4
	if flags.hasVCol {
		srcVCol = *vertexColors
	}

	var faces meshfaces.Builder
	for _, face := range meshfaces.List(m) {
		n := len(face)
		pts := make([][3]float64, n)
		for k, v := range face {
			pts[k] = minsVec3To64(m.Positions[v])
		}
		fn, area := minsTriangleNormalArea(pts[0], pts[1], pts[2])
		if n > 3 {
			fn = meshfaces.Newell(pts)
			if area = math.Sqrt(fn[0]*fn[0] + fn[1]*fn[1] + fn[2]*fn[2]); area > 0 {
				fn = [3]float64{fn[0] / area, fn[1] / area, fn[2] / area}
			}
		}
		if area <= 0 {
			if flags.hasNorm {
				n0 := minsNormalizeVec3(m.Normals[face[0]])
				fn = [3]float64{float64(n0.X), float64(n0.Y), float64(n0.Z)}
			} else {
				fn = [3]float64{0, 1, 0}
			}
		}
		faceNorm := minsVec64To32(fn)

		var centroid [3]float64
		for i := range 3 {
			for _, q := range pts {
				centroid[i] += q[i]
			}
			centroid[i] /= float64(n)
		}

		outerPos := pts
		outerV := make([]minsVertexData, n)
		innerPos := make([][3]float64, n)
		innerV := make([]minsVertexData, n)
		wSelf := 1.0 - (float64(n-1)/float64(n))*t
		wOther := t / float64(n)

		for k := range n {
			outerV[k] = minsReadVertex(m, srcVCol, srcSkin, face[k], flags)

			// v_in = lerp(v_k, centroid, t) + fn * depth
			ix := outerPos[k][0]*(1.0-t) + centroid[0]*t + fn[0]*depth
			iy := outerPos[k][1]*(1.0-t) + centroid[1]*t + fn[1]*depth
			iz := outerPos[k][2]*(1.0-t) + centroid[2]*t + fn[2]*depth
			innerPos[k] = [3]float64{ix, iy, iz}

			bw := make([]float64, n)
			for j := range n {
				if j == k {
					bw[j] = wSelf
				} else {
					bw[j] = wOther
				}
			}
			innerV[k] = minsBlendVertex(m, srcVCol, srcSkin, face, bw, math3d.Vec3{
				X: minsCleanZero(float32(ix)),
				Y: minsCleanZero(float32(iy)),
				Z: minsCleanZero(float32(iz)),
			}, faceNorm, flags)
		}

		// Emit the connecting rim quads.
		for e := range n {
			a := e
			b := (e + 1) % n

			qn, qArea := minsTriangleNormalArea(outerPos[a], outerPos[b], innerPos[b])
			if qArea <= 0 {
				qn, qArea = minsTriangleNormalArea(outerPos[a], innerPos[b], innerPos[a])
			}
			var rimNorm math3d.Vec3
			if qArea > 0 {
				rimNorm = minsVec64To32(qn)
			} else {
				rimNorm = faceNorm
			}

			vaIdx := appendVert(outerV[a], rimNorm)
			vbIdx := appendVert(outerV[b], rimNorm)
			ubIdx := appendVert(innerV[b], rimNorm)
			uaIdx := appendVert(innerV[a], rimNorm)

			faces.Quad(vaIdx, vbIdx, ubIdx, uaIdx)
		}

		// Emit the inner face unless OpenInner is requested.
		if !opts.OpenInner {
			inner := make([]uint32, n)
			for k := range n {
				inner[k] = appendVert(innerV[k], faceNorm)
			}
			faces.Face(inner, meshfaces.Positions(outPos))
		}
	}

	m.Positions = outPos
	m.Normals = outNorm
	m.UVs = outUVs
	m.UV2s = outUV2s
	m.Colors = outCols
	m.LinearColors = outLinCols
	m.Tangents = outTans
	m.Indices, m.Faces = faces.Indices, faces.KeptIf(m.Faces)
	if flags.hasVCol {
		*vertexColors = outVCols
	}
	if flags.hasSkin {
		cp := **skin
		cp.Joints = outJoints
		cp.Weights = outWeights
		*skin = &cp
	}

	if opts.RecalcTangents {
		minsRefreshTangents(m)
	}

	stats.verticesAfter = len(m.Positions)
	stats.trianglesAfter = len(m.Indices) / 3
	return stats
}

func minsReadVertex(m *render3d.Mesh, vcols []math3d.Vec4, skin *scenemodel.PartSkin, idx uint32, f minsAttrFlags) minsVertexData {
	v := minsVertexData{pos: m.Positions[idx]}
	if f.hasNorm {
		v.norm = m.Normals[idx]
	}
	if f.hasUV {
		v.uv = m.UVs[idx]
	}
	if f.hasUV2 {
		v.uv2 = m.UV2s[idx]
	}
	if f.hasCol {
		v.col = m.Colors[idx]
	}
	if f.hasLinCol {
		v.linCol = m.LinearColors[idx]
	}
	if f.hasTan {
		v.tan = m.Tangents[idx]
	}
	if f.hasVCol {
		v.vcol = vcols[idx]
	}
	if f.hasSkin {
		v.joints = skin.Joints[idx]
		v.weight = skin.Weights[idx]
	}
	return v
}

func minsBlendVertex(
	m *render3d.Mesh,
	vcols []math3d.Vec4,
	skin *scenemodel.PartSkin,
	face []uint32,
	bw []float64,
	pos math3d.Vec3,
	fallbackNorm math3d.Vec3,
	f minsAttrFlags,
) minsVertexData {
	v := minsVertexData{
		pos:  pos,
		norm: fallbackNorm,
	}

	if f.hasUV {
		var u, vv float64
		for k := range face {
			u += bw[k] * float64(m.UVs[face[k]].X)
			vv += bw[k] * float64(m.UVs[face[k]].Y)
		}
		v.uv = math3d.Vec2{X: float32(u), Y: float32(vv)}
	}
	if f.hasUV2 {
		var u, vv float64
		for k := range face {
			u += bw[k] * float64(m.UV2s[face[k]].X)
			vv += bw[k] * float64(m.UV2s[face[k]].Y)
		}
		v.uv2 = math3d.Vec2{X: float32(u), Y: float32(vv)}
	}
	if f.hasCol {
		var r, g, b, a float64
		for k := range face {
			c := uint32(m.Colors[face[k]])
			r += bw[k] * float64((c>>24)&0xff)
			g += bw[k] * float64((c>>16)&0xff)
			b += bw[k] * float64((c>>8)&0xff)
			a += bw[k] * float64(c&0xff)
		}
		packed := (uint32(math.Round(r)) << 24) |
			(uint32(math.Round(g)) << 16) |
			(uint32(math.Round(b)) << 8) |
			uint32(math.Round(a))
		v.col = core.Color(packed)
	}
	if f.hasLinCol {
		var x, y, z, w float64
		for k := range face {
			c := m.LinearColors[face[k]]
			x += bw[k] * float64(c.X)
			y += bw[k] * float64(c.Y)
			z += bw[k] * float64(c.Z)
			w += bw[k] * float64(c.W)
		}
		v.linCol = math3d.Vec4{X: float32(x), Y: float32(y), Z: float32(z), W: float32(w)}
	}
	if f.hasTan {
		var x, y, z, w float64
		for k := range face {
			t := m.Tangents[face[k]]
			x += bw[k] * float64(t.X)
			y += bw[k] * float64(t.Y)
			z += bw[k] * float64(t.Z)
			w += bw[k] * float64(t.W)
		}
		sign := float32(1)
		if w < 0 {
			sign = -1
		}
		if l := math.Sqrt(x*x + y*y + z*z); l > 1e-12 {
			v.tan = math3d.Vec4{X: float32(x / l), Y: float32(y / l), Z: float32(z / l), W: sign}
		} else {
			v.tan = math3d.Vec4{X: 1, Y: 0, Z: 0, W: sign}
		}
	}
	if f.hasVCol {
		var x, y, z, w float64
		for k := range face {
			c := vcols[face[k]]
			x += bw[k] * float64(c.X)
			y += bw[k] * float64(c.Y)
			z += bw[k] * float64(c.Z)
			w += bw[k] * float64(c.W)
		}
		v.vcol = math3d.Vec4{X: float32(x), Y: float32(y), Z: float32(z), W: float32(w)}
	}
	if f.hasSkin {
		v.joints, v.weight = minsBlendSkinWeights(skin, face, bw)
	}
	return v
}

func minsBlendSkinWeights(skin *scenemodel.PartSkin, face []uint32, bw []float64) ([4]uint16, math3d.Vec4) {
	type minsJW struct {
		joint  uint16
		weight float64
	}
	acc := make(map[uint16]float64, 8)
	for c := range face {
		js := skin.Joints[face[c]]
		ws := skin.Weights[face[c]]
		wv := [4]float64{float64(ws.X), float64(ws.Y), float64(ws.Z), float64(ws.W)}
		for k := range 4 {
			if wv[k] > 0 && bw[c] > 0 {
				acc[js[k]] += bw[c] * wv[k]
			}
		}
	}
	if len(acc) == 0 {
		return skin.Joints[face[0]], skin.Weights[face[0]]
	}

	list := make([]minsJW, 0, len(acc))
	for j, w := range acc {
		list = append(list, minsJW{joint: j, weight: w})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].weight != list[j].weight {
			return list[i].weight > list[j].weight
		}
		return list[i].joint < list[j].joint
	})
	if len(list) > 4 {
		list = list[:4]
	}

	var sum float64
	for _, item := range list {
		sum += item.weight
	}
	if sum <= 1e-12 {
		return [4]uint16{list[0].joint}, math3d.Vec4{X: 1}
	}

	var outJ [4]uint16
	var outW [4]float32
	for i, item := range list {
		outJ[i] = item.joint
		outW[i] = float32(item.weight / sum)
	}
	return outJ, math3d.Vec4{X: outW[0], Y: outW[1], Z: outW[2], W: outW[3]}
}

func minsExtractTriangles(m *render3d.Mesh) [][3]uint32 {
	n := len(m.Positions)
	if n == 0 {
		return nil
	}
	if len(m.Indices) > 0 {
		nt := len(m.Indices) / 3
		tris := make([][3]uint32, 0, nt)
		for i := range nt {
			a, b, c := m.Indices[i*3], m.Indices[i*3+1], m.Indices[i*3+2]
			if int(a) < n && int(b) < n && int(c) < n {
				tris = append(tris, [3]uint32{a, b, c})
			}
		}
		return tris
	}
	nt := n / 3
	tris := make([][3]uint32, nt)
	for i := range nt {
		tris[i] = [3]uint32{uint32(i * 3), uint32(i*3 + 1), uint32(i*3 + 2)}
	}
	return tris
}

func minsVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func minsVec64To32(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{
		X: minsCleanZero(float32(v[0])),
		Y: minsCleanZero(float32(v[1])),
		Z: minsCleanZero(float32(v[2])),
	}
}

func minsTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= 1e-18 {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func minsNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l <= 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{
		X: minsCleanZero(float32(float64(v.X) / l)),
		Y: minsCleanZero(float32(float64(v.Y) / l)),
		Z: minsCleanZero(float32(float64(v.Z) / l)),
	}
}

func minsCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func minsRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
	if len(m.Tangents) > 0 {
		m.Tangents = nil
	}
}

func minsAccumulateBounds(positions []math3d.Vec3, wm *math3d.Mat4, bMin, bMax *[3]float64, hasBounds *bool) {
	for _, pos := range positions {
		p := pos
		if wm != nil {
			p = wm.TransformPoint(pos)
		}
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if !*hasBounds {
			*bMin = [3]float64{x, y, z}
			*bMax = [3]float64{x, y, z}
			*hasBounds = true
		} else {
			bMin[0] = min(bMin[0], x)
			bMin[1] = min(bMin[1], y)
			bMin[2] = min(bMin[2], z)
			bMax[0] = max(bMax[0], x)
			bMax[1] = max(bMax[1], y)
			bMax[2] = max(bMax[2], z)
		}
	}
}

func minsCloneMesh(m render3d.Mesh) render3d.Mesh {
	out := m
	if m.Positions != nil {
		out.Positions = append([]math3d.Vec3(nil), m.Positions...)
	}
	if m.Normals != nil {
		out.Normals = append([]math3d.Vec3(nil), m.Normals...)
	}
	if m.UVs != nil {
		out.UVs = append([]math3d.Vec2(nil), m.UVs...)
	}
	if m.UV2s != nil {
		out.UV2s = append([]math3d.Vec2(nil), m.UV2s...)
	}
	if m.Colors != nil {
		out.Colors = append([]core.Color(nil), m.Colors...)
	}
	if m.LinearColors != nil {
		out.LinearColors = append([]math3d.Vec4(nil), m.LinearColors...)
	}
	if m.Tangents != nil {
		out.Tangents = append([]math3d.Vec4(nil), m.Tangents...)
	}
	if m.Indices != nil {
		out.Indices = append([]uint32(nil), m.Indices...)
	}
	return out
}

func minsSanitizeStem(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "model"
	}
	return b.String()
}

func minsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-inset-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
