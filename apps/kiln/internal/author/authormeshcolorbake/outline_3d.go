package authormeshcolorbake

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultOutline3DThickness is the default outward shell inflation distance in metres.
	DefaultOutline3DThickness = 0.015
	// DefaultOutline3DColor is the default sRGB hex ink colour for inverted-hull outlines.
	DefaultOutline3DColor = "#111114"
	// DefaultOutline3DWeldTol is the default spatial weld tolerance in metres for smooth corner normal averaging.
	DefaultOutline3DWeldTol = 1e-5

	out3MinTriArea   = 1e-12
	out3MinNormLen   = 1e-12
	out3MaterialName = "outline_hull"
)

// Outline3DOptions configures GenerateOutline3DBuilt and GenerateOutline3DGLB.
type Outline3DOptions struct {
	// Thickness is the outward shell inflation distance in metres (> 0, default 0.015).
	Thickness float64
	// Color is the sRGB #RRGGBB outline ink colour (default "#111114").
	Color string
	// ShellOnly outputs only the inverted outline shell when true, or combines original + outline shell when false.
	ShellOnly bool
	// DoubleSided controls double-sided rendering on the outline material (default false for backface-culled inverted hulls).
	DoubleSided bool
	// WeldTol is the spatial weld tolerance in metres for smooth corner normal averaging (> 0, default 1e-5).
	WeldTol float64
}

// DefaultOutline3DOptions returns the default inverted-hull 3D outline settings.
func DefaultOutline3DOptions() Outline3DOptions {
	return Outline3DOptions{
		Thickness:   DefaultOutline3DThickness,
		Color:       DefaultOutline3DColor,
		ShellOnly:   false,
		DoubleSided: false,
		WeldTol:     DefaultOutline3DWeldTol,
	}
}

// Outline3DReport summarizes geometry counts and world-space bounds produced by GenerateOutline3DBuilt or GenerateOutline3DGLB.
type Outline3DReport struct {
	Input             string        `json:"input,omitempty"`
	Output            string        `json:"output,omitempty"`
	Thickness         float64       `json:"thickness"`
	Color             string        `json:"color"`
	ShellOnly         bool          `json:"shellOnly"`
	OriginalTriangles int           `json:"originalTriangles"`
	OutlineTriangles  int           `json:"outlineTriangles"`
	TotalTriangles    int           `json:"totalTriangles"`
	BoundsBefore      [2][3]float64 `json:"boundsBefore"`
	BoundsAfter       [2][3]float64 `json:"boundsAfter"`
}

