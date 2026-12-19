package authorcore

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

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
	mdspDefaultStrength  = 0.1
	mdspDefaultMidlevel  = 0.5
	mdspDefaultDirection = "normal"
	mdspDefaultChannel   = "luma"
	mdspDefaultUVScale   = 1.0
	mdspWeldScale        = 1e5
	mdspEps              = 1e-12
)

// MeshDisplaceOptions configures DisplaceMeshBuilt and DisplaceMeshGLB.
type MeshDisplaceOptions struct {
	// MapPath is the path to a PNG heightmap image (used by DisplaceMeshGLB).
	MapPath string
	// Strength is the signed displacement scale in metres (default 0.1; negative carves inward).
	Strength float64
	// Midlevel is the texture value in [0, 1] producing zero displacement (default 0.5).
	Midlevel float64
	// Direction selects the displacement vector: "normal" (default), "x", "y", or "z".
	Direction string
	// Channel selects the heightmap channel to sample: "luma" (default), "r", "g", "b", or "a".
	Channel string
	// UVScale is the UV tiling scale multiplier (> 0, default 1.0).
	UVScale float64
	// Wrap tiles UVs modulo 1.0 when true (default true), or clamps to [0, 1] when false.
	Wrap bool
	// PinBorders locks open boundary edges to zero displacement so tiled patches stay stitched (default false).
	PinBorders bool
	// RecomputeNormals recomputes smooth vertex normals (and refreshes tangents when present) after displacement (default true).
	RecomputeNormals bool
}

// DefaultMeshDisplaceOptions returns the default texture displacement modifier options.
func DefaultMeshDisplaceOptions() MeshDisplaceOptions {
	return MeshDisplaceOptions{
		Strength:         mdspDefaultStrength,
		Midlevel:         mdspDefaultMidlevel,
		Direction:        mdspDefaultDirection,
		Channel:          mdspDefaultChannel,
		UVScale:          mdspDefaultUVScale,
		Wrap:             true,
		PinBorders:       false,
		RecomputeNormals: true,
	}
}

// ParseMeshDisplaceDirection validates and canonicalizes a displacement direction name.
func ParseMeshDisplaceDirection(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "normal":
		return "normal", nil
	case "x":
		return "x", nil
	case "y":
		return "y", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("unknown direction %q (want normal, x, y, or z)", s)
	}
}

// ParseMeshDisplaceChannel validates and canonicalizes a heightmap channel name.
func ParseMeshDisplaceChannel(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "luma":
		return "luma", nil
	case "r":
		return "r", nil
	case "g":
		return "g", nil
	case "b":
		return "b", nil
	case "a":
		return "a", nil
	default:
		return "", fmt.Errorf("unknown channel %q (want luma, r, g, b, or a)", s)
	}
}

