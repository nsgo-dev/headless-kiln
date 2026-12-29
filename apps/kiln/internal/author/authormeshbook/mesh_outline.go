package authormeshbook

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	moutDefaultThickness = 0.02
	moutDefaultColor     = "#141418"
	moutDefaultMaterial  = "outline"
	moutWeldScale        = 1e5
	// DefaultMeshOutlineWeldTol is the default spatial weld tolerance in metres that joins coincident vertices before smooth normals are averaged.
	DefaultMeshOutlineWeldTol = 1.0 / moutWeldScale
	moutEps                   = 1e-12
)

// MeshOutlineOptions configures OutlineMeshBuilt and OutlineMeshGLB
// (inverted-hull anime / cel-shaded outline shell generator).
type MeshOutlineOptions struct {
	// Thickness is the outline extrusion distance in metres (> 0, default 0.02),
	// or a fraction of the bounding-box diagonal when Relative is true.
	Thickness float64
	// Relative scales Thickness proportionally by the input bounding-box diagonal
	// (default false).
	Relative bool
	// Color is the sRGB #RRGGBB hex base color of the outline material
	// (default "#141418").
	Color string
	// MaterialName is the material name assigned to the outline shell
	// (default "outline").
	MaterialName string
	// ShellOnly outputs only the inverted-hull outline shell without the original
	// mesh submeshes when true (default false).
	ShellOnly bool
	// WeldTol is the spatial weld tolerance in metres that joins coincident vertices so they share one smooth normal (> 0; 0 means DefaultMeshOutlineWeldTol).
	WeldTol float64
}

// DefaultMeshOutlineOptions returns the default inverted-hull outline options.
func DefaultMeshOutlineOptions() MeshOutlineOptions {
	return MeshOutlineOptions{
		Thickness:    moutDefaultThickness,
		Relative:     false,
		Color:        moutDefaultColor,
		MaterialName: moutDefaultMaterial,
		ShellOnly:    false,
	}
}

// MeshOutlineReport summarizes an OutlineMeshBuilt or OutlineMeshGLB run.
type MeshOutlineReport struct {
	// Warnings name the clips that lost their shape keys.
	Warnings           []diag.Diagnostic `json:"-" yaml:"-" xml:"-"`
	Input              string            `json:"input,omitempty"`
	Output             string            `json:"output,omitempty"`
	InputTriangles     int               `json:"inputTriangles"`
	OutlineTriangles   int               `json:"outlineTriangles"`
	OutputTriangles    int               `json:"outputTriangles"`
	Thickness          float64           `json:"thickness"`
	EffectiveThickness float64           `json:"effectiveThickness"`
	Color              string            `json:"color"`
	MaterialName       string            `json:"materialName"`
	ShellOnly          bool              `json:"shellOnly"`
	BoundsBeforeMin    [3]float64        `json:"boundsBeforeMin"`
	BoundsBeforeMax    [3]float64        `json:"boundsBeforeMax"`
	BoundsAfterMin     [3]float64        `json:"boundsAfterMin"`
	BoundsAfterMax     [3]float64        `json:"boundsAfterMax"`
}

type moutPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type moutPartWork struct {
	drawableIdx int
	partIdx     int
	part        *scenemodel.Part
	wm          math3d.Mat4
	invM3       math3d.Mat3
	normalM3    math3d.Mat3
	isIdentity  bool
	tris        [][3]int
	worldPos    [][3]float64
	spatialIDs  []int
}

func moutNormalizeOptions(o *MeshOutlineOptions) (math3d.Vec4, error) {
	if !moutIsFiniteFloat(o.Thickness) || o.Thickness <= 0 {
		return math3d.Vec4{}, fmt.Errorf("meshoutline: thickness must be finite and > 0, got %v", o.Thickness)
	}
	if !moutIsFiniteFloat(o.WeldTol) || o.WeldTol < 0 {
		return math3d.Vec4{}, fmt.Errorf("meshoutline: weld-tol must be finite and > 0, got %v", o.WeldTol)
	}
	canonColor, linearRGBA, err := moutParseHexColor(o.Color)
	if err != nil {
		return math3d.Vec4{}, err
	}
	o.Color = canonColor
	matName := strings.TrimSpace(o.MaterialName)
	if matName == "" {
		matName = moutDefaultMaterial
	}
	o.MaterialName = matName
	return linearRGBA, nil
}