// ParseOutline3DColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB in [0, 1] and its canonical "#rrggbb" form.
func ParseOutline3DColor(s string) ([3]float32, string, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float32{}, "", fmt.Errorf("outline3d: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, "", fmt.Errorf("outline3d: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	lin := [3]float32{
		float32(out3SRGBToLinear(r)),
		float32(out3SRGBToLinear(g)),
		float32(out3SRGBToLinear(b)),
	}
	return lin, "#" + strings.ToLower(raw), nil
}

func out3SRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func out3NormalizeOptions(o *Outline3DOptions) ([3]float32, error) {
	if math.IsNaN(o.Thickness) || math.IsInf(o.Thickness, 0) || o.Thickness < 0 {
		return [3]float32{}, fmt.Errorf("outline3d: thickness must be > 0, got %v", o.Thickness)
	}
	if o.Thickness == 0 {
		o.Thickness = DefaultOutline3DThickness
	}
	if math.IsNaN(o.WeldTol) || math.IsInf(o.WeldTol, 0) || o.WeldTol < 0 {
		return [3]float32{}, fmt.Errorf("outline3d: weld-tol must be > 0, got %v", o.WeldTol)
	}
	if o.WeldTol == 0 {
		o.WeldTol = DefaultOutline3DWeldTol
	}
	if strings.TrimSpace(o.Color) == "" {
		o.Color = DefaultOutline3DColor
	}
	lin, canonical, err := ParseOutline3DColor(o.Color)
	if err != nil {
		return [3]float32{}, err
	}
	o.Color = canonical
	return lin, nil
}

// GenerateOutline3DGLB loads inPath, builds a watertight inverted-hull outline shell around its meshes,
// and writes the resulting deterministic GLB atomically to outPath.
func GenerateOutline3DGLB(inPath, outPath string, opts Outline3DOptions) (Outline3DReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return Outline3DReport{}, errors.New("outline3d: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return Outline3DReport{}, errors.New("outline3d: output path is required")
	}
	if _, err := out3NormalizeOptions(&opts); err != nil {
		return Outline3DReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return Outline3DReport{}, fmt.Errorf("outline3d: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return Outline3DReport{}, fmt.Errorf("outline3d: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return Outline3DReport{}, fmt.Errorf("outline3d: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return Outline3DReport{}, fmt.Errorf("outline3d: load %s: %s", inPath, d.Message)
			}
		}
		return Outline3DReport{}, fmt.Errorf("outline3d: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := GenerateOutline3DBuilt(sc.Built, opts)
	if err != nil {
		return Outline3DReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return Outline3DReport{}, fmt.Errorf("outline3d: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return Outline3DReport{}, fmt.Errorf("outline3d: mkdir: %w", err)
	}
	if err := out3WriteFileAtomic(outPath, glbBytes); err != nil {
		return Outline3DReport{}, fmt.Errorf("outline3d: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// GenerateOutline3DBuilt generates a watertight inverted-hull outline shell for every drawable in b in place.
// Original mesh materials, UVs, normals, tangents, vertex colors and skinning weights are preserved.
func GenerateOutline3DBuilt(b *scenemodel.Built, opts Outline3DOptions) (Outline3DReport, error) {
	if b == nil {
		return Outline3DReport{}, errors.New("outline3d: nil built scene")
	}
	lin, err := out3NormalizeOptions(&opts)
	if err != nil {
		return Outline3DReport{}, err
	}

	var maxMeshID, maxMatID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.MeshID > maxMeshID {
				maxMeshID = p.MeshID
			}
			if p.MaterialID > maxMatID {
				maxMatID = p.MaterialID
			}
		}
	}

	outlineMat := scenemodel.Material{
		Name:        out3MaterialName,
		BaseColor:   math3d.Vec4{X: lin[0], Y: lin[1], Z: lin[2], W: 1},
		Metallic:    0.0,
		Roughness:   1.0,
		DoubleSided: opts.DoubleSided,
		Unlit:       true,
	}
	outlineMatID := maxMatID + 1
	if opts.ShellOnly {
		outlineMatID = 0
	}

	rep := Outline3DReport{
		Thickness: opts.Thickness,
		Color:     opts.Color,
		ShellOnly: opts.ShellOnly,
	}

	var beforeMin, beforeMax [3]float64
	var afterMin, afterMax [3]float64
	hasBefore := false
	hasAfter := false
	addedShell := false

	for _, d := range b.Drawables {
		if d == nil || len(d.Parts) == 0 {
			continue
		}
		var wm *math3d.Mat4
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			wm = &m
		}

		// Measure original bounds and triangles.
		for pi := range d.Parts {
			p := &d.Parts[pi]
			rep.OriginalTriangles += out3TriCount(&p.Mesh)
			out3AccumulateBounds(p.Mesh.Positions, wm, &beforeMin, &beforeMax, &hasBefore)
		}

		// Compute globally-welded smooth vertex normals across all parts of this drawable
		// so hard edges and multi-material seams inflate cleanly with zero cracks.
		partWeldIDs, smoothNormals := out3ComputeDrawableSmoothNormals(d.Parts, opts.WeldTol)

		shellParts := make([]scenemodel.Part, 0, len(d.Parts))
		for pi := range d.Parts {
			src := &d.Parts[pi]
			if len(src.Mesh.Positions) == 0 || out3TriCount(&src.Mesh) == 0 {
				continue
			}

			shellMesh := out3BuildShellMesh(&src.Mesh, partWeldIDs[pi], smoothNormals, opts.Thickness)
			rep.OutlineTriangles += out3TriCount(&shellMesh)

			var meshID uint32
			if opts.ShellOnly {
				meshID = src.MeshID
			} else {
				maxMeshID++
				meshID = maxMeshID
			}

			shellPart := scenemodel.Part{
				Mesh:         shellMesh,
				VertexColors: slices.Clone(src.VertexColors),
				MeshID:       meshID,
				Material:     outlineMat,
				MaterialID:   outlineMatID,
				Skin:         out3ClonePartSkin(src.Skin),
			}
			shellParts = append(shellParts, shellPart)
		}

		if len(shellParts) > 0 {
			addedShell = true
		}

		if opts.ShellOnly {
			for pi := range d.Parts {
				if targets := d.MorphTargets(pi); len(targets) > 0 {
					_ = d.SetMorphTargets(pi, nil)
				}
			}
			d.Parts = shellParts
		} else {
			d.Parts = append(d.Parts, shellParts...)
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			rep.TotalTriangles += out3TriCount(&p.Mesh)
			out3AccumulateBounds(p.Mesh.Positions, wm, &afterMin, &afterMax, &hasAfter)
		}
	}

	if addedShell {
		if opts.ShellOnly {
			b.Materials = 1
		} else {
			if int(maxMeshID)+1 > b.Meshes {
				b.Meshes = int(maxMeshID) + 1
			}
			if int(outlineMatID)+1 > b.Materials {
				b.Materials = int(outlineMatID) + 1
			}
		}
	}

	if hasBefore {
		rep.BoundsBefore = [2][3]float64{beforeMin, beforeMax}
	}
	if hasAfter {
		rep.BoundsAfter = [2][3]float64{afterMin, afterMax}
	}
	return rep, nil
}

type out3PosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

func out3ComputeDrawableSmoothNormals(parts []scenemodel.Part, weldTol float64) ([][]int, [][3]float64) {
	invTol := 1.0 / weldTol
	posToID := make(map[out3PosKey]int)
	partWeldIDs := make([][]int, len(parts))
	numWeld := 0

	for pi := range parts {
		m := &parts[pi].Mesh
		n := len(m.Positions)
		ids := make([]int, n)
		for i, p := range m.Positions {
			if !out3IsFiniteVec3(p) {
				ids[i] = -1
				continue
			}
			key := out3PosKey{
				X: int64(math.Round(float64(p.X) * invTol)),
				Y: int64(math.Round(float64(p.Y) * invTol)),
				Z: int64(math.Round(float64(p.Z) * invTol)),
			}
			id, ok := posToID[key]
			if !ok {
				id = numWeld
				posToID[key] = id
				numWeld++
			}
			ids[i] = id
		}
		partWeldIDs[pi] = ids
	}

	// Accumulate corner-angle-weighted triangle face normals per welded position.
	// Corner-angle weighting guarantees that triangulated quads (like box faces where
	// one corner meets two 45-deg triangles and another meets one 90-deg triangle)
	// contribute equal weight per face, producing exact (+/-1,+/-1,+/-1)/sqrt(3) bisectors.
	accN := make([][3]float64, numWeld)
	fallbackN := make([][3]float64, numWeld)

	for pi := range parts {
		m := &parts[pi].Mesh
		n := len(m.Positions)
		ids := partWeldIDs[pi]

		if len(m.Normals) == n {
			for i, vn := range m.Normals {
				id := ids[i]
				if id < 0 || !out3IsFiniteVec3(vn) {
					continue
				}
				fallbackN[id][0] += float64(vn.X)
				fallbackN[id][1] += float64(vn.Y)
				fallbackN[id][2] += float64(vn.Z)
			}
		}

		tc := out3TriCount(m)
		for t := range tc {
			i0, i1, i2 := out3TriIndices(m, t)
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				continue
			}
			w0, w1, w2 := ids[i0], ids[i1], ids[i2]
			if w0 < 0 || w1 < 0 || w2 < 0 {
				continue
			}
			p0 := out3Vec3To64(m.Positions[i0])
			p1 := out3Vec3To64(m.Positions[i1])
			p2 := out3Vec3To64(m.Positions[i2])
			fn, area := out3TriangleNormalArea(p0, p1, p2)
			if area <= out3MinTriArea {
				continue
			}
			angles := out3TriCornerAngles(p0, p1, p2)
			wIDs := [3]int{w0, w1, w2}
			for k := range 3 {
				w := angles[k]
				if w <= 0 {
					w = 1e-6
				}
				id := wIDs[k]
				accN[id][0] += fn[0] * w
				accN[id][1] += fn[1] * w
				accN[id][2] += fn[2] * w
			}
		}
	}

	smoothNormals := make([][3]float64, numWeld)
	for id := range numWeld {
		if unit, ok := out3TryNormalize64(accN[id]); ok {
			smoothNormals[id] = unit
		} else if unit, ok := out3TryNormalize64(fallbackN[id]); ok {
			smoothNormals[id] = unit
		} else {
			smoothNormals[id] = [3]float64{0, 1, 0}
		}
	}
	return partWeldIDs, smoothNormals
}

func out3BuildShellMesh(src *render3d.Mesh, weldIDs []int, smoothNormals [][3]float64, thickness float64) render3d.Mesh {
	n := len(src.Positions)
	out := render3d.Mesh{
		Positions:    make([]math3d.Vec3, n),
		Normals:      make([]math3d.Vec3, n),
		UVs:          slices.Clone(src.UVs),
		UV2s:         slices.Clone(src.UV2s),
		Colors:       slices.Clone(src.Colors),
		LinearColors: slices.Clone(src.LinearColors),
		Tangents:     slices.Clone(src.Tangents),
	}

	hasOrigNormals := len(src.Normals) == n
	for i := range n {
		p := src.Positions[i]
		sn := [3]float64{0, 1, 0}
		if i < len(weldIDs) && weldIDs[i] >= 0 && weldIDs[i] < len(smoothNormals) {
			sn = smoothNormals[weldIDs[i]]
		}
		out.Positions[i] = math3d.Vec3{
			X: out3CleanZero(float32(float64(p.X) + sn[0]*thickness)),
			Y: out3CleanZero(float32(float64(p.Y) + sn[1]*thickness)),
			Z: out3CleanZero(float32(float64(p.Z) + sn[2]*thickness)),
		}

		// Negate normals on the inverted outline shell.
		if hasOrigNormals && out3IsFiniteVec3(src.Normals[i]) {
			if unit, ok := out3TryNormalize64(out3Vec3To64(src.Normals[i])); ok {
				out.Normals[i] = out3Vec64To32([3]float64{-unit[0], -unit[1], -unit[2]})
			} else {
				out.Normals[i] = out3Vec64To32([3]float64{-sn[0], -sn[1], -sn[2]})
			}
		} else {
			out.Normals[i] = out3Vec64To32([3]float64{-sn[0], -sn[1], -sn[2]})
		}
	}

	// Flip tangent handedness W to match reversed winding when tangents are present.
	for i := range out.Tangents {
		out.Tangents[i].W = out3CleanZero(-out.Tangents[i].W)
	}

	// Reverse triangle winding: (i0, i1, i2) -> (i0, i2, i1).
	tc := out3TriCount(src)
	out.Indices = make([]uint32, tc*3)
	for t := range tc {
		i0, i1, i2 := out3TriIndices(src, t)
		out.Indices[3*t] = i0
		out.Indices[3*t+1] = i2
		out.Indices[3*t+2] = i1
	}
	return out
}

func out3ClonePartSkin(src *scenemodel.PartSkin) *scenemodel.PartSkin {
	if src == nil {
		return nil
	}
	return &scenemodel.PartSkin{
		Joints:  slices.Clone(src.Joints),
		Weights: slices.Clone(src.Weights),
	}
}

func out3TriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	if len(m.Positions) >= 3 {
		return len(m.Positions) / 3
	}
	return 0
}

func out3TriIndices(m *render3d.Mesh, t int) (uint32, uint32, uint32) {
	if len(m.Indices) > 0 {
		return m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
	}
	base := uint32(3 * t)
	return base, base + 1, base + 2
}

func out3IsFiniteVec3(v math3d.Vec3) bool {
	return !math.IsNaN(float64(v.X)) && !math.IsInf(float64(v.X), 0) &&
		!math.IsNaN(float64(v.Y)) && !math.IsInf(float64(v.Y), 0) &&
		!math.IsNaN(float64(v.Z)) && !math.IsInf(float64(v.Z), 0)
}

func out3Vec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func out3Vec64To32(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{
		X: out3CleanZero(float32(v[0])),
		Y: out3CleanZero(float32(v[1])),
		Z: out3CleanZero(float32(v[2])),
	}
}

func out3CleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func out3Dot64(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func out3TryNormalize64(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= out3MinNormLen {
		return [3]float64{}, false
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, true
}

func out3TriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= 1e-18 {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func out3TriCornerAngles(p0, p1, p2 [3]float64) [3]float64 {
	p := [3][3]float64{p0, p1, p2}
	var out [3]float64
	for k := range 3 {
		u := p[(k+1)%3]
		v := p[(k+2)%3]
		e1 := [3]float64{u[0] - p[k][0], u[1] - p[k][1], u[2] - p[k][2]}
		e2 := [3]float64{v[0] - p[k][0], v[1] - p[k][1], v[2] - p[k][2]}
		l1 := math.Sqrt(out3Dot64(e1, e1))
		l2 := math.Sqrt(out3Dot64(e2, e2))
		if l1 <= 1e-15 || l2 <= 1e-15 {
			continue
		}
		cs := out3Dot64(e1, e2) / (l1 * l2)
		if cs > 1 {
			cs = 1
		} else if cs < -1 {
			cs = -1
		}
		out[k] = math.Acos(cs)
	}
	return out
}

func out3AccumulateBounds(positions []math3d.Vec3, wm *math3d.Mat4, bMin, bMax *[3]float64, hasBounds *bool) {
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

func out3WriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".outline3d-*.tmp")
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
