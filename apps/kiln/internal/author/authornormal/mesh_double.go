package authornormal

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	mdblModeGeometry = "geometry"
	mdblEps          = 1e-12
)

// MeshDoubleOptions configures DoubleSidedMeshBuilt and DoubleSidedMeshGLB.
type MeshDoubleOptions struct {
	// Mode is how single-sided surfaces are made double-sided: "geometry", the default and the only one, duplicates triangles with reversed winding and negated normals.
	Mode string
	// Offset separates back-face vertices along -normal in metres (default 0, must be >= 0)
	// in "geometry" mode to prevent Z-fighting and shadow-map self-acne.
	Offset float64
	// FlipBackU mirrors back-face UV0 U coordinates (u' = 1 - u) in "geometry" mode
	// so decals, text, and logos on flags or banners read cleanly from both sides.
	FlipBackU bool
	// Match is an optional case-insensitive substring filter on material names.
	// Empty matches all submeshes/materials.
	Match string
}

// DefaultMeshDoubleOptions returns the default options for DoubleSidedMeshBuilt and DoubleSidedMeshGLB.
func DefaultMeshDoubleOptions() MeshDoubleOptions {
	return MeshDoubleOptions{
		Mode:      mdblModeGeometry,
		Offset:    0,
		FlipBackU: false,
		Match:     "",
	}
}

// MeshDoubleReport summarizes a DoubleSidedMeshBuilt or DoubleSidedMeshGLB run.
type MeshDoubleReport struct {
	// Warnings name the clips that lost their shape keys.
	Warnings          []diag.Diagnostic `json:"-" yaml:"-" xml:"-"`
	Input             string            `json:"input,omitempty"`
	Output            string            `json:"output,omitempty"`
	Mode              string            `json:"mode"`
	InputVertices     int               `json:"inputVertices"`
	OutputVertices    int               `json:"outputVertices"`
	InputTriangles    int               `json:"inputTriangles"`
	OutputTriangles   int               `json:"outputTriangles"`
	ModifiedSubmeshes int               `json:"modifiedSubmeshes"`
	Offset            float64           `json:"offset"`
	FlipBackU         bool              `json:"flipBackU"`
}

func mdblNormalizeOptions(o *MeshDoubleOptions) error {
	mode := strings.ToLower(strings.TrimSpace(o.Mode))
	if mode == "" {
		mode = mdblModeGeometry
	}
	switch mode {
	case mdblModeGeometry:
		o.Mode = mode
	default:
		return fmt.Errorf("meshdouble: unknown mode %q (want %q)", o.Mode, mdblModeGeometry)
	}
	if !mdblIsFiniteFloat(o.Offset) || o.Offset < 0 {
		return fmt.Errorf("meshdouble: offset must be finite and >= 0, got %v", o.Offset)
	}
	o.Offset = mdblCleanZero64(o.Offset)
	o.Match = strings.TrimSpace(o.Match)
	return nil
}

// DoubleSidedMeshBuilt converts single-sided drawable parts in b in place into
// double-sided assets by duplicating their faces as back faces.
func DoubleSidedMeshBuilt(b *scenemodel.Built, opts MeshDoubleOptions) (MeshDoubleReport, error) {
	if b == nil {
		return MeshDoubleReport{}, errors.New("meshdouble: nil built scene")
	}
	if err := mdblNormalizeOptions(&opts); err != nil {
		return MeshDoubleReport{}, err
	}
	hydrateBuiltMaterialNames(b)

	rep := MeshDoubleReport{
		Mode:      opts.Mode,
		Offset:    opts.Offset,
		FlipBackU: opts.FlipBackU,
	}

	ident := math3d.Mat4Identity()

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mdblNodeVisible(d.Node) {
			continue
		}

		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		invM3 := math3d.Mat3Identity()
		normalM3 := math3d.Mat3Identity()
		if !isIdent {
			m3 := wm.Mat3()
			if inv, ok := m3.Inverse(); ok {
				invM3 = inv
				normalM3 = inv.Transpose()
			} else {
				normalM3 = m3
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			inVerts := len(p.Mesh.Positions)
			inTris := len(mdblExtractTriangles(&p.Mesh))
			rep.InputVertices += inVerts
			rep.InputTriangles += inTris

			if !mdblMatchesMaterial(p.Material.Name, opts.Match) {
				rep.OutputVertices += inVerts
				rep.OutputTriangles += inTris
				continue
			}

			switch opts.Mode {
			case mdblModeGeometry:
				outVerts, outTris, modified := mdblDuplicateGeometryInPlace(&p.Mesh, &p.VertexColors, p.Skin, invM3, normalM3, isIdent, opts)
				p.Material.DoubleSided = false
				if modified {
					rep.ModifiedSubmeshes++
					for li := range p.LODs {
						lod := &p.LODs[li]
						if len(lod.Mesh.Positions) == 0 {
							continue
						}
						mdblDuplicateGeometryInPlace(&lod.Mesh, nil, lod.Skin, invM3, normalM3, isIdent, opts)
					}
				}
				rep.OutputVertices += outVerts
				rep.OutputTriangles += outTris
			}
		}
	}

	return rep, nil
}