func moutParseHexColor(raw string) (string, math3d.Vec4, error) {
	s := strings.TrimSpace(raw)
	if len(s) == 6 && s[0] != '#' {
		s = "#" + s
	}
	if len(s) != 7 || s[0] != '#' {
		return "", math3d.Vec4{}, fmt.Errorf("meshoutline: color %q must be #RRGGBB", raw)
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, fmt.Errorf("meshoutline: invalid hex color %q: %w", raw, err)
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, fmt.Errorf("meshoutline: invalid hex color %q: %w", raw, err)
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, fmt.Errorf("meshoutline: invalid hex color %q: %w", raw, err)
	}
	lin := SRGBToLinearRGB([3]float64{
		float64(rv) / 255.0,
		float64(gv) / 255.0,
		float64(bv) / 255.0,
	})
	return "#" + strings.ToLower(s[1:]), math3d.Vec4{
		X: float32(lin[0]),
		Y: float32(lin[1]),
		Z: float32(lin[2]),
		W: 1.0,
	}, nil
}

// OutlineMeshBuilt generates a crack-free inverted-hull anime/cel-shaded outline
// shell along angle-weighted welded smooth normals for all visible drawable parts
// in b in place.
func OutlineMeshBuilt(b *scenemodel.Built, opts MeshOutlineOptions) (MeshOutlineReport, error) {
	if b == nil {
		return MeshOutlineReport{}, errors.New("meshoutline: nil built scene")
	}
	linearColor, err := moutNormalizeOptions(&opts)
	if err != nil {
		return MeshOutlineReport{}, err
	}

	rep := MeshOutlineReport{
		Thickness:    moutCleanZero64(opts.Thickness),
		Color:        opts.Color,
		MaterialName: opts.MaterialName,
		ShellOnly:    opts.ShellOnly,
	}

	// Track highest existing MeshID / MaterialID across the entire Built scene so
	// appended outline parts never collide with existing IDs.
	var nextMeshID uint32
	var nextMatID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.MeshID >= nextMeshID {
				nextMeshID = p.MeshID + 1
			}
			if p.MaterialID >= nextMatID {
				nextMatID = p.MaterialID + 1
			}
		}
	}

	ident := math3d.Mat4Identity()
	works := make([]moutPartWork, 0)
	var beforeMin, beforeMax [3]float64
	hasBeforeBounds := false

	// Pass 1: collect visible parts, compute input bounds, and weld vertices by world position quantized to WeldTol so hard-surface corners stay crack-free.
	keyToSpatial := make(map[moutPosKey]int)
	weldScale := moutWeldScaleFor(opts.WeldTol)
	numSpatial := 0

	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !moutNodeVisible(d.Node) {
			continue
		}

		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		m3 := wm.Mat3()
		invM3 := math3d.Mat3Identity()
		normalM3 := math3d.Mat3Identity()
		if !isIdent {
			if inv, ok := m3.Inverse(); ok {
				invM3 = inv
				normalM3 = inv.Transpose()
			} else {
				normalM3 = m3
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			tris := moutExtractTriangles(&p.Mesh)
			if len(tris) == 0 {
				continue
			}

			worldPos := make([][3]float64, n)
			spatialIDs := make([]int, n)
			for i, pos := range p.Mesh.Positions {
				wp := pos
				if !isIdent {
					wp = wm.TransformPoint(pos)
				}
				wx, wy, wz := float64(wp.X), float64(wp.Y), float64(wp.Z)
				worldPos[i] = [3]float64{wx, wy, wz}
				if moutIsFiniteVec3(wp) {
					moutIncludeBounds(worldPos[i], &beforeMin, &beforeMax, &hasBeforeBounds)
				}
				key := moutQuantizePosScale(wx, wy, wz, weldScale)
				sid, ok := keyToSpatial[key]
				if !ok {
					sid = numSpatial
					keyToSpatial[key] = sid
					numSpatial++
				}
				spatialIDs[i] = sid
			}

			rep.InputTriangles += len(tris)
			works = append(works, moutPartWork{
				drawableIdx: di,
				partIdx:     pi,
				part:        p,
				wm:          wm,
				invM3:       invM3,
				normalM3:    normalM3,
				isIdentity:  isIdent,
				tris:        tris,
				worldPos:    worldPos,
				spatialIDs:  spatialIDs,
			})
		}
	}

	if hasBeforeBounds {
		rep.BoundsBeforeMin = moutCleanVec3_64(beforeMin)
		rep.BoundsBeforeMax = moutCleanVec3_64(beforeMax)
	}

	effectiveThickness := opts.Thickness
	if opts.Relative {
		dx := beforeMax[0] - beforeMin[0]
		dy := beforeMax[1] - beforeMin[1]
		dz := beforeMax[2] - beforeMin[2]
		diagLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if hasBeforeBounds && diagLen > moutEps {
			effectiveThickness = opts.Thickness * diagLen
		}
	}
	rep.EffectiveThickness = moutCleanZero64(effectiveThickness)

	if len(works) == 0 {
		return rep, nil
	}

	// Pass 2: accumulate angle-weighted incident face normals per welded spatial ID.
	weldedNormalsW := moutComputeWeldedSmoothNormals(works, numSpatial)

	// Pass 3: build inverted-hull outline parts per drawable.
	outlineMat := scenemodel.Material{
		Name:        opts.MaterialName,
		BaseColor:   linearColor,
		Roughness:   1.0,
		Metallic:    0.0,
		DoubleSided: false,
		Unlit:       true,
	}
	outlineMatID := nextMatID
	if opts.ShellOnly {
		outlineMatID = 0
		nextMeshID = 0
	}

	outlineByDrawable := make(map[int][]scenemodel.Part)
	for wi := range works {
		w := &works[wi]
		src := &w.part.Mesh
		origN := len(src.Positions)

		outPos := make([]math3d.Vec3, origN)
		outNorm := make([]math3d.Vec3, origN)
		for i := range origN {
			sid := w.spatialIDs[i]
			nw := weldedNormalsW[sid]

			delta := moutWorldDeltaToLocal(nw, effectiveThickness, w.invM3, w.isIdentity)
			orig := src.Positions[i]
			outPos[i] = math3d.Vec3{
				X: moutCleanZero32(float32(float64(orig.X) + delta[0])),
				Y: moutCleanZero32(float32(float64(orig.Y) + delta[1])),
				Z: moutCleanZero32(float32(float64(orig.Z) + delta[2])),
			}

			localN := moutWorldNormalToLocal(nw, w.wm.Mat3(), w.isIdentity)
			outNorm[i] = moutNegVec3(localN)
		}

		// Flip triangle winding (i0, i2, i1) so backface culling renders only the silhouette.
		outIdx := make([]uint32, 0, len(w.tris)*3)
		for _, tri := range w.tris {
			outIdx = append(outIdx, uint32(tri[0]), uint32(tri[2]), uint32(tri[1]))
		}

		outMesh := render3d.Mesh{
			Positions: outPos,
			Normals:   outNorm,
			Indices:   outIdx,
		}
		if len(src.UVs) == origN {
			outMesh.UVs = append([]math3d.Vec2(nil), src.UVs...)
		}

		var outSkin *scenemodel.PartSkin
		if w.part.Skin != nil && len(w.part.Skin.Joints) == origN && len(w.part.Skin.Weights) == origN {
			outSkin = &scenemodel.PartSkin{
				Joints:  append([][4]uint16(nil), w.part.Skin.Joints...),
				Weights: append([]math3d.Vec4(nil), w.part.Skin.Weights...),
			}
		}

		outlinePart := scenemodel.Part{
			Mesh:       outMesh,
			MeshID:     nextMeshID,
			Material:   outlineMat,
			MaterialID: outlineMatID,
			Skin:       outSkin,
		}
		nextMeshID++

		outlineByDrawable[w.drawableIdx] = append(outlineByDrawable[w.drawableIdx], outlinePart)
		rep.OutlineTriangles += len(w.tris)
	}

	// Pass 4: attach or replace parts on each visible drawable and recompute bounds & counts.
	var afterMin, afterMax [3]float64
	hasAfterBounds := false
	distinctMeshes := make(map[uint32]struct{})
	distinctMats := make(map[uint32]struct{})

	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		visible := d.Node == nil || moutNodeVisible(d.Node)
		if visible {
			if outParts, ok := outlineByDrawable[di]; ok {
				if opts.ShellOnly {
					d.Parts = outParts
				} else {
					d.Parts = append(d.Parts, outParts...)
				}
			} else if opts.ShellOnly {
				d.Parts = nil
			}
		}

		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			distinctMeshes[p.MeshID] = struct{}{}
			distinctMats[p.MaterialID] = struct{}{}
			if !visible {
				continue
			}
			for _, pos := range p.Mesh.Positions {
				wp := pos
				if !isIdent {
					wp = wm.TransformPoint(pos)
				}
				if moutIsFiniteVec3(wp) {
					moutIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &afterMin, &afterMax, &hasAfterBounds)
				}
			}
		}
	}

	b.Meshes = len(distinctMeshes)
	b.Materials = len(distinctMats)

	if opts.ShellOnly {
		rep.OutputTriangles = rep.OutlineTriangles
	} else {
		rep.OutputTriangles = rep.InputTriangles + rep.OutlineTriangles
	}
	if hasAfterBounds {
		rep.BoundsAfterMin = moutCleanVec3_64(afterMin)
		rep.BoundsAfterMax = moutCleanVec3_64(afterMax)
	}
	return rep, nil
}

