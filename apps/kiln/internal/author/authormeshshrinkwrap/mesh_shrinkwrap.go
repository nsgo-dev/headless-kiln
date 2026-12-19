package authormeshshrinkwrap

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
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
	mshwDefaultAxis          = "y"
	mshwDefaultTerrainHeight = 1.0
	mshwDefaultStrength      = 1.0
	mshwWeldScale            = 1e5
	mshwEps                  = 1e-12
	mshwBaryEps              = 1e-9
	mshwLeafMax              = 4
)

// MeshShrinkwrapOptions configures ShrinkwrapMeshBuilt and ShrinkwrapMeshGLB.
type MeshShrinkwrapOptions struct {
	// TargetPath is the path to a target GLB surface mesh (mutually exclusive with HeightmapPath).
	TargetPath string
	// HeightmapPath is the path to a PNG terrain heightmap (mutually exclusive with TargetPath).
	HeightmapPath string
	// Heightmap is a decoded heightmap that ShrinkwrapMeshGLB uses instead of reading HeightmapPath; an elevation grid from sceneterraingen.LoadTerrainHeightmap is sampled at full precision.
	Heightmap image.Image
	// Method selects the wrap strategy: "nearest" (default for GLB target) or "project" (default for heightmap).
	Method string
	// Axis selects the projection axis ("x", "y", or "z", default "y") for project mode.
	Axis string
	// Offset is the signed surface clearance in metres along the surface normal or projection axis.
	Offset float64
	// PreserveHeight preserves each vertex's original elevation above the source mesh minimum
	// along the projection axis so 3D objects drape over terrain without flattening into 2D.
	PreserveHeight bool
	// TerrainSize is the world XZ extent of the heightmap in metres (0 fits to source mesh XZ bounds).
	TerrainSize float64
	// TerrainSizeZ is the heightmap's Z extent in metres when it differs from TerrainSize (0 uses TerrainSize).
	TerrainSizeZ float64
	// TerrainHeight is the peak vertical elevation in metres for heightmap value 1.0 (default 1.0).
	TerrainHeight float64
	// Strength blends between the original and wrapped vertex position in [0, 1] (default 1.0).
	Strength float64
	// RecomputeNormals recomputes smooth vertex normals (and refreshes tangents when present) after wrapping.
	RecomputeNormals bool
}

// DefaultMeshShrinkwrapOptions returns the default shrinkwrap modifier options.
func DefaultMeshShrinkwrapOptions() MeshShrinkwrapOptions {
	return MeshShrinkwrapOptions{
		Method:           "",
		Axis:             mshwDefaultAxis,
		Offset:           0.0,
		PreserveHeight:   false,
		TerrainSize:      0.0,
		TerrainHeight:    mshwDefaultTerrainHeight,
		Strength:         mshwDefaultStrength,
		RecomputeNormals: true,
	}
}

// ParseMeshShrinkwrapMethod validates and canonicalizes a shrinkwrap method name.
// An empty string returns "" so callers can apply the backend-specific default.
func ParseMeshShrinkwrapMethod(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return "", nil
	case "nearest":
		return "nearest", nil
	case "project":
		return "project", nil
	default:
		return "", fmt.Errorf("unknown method %q (want nearest or project)", s)
	}
}

// ParseMeshShrinkwrapAxis validates and canonicalizes a projection axis name.
func ParseMeshShrinkwrapAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "y":
		return "y", nil
	case "x":
		return "x", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("unknown axis %q (want x, y, or z)", s)
	}
}