// DoubleSidedMeshGLB loads inPath, converts matched single-sided meshes to
// double-sided assets according to opts, and writes the resulting GLB atomically
// to outPath.
func DoubleSidedMeshGLB(inPath, outPath string, opts MeshDoubleOptions) (MeshDoubleReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshDoubleReport{}, errors.New("meshdouble: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshDoubleReport{}, errors.New("meshdouble: output path is required")
	}
	if err := mdblNormalizeOptions(&opts); err != nil {
		return MeshDoubleReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshDoubleReport{}, fmt.Errorf("meshdouble: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshDoubleReport{}, fmt.Errorf("meshdouble: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshDoubleReport{}, fmt.Errorf("meshdouble: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshDoubleReport{}, fmt.Errorf("meshdouble: load %s: %s", inPath, d.Message)
			}
		}
		return MeshDoubleReport{}, fmt.Errorf("meshdouble: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := DoubleSidedMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshDoubleReport{}, err
	}

	rep.Warnings = scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "meshdouble")
	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshDoubleReport{}, fmt.Errorf("meshdouble: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshDoubleReport{}, fmt.Errorf("meshdouble: mkdir: %w", err)
	}
	if err := mdblWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshDoubleReport{}, fmt.Errorf("meshdouble: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mdblDuplicateGeometryInPlace(
	m *render3d.Mesh,
	partVColors *[]math3d.Vec4,
	skin *scenemodel.PartSkin,
	invM3, normalM3 math3d.Mat3,
	isIdent bool,
	opts MeshDoubleOptions,
) (outVerts, outTris int, modified bool) {
	origN := len(m.Positions)
	tris := mdblExtractTriangles(m)
	if origN == 0 || len(tris) == 0 {
		return origN, len(tris), false
	}

	frontNormals := mdblResolveVertexNormals(m, tris)
	totalVerts := origN * 2

	outPos := make([]math3d.Vec3, totalVerts)
	outNorm := make([]math3d.Vec3, totalVerts)

	for i := 0; i < origN; i++ {
		p := m.Positions[i]
		n := frontNormals[i]
		outPos[i] = p
		outNorm[i] = n

		backPos := p
		if opts.Offset > 0 {
			if isIdent {
				off := float32(opts.Offset)
				backPos = math3d.Vec3{
					X: mdblCleanZero32(p.X - n.X*off),
					Y: mdblCleanZero32(p.Y - n.Y*off),
					Z: mdblCleanZero32(p.Z - n.Z*off),
				}
			} else {
				wn := normalM3.MulVec3(n)
				if wnUnit, ok := mdblNormalizeVec3(wn); ok {
					wDelta := math3d.Vec3{
						X: float32(-float64(wnUnit.X) * opts.Offset),
						Y: float32(-float64(wnUnit.Y) * opts.Offset),
						Z: float32(-float64(wnUnit.Z) * opts.Offset),
					}
					lDelta := invM3.MulVec3(wDelta)
					backPos = math3d.Vec3{
						X: mdblCleanZero32(p.X + lDelta.X),
						Y: mdblCleanZero32(p.Y + lDelta.Y),
						Z: mdblCleanZero32(p.Z + lDelta.Z),
					}
				}
			}
		}
		outPos[origN+i] = backPos
		outNorm[origN+i] = mdblNegVec3(n)
	}

	hasUVs := len(m.UVs) == origN
	hasUV2s := len(m.UV2s) == origN
	hasTangents := len(m.Tangents) == origN
	hasColors := len(m.Colors) == origN
	hasLinearColors := len(m.LinearColors) == origN
	hasPartVColors := partVColors != nil && len(*partVColors) == origN
	hasSkin := skin != nil && len(skin.Joints) == origN && len(skin.Weights) == origN

	if hasUVs {
		outUVs := make([]math3d.Vec2, totalVerts)
		copy(outUVs[:origN], m.UVs)
		for i := 0; i < origN; i++ {
			uv := m.UVs[i]
			if opts.FlipBackU {
				uv.X = mdblCleanZero32(1 - uv.X)
			}
			outUVs[origN+i] = uv
		}
		m.UVs = outUVs
	}

	if hasUV2s {
		outUV2s := make([]math3d.Vec2, totalVerts)
		copy(outUV2s[:origN], m.UV2s)
		copy(outUV2s[origN:], m.UV2s)
		m.UV2s = outUV2s
	}

	if hasTangents {
		outTangents := make([]math3d.Vec4, totalVerts)
		copy(outTangents[:origN], m.Tangents)
		for i := 0; i < origN; i++ {
			t := m.Tangents[i]
			t.W = mdblCleanZero32(-t.W)
			outTangents[origN+i] = t
		}
		m.Tangents = outTangents
	}

	if hasColors {
		outColors := make([]core.Color, totalVerts)
		copy(outColors[:origN], m.Colors)
		copy(outColors[origN:], m.Colors)
		m.Colors = outColors
	}

	if hasLinearColors {
		outLinear := make([]math3d.Vec4, totalVerts)
		copy(outLinear[:origN], m.LinearColors)
		copy(outLinear[origN:], m.LinearColors)
		m.LinearColors = outLinear
	}

	if hasPartVColors {
		outPVC := make([]math3d.Vec4, totalVerts)
		copy(outPVC[:origN], *partVColors)
		copy(outPVC[origN:], *partVColors)
		*partVColors = outPVC
	}

	if hasSkin {
		outJoints := make([][4]uint16, totalVerts)
		outWeights := make([]math3d.Vec4, totalVerts)
		copy(outJoints[:origN], skin.Joints)
		copy(outJoints[origN:], skin.Joints)
		copy(outWeights[:origN], skin.Weights)
		copy(outWeights[origN:], skin.Weights)
		skin.Joints = outJoints
		skin.Weights = outWeights
	}

	outIndices := make([]uint32, 0, len(tris)*6)
	for _, tri := range tris {
		outIndices = append(outIndices, uint32(tri[0]), uint32(tri[1]), uint32(tri[2]))
	}
	base := uint32(origN)
	for _, tri := range tris {
		outIndices = append(outIndices, base+uint32(tri[0]), base+uint32(tri[2]), base+uint32(tri[1]))
	}

	m.Positions = outPos
	m.Normals = outNorm
	m.Indices = outIndices
	m.Faces = meshfaces.Repeat(m.Faces, 2)
	return len(outPos), len(outIndices) / 3, true
}

func mdblResolveVertexNormals(m *render3d.Mesh, tris [][3]int) []math3d.Vec3 {
	n := len(m.Positions)
	out := make([]math3d.Vec3, n)
	hasExisting := len(m.Normals) == n

	var fallback []math3d.Vec3
	ensureFallback := func() {
		if fallback != nil {
			return
		}
		acc := make([][3]float64, n)
		for _, tri := range tris {
			p0, p1, p2 := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
			e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
			e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
			cx := e1y*e2z - e1z*e2y
			cy := e1z*e2x - e1x*e2z
			cz := e1x*e2y - e1y*e2x
			for _, idx := range tri {
				acc[idx][0] += cx
				acc[idx][1] += cy
				acc[idx][2] += cz
			}
		}
		fallback = make([]math3d.Vec3, n)
		for i := 0; i < n; i++ {
			v := math3d.Vec3{X: float32(acc[i][0]), Y: float32(acc[i][1]), Z: float32(acc[i][2])}
			if unit, ok := mdblNormalizeVec3(v); ok {
				fallback[i] = unit
			} else {
				fallback[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
			}
		}
	}

	for i := 0; i < n; i++ {
		if hasExisting {
			if unit, ok := mdblNormalizeVec3(m.Normals[i]); ok {
				out[i] = unit
				continue
			}
		}
		ensureFallback()
		out[i] = fallback[i]
	}
	return out
}

func mdblExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	if len(m.Indices) >= 3 {
		tris := make([][3]int, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if i0 >= 0 && i0 < n && i1 >= 0 && i1 < n && i2 >= 0 && i2 < n {
				tris = append(tris, [3]int{i0, i1, i2})
			}
		}
		return tris
	}
	tris := make([][3]int, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		tris = append(tris, [3]int{i, i + 1, i + 2})
	}
	return tris
}

func mdblMatchesMaterial(name, match string) bool {
	if match == "" {
		return true
	}
	return strings.Contains(strings.ToLower(name), strings.ToLower(match))
}

func mdblNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mdblNormalizeVec3(v math3d.Vec3) (math3d.Vec3, bool) {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	if !mdblIsFiniteFloat(x) || !mdblIsFiniteFloat(y) || !mdblIsFiniteFloat(z) {
		return math3d.Vec3{}, false
	}
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= mdblEps || !mdblIsFiniteFloat(l) {
		return math3d.Vec3{}, false
	}
	return math3d.Vec3{
		X: mdblCleanZero32(float32(x / l)),
		Y: mdblCleanZero32(float32(y / l)),
		Z: mdblCleanZero32(float32(z / l)),
	}, true
}

func mdblNegVec3(v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: mdblCleanZero32(-v.X),
		Y: mdblCleanZero32(-v.Y),
		Z: mdblCleanZero32(-v.Z),
	}
}

func mdblIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mdblCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mdblCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mdblWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdouble-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