// OutlineMeshGLB loads inPath, generates a crack-free inverted-hull outline shell
// along welded smooth normals, and writes the resulting GLB atomically to outPath.
func OutlineMeshGLB(inPath, outPath string, opts MeshOutlineOptions) (MeshOutlineReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshOutlineReport{}, errors.New("meshoutline: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshOutlineReport{}, errors.New("meshoutline: output path is required")
	}
	if _, err := moutNormalizeOptions(&opts); err != nil {
		return MeshOutlineReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshOutlineReport{}, fmt.Errorf("meshoutline: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshOutlineReport{}, fmt.Errorf("meshoutline: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshOutlineReport{}, fmt.Errorf("meshoutline: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshOutlineReport{}, fmt.Errorf("meshoutline: load %s: %s", inPath, d.Message)
			}
		}
		return MeshOutlineReport{}, fmt.Errorf("meshoutline: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := OutlineMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshOutlineReport{}, err
	}

	rep.Warnings = scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "meshoutline")
	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshOutlineReport{}, fmt.Errorf("meshoutline: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshOutlineReport{}, fmt.Errorf("meshoutline: mkdir: %w", err)
	}
	if err := moutWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshOutlineReport{}, fmt.Errorf("meshoutline: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Welded smooth normals and geometry helpers ---

func moutComputeWeldedSmoothNormals(works []moutPartWork, numSpatial int) [][3]float64 {
	acc := make([][3]float64, numSpatial)
	fallback := make([][3]float64, numSpatial)
	hasFallback := make([]bool, numSpatial)

	for wi := range works {
		w := &works[wi]
		for _, tri := range w.tris {
			p0 := w.worldPos[tri[0]]
			p1 := w.worldPos[tri[1]]
			p2 := w.worldPos[tri[2]]
			fn, area := moutTriangleNormalArea(p0, p1, p2)
			if area <= 0 {
				continue
			}
			angles := [3]float64{
				moutCornerAngle(p0, p1, p2),
				moutCornerAngle(p1, p2, p0),
				moutCornerAngle(p2, p0, p1),
			}
			for c := range 3 {
				sid := w.spatialIDs[tri[c]]
				weight := angles[c]
				if weight <= moutEps {
					weight = area
				}
				acc[sid][0] += fn[0] * weight
				acc[sid][1] += fn[1] * weight
				acc[sid][2] += fn[2] * weight
				if !hasFallback[sid] {
					fallback[sid] = fn
					hasFallback[sid] = true
				}
			}
		}

		// Secondary fallback from vertex normals if any welded vertex only belonged to degenerate triangles.
		m := &w.part.Mesh
		if len(m.Normals) == len(m.Positions) {
			for i, nrm := range m.Normals {
				sid := w.spatialIDs[i]
				if hasFallback[sid] {
					continue
				}
				wn := nrm
				if !w.isIdentity {
					wn = w.normalM3.MulVec3(nrm)
				}
				nx, ny, nz := float64(wn.X), float64(wn.Y), float64(wn.Z)
				if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > moutEps {
					fallback[sid] = [3]float64{nx / l, ny / l, nz / l}
					hasFallback[sid] = true
				}
			}
		}
	}

	normals := make([][3]float64, numSpatial)
	for sid := range numSpatial {
		a := acc[sid]
		l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
		if l > moutEps {
			normals[sid] = [3]float64{a[0] / l, a[1] / l, a[2] / l}
		} else if hasFallback[sid] {
			normals[sid] = fallback[sid]
		} else {
			normals[sid] = [3]float64{0, 1, 0}
		}
	}
	return normals
}

func moutNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func moutQuantizePos(x, y, z float64) moutPosKey {
	return moutQuantizePosScale(x, y, z, moutWeldScale)
}

// moutQuantizePosScale quantizes a world position to the weld grid of 1/scale metres.
func moutQuantizePosScale(x, y, z, scale float64) moutPosKey {
	return moutPosKey{
		X: int64(math.Round(x * scale)),
		Y: int64(math.Round(y * scale)),
		Z: int64(math.Round(z * scale)),
	}
}

// moutWeldScaleFor returns the weld grid scale for a weld tolerance, keeping the exact default scale for the default tolerance.
func moutWeldScaleFor(weldTol float64) float64 {
	if weldTol <= 0 || weldTol == DefaultMeshOutlineWeldTol {
		return moutWeldScale
	}
	return 1 / weldTol
}

func moutExtractTriangles(m *render3d.Mesh) [][3]int {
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

func moutTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= moutEps || !moutIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func moutCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= moutEps || lv <= moutEps {
		return 0
	}
	dot := (ux*vx + uy*vy + uz*vz) / (lu * lv)
	if dot < -1 {
		dot = -1
	} else if dot > 1 {
		dot = 1
	}
	return math.Acos(dot)
}

func moutWorldDeltaToLocal(n [3]float64, dist float64, invM3 math3d.Mat3, isIdent bool) [3]float64 {
	if dist == 0 {
		return [3]float64{}
	}
	dx, dy, dz := n[0]*dist, n[1]*dist, n[2]*dist
	if isIdent {
		return [3]float64{dx, dy, dz}
	}
	dl := invM3.MulVec3(math3d.Vec3{X: float32(dx), Y: float32(dy), Z: float32(dz)})
	return [3]float64{float64(dl.X), float64(dl.Y), float64(dl.Z)}
}

func moutWorldNormalToLocal(n [3]float64, m3 math3d.Mat3, isIdent bool) math3d.Vec3 {
	v := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	if !isIdent {
		v = m3.Transpose().MulVec3(v)
	}
	return moutNormalizeVec3(v)
}

func moutNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= moutEps || !moutIsFiniteFloat(l) {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{
		X: moutCleanZero32(float32(x / l)),
		Y: moutCleanZero32(float32(y / l)),
		Z: moutCleanZero32(float32(z / l)),
	}
}

func moutNegVec3(v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: moutCleanZero32(-v.X),
		Y: moutCleanZero32(-v.Y),
		Z: moutCleanZero32(-v.Z),
	}
}

func moutIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func moutIsFiniteVec3(v math3d.Vec3) bool {
	return moutIsFiniteFloat(float64(v.X)) &&
		moutIsFiniteFloat(float64(v.Y)) &&
		moutIsFiniteFloat(float64(v.Z))
}

func moutCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func moutCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func moutCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		moutCleanZero64(v[0]),
		moutCleanZero64(v[1]),
		moutCleanZero64(v[2]),
	}
}

func moutIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
	if !*hasBounds {
		*bMin = p
		*bMax = p
		*hasBounds = true
		return
	}
	bMin[0] = min(bMin[0], p[0])
	bMin[1] = min(bMin[1], p[1])
	bMin[2] = min(bMin[2], p[2])
	bMax[0] = max(bMax[0], p[0])
	bMax[1] = max(bMax[1], p[1])
	bMax[2] = max(bMax[2], p[2])
}

func moutWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshoutline-*.tmp")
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