// MeshShrinkwrapReport summarizes a ShrinkwrapMeshBuilt or ShrinkwrapMeshGLB run.
type MeshShrinkwrapReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	TargetPath          string     `json:"targetPath,omitempty"`
	HeightmapPath       string     `json:"heightmapPath,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	VerticesWrapped     int        `json:"verticesWrapped"`
	VerticesMissed      int        `json:"verticesMissed"`
	Method              string     `json:"method"`
	Offset              float64    `json:"offset"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	MeanDisplacement    float64    `json:"meanDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

func mshwNormalizeOptions(o *MeshShrinkwrapOptions, isHeightmap bool) error {
	method, err := ParseMeshShrinkwrapMethod(o.Method)
	if err != nil {
		return fmt.Errorf("meshshrinkwrap: %w", err)
	}
	if method == "" {
		if isHeightmap {
			method = "project"
		} else {
			method = "nearest"
		}
	}
	o.Method = method

	axis, err := ParseMeshShrinkwrapAxis(o.Axis)
	if err != nil {
		return fmt.Errorf("meshshrinkwrap: %w", err)
	}
	o.Axis = axis

	if !mshwIsFiniteFloat(o.Offset) {
		return fmt.Errorf("meshshrinkwrap: offset must be finite, got %v", o.Offset)
	}
	if !mshwIsFiniteFloat(o.TerrainSize) || o.TerrainSize < 0 {
		return fmt.Errorf("meshshrinkwrap: terrain-size must be finite and >= 0, got %v", o.TerrainSize)
	}
	if !mshwIsFiniteFloat(o.TerrainSizeZ) || o.TerrainSizeZ < 0 {
		return fmt.Errorf("meshshrinkwrap: terrain size along Z must be finite and >= 0, got %v", o.TerrainSizeZ)
	}
	if !mshwIsFiniteFloat(o.TerrainHeight) {
		return fmt.Errorf("meshshrinkwrap: terrain-height must be finite, got %v", o.TerrainHeight)
	}
	if !mshwIsFiniteFloat(o.Strength) || o.Strength < 0 || o.Strength > 1 {
		return fmt.Errorf("meshshrinkwrap: strength must be in [0, 1], got %v", o.Strength)
	}
	return nil
}

type mshwPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	isIdentity  bool
	isLOD       bool
	worldPos    [][3]float64
	needTangent bool
}

// ShrinkwrapMeshBuilt wraps all visible drawable parts in source in place onto
// either a target Built scene surface (using exact point-to-triangle BVH queries
// or Möller-Trumbore ray-triangle projection) or a heightmap image.
// Exactly one of target and heightImg must be non-nil.
func ShrinkwrapMeshBuilt(source *scenemodel.Built, target *scenemodel.Built, heightImg image.Image, opts MeshShrinkwrapOptions) (MeshShrinkwrapReport, error) {
	if source == nil {
		return MeshShrinkwrapReport{}, errors.New("meshshrinkwrap: nil source scene")
	}
	if target != nil && heightImg != nil {
		return MeshShrinkwrapReport{}, errors.New("meshshrinkwrap: target scene and heightmap are mutually exclusive")
	}
	if target == nil && heightImg == nil {
		return MeshShrinkwrapReport{}, errors.New("meshshrinkwrap: either a target scene or a heightmap image is required")
	}

	isHeightmap := heightImg != nil
	if err := mshwNormalizeOptions(&opts, isHeightmap); err != nil {
		return MeshShrinkwrapReport{}, err
	}

	var (
		bvh      *MshwBVH
		hmGrid   []float64
		hmW, hmH int
	)
	if isHeightmap {
		hb := heightImg.Bounds()
		if hb.Dx() <= 0 || hb.Dy() <= 0 {
			return MeshShrinkwrapReport{}, errors.New("meshshrinkwrap: empty heightmap image")
		}
		hmGrid, hmW, hmH = mshwExtractLumaGrid(heightImg)
	} else {
		tris := mshwCollectTargetTriangles(target)
		if len(tris) == 0 {
			return MeshShrinkwrapReport{}, errors.New("meshshrinkwrap: target scene has no triangles")
		}
		bvh = MshwBuildBVH(tris)
	}

	rep := MeshShrinkwrapReport{
		Method: opts.Method,
		Offset: mshwCleanZero64(opts.Offset),
	}

	refs, primaryPrims := mshwCollectSourceParts(source)
	rep.PrimitivesProcessed = primaryPrims
	if len(refs) == 0 {
		return rep, nil
	}

	// Compute world positions and initial source bounds (primary parts).
	var initMin, initMax [3]float64
	hasInitBounds := false
	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		n := len(m.Positions)
		ref.worldPos = make([][3]float64, n)
		for i, pos := range m.Positions {
			wp := pos
			if !ref.isIdentity {
				wp = ref.wm.TransformPoint(pos)
			}
			w := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			ref.worldPos[i] = w
			if !ref.isLOD && mshwIsFiniteVec3(wp) {
				mshwIncludeBounds(w, &initMin, &initMax, &hasInitBounds)
			}
		}
		if !ref.isLOD {
			rep.VerticesProcessed += n
		}
	}

	axisIdx, axisVec := mshwAxisVector(opts.Axis)
	negAxisVec := [3]float64{-axisVec[0], -axisVec[1], -axisVec[2]}

	var (
		outMin, outMax [3]float64
		hasOutBounds   bool
		totalDisp      float64
		maxDisp        float64
		wrappedCount   int
		missedCount    int
	)

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		n := len(m.Positions)

		for i := range n {
			orig := ref.worldPos[i]
			var (
				targetPos [3]float64
				hit       bool
			)

			if isHeightmap {
				targetPos = mshwSampleHeightmapTarget(orig, hmGrid, hmW, hmH, initMin, initMax, opts)
				hit = true
			} else if opts.Method == "project" {
				rayOrig := orig
				localH := 0.0
				if opts.PreserveHeight && hasInitBounds {
					localH = orig[axisIdx] - initMin[axisIdx]
					rayOrig[axisIdx] = initMin[axisIdx]
				}
				hitPt, ok := mshwProjectRayBVH(bvh, rayOrig, negAxisVec, axisVec)
				if ok {
					shift := localH + opts.Offset
					targetPos = [3]float64{
						hitPt[0] + axisVec[0]*shift,
						hitPt[1] + axisVec[1]*shift,
						hitPt[2] + axisVec[2]*shift,
					}
					hit = true
				}
			} else {
				// Exact nearest point on target triangle surface.
				cp, triNorm, ok := MshwNearestPointBVH(bvh, orig)
				if ok {
					targetPos = [3]float64{
						cp[0] + triNorm[0]*opts.Offset,
						cp[1] + triNorm[1]*opts.Offset,
						cp[2] + triNorm[2]*opts.Offset,
					}
					hit = true
				}
			}

			finalWorld := orig
			if hit {
				dx := (targetPos[0] - orig[0]) * opts.Strength
				dy := (targetPos[1] - orig[1]) * opts.Strength
				dz := (targetPos[2] - orig[2]) * opts.Strength
				finalWorld = [3]float64{orig[0] + dx, orig[1] + dy, orig[2] + dz}

				deltaLocal := math3d.Vec3{X: float32(dx), Y: float32(dy), Z: float32(dz)}
				if !ref.isIdentity {
					deltaLocal = ref.invM3.MulVec3(deltaLocal)
				}
				m.Positions[i] = math3d.Vec3{
					X: mshwCleanZero32(m.Positions[i].X + deltaLocal.X),
					Y: mshwCleanZero32(m.Positions[i].Y + deltaLocal.Y),
					Z: mshwCleanZero32(m.Positions[i].Z + deltaLocal.Z),
				}

				if !ref.isLOD {
					disp := math.Sqrt(dx*dx + dy*dy + dz*dz)
					totalDisp += disp
					if disp > maxDisp {
						maxDisp = disp
					}
					wrappedCount++
				}
			} else if !ref.isLOD {
				missedCount++
			}

			if !ref.isLOD {
				mshwIncludeBounds(finalWorld, &outMin, &outMax, &hasOutBounds)
			}
		}

		if opts.RecomputeNormals {
			MshwRecalcSmoothNormals(m)
			if ref.needTangent {
				MshwRefreshTangents(m)
			}
		}
	}

	rep.VerticesWrapped = wrappedCount
	rep.VerticesMissed = missedCount
	rep.MaxDisplacement = mshwCleanZero64(maxDisp)
	if rep.VerticesProcessed > 0 {
		rep.MeanDisplacement = mshwCleanZero64(totalDisp / float64(rep.VerticesProcessed))
	}
	if hasOutBounds {
		rep.BoundsMin = mshwCleanVec3_64(outMin)
		rep.BoundsMax = mshwCleanVec3_64(outMax)
	}
	return rep, nil
}

// ShrinkwrapMeshGLB loads inPath, wraps its meshes onto either opts.TargetPath (GLB)
// or opts.HeightmapPath (PNG), recomputes bounds and optionally normals, and writes
// the resulting GLB atomically to outPath.
func ShrinkwrapMeshGLB(inPath, outPath string, opts MeshShrinkwrapOptions) (MeshShrinkwrapReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshShrinkwrapReport{}, errors.New("meshshrinkwrap: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshShrinkwrapReport{}, errors.New("meshshrinkwrap: output path is required")
	}

	hasTarget := strings.TrimSpace(opts.TargetPath) != ""
	hasHeightmap := strings.TrimSpace(opts.HeightmapPath) != "" || opts.Heightmap != nil
	if hasTarget && hasHeightmap {
		return MeshShrinkwrapReport{}, errors.New("meshshrinkwrap: -target and -heightmap are mutually exclusive")
	}
	if !hasTarget && !hasHeightmap {
		return MeshShrinkwrapReport{}, errors.New("meshshrinkwrap: either -target or -heightmap is required")
	}
	if err := mshwNormalizeOptions(&opts, hasHeightmap); err != nil {
		return MeshShrinkwrapReport{}, err
	}

	srcSc, err := mshwLoadGLB(inPath)
	if err != nil {
		return MeshShrinkwrapReport{}, err
	}

	var (
		tgtBuilt  *scenemodel.Built
		heightImg image.Image
	)
	if hasTarget {
		tgtSc, err := mshwLoadGLB(opts.TargetPath)
		if err != nil {
			return MeshShrinkwrapReport{}, err
		}
		tgtBuilt = tgtSc.Built
	} else if opts.Heightmap != nil {
		heightImg = opts.Heightmap
	} else {
		img, err := mshwLoadPNG(opts.HeightmapPath)
		if err != nil {
			return MeshShrinkwrapReport{}, err
		}
		heightImg = img
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(srcSc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := ShrinkwrapMeshBuilt(srcSc.Built, tgtBuilt, heightImg, opts)
	if err != nil {
		return MeshShrinkwrapReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(srcSc.Built, modelAnims)
	if err != nil {
		return MeshShrinkwrapReport{}, fmt.Errorf("meshshrinkwrap: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshShrinkwrapReport{}, fmt.Errorf("meshshrinkwrap: mkdir: %w", err)
	}
	if err := mshwWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshShrinkwrapReport{}, fmt.Errorf("meshshrinkwrap: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	rep.TargetPath = opts.TargetPath
	rep.HeightmapPath = opts.HeightmapPath
	return rep, nil
}

// --- Heightmap sampling ---

func mshwSampleHeightmapTarget(orig [3]float64, grid []float64, w, h int, initMin, initMax [3]float64, opts MeshShrinkwrapOptions) [3]float64 {
	var u, v float64
	if opts.TerrainSize > 0 {
		half := opts.TerrainSize * 0.5
		u = (orig[0] + half) / opts.TerrainSize
		v = (orig[2] + half) / opts.TerrainSize
		if opts.TerrainSizeZ > 0 {
			v = (orig[2] + opts.TerrainSizeZ*0.5) / opts.TerrainSizeZ
		}
	} else {
		spanX := initMax[0] - initMin[0]
		spanZ := initMax[2] - initMin[2]
		if spanX > mshwEps {
			u = (orig[0] - initMin[0]) / spanX
		} else {
			u = 0.5
		}
		if spanZ > mshwEps {
			v = (orig[2] - initMin[2]) / spanZ
		} else {
			v = 0.5
		}
	}

	elev := mshwSampleBilinear(grid, w, h, u, v) * opts.TerrainHeight
	targetY := elev + opts.Offset
	if opts.PreserveHeight {
		localH := orig[1] - initMin[1]
		targetY = elev + localH + opts.Offset
	}
	return [3]float64{orig[0], targetY, orig[2]}
}

func mshwLoadPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("meshshrinkwrap: open heightmap %s: %w", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("meshshrinkwrap: decode png %s: %w", path, err)
	}
	return img, nil
}

func mshwExtractLumaGrid(img image.Image) ([]float64, int, int) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	grid := make([]float64, w*h)
	if src, ok := img.(interface{ NormalizedAt(x, y int) float64 }); ok {
		for y := range h {
			for x := range w {
				grid[y*w+x] = src.NormalizedAt(b.Min.X+x, b.Min.Y+y)
			}
		}
		return grid, w, h
	}
	const inv65535 = 1.0 / 65535.0
	for y := range h {
		row := y * w
		sy := b.Min.Y + y
		for x := range w {
			c := color.NRGBA64Model.Convert(img.At(b.Min.X+x, sy)).(color.NRGBA64)
			r := float64(c.R) * inv65535
			g := float64(c.G) * inv65535
			bl := float64(c.B) * inv65535
			grid[row+x] = 0.2126*r + 0.7152*g + 0.0722*bl
		}
	}
	return grid, w, h
}

func mshwSampleBilinear(grid []float64, w, h int, u, v float64) float64 {
	if !mshwIsFiniteFloat(u) {
		u = 0
	}
	if !mshwIsFiniteFloat(v) {
		v = 0
	}
	u = mshwClamp01(u)
	v = mshwClamp01(v)

	fx := u * float64(w-1)
	fy := v * float64(h-1)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	x1 := x0 + 1
	if x0 >= w-1 {
		x0 = w - 1
		x1 = w - 1
		tx = 0
	}
	y1 := y0 + 1
	if y0 >= h-1 {
		y0 = h - 1
		y1 = h - 1
		ty = 0
	}

	c00 := grid[y0*w+x0]
	c10 := grid[y0*w+x1]
	c01 := grid[y1*w+x0]
	c11 := grid[y1*w+x1]

	top := c00*(1-tx) + c10*tx
	bot := c01*(1-tx) + c11*tx
	return top*(1-ty) + bot*ty
}

// --- BVH and exact triangle geometry ---

type MshwTri struct {
	V0, V1, V2 [3]float64 `json:"-" yaml:"-" xml:"-"`
	Normal     [3]float64
	MinB, MaxB [3]float64 `json:"-" yaml:"-" xml:"-"`
	Centroid   [3]float64
}

type mshwBVHNode struct {
	MinB, MaxB [3]float64 `json:"-" yaml:"-" xml:"-"`
	Left       int        `json:"-" yaml:"-" xml:"-"`
	Right      int
	Start      int
	Count      int `json:"-" yaml:"-" xml:"-"`
}

type MshwBVH struct {
	Tris   []MshwTri     `json:"-" yaml:"-" xml:"-"`
	TriIdx []int         `json:"-" yaml:"-" xml:"-"`
	Nodes  []mshwBVHNode `json:"-" yaml:"-" xml:"-"`
}

func mshwCollectTargetTriangles(target *scenemodel.Built) []MshwTri {
	ident := math3d.Mat4Identity()
	tris := make([]MshwTri, 0)
	for _, d := range target.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mshwNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			idxTris := mshwExtractTriangles(m)
			for _, it := range idxTris {
				p0 := m.Positions[it[0]]
				p1 := m.Positions[it[1]]
				p2 := m.Positions[it[2]]
				if !isIdent {
					p0 = wm.TransformPoint(p0)
					p1 = wm.TransformPoint(p1)
					p2 = wm.TransformPoint(p2)
				}
				v0 := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
				v1 := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
				v2 := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
				nrm, area := mshwTriangleNormalArea(v0, v1, v2)
				if area <= 0 {
					continue
				}
				minB := [3]float64{
					min(v0[0], min(v1[0], v2[0])),
					min(v0[1], min(v1[1], v2[1])),
					min(v0[2], min(v1[2], v2[2])),
				}
				maxB := [3]float64{
					max(v0[0], max(v1[0], v2[0])),
					max(v0[1], max(v1[1], v2[1])),
					max(v0[2], max(v1[2], v2[2])),
				}
				centroid := [3]float64{
					(v0[0] + v1[0] + v2[0]) / 3.0,
					(v0[1] + v1[1] + v2[1]) / 3.0,
					(v0[2] + v1[2] + v2[2]) / 3.0,
				}
				tris = append(tris, MshwTri{
					V0:       v0,
					V1:       v1,
					V2:       v2,
					Normal:   nrm,
					MinB:     minB,
					MaxB:     maxB,
					Centroid: centroid,
				})
			}
		}
	}
	return tris
}

func MshwBuildBVH(tris []MshwTri) *MshwBVH {
	n := len(tris)
	idx := make([]int, n)
	for i := range n {
		idx[i] = i
	}
	b := &MshwBVH{
		Tris:   tris,
		TriIdx: idx,
		Nodes:  make([]mshwBVHNode, 0, max(1, 2*n/mshwLeafMax)),
	}
	b.BuildNode(0, n)
	return b
}

func (b *MshwBVH) BuildNode(start, count int) int {
	nodeIdx := len(b.Nodes)
	b.Nodes = append(b.Nodes, mshwBVHNode{Left: -1, Right: -1})

	first := b.Tris[b.TriIdx[start]]
	minB, maxB := first.MinB, first.MaxB
	cMin, cMax := first.Centroid, first.Centroid
	for i := start + 1; i < start+count; i++ {
		t := b.Tris[b.TriIdx[i]]
		for k := range 3 {
			minB[k] = min(minB[k], t.MinB[k])
			maxB[k] = max(maxB[k], t.MaxB[k])
			cMin[k] = min(cMin[k], t.Centroid[k])
			cMax[k] = max(cMax[k], t.Centroid[k])
		}
	}
	b.Nodes[nodeIdx].MinB = minB
	b.Nodes[nodeIdx].MaxB = maxB

	if count <= mshwLeafMax {
		b.Nodes[nodeIdx].Start = start
		b.Nodes[nodeIdx].Count = count
		return nodeIdx
	}

	// Pick longest centroid extent axis.
	axis := 0
	extX := cMax[0] - cMin[0]
	extY := cMax[1] - cMin[1]
	extZ := cMax[2] - cMin[2]
	if extY > extX && extY >= extZ {
		axis = 1
	} else if extZ > extX && extZ > extY {
		axis = 2
	}

	sub := b.TriIdx[start : start+count]
	sort.Slice(sub, func(i, j int) bool {
		ci := b.Tris[sub[i]].Centroid[axis]
		cj := b.Tris[sub[j]].Centroid[axis]
		if ci != cj {
			return ci < cj
		}
		return sub[i] < sub[j]
	})

	mid := count / 2
	leftIdx := b.BuildNode(start, mid)
	rightIdx := b.BuildNode(start+mid, count-mid)
	b.Nodes[nodeIdx].Left = leftIdx
	b.Nodes[nodeIdx].Right = rightIdx
	return nodeIdx
}

func MshwNearestPointBVH(b *MshwBVH, p [3]float64) ([3]float64, [3]float64, bool) {
	if b == nil || len(b.Nodes) == 0 {
		return [3]float64{}, [3]float64{}, false
	}
	bestDistSq := math.Inf(1)
	var bestPt, bestNorm [3]float64
	found := false

	var stack [128]int
	sp := 0
	stack[sp] = 0
	sp++

	for sp > 0 {
		sp--
		ni := stack[sp]
		node := b.Nodes[ni]
		if mshwPointAABBDistSq(p, node.MinB, node.MaxB) >= bestDistSq {
			continue
		}
		if node.Count > 0 {
			for i := node.Start; i < node.Start+node.Count; i++ {
				tri := b.Tris[b.TriIdx[i]]
				cp, dSq := mshwClosestPointOnTri(p, tri.V0, tri.V1, tri.V2)
				if dSq < bestDistSq {
					bestDistSq = dSq
					bestPt = cp
					bestNorm = tri.Normal
					found = true
				}
			}
			continue
		}
		dL := mshwPointAABBDistSq(p, b.Nodes[node.Left].MinB, b.Nodes[node.Left].MaxB)
		dR := mshwPointAABBDistSq(p, b.Nodes[node.Right].MinB, b.Nodes[node.Right].MaxB)
		if dL < dR {
			if dR < bestDistSq {
				stack[sp] = node.Right
				sp++
			}
			if dL < bestDistSq {
				stack[sp] = node.Left
				sp++
			}
		} else {
			if dL < bestDistSq {
				stack[sp] = node.Left
				sp++
			}
			if dR < bestDistSq {
				stack[sp] = node.Right
				sp++
			}
		}
	}

	return bestPt, bestNorm, found
}

// mshwProjectRayBVH casts rays along negDir (-axis) and posDir (+axis) and returns
// the closest intersection point (preferring negDir on exact ties).
func mshwProjectRayBVH(b *MshwBVH, orig, negDir, posDir [3]float64) ([3]float64, bool) {
	tNeg, okNeg := mshwRaycastBVH(b, orig, negDir)
	tPos, okPos := mshwRaycastBVH(b, orig, posDir)
	if !okNeg && !okPos {
		return [3]float64{}, false
	}
	if okNeg && (!okPos || tNeg <= tPos) {
		return [3]float64{
			orig[0] + negDir[0]*tNeg,
			orig[1] + negDir[1]*tNeg,
			orig[2] + negDir[2]*tNeg,
		}, true
	}
	return [3]float64{
		orig[0] + posDir[0]*tPos,
		orig[1] + posDir[1]*tPos,
		orig[2] + posDir[2]*tPos,
	}, true
}

func mshwRaycastBVH(b *MshwBVH, orig, dir [3]float64) (float64, bool) {
	if b == nil || len(b.Nodes) == 0 {
		return 0, false
	}
	bestT := math.Inf(1)
	found := false

	var stack [128]int
	sp := 0
	stack[sp] = 0
	sp++

	for sp > 0 {
		sp--
		ni := stack[sp]
		node := b.Nodes[ni]
		if _, ok := MshwRayAABB(orig, dir, node.MinB, node.MaxB, bestT); !ok {
			continue
		}
		if node.Count > 0 {
			for i := node.Start; i < node.Start+node.Count; i++ {
				tri := b.Tris[b.TriIdx[i]]
				if tHit, ok := MshwRayTri(orig, dir, tri); ok && tHit < bestT {
					bestT = tHit
					found = true
				}
			}
			continue
		}
		tL, okL := MshwRayAABB(orig, dir, b.Nodes[node.Left].MinB, b.Nodes[node.Left].MaxB, bestT)
		tR, okR := MshwRayAABB(orig, dir, b.Nodes[node.Right].MinB, b.Nodes[node.Right].MaxB, bestT)
		if okL && okR {
			if tL < tR {
				stack[sp] = node.Right
				sp++
				stack[sp] = node.Left
				sp++
			} else {
				stack[sp] = node.Left
				sp++
				stack[sp] = node.Right
				sp++
			}
		} else if okL {
			stack[sp] = node.Left
			sp++
		} else if okR {
			stack[sp] = node.Right
			sp++
		}
	}
	return bestT, found
}

func mshwPointAABBDistSq(p, minB, maxB [3]float64) float64 {
	var dSq float64
	for k := range 3 {
		if p[k] < minB[k] {
			d := minB[k] - p[k]
			dSq += d * d
		} else if p[k] > maxB[k] {
			d := p[k] - maxB[k]
			dSq += d * d
		}
	}
	return dSq
}

func MshwRayAABB(orig, dir, minB, maxB [3]float64, maxT float64) (float64, bool) {
	tMin := 0.0
	tMax := maxT
	for k := range 3 {
		if math.Abs(dir[k]) < mshwEps {
			if orig[k] < minB[k]-mshwBaryEps || orig[k] > maxB[k]+mshwBaryEps {
				return 0, false
			}
			continue
		}
		invD := 1.0 / dir[k]
		t0 := (minB[k] - orig[k]) * invD
		t1 := (maxB[k] - orig[k]) * invD
		if t0 > t1 {
			t0, t1 = t1, t0
		}
		if t0 > tMin {
			tMin = t0
		}
		if t1 < tMax {
			tMax = t1
		}
		if tMax < tMin {
			return 0, false
		}
	}
	return tMin, true
}

// mshwRayTri performs double-sided Möller-Trumbore ray-triangle intersection.
func MshwRayTri(orig, dir [3]float64, tri MshwTri) (float64, bool) {
	e1 := mshwSub3(tri.V1, tri.V0)
	e2 := mshwSub3(tri.V2, tri.V0)
	h := mshwCross3(dir, e2)
	a := mshwDot3(e1, h)
	if math.Abs(a) < mshwEps {
		return 0, false
	}
	f := 1.0 / a
	s := mshwSub3(orig, tri.V0)
	u := f * mshwDot3(s, h)
	if u < -mshwBaryEps || u > 1.0+mshwBaryEps {
		return 0, false
	}
	q := mshwCross3(s, e1)
	v := f * mshwDot3(dir, q)
	if v < -mshwBaryEps || u+v > 1.0+mshwBaryEps {
		return 0, false
	}
	t := f * mshwDot3(e2, q)
	if t < -mshwBaryEps {
		return 0, false
	}
	if t < 0 {
		t = 0
	}
	return t, true
}

// mshwClosestPointOnTri computes the exact closest point on triangle (a, b, c)
// to point p using Voronoi region classification (Ericson, RTCD 5.1.5).
func mshwClosestPointOnTri(p, a, b, c [3]float64) ([3]float64, float64) {
	ab := mshwSub3(b, a)
	ac := mshwSub3(c, a)
	ap := mshwSub3(p, a)
	d1 := mshwDot3(ab, ap)
	d2 := mshwDot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a, mshwDistSq3(p, a)
	}

	bp := mshwSub3(p, b)
	d3 := mshwDot3(ab, bp)
	d4 := mshwDot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b, mshwDistSq3(p, b)
	}

	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		cp := [3]float64{a[0] + v*ab[0], a[1] + v*ab[1], a[2] + v*ab[2]}
		return cp, mshwDistSq3(p, cp)
	}

	cpVec := mshwSub3(p, c)
	d5 := mshwDot3(ab, cpVec)
	d6 := mshwDot3(ac, cpVec)
	if d6 >= 0 && d5 <= d6 {
		return c, mshwDistSq3(p, c)
	}

	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		cp := [3]float64{a[0] + w*ac[0], a[1] + w*ac[1], a[2] + w*ac[2]}
		return cp, mshwDistSq3(p, cp)
	}

	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		cp := [3]float64{
			b[0] + w*(c[0]-b[0]),
			b[1] + w*(c[1]-b[1]),
			b[2] + w*(c[2]-b[2]),
		}
		return cp, mshwDistSq3(p, cp)
	}

	denom := 1.0 / (va + vb + vc)
	v := vb * denom
	w := vc * denom
	cp := [3]float64{
		a[0] + ab[0]*v + ac[0]*w,
		a[1] + ab[1]*v + ac[1]*w,
		a[2] + ab[2]*v + ac[2]*w,
	}
	return cp, mshwDistSq3(p, cp)
}

// --- Scene loading, part collection, normals, and math utilities ---

func mshwLoadGLB(path string) (*sceneclothedit1.Scene, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("meshshrinkwrap: resolve %s: %w", path, err)
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, fmt.Errorf("meshshrinkwrap: %w", err)
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absPath)), filepath.Base(absPath), scenecore2.ImportOptions{})
	if err != nil {
		return nil, fmt.Errorf("meshshrinkwrap: load %s: %w", path, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, fmt.Errorf("meshshrinkwrap: load %s: %s", path, d.Message)
			}
		}
		return nil, fmt.Errorf("meshshrinkwrap: load %s: empty scene", path)
	}
	return sc, nil
}

func mshwCollectSourceParts(b *scenemodel.Built) ([]mshwPartRef, int) {
	ident := math3d.Mat4Identity()
	refs := make([]mshwPartRef, 0)
	primaryPrims := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mshwNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		invM3 := math3d.Mat3Identity()
		if !isIdent {
			if inv, ok := wm.Mat3().Inverse(); ok {
				invM3 = inv
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			primaryPrims++
			needTan := len(p.Mesh.Tangents) == len(p.Mesh.Positions) && len(p.Mesh.Tangents) > 0
			refs = append(refs, mshwPartRef{
				mesh:        &p.Mesh,
				wm:          wm,
				invM3:       invM3,
				isIdentity:  isIdent,
				isLOD:       false,
				needTangent: needTan,
			})
			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				lodNeedTan := len(lod.Mesh.Tangents) == len(lod.Mesh.Positions) && len(lod.Mesh.Tangents) > 0
				refs = append(refs, mshwPartRef{
					mesh:        &lod.Mesh,
					wm:          wm,
					invM3:       invM3,
					isIdentity:  isIdent,
					isLOD:       true,
					needTangent: lodNeedTan,
				})
			}
		}
	}
	return refs, primaryPrims
}

func mshwAxisVector(axis string) (int, [3]float64) {
	switch axis {
	case "x":
		return 0, [3]float64{1, 0, 0}
	case "z":
		return 2, [3]float64{0, 0, 1}
	default:
		return 1, [3]float64{0, 1, 0}
	}
}

func mshwNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mshwExtractTriangles(m *render3d.Mesh) [][3]int {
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

func mshwTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1 := mshwSub3(p1, p0)
	e2 := mshwSub3(p2, p0)
	c := mshwCross3(e1, e2)
	l := math.Sqrt(c[0]*c[0] + c[1]*c[1] + c[2]*c[2])
	if l <= mshwEps || !mshwIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{c[0] / l, c[1] / l, c[2] / l}, 0.5 * l
}

func mshwCornerAngle(a, b, c [3]float64) float64 {
	u := mshwSub3(b, a)
	v := mshwSub3(c, a)
	lu := math.Sqrt(mshwDot3(u, u))
	lv := math.Sqrt(mshwDot3(v, v))
	if lu <= mshwEps || lv <= mshwEps {
		return 0
	}
	dot := mshwDot3(u, v) / (lu * lv)
	if dot < -1 {
		dot = -1
	} else if dot > 1 {
		dot = 1
	}
	return math.Acos(dot)
}

type mshwPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

func mshwQuantizePos(x, y, z float64) mshwPosKey {
	return mshwPosKey{
		X: int64(math.Round(x * mshwWeldScale)),
		Y: int64(math.Round(y * mshwWeldScale)),
		Z: int64(math.Round(z * mshwWeldScale)),
	}
}

func MshwRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mshwExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mshwPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mshwQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		if sid, ok := keyToSpatial[key]; ok {
			vertToSpatial[i] = sid
		} else {
			keyToSpatial[key] = nextSpatial
			vertToSpatial[i] = nextSpatial
			nextSpatial++
		}
	}

	acc := make([][3]float64, nextSpatial)
	fallback := make([][3]float64, nextSpatial)
	hasFallback := make([]bool, nextSpatial)

	for _, tri := range tris {
		p0 := [3]float64{float64(m.Positions[tri[0]].X), float64(m.Positions[tri[0]].Y), float64(m.Positions[tri[0]].Z)}
		p1 := [3]float64{float64(m.Positions[tri[1]].X), float64(m.Positions[tri[1]].Y), float64(m.Positions[tri[1]].Z)}
		p2 := [3]float64{float64(m.Positions[tri[2]].X), float64(m.Positions[tri[2]].Y), float64(m.Positions[tri[2]].Z)}
		fn, area := mshwTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mshwCornerAngle(p0, p1, p2),
			mshwCornerAngle(p1, p2, p0),
			mshwCornerAngle(p2, p0, p1),
		}
		for c := range 3 {
			s := vertToSpatial[tri[c]]
			w := area * angles[c]
			if w <= 1e-18 {
				w = angles[c]
			}
			if w <= 1e-18 {
				w = area
			}
			acc[s][0] += fn[0] * w
			acc[s][1] += fn[1] * w
			acc[s][2] += fn[2] * w
			if !hasFallback[s] {
				fallback[s] = fn
				hasFallback[s] = true
			}
		}
	}

	groupNorm := make([]math3d.Vec3, nextSpatial)
	for s := range nextSpatial {
		sx, sy, sz := acc[s][0], acc[s][1], acc[s][2]
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mshwEps {
			groupNorm[s] = math3d.Vec3{
				X: mshwCleanZero32(float32(sx / l)),
				Y: mshwCleanZero32(float32(sy / l)),
				Z: mshwCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mshwCleanZero32(float32(fn[0])),
				Y: mshwCleanZero32(float32(fn[1])),
				Z: mshwCleanZero32(float32(fn[2])),
			}
		} else {
			groupNorm[s] = math3d.Vec3{Y: 1}
		}
	}

	outNorm := make([]math3d.Vec3, n)
	for i := range n {
		outNorm[i] = groupNorm[vertToSpatial[i]]
	}
	m.Normals = outNorm
}

func MshwRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		_ = authorcore.GenerateGLTFAwareTangents(m)
	}
}

func mshwSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mshwDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mshwCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mshwDistSq3(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func mshwClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mshwIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mshwIsFiniteVec3(v math3d.Vec3) bool {
	return mshwIsFiniteFloat(float64(v.X)) &&
		mshwIsFiniteFloat(float64(v.Y)) &&
		mshwIsFiniteFloat(float64(v.Z))
}

func mshwCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mshwCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mshwCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mshwCleanZero64(v[0]),
		mshwCleanZero64(v[1]),
		mshwCleanZero64(v[2]),
	}
}

func mshwIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mshwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshshrinkwrap-*.tmp")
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