// MeshDisplaceReport summarizes a DisplaceMeshBuilt or DisplaceMeshGLB run.
type MeshDisplaceReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	MapPath             string     `json:"mapPath,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	VerticesPinned      int        `json:"verticesPinned"`
	Direction           string     `json:"direction"`
	Channel             string     `json:"channel,omitempty"`
	Strength            float64    `json:"strength"`
	Midlevel            float64    `json:"midlevel"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	MeanDisplacement    float64    `json:"meanDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

func mdspNormalizeOptions(o *MeshDisplaceOptions) error {
	if !mdspIsFiniteFloat(o.Strength) {
		return fmt.Errorf("meshdisplace: strength must be finite, got %v", o.Strength)
	}
	if !mdspIsFiniteFloat(o.Midlevel) || o.Midlevel < 0 || o.Midlevel > 1 {
		return fmt.Errorf("meshdisplace: midlevel must be in [0, 1], got %v", o.Midlevel)
	}
	dir, err := ParseMeshDisplaceDirection(o.Direction)
	if err != nil {
		return fmt.Errorf("meshdisplace: %w", err)
	}
	o.Direction = dir

	ch, err := ParseMeshDisplaceChannel(o.Channel)
	if err != nil {
		return fmt.Errorf("meshdisplace: %w", err)
	}
	o.Channel = ch

	if !mdspIsFiniteFloat(o.UVScale) || o.UVScale <= 0 {
		return fmt.Errorf("meshdisplace: uv-scale must be finite and > 0, got %v", o.UVScale)
	}
	return nil
}

type mdspPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mdspEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mdspPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	normalM3    math3d.Mat3
	isIdentity  bool
	isLOD       bool
	spatialIDs  []int
	worldPos    [][3]float64
	needTangent bool
}

// DisplaceMeshBuilt displaces all visible drawable parts in b in place by
// bilinearly sampling heightImg at each vertex's UV coordinates (falling back
// to normalized XZ planar UVs when TEXCOORD_0 is absent). Displacements are
// averaged across seam-welded coincident vertices so UV seams never crack open.
func DisplaceMeshBuilt(b *scenemodel.Built, heightImg image.Image, opts MeshDisplaceOptions) (MeshDisplaceReport, error) {
	if b == nil {
		return MeshDisplaceReport{}, errors.New("meshdisplace: nil built scene")
	}
	if heightImg == nil {
		return MeshDisplaceReport{}, errors.New("meshdisplace: nil heightmap image")
	}
	bounds := heightImg.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return MeshDisplaceReport{}, errors.New("meshdisplace: empty heightmap image")
	}
	if err := mdspNormalizeOptions(&opts); err != nil {
		return MeshDisplaceReport{}, err
	}

	rep := MeshDisplaceReport{
		Direction: opts.Direction,
		Channel:   opts.Channel,
		Strength:  mdspCleanZero64(opts.Strength),
		Midlevel:  mdspCleanZero64(opts.Midlevel),
	}

	ident := math3d.Mat4Identity()
	refs := make([]mdspPartRef, 0)
	primaryPrims := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mdspNodeVisible(d.Node) {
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
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			primaryPrims++
			needTan := len(p.Mesh.Tangents) == len(p.Mesh.Positions) && len(p.Mesh.Tangents) > 0
			refs = append(refs, mdspPartRef{
				mesh:        &p.Mesh,
				wm:          wm,
				invM3:       invM3,
				normalM3:    normalM3,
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
				refs = append(refs, mdspPartRef{
					mesh:        &lod.Mesh,
					wm:          wm,
					invM3:       invM3,
					normalM3:    normalM3,
					isIdentity:  isIdent,
					isLOD:       true,
					needTangent: lodNeedTan,
				})
			}
		}
	}

	rep.PrimitivesProcessed = primaryPrims
	if len(refs) == 0 {
		return rep, nil
	}

	// Pass 1: group vertices globally by 1e-5 quantized world position so UV splits stay welded,
	// and compute XZ bounds for fallback planar UVs.
	keyToSpatial := make(map[mdspPosKey]int)
	numSpatial := 0
	var initMin, initMax [3]float64
	hasInitBounds := false

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		n := len(m.Positions)
		ref.spatialIDs = make([]int, n)
		ref.worldPos = make([][3]float64, n)

		for i, pos := range m.Positions {
			wp := pos
			if !ref.isIdentity {
				wp = ref.wm.TransformPoint(pos)
			}
			wx, wy, wz := float64(wp.X), float64(wp.Y), float64(wp.Z)
			ref.worldPos[i] = [3]float64{wx, wy, wz}

			key := mdspQuantizePos(wx, wy, wz)
			sid, ok := keyToSpatial[key]
			if !ok {
				sid = numSpatial
				keyToSpatial[key] = sid
				numSpatial++
			}
			ref.spatialIDs[i] = sid

			if !ref.isLOD && mdspIsFiniteVec3(wp) {
				mdspIncludeBounds([3]float64{wx, wy, wz}, &initMin, &initMax, &hasInitBounds)
			}
		}
		if !ref.isLOD {
			rep.VerticesProcessed += n
		}
	}

	// Pass 2: detect open boundary edges for -pin-borders on seam-welded topology.
	spatialPinned := make([]bool, numSpatial)
	if opts.PinBorders {
		edgeCounts := make(map[mdspEdgeKey]int)
		for ri := range refs {
			ref := &refs[ri]
			if ref.isLOD {
				continue
			}
			tris := mdspExtractTriangles(ref.mesh)
			for _, tri := range tris {
				s0 := ref.spatialIDs[tri[0]]
				s1 := ref.spatialIDs[tri[1]]
				s2 := ref.spatialIDs[tri[2]]
				if s0 == s1 || s1 == s2 || s2 == s0 {
					continue
				}
				edgeCounts[mdspMakeEdgeKey(s0, s1)]++
				edgeCounts[mdspMakeEdgeKey(s1, s2)]++
				edgeCounts[mdspMakeEdgeKey(s2, s0)]++
			}
		}
		for ek, count := range edgeCounts {
			if count == 1 {
				spatialPinned[ek.A] = true
				spatialPinned[ek.B] = true
			}
		}
	}

	// Pass 3: compute welded world normals if displacing along normals.
	var weldedNormals [][3]float64
	if opts.Direction == "normal" {
		weldedNormals = mdspComputeWeldedNormals(refs, numSpatial)
	}

	// Pass 4: pre-extract selected channel into a flat float64 grid and sample per vertex,
	// averaging displacement across seam-welded coincident vertices.
	grid, imgW, imgH := mdspExtractChannelGrid(heightImg, opts.Channel)

	spanX := initMax[0] - initMin[0]
	spanZ := initMax[2] - initMin[2]

	primaryDispSum := make([]float64, numSpatial)
	primaryDispCount := make([]int, numSpatial)
	lodDispSum := make([]float64, numSpatial)
	lodDispCount := make([]int, numSpatial)

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		hasUV := len(m.UVs) == len(m.Positions)
		for i := range m.Positions {
			var u, v float64
			if hasUV {
				u = float64(m.UVs[i].X)
				v = float64(m.UVs[i].Y)
			} else {
				wp := ref.worldPos[i]
				if spanX > mdspEps {
					u = (wp[0] - initMin[0]) / spanX
				} else {
					u = 0.5
				}
				if spanZ > mdspEps {
					v = (wp[2] - initMin[2]) / spanZ
				} else {
					v = 0.5
				}
			}
			sample := mdspSampleBilinear(grid, imgW, imgH, u, v, opts.UVScale, opts.Wrap)
			disp := (sample - opts.Midlevel) * opts.Strength
			sid := ref.spatialIDs[i]
			if !ref.isLOD {
				primaryDispSum[sid] += disp
				primaryDispCount[sid]++
			} else {
				lodDispSum[sid] += disp
				lodDispCount[sid]++
			}
		}
	}

	spatialDelta := make([][3]float64, numSpatial)
	for sid := range numSpatial {
		if opts.PinBorders && spatialPinned[sid] {
			continue
		}
		var avgDisp float64
		if primaryDispCount[sid] > 0 {
			avgDisp = primaryDispSum[sid] / float64(primaryDispCount[sid])
		} else if lodDispCount[sid] > 0 {
			avgDisp = lodDispSum[sid] / float64(lodDispCount[sid])
		} else {
			continue
		}
		if avgDisp == 0 {
			continue
		}

		var dir [3]float64
		switch opts.Direction {
		case "normal":
			dir = weldedNormals[sid]
		case "x":
			dir = [3]float64{1, 0, 0}
		case "y":
			dir = [3]float64{0, 1, 0}
		case "z":
			dir = [3]float64{0, 0, 1}
		}
		spatialDelta[sid] = [3]float64{
			dir[0] * avgDisp,
			dir[1] * avgDisp,
			dir[2] * avgDisp,
		}
	}

	// Pass 5: apply welded displacements, optionally recompute normals, and collect bounds/metrics.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	var sumDisp, maxDisp float64
	dispCount := 0
	vertsPinned := 0

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh

		for i, sid := range ref.spatialIDs {
			if opts.PinBorders && spatialPinned[sid] {
				if !ref.isLOD {
					vertsPinned++
				}
				continue
			}
			deltaW := spatialDelta[sid]
			if deltaW[0] != 0 || deltaW[1] != 0 || deltaW[2] != 0 {
				var dlx, dly, dlz float64
				if ref.isIdentity {
					dlx, dly, dlz = deltaW[0], deltaW[1], deltaW[2]
				} else {
					dl := ref.invM3.MulVec3(math3d.Vec3{
						X: float32(deltaW[0]),
						Y: float32(deltaW[1]),
						Z: float32(deltaW[2]),
					})
					dlx, dly, dlz = float64(dl.X), float64(dl.Y), float64(dl.Z)
				}
				orig := m.Positions[i]
				m.Positions[i] = math3d.Vec3{
					X: mdspCleanZero32(float32(float64(orig.X) + dlx)),
					Y: mdspCleanZero32(float32(float64(orig.Y) + dly)),
					Z: mdspCleanZero32(float32(float64(orig.Z) + dlz)),
				}
			}
		}

		if opts.RecomputeNormals {
			mdspRecalcSmoothNormals(m)
			if ref.needTangent {
				mdspRefreshTangents(m)
			}
		}

		if !ref.isLOD {
			for i, pos := range m.Positions {
				wp := pos
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(pos)
				}
				if mdspIsFiniteVec3(wp) {
					w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					mdspIncludeBounds(w64, &finalMin, &finalMax, &hasFinalBounds)
					ow := ref.worldPos[i]
					dx, dy, dz := w64[0]-ow[0], w64[1]-ow[1], w64[2]-ow[2]
					dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
					sumDisp += dist
					if dist > maxDisp {
						maxDisp = dist
					}
					dispCount++
				}
			}
		}
	}

	rep.VerticesPinned = vertsPinned
	rep.MaxDisplacement = mdspCleanZero64(maxDisp)
	if dispCount > 0 {
		rep.MeanDisplacement = mdspCleanZero64(sumDisp / float64(dispCount))
	}
	if hasFinalBounds {
		rep.BoundsMin = mdspCleanVec3_64(finalMin)
		rep.BoundsMax = mdspCleanVec3_64(finalMax)
	}
	return rep, nil
}

// DisplaceMeshGLB loads inPath, decodes the PNG heightmap at opts.MapPath,
// applies seam-welded texture displacement, updates bounds and optionally
// recomputes normals, and writes the resulting GLB atomically to outPath.
func DisplaceMeshGLB(inPath, outPath string, opts MeshDisplaceOptions) (MeshDisplaceReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshDisplaceReport{}, errors.New("meshdisplace: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshDisplaceReport{}, errors.New("meshdisplace: output path is required")
	}
	if strings.TrimSpace(opts.MapPath) == "" {
		return MeshDisplaceReport{}, errors.New("meshdisplace: heightmap path is required")
	}
	if err := mdspNormalizeOptions(&opts); err != nil {
		return MeshDisplaceReport{}, err
	}

	heightImg, err := mdspLoadPNG(opts.MapPath)
	if err != nil {
		return MeshDisplaceReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshDisplaceReport{}, fmt.Errorf("meshdisplace: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshDisplaceReport{}, fmt.Errorf("meshdisplace: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshDisplaceReport{}, fmt.Errorf("meshdisplace: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshDisplaceReport{}, fmt.Errorf("meshdisplace: load %s: %s", inPath, d.Message)
			}
		}
		return MeshDisplaceReport{}, fmt.Errorf("meshdisplace: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := DisplaceMeshBuilt(sc.Built, heightImg, opts)
	if err != nil {
		return MeshDisplaceReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshDisplaceReport{}, fmt.Errorf("meshdisplace: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshDisplaceReport{}, fmt.Errorf("meshdisplace: mkdir: %w", err)
	}
	if err := mdspWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshDisplaceReport{}, fmt.Errorf("meshdisplace: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	rep.MapPath = opts.MapPath
	return rep, nil
}

// --- Heightmap loading and bilinear sampling ---

func mdspLoadPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("meshdisplace: open heightmap %s: %w", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("meshdisplace: decode png %s: %w", path, err)
	}
	return img, nil
}

func mdspExtractChannelGrid(img image.Image, channel string) ([]float64, int, int) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	grid := make([]float64, w*h)
	const inv65535 = 1.0 / 65535.0

	for y := range h {
		row := y * w
		sy := b.Min.Y + y
		for x := range w {
			c := color.NRGBA64Model.Convert(img.At(b.Min.X+x, sy)).(color.NRGBA64)
			var val float64
			switch channel {
			case "r":
				val = float64(c.R) * inv65535
			case "g":
				val = float64(c.G) * inv65535
			case "b":
				val = float64(c.B) * inv65535
			case "a":
				val = float64(c.A) * inv65535
			default: // "luma"
				r := float64(c.R) * inv65535
				g := float64(c.G) * inv65535
				bl := float64(c.B) * inv65535
				val = 0.2126*r + 0.7152*g + 0.0722*bl
			}
			grid[row+x] = val
		}
	}
	return grid, w, h
}

func mdspSampleBilinear(grid []float64, w, h int, u, v, uvScale float64, wrap bool) float64 {
	if !mdspIsFiniteFloat(u) {
		u = 0
	}
	if !mdspIsFiniteFloat(v) {
		v = 0
	}
	su := u * uvScale
	sv := v * uvScale

	var x0, x1, y0, y1 int
	var tx, ty float64

	if wrap {
		su = su - math.Floor(su)
		sv = sv - math.Floor(sv)
		fx := su * float64(w)
		fy := sv * float64(h)
		ix := int(math.Floor(fx))
		iy := int(math.Floor(fy))
		tx = fx - float64(ix)
		ty = fy - float64(iy)
		x0 = ((ix % w) + w) % w
		x1 = (x0 + 1) % w
		y0 = ((iy % h) + h) % h
		y1 = (y0 + 1) % h
	} else {
		su = mdspClamp01(su)
		sv = mdspClamp01(sv)
		fx := su * float64(w-1)
		fy := sv * float64(h-1)
		x0 = int(math.Floor(fx))
		y0 = int(math.Floor(fy))
		tx = fx - float64(x0)
		ty = fy - float64(y0)
		if x0 >= w-1 {
			x0 = w - 1
			x1 = w - 1
			tx = 0
		} else {
			x1 = x0 + 1
		}
		if y0 >= h-1 {
			y0 = h - 1
			y1 = h - 1
			ty = 0
		} else {
			y1 = y0 + 1
		}
	}

	c00 := grid[y0*w+x0]
	c10 := grid[y0*w+x1]
	c01 := grid[y1*w+x0]
	c11 := grid[y1*w+x1]

	top := c00*(1-tx) + c10*tx
	bot := c01*(1-tx) + c11*tx
	return top*(1-ty) + bot*ty
}

func mdspClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// --- Welded normals, boundary edges, and geometry helpers ---

func mdspNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mdspQuantizePos(x, y, z float64) mdspPosKey {
	return mdspPosKey{
		X: int64(math.Round(x * mdspWeldScale)),
		Y: int64(math.Round(y * mdspWeldScale)),
		Z: int64(math.Round(z * mdspWeldScale)),
	}
}

func mdspMakeEdgeKey(a, b int) mdspEdgeKey {
	if a < b {
		return mdspEdgeKey{A: a, B: b}
	}
	return mdspEdgeKey{A: b, B: a}
}

func mdspExtractTriangles(m *render3d.Mesh) [][3]int {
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

func mdspTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mdspEps || !mdspIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mdspCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mdspEps || lv <= mdspEps {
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

func mdspComputeWeldedNormals(refs []mdspPartRef, numSpatial int) [][3]float64 {
	acc := make([][3]float64, numSpatial)
	fallback := make([][3]float64, numSpatial)
	hasFallback := make([]bool, numSpatial)

	for ri := range refs {
		ref := &refs[ri]
		if ref.isLOD {
			continue
		}
		tris := mdspExtractTriangles(ref.mesh)
		for _, tri := range tris {
			p0 := ref.worldPos[tri[0]]
			p1 := ref.worldPos[tri[1]]
			p2 := ref.worldPos[tri[2]]
			fn, area := mdspTriangleNormalArea(p0, p1, p2)
			if area <= 0 {
				continue
			}
			angles := [3]float64{
				mdspCornerAngle(p0, p1, p2),
				mdspCornerAngle(p1, p2, p0),
				mdspCornerAngle(p2, p0, p1),
			}
			for c := range 3 {
				sid := ref.spatialIDs[tri[c]]
				w := area * angles[c]
				if w <= 1e-18 {
					w = angles[c]
				}
				if w <= 1e-18 {
					w = area
				}
				acc[sid][0] += fn[0] * w
				acc[sid][1] += fn[1] * w
				acc[sid][2] += fn[2] * w
				if !hasFallback[sid] {
					fallback[sid] = fn
					hasFallback[sid] = true
				}
			}
		}
	}

	// Fallback to existing vertex normals for vertices without non-degenerate primary triangles.
	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		if len(m.Normals) != len(m.Positions) {
			continue
		}
		for i, nrm := range m.Normals {
			sid := ref.spatialIDs[i]
			if hasFallback[sid] {
				continue
			}
			wn := nrm
			if !ref.isIdentity {
				wn = ref.normalM3.MulVec3(nrm)
			}
			nx, ny, nz := float64(wn.X), float64(wn.Y), float64(wn.Z)
			if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > mdspEps {
				fallback[sid] = [3]float64{nx / l, ny / l, nz / l}
				hasFallback[sid] = true
			}
		}
	}

	normals := make([][3]float64, numSpatial)
	for sid := range numSpatial {
		a := acc[sid]
		if l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]); l > mdspEps {
			normals[sid] = [3]float64{a[0] / l, a[1] / l, a[2] / l}
		} else if hasFallback[sid] {
			normals[sid] = fallback[sid]
		} else {
			normals[sid] = [3]float64{0, 1, 0}
		}
	}
	return normals
}

func mdspRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mdspExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mdspPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mdspQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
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
		fn, area := mdspTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mdspCornerAngle(p0, p1, p2),
			mdspCornerAngle(p1, p2, p0),
			mdspCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mdspEps {
			groupNorm[s] = math3d.Vec3{
				X: mdspCleanZero32(float32(sx / l)),
				Y: mdspCleanZero32(float32(sy / l)),
				Z: mdspCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mdspCleanZero32(float32(fn[0])),
				Y: mdspCleanZero32(float32(fn[1])),
				Z: mdspCleanZero32(float32(fn[2])),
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

func mdspRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

func mdspIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mdspIsFiniteVec3(v math3d.Vec3) bool {
	return mdspIsFiniteFloat(float64(v.X)) &&
		mdspIsFiniteFloat(float64(v.Y)) &&
		mdspIsFiniteFloat(float64(v.Z))
}

func mdspCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mdspCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mdspCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mdspCleanZero64(v[0]),
		mdspCleanZero64(v[1]),
		mdspCleanZero64(v[2]),
	}
}

func mdspIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mdspWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshdisplace-*.tmp")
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
