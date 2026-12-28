package authormeshcolorbake

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/voxwrite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultVoxelResolution is the default voxel grid resolution along the longest bounding axis.
	DefaultVoxelResolution = 32
	// MinVoxelResolution is the minimum allowed voxel grid resolution.
	MinVoxelResolution = 2
	// MaxVoxelResolution is the maximum allowed voxel grid resolution.
	MaxVoxelResolution = 256

	// MaxVoxelPalette is the maximum allowed quantized palette size.
	MaxVoxelPalette = 256
)

// VoxelizeOptions configures VoxelizeScene and VoxelizeBuilt.
type VoxelizeOptions struct {
	Resolution int
	// Cell, when > 0, is the voxel edge in metres and overrides Resolution; no axis may then exceed MaxVoxelResolution voxels.
	Cell    float64
	Solid   bool
	Greedy  bool
	Palette int
	BakedAO bool
	Name    string
}

// DefaultVoxelizeOptions returns the default voxelizer configuration.
func DefaultVoxelizeOptions() VoxelizeOptions {
	return VoxelizeOptions{
		Resolution: DefaultVoxelResolution,
		Solid:      true,
		Greedy:     true,
		Palette:    0,
		BakedAO:    false,
		Name:       "voxels",
	}
}

// VoxelBounds is a world-space axis-aligned bounding box for the voxelized mesh.
type VoxelBounds struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

// VoxelizeReport summarizes the voxelization, palette quantization, and greedy meshing results.
type VoxelizeReport struct {
	Resolution           int         `json:"resolution"`
	Solid                bool        `json:"solid"`
	Greedy               bool        `json:"greedy"`
	BakedAO              bool        `json:"bakedAO"`
	PaletteLimit         int         `json:"paletteLimit"`
	PaletteSize          int         `json:"paletteSize"`
	GridDims             [3]int      `json:"gridDims"`
	VoxelSize            float64     `json:"voxelSize"`
	VoxelCount           int         `json:"voxelCount"`
	SurfaceVoxelCount    int         `json:"surfaceVoxelCount"`
	InteriorVoxelCount   int         `json:"interiorVoxelCount"`
	NaiveQuads           int         `json:"naiveQuads"`
	NaiveTriangles       int         `json:"naiveTriangles"`
	VisibleQuads         int         `json:"visibleQuads"`
	VisibleTriangles     int         `json:"visibleTriangles"`
	OutputQuads          int         `json:"outputQuads"`
	OutputTriangles      int         `json:"outputTriangles"`
	OutputVertices       int         `json:"outputVertices"`
	QuadReductionPercent float64     `json:"quadReductionPercent"`
	TriReductionPercent  float64     `json:"triReductionPercent"`
	Bounds               VoxelBounds `json:"bounds"`
}

// VoxelizeResult holds the voxelized scene and its deterministic statistics report.
type VoxelizeResult struct {
	Built  *scenemodel.Built
	Report VoxelizeReport
	// grid and palette are the voxels Built was meshed from, for VoxGrid.
	grid    *voxelArtGrid
	palette []voxelRGB
}

func normalizeVoxelizeOptions(opts VoxelizeOptions) (VoxelizeOptions, error) {
	if opts.Resolution == 0 {
		opts.Resolution = DefaultVoxelResolution
	}
	if opts.Resolution < MinVoxelResolution || opts.Resolution > MaxVoxelResolution {
		return VoxelizeOptions{}, fmt.Errorf("voxelize: resolution must be between %d and %d, got %d", MinVoxelResolution, MaxVoxelResolution, opts.Resolution)
	}
	if math.IsNaN(opts.Cell) || math.IsInf(opts.Cell, 0) || opts.Cell < 0 {
		return VoxelizeOptions{}, fmt.Errorf("voxelize: cell must be finite and >= 0, got %v", opts.Cell)
	}
	if opts.Palette < 0 || opts.Palette > MaxVoxelPalette {
		return VoxelizeOptions{}, fmt.Errorf("voxelize: palette must be between 0 and %d, got %d", MaxVoxelPalette, opts.Palette)
	}
	opts.Name = sanitizeVoxelNodeName(opts.Name)
	return opts, nil
}

func sanitizeVoxelNodeName(s string) string {
	var b strings.Builder
	prevUnder := false
	for _, r := range strings.TrimSpace(s) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevUnder = false
		case !prevUnder && b.Len() > 0:
			b.WriteByte('_')
			prevUnder = true
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "voxels"
	}
	return out
}

// VoxelizeScene converts all visible geometry in sc into a greedy-meshed voxel art scene.
func VoxelizeScene(sc *sceneclothedit1.Scene, opts VoxelizeOptions) (*VoxelizeResult, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("voxelize: scene has no built geometry")
	}
	return VoxelizeBuilt(sc.Built, opts)
}

// VoxelizeBuilt converts all visible drawables in built into a voxel art scene.
func VoxelizeBuilt(built *scenemodel.Built, opts VoxelizeOptions) (*VoxelizeResult, error) {
	opts, err := normalizeVoxelizeOptions(opts)
	if err != nil {
		return nil, err
	}
	if built == nil {
		return nil, errors.New("voxelize: built scene is nil")
	}

	tris, bb := extractVoxelTriangles(built)
	if len(tris) == 0 {
		return nil, errors.New("voxelize: input mesh has no triangles")
	}

	ext := bb.Max.Sub(bb.Min)
	longest := max(ext.X, ext.Y, ext.Z)
	if !(longest > 1e-12) {
		return nil, errors.New("voxelize: input mesh has degenerate bounding box")
	}

	cell := longest / float64(opts.Resolution)
	if opts.Cell > 0 {
		cell = opts.Cell
	}
	var dims [3]int
	var origin cadcore.Vec3
	center := bb.Min.Add(bb.Max).Scale(0.5)
	for a := range 3 {
		dims[a] = max(1, int(math.Ceil(ext.Axis(a)/cell-1e-9)))
		if dims[a] > MaxVoxelResolution {
			return nil, fmt.Errorf("voxelize: a %.6g m voxel needs %d voxels along axis %d, more than %d", cell, dims[a], a, MaxVoxelResolution)
		}
		origin.SetAxis(a, center.Axis(a)-float64(dims[a])*cell*0.5)
	}
	if opts.Cell > 0 {
		opts.Resolution = max(dims[0], dims[1], dims[2])
	}

	grid := newVoxelArtGrid(dims, origin, cell)
	rasterizeSurfaceVoxels(grid, tris)
	if grid.surfaceCount == 0 {
		return nil, errors.New("voxelize: voxelization produced no occupied voxels")
	}

	if opts.Solid {
		floodFillInteriorVoxels(grid)
	}

	palette := buildVoxelPalette(grid, opts.Palette)
	mesh, vcolors, visibleQuads, outputQuads := buildVoxelMesh(grid, palette, opts.Greedy, opts.BakedAO)

	nodeName := opts.Name
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, err
	}

	part := scenemodel.Part{
		Mesh:         mesh,
		MeshID:       1,
		MaterialID:   1,
		VertexColors: vcolors,
		Material: scenemodel.Material{
			Name:      "mat_" + nodeName,
			BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
			Roughness: 0.85,
			Metallic:  0.0,
		},
	}
	outBuilt := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	voxelCount := grid.surfaceCount + grid.interiorCount
	naiveQuads := voxelCount * 6
	naiveTris := naiveQuads * 2
	visibleTris := visibleQuads * 2
	outputTris := outputQuads * 2

	quadRed := 0.0
	triRed := 0.0
	if naiveQuads > 0 {
		quadRed = 100.0 * float64(naiveQuads-outputQuads) / float64(naiveQuads)
		triRed = 100.0 * float64(naiveTris-outputTris) / float64(naiveTris)
	}

	vbb := voxelOccupiedBounds(grid)

	report := VoxelizeReport{
		Resolution:           opts.Resolution,
		Solid:                opts.Solid,
		Greedy:               opts.Greedy,
		BakedAO:              opts.BakedAO,
		PaletteLimit:         opts.Palette,
		PaletteSize:          len(palette),
		GridDims:             dims,
		VoxelSize:            authormeshchest.Sig6(cell),
		VoxelCount:           voxelCount,
		SurfaceVoxelCount:    grid.surfaceCount,
		InteriorVoxelCount:   grid.interiorCount,
		NaiveQuads:           naiveQuads,
		NaiveTriangles:       naiveTris,
		VisibleQuads:         visibleQuads,
		VisibleTriangles:     visibleTris,
		OutputQuads:          outputQuads,
		OutputTriangles:      outputTris,
		OutputVertices:       len(mesh.Positions),
		QuadReductionPercent: authormeshchest.R6(quadRed),
		TriReductionPercent:  authormeshchest.R6(triRed),
		Bounds: VoxelBounds{
			Min: [3]float64{authormeshchest.R6(vbb.Min.X), authormeshchest.R6(vbb.Min.Y), authormeshchest.R6(vbb.Min.Z)},
			Max: [3]float64{authormeshchest.R6(vbb.Max.X), authormeshchest.R6(vbb.Max.Y), authormeshchest.R6(vbb.Max.Z)},
		},
	}

	return &VoxelizeResult{
		Built:   outBuilt,
		Report:  report,
		grid:    grid,
		palette: palette,
	}, nil
}

// EncodeVoxelGLB encodes a voxelized Built scene into a GLB binary with COLOR_0 and clean UVs.
func EncodeVoxelGLB(built *scenemodel.Built) ([]byte, error) {
	if built == nil || len(built.Drawables) == 0 {
		return nil, errors.New("voxelize glb: empty built scene")
	}
	return sceneexportglb.EncodeGLBFull(built, nil)
}

// VoxGrid returns the voxels for a MagicaVoxel .vox file: each surface voxel in its (palette-quantised) colour, turned from the mesh's linear colour to sRGB, and each interior voxel filled by -solid in the colour of the surface voxel a breadth-first walk from the surface reaches it from, which the mesh never shows. Baked AO shades the mesh only.
func (r *VoxelizeResult) VoxGrid() *voxwrite.Grid {
	g := r.grid
	out := &voxwrite.Grid{Size: g.dims, Cells: make([]int32, len(g.occ)), Swatches: make([]voxwrite.Swatch, len(r.palette))}
	for i, c := range r.palette {
		out.Swatches[i] = voxwrite.Swatch{
			R: scenesculpt.LinearToSRGBByte(float64(c.r) / 255),
			G: scenesculpt.LinearToSRGBByte(float64(c.g) / 255),
			B: scenesculpt.LinearToSRGBByte(float64(c.b) / 255),
		}
	}
	var queue []int
	for id, s := range g.surface {
		if s {
			out.Cells[id] = int32(g.palIdx[id]) + 1
			queue = append(queue, id)
		}
	}
	nx, ny := g.dims[0], g.dims[1]
	for head := 0; head < len(queue); head++ {
		id := queue[head]
		i, j, k := id%nx, (id/nx)%ny, id/(nx*ny)
		for _, n := range [6][3]int{{i - 1, j, k}, {i + 1, j, k}, {i, j - 1, k}, {i, j + 1, k}, {i, j, k - 1}, {i, j, k + 1}} {
			if !g.isOccupied(n[0], n[1], n[2]) {
				continue
			}
			nid := g.Idx(n[0], n[1], n[2])
			if out.Cells[nid] == 0 {
				out.Cells[nid] = out.Cells[id]
				queue = append(queue, nid)
			}
		}
	}
	return out
}

// --- Colored triangle extraction ---

type voxelInputTri struct {
	v     [3]cadcore.Vec3
	col   [3][3]float64
	uv    [3][2]float64
	hasUV bool
	tex   *image.NRGBA
}

func extractVoxelTriangles(built *scenemodel.Built) ([]voxelInputTri, cadcore.BBox) {
	bb := cadcore.EmptyBBox()
	var tris []voxelInputTri

	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !voxelNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			nVerts := len(m.Positions)
			if nVerts == 0 {
				continue
			}

			bc := p.Material.BaseColor
			baseR, baseG, baseB := float64(bc.X), float64(bc.Y), float64(bc.Z)
			if baseR == 0 && baseG == 0 && baseB == 0 && bc.W == 0 {
				baseR, baseG, baseB = 1, 1, 1
			}

			var tex *image.NRGBA
			uvs := sceneuvsets.Of(m, &p.Material, sceneuvsets.BaseColor)
			hasUV := len(uvs) == nVerts
			if hasUV && p.Material.BaseColorTexture != nil && p.Material.BaseColorTexture.Image != nil {
				tex = imageToNRGBA(p.Material.BaseColorTexture.Image)
			}

			wPos := make([]cadcore.Vec3, nVerts)
			vCol := make([][3]float64, nVerts)
			for i := range nVerts {
				wp := wm.TransformPoint(m.Positions[i])
				pt := cadcore.Vec3{X: float64(wp.X), Y: float64(wp.Y), Z: float64(wp.Z)}
				wPos[i] = pt
				bb.Expand(pt)

				vr, vg, vb := 1.0, 1.0, 1.0
				switch {
				case len(p.VertexColors) == nVerts:
					vr = float64(p.VertexColors[i].X)
					vg = float64(p.VertexColors[i].Y)
					vb = float64(p.VertexColors[i].Z)
				case len(m.LinearColors) == nVerts:
					vr = float64(m.LinearColors[i].X)
					vg = float64(m.LinearColors[i].Y)
					vb = float64(m.LinearColors[i].Z)
				case len(m.Colors) == nVerts:
					mc := uint32(m.Colors[i])
					vr = float64(uint8(mc>>24)) / 255.0
					vg = float64(uint8(mc>>16)) / 255.0
					vb = float64(uint8(mc>>8)) / 255.0
				}
				vCol[i] = [3]float64{
					voxelClamp01(baseR * vr),
					voxelClamp01(baseG * vg),
					voxelClamp01(baseB * vb),
				}
			}

			addTri := func(i0, i1, i2 int) {
				if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= nVerts || i1 >= nVerts || i2 >= nVerts {
					return
				}
				vt := voxelInputTri{
					v:     [3]cadcore.Vec3{wPos[i0], wPos[i1], wPos[i2]},
					col:   [3][3]float64{vCol[i0], vCol[i1], vCol[i2]},
					hasUV: hasUV,
					tex:   tex,
				}
				if hasUV {
					vt.uv = [3][2]float64{
						{float64(uvs[i0].X), float64(uvs[i0].Y)},
						{float64(uvs[i1].X), float64(uvs[i1].Y)},
						{float64(uvs[i2].X), float64(uvs[i2].Y)},
					}
				}
				tris = append(tris, vt)
			}

			if len(m.Indices) > 0 {
				for idx := 0; idx+2 < len(m.Indices); idx += 3 {
					addTri(int(m.Indices[idx]), int(m.Indices[idx+1]), int(m.Indices[idx+2]))
				}
			} else {
				for idx := 0; idx+2 < nVerts; idx += 3 {
					addTri(idx, idx+1, idx+2)
				}
			}
		}
	}
	return tris, bb
}

func voxelNodeChainVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

// --- Voxel grid & surface rasterization ---

type voxelRGB struct {
	r, g, b uint8
}

type voxelArtGrid struct {
	dims          [3]int
	origin        cadcore.Vec3
	cell          float64
	occ           []bool
	surface       []bool
	bestDistSq    []float64
	color         []voxelRGB
	palIdx        []uint16
	surfaceCount  int
	interiorCount int
}

func newVoxelArtGrid(dims [3]int, origin cadcore.Vec3, cell float64) *voxelArtGrid {
	total := dims[0] * dims[1] * dims[2]
	dist := make([]float64, total)
	for i := range dist {
		dist[i] = math.Inf(1)
	}
	return &voxelArtGrid{
		dims:       dims,
		origin:     origin,
		cell:       cell,
		occ:        make([]bool, total),
		surface:    make([]bool, total),
		bestDistSq: dist,
		color:      make([]voxelRGB, total),
		palIdx:     make([]uint16, total),
	}
}

func (g *voxelArtGrid) Idx(i, j, k int) int {
	return i + g.dims[0]*(j+g.dims[1]*k)
}

func (g *voxelArtGrid) isOccupied(i, j, k int) bool {
	if i < 0 || j < 0 || k < 0 || i >= g.dims[0] || j >= g.dims[1] || k >= g.dims[2] {
		return false
	}
	return g.occ[g.Idx(i, j, k)]
}

func (g *voxelArtGrid) Center(i, j, k int) cadcore.Vec3 {
	return cadcore.Vec3{
		X: g.origin.X + (float64(i)+0.5)*g.cell,
		Y: g.origin.Y + (float64(j)+0.5)*g.cell,
		Z: g.origin.Z + (float64(k)+0.5)*g.cell,
	}
}

func rasterizeSurfaceVoxels(g *voxelArtGrid, tris []voxelInputTri) {
	nx, ny, nz := g.dims[0], g.dims[1], g.dims[2]
	half := g.cell * 0.5
	eps := g.cell * 1e-6

	for ti := range tris {
		tri := &tris[ti]
		a, b, c := tri.v[0], tri.v[1], tri.v[2]

		minX, maxX := min(a.X, b.X, c.X), max(a.X, b.X, c.X)
		minY, maxY := min(a.Y, b.Y, c.Y), max(a.Y, b.Y, c.Y)
		minZ, maxZ := min(a.Z, b.Z, c.Z), max(a.Z, b.Z, c.Z)

		i0 := authormeshchest.ClampInt(int(math.Floor((minX-g.origin.X-eps)/g.cell)), 0, nx-1)
		i1 := authormeshchest.ClampInt(int(math.Floor((maxX-g.origin.X+eps)/g.cell)), 0, nx-1)
		j0 := authormeshchest.ClampInt(int(math.Floor((minY-g.origin.Y-eps)/g.cell)), 0, ny-1)
		j1 := authormeshchest.ClampInt(int(math.Floor((maxY-g.origin.Y+eps)/g.cell)), 0, ny-1)
		k0 := authormeshchest.ClampInt(int(math.Floor((minZ-g.origin.Z-eps)/g.cell)), 0, nz-1)
		k1 := authormeshchest.ClampInt(int(math.Floor((maxZ-g.origin.Z+eps)/g.cell)), 0, nz-1)

		for k := k0; k <= k1; k++ {
			for j := j0; j <= j1; j++ {
				for i := i0; i <= i1; i++ {
					vc := g.Center(i, j, k)
					if !triOverlapsCube(a, b, c, vc, half+eps) {
						continue
					}
					cp, w0, w1, w2 := closestPointOnTriangleBary(vc, a, b, c)
					dSq := cp.Sub(vc).LenSq()
					id := g.Idx(i, j, k)
					if !g.occ[id] {
						g.occ[id] = true
						g.surface[id] = true
						g.surfaceCount++
						g.bestDistSq[id] = dSq
						g.color[id] = sampleTriColor(tri, w0, w1, w2)
					} else if dSq < g.bestDistSq[id] {
						g.bestDistSq[id] = dSq
						g.color[id] = sampleTriColor(tri, w0, w1, w2)
					}
				}
			}
		}
	}
}

func sampleTriColor(tri *voxelInputTri, w0, w1, w2 float64) voxelRGB {
	r := w0*tri.col[0][0] + w1*tri.col[1][0] + w2*tri.col[2][0]
	g := w0*tri.col[0][1] + w1*tri.col[1][1] + w2*tri.col[2][1]
	b := w0*tri.col[0][2] + w1*tri.col[1][2] + w2*tri.col[2][2]

	if tri.tex != nil && tri.hasUV {
		u := w0*tri.uv[0][0] + w1*tri.uv[1][0] + w2*tri.uv[2][0]
		v := w0*tri.uv[0][1] + w1*tri.uv[1][1] + w2*tri.uv[2][1]
		tr, tg, tb := sampleNRGBALinear(tri.tex, u, v)
		r *= tr
		g *= tg
		b *= tb
	}

	return voxelRGB{
		r: uint8(math.Round(voxelClamp01(r) * 255.0)),
		g: uint8(math.Round(voxelClamp01(g) * 255.0)),
		b: uint8(math.Round(voxelClamp01(b) * 255.0)),
	}
}

func sampleNRGBALinear(img *image.NRGBA, u, v float64) (float64, float64, float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return 1, 1, 1
	}
	u = u - math.Floor(u)
	v = v - math.Floor(v)
	px := authormeshchest.ClampInt(int(math.Floor(u*float64(w))), 0, w-1)
	py := authormeshchest.ClampInt(int(math.Floor(v*float64(h))), 0, h-1)
	off := img.PixOffset(b.Min.X+px, b.Min.Y+py)
	sr := float64(img.Pix[off]) / 255.0
	sg := float64(img.Pix[off+1]) / 255.0
	sb := float64(img.Pix[off+2]) / 255.0
	return voxelSRGBToLinear(sr), voxelSRGBToLinear(sg), voxelSRGBToLinear(sb)
}

func voxelSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// triOverlapsCube runs the Akenine-Möller 13-axis SAT triangle-cube overlap test.
func triOverlapsCube(a, b, c, center cadcore.Vec3, h float64) bool {
	v0 := a.Sub(center)
	v1 := b.Sub(center)
	v2 := c.Sub(center)

	// 3 box face normals.
	if min(v0.X, v1.X, v2.X) > h || max(v0.X, v1.X, v2.X) < -h {
		return false
	}
	if min(v0.Y, v1.Y, v2.Y) > h || max(v0.Y, v1.Y, v2.Y) < -h {
		return false
	}
	if min(v0.Z, v1.Z, v2.Z) > h || max(v0.Z, v1.Z, v2.Z) < -h {
		return false
	}

	e0 := v1.Sub(v0)
	e1 := v2.Sub(v1)
	e2 := v0.Sub(v2)

	// 9 edge x box-axis cross products.
	edges := [3]cadcore.Vec3{e0, e1, e2}
	for _, e := range edges {
		// X x e = (0, -e.Z, e.Y)
		ax, ay, az := 0.0, -e.Z, e.Y
		r := h * (math.Abs(ay) + math.Abs(az))
		p0 := ay*v0.Y + az*v0.Z
		p1 := ay*v1.Y + az*v1.Z
		p2 := ay*v2.Y + az*v2.Z
		if min(p0, p1, p2) > r || max(p0, p1, p2) < -r {
			return false
		}
		// Y x e = (e.Z, 0, -e.X)
		ax, ay, az = e.Z, 0.0, -e.X
		r = h * (math.Abs(ax) + math.Abs(az))
		p0 = ax*v0.X + az*v0.Z
		p1 = ax*v1.X + az*v1.Z
		p2 = ax*v2.X + az*v2.Z
		if min(p0, p1, p2) > r || max(p0, p1, p2) < -r {
			return false
		}
		// Z x e = (-e.Y, e.X, 0)
		ax, ay, az = -e.Y, e.X, 0.0
		r = h * (math.Abs(ax) + math.Abs(ay))
		p0 = ax*v0.X + ay*v0.Y
		p1 = ax*v1.X + ay*v1.Y
		p2 = ax*v2.X + ay*v2.Y
		if min(p0, p1, p2) > r || max(p0, p1, p2) < -r {
			return false
		}
	}

	// Triangle plane normal.
	n := e0.Cross(e1)
	if n.LenSq() > 0 {
		r := h * (math.Abs(n.X) + math.Abs(n.Y) + math.Abs(n.Z))
		d := n.Dot(v0)
		if math.Abs(d) > r {
			return false
		}
	}
	return true
}

// closestPointOnTriangleBary computes the closest point on triangle (a, b, c) to p and its barycentric coordinates.
func closestPointOnTriangleBary(p, a, b, c cadcore.Vec3) (cadcore.Vec3, float64, float64, float64) {
	ab := b.Sub(a)
	ac := c.Sub(a)
	ap := p.Sub(a)

	d1 := ab.Dot(ap)
	d2 := ac.Dot(ap)
	if d1 <= 0 && d2 <= 0 {
		return a, 1, 0, 0
	}

	bp := p.Sub(b)
	d3 := ab.Dot(bp)
	d4 := ac.Dot(bp)
	if d3 >= 0 && d4 <= d3 {
		return b, 0, 1, 0
	}

	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		return a.Add(ab.Scale(v)), 1 - v, v, 0
	}

	cp := p.Sub(c)
	d5 := ab.Dot(cp)
	d6 := ac.Dot(cp)
	if d6 >= 0 && d5 <= d6 {
		return c, 0, 0, 1
	}

	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return a.Add(ac.Scale(w)), 1 - w, 0, w
	}

	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return b.Add(c.Sub(b).Scale(w)), 0, 1 - w, w
	}

	denom := 1.0 / (va + vb + vc)
	v := vb * denom
	w := vc * denom
	u := 1.0 - v - w
	return a.Add(ab.Scale(v)).Add(ac.Scale(w)), u, v, w
}

// --- Solid interior flood-fill ---

func floodFillInteriorVoxels(g *voxelArtGrid) {
	nx, ny, nz := g.dims[0], g.dims[1], g.dims[2]
	total := nx * ny * nz
	outside := make([]bool, total)
	queue := make([]int, 0, 2*(nx*ny+ny*nz+nx*nz))

	enqueue := func(i, j, k int) {
		id := g.Idx(i, j, k)
		if !g.occ[id] && !outside[id] {
			outside[id] = true
			queue = append(queue, id)
		}
	}

	// Seed BFS from all 6 outer boundary faces of the grid.
	for k := range nz {
		for j := range ny {
			enqueue(0, j, k)
			enqueue(nx-1, j, k)
		}
	}
	for k := range nz {
		for i := range nx {
			enqueue(i, 0, k)
			enqueue(i, ny-1, k)
		}
	}
	for j := range ny {
		for i := range nx {
			enqueue(i, j, 0)
			enqueue(i, j, nz-1)
		}
	}

	strideY := nx
	strideZ := nx * ny
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		ci := cur % nx
		cj := (cur / strideY) % ny
		ck := cur / strideZ

		if ci > 0 {
			nid := cur - 1
			if !g.occ[nid] && !outside[nid] {
				outside[nid] = true
				queue = append(queue, nid)
			}
		}
		if ci+1 < nx {
			nid := cur + 1
			if !g.occ[nid] && !outside[nid] {
				outside[nid] = true
				queue = append(queue, nid)
			}
		}
		if cj > 0 {
			nid := cur - strideY
			if !g.occ[nid] && !outside[nid] {
				outside[nid] = true
				queue = append(queue, nid)
			}
		}
		if cj+1 < ny {
			nid := cur + strideY
			if !g.occ[nid] && !outside[nid] {
				outside[nid] = true
				queue = append(queue, nid)
			}
		}
		if ck > 0 {
			nid := cur - strideZ
			if !g.occ[nid] && !outside[nid] {
				outside[nid] = true
				queue = append(queue, nid)
			}
		}
		if ck+1 < nz {
			nid := cur + strideZ
			if !g.occ[nid] && !outside[nid] {
				outside[nid] = true
				queue = append(queue, nid)
			}
		}
	}

	for id := range total {
		if !g.occ[id] && !outside[id] {
			g.occ[id] = true
			g.interiorCount++
		}
	}
}

// --- Deterministic color palette quantization (median-cut + k-means) ---

type weightedColor struct {
	key    voxelRGB
	weight int
}

func compareVoxelRGB(a, b voxelRGB) int {
	if a.r != b.r {
		if a.r < b.r {
			return -1
		}
		return 1
	}
	if a.g != b.g {
		if a.g < b.g {
			return -1
		}
		return 1
	}
	if a.b != b.b {
		if a.b < b.b {
			return -1
		}
		return 1
	}
	return 0
}

func buildVoxelPalette(g *voxelArtGrid, maxColors int) []voxelRGB {
	counts := make(map[voxelRGB]int)
	for id, isSurf := range g.surface {
		if isSurf {
			counts[g.color[id]]++
		}
	}

	entries := make([]weightedColor, 0, len(counts))
	for k, w := range counts {
		entries = append(entries, weightedColor{key: k, weight: w})
	}
	slices.SortFunc(entries, func(a, b weightedColor) int {
		return compareVoxelRGB(a.key, b.key)
	})

	var palette []voxelRGB
	if maxColors <= 0 || len(entries) <= maxColors {
		palette = make([]voxelRGB, len(entries))
		for i, e := range entries {
			palette[i] = e.key
		}
	} else {
		palette = quantizePaletteMedianCutKMeans(entries, maxColors)
	}

	// Build direct lookup for exact hits and nearest-neighbor fallback for quantized colors.
	lookup := make(map[voxelRGB]uint16, len(entries))
	if maxColors <= 0 || len(entries) <= maxColors {
		for i, c := range palette {
			lookup[c] = uint16(i)
		}
	} else {
		for _, e := range entries {
			lookup[e.key] = uint16(nearestPaletteIndex(e.key, palette))
		}
	}

	for id, isSurf := range g.surface {
		if isSurf {
			g.palIdx[id] = lookup[g.color[id]]
		}
	}
	return palette
}

func quantizePaletteMedianCutKMeans(entries []weightedColor, k int) []voxelRGB {
	type bucket struct {
		items []weightedColor
	}
	buckets := []bucket{{items: slices.Clone(entries)}}

	bucketStats := func(b bucket) (chanIdx int, span int, totalWeight int) {
		minR, maxR := 255, 0
		minG, maxG := 255, 0
		minB, maxB := 255, 0
		for _, it := range b.items {
			r, g, bl := int(it.key.r), int(it.key.g), int(it.key.b)
			if r < minR {
				minR = r
			}
			if r > maxR {
				maxR = r
			}
			if g < minG {
				minG = g
			}
			if g > maxG {
				maxG = g
			}
			if bl < minB {
				minB = bl
			}
			if bl > maxB {
				maxB = bl
			}
			totalWeight += it.weight
		}
		rSpan := maxR - minR
		gSpan := maxG - minG
		bSpan := maxB - minB
		chanIdx, span = 0, rSpan
		if gSpan > span {
			chanIdx, span = 1, gSpan
		}
		if bSpan > span {
			chanIdx, span = 2, bSpan
		}
		return chanIdx, span, totalWeight
	}

	for len(buckets) < k {
		bestIdx := -1
		bestChan := 0
		bestSpan := -1
		bestWeight := -1
		for bi, b := range buckets {
			if len(b.items) < 2 {
				continue
			}
			ch, sp, tw := bucketStats(b)
			if sp > bestSpan || (sp == bestSpan && tw > bestWeight) {
				bestIdx, bestChan, bestSpan, bestWeight = bi, ch, sp, tw
			}
		}
		if bestIdx < 0 || bestSpan == 0 {
			break
		}

		items := buckets[bestIdx].items
		slices.SortFunc(items, func(a, b weightedColor) int {
			var ca, cb uint8
			switch bestChan {
			case 0:
				ca, cb = a.key.r, b.key.r
			case 1:
				ca, cb = a.key.g, b.key.g
			default:
				ca, cb = a.key.b, b.key.b
			}
			if ca != cb {
				if ca < cb {
					return -1
				}
				return 1
			}
			return compareVoxelRGB(a.key, b.key)
		})

		halfWeight := bestWeight / 2
		acc := 0
		split := 1
		for i, it := range items {
			acc += it.weight
			if acc >= halfWeight && i+1 < len(items) {
				split = i + 1
				break
			}
		}
		left := bucket{items: items[:split]}
		right := bucket{items: items[split:]}
		buckets[bestIdx] = left
		buckets = append(buckets, right)
	}

	// Initialize k-means centroids from median-cut bucket weighted means.
	centroids := make([][3]float64, len(buckets))
	for i, b := range buckets {
		var sr, sg, sb, sw float64
		for _, it := range b.items {
			w := float64(it.weight)
			sr += float64(it.key.r) * w
			sg += float64(it.key.g) * w
			sb += float64(it.key.b) * w
			sw += w
		}
		if sw > 0 {
			centroids[i] = [3]float64{sr / sw, sg / sw, sb / sw}
		}
	}

	// Deterministic k-means refinement.
	assign := make([]int, len(entries))
	for i := range assign {
		assign[i] = -1
	}
	const maxIters = 16
	for range maxIters {
		changed := false
		for ei, e := range entries {
			best := 0
			bestD := math.Inf(1)
			for ci, c := range centroids {
				dr := float64(e.key.r) - c[0]
				dg := float64(e.key.g) - c[1]
				db := float64(e.key.b) - c[2]
				d := dr*dr + dg*dg + db*db
				if d < bestD {
					bestD, best = d, ci
				}
			}
			if assign[ei] != best {
				assign[ei] = best
				changed = true
			}
		}
		if !changed {
			break
		}
		sums := make([][3]float64, len(centroids))
		weights := make([]float64, len(centroids))
		for ei, e := range entries {
			ci := assign[ei]
			w := float64(e.weight)
			sums[ci][0] += float64(e.key.r) * w
			sums[ci][1] += float64(e.key.g) * w
			sums[ci][2] += float64(e.key.b) * w
			weights[ci] += w
		}
		for ci := range centroids {
			if weights[ci] > 0 {
				centroids[ci] = [3]float64{
					sums[ci][0] / weights[ci],
					sums[ci][1] / weights[ci],
					sums[ci][2] / weights[ci],
				}
			}
		}
	}

	// Round centroids to unique sorted palette entries (<= k).
	seen := make(map[voxelRGB]struct{}, len(centroids))
	palette := make([]voxelRGB, 0, len(centroids))
	for _, c := range centroids {
		rgb := voxelRGB{
			r: uint8(authormeshchest.ClampInt(int(math.Round(c[0])), 0, 255)),
			g: uint8(authormeshchest.ClampInt(int(math.Round(c[1])), 0, 255)),
			b: uint8(authormeshchest.ClampInt(int(math.Round(c[2])), 0, 255)),
		}
		if _, ok := seen[rgb]; !ok {
			seen[rgb] = struct{}{}
			palette = append(palette, rgb)
		}
	}
	slices.SortFunc(palette, compareVoxelRGB)
	return palette
}

func nearestPaletteIndex(c voxelRGB, palette []voxelRGB) int {
	best := 0
	bestD := math.MaxInt
	for i, p := range palette {
		dr := int(c.r) - int(p.r)
		dg := int(c.g) - int(p.g)
		db := int(c.b) - int(p.b)
		d := dr*dr + dg*dg + db*db
		if d < bestD {
			bestD, best = d, i
		}
	}
	return best
}

// --- 2D Greedy Meshing & 4-Neighbor Corner AO ---

type voxelFaceDir struct {
	axis  int
	sign  int
	uAxis int
	vAxis int
	norm  math3d.Vec3
}

// Six axis-aligned face directions ordered so cross(U, V) == outward normal N.
var voxelFaceDirs = [6]voxelFaceDir{
	{axis: 0, sign: +1, uAxis: 1, vAxis: 2, norm: math3d.Vec3{X: 1, Y: 0, Z: 0}},
	{axis: 0, sign: -1, uAxis: 2, vAxis: 1, norm: math3d.Vec3{X: -1, Y: 0, Z: 0}},
	{axis: 1, sign: +1, uAxis: 2, vAxis: 0, norm: math3d.Vec3{X: 0, Y: 1, Z: 0}},
	{axis: 1, sign: -1, uAxis: 0, vAxis: 2, norm: math3d.Vec3{X: 0, Y: -1, Z: 0}},
	{axis: 2, sign: +1, uAxis: 0, vAxis: 1, norm: math3d.Vec3{X: 0, Y: 0, Z: 1}},
	{axis: 2, sign: -1, uAxis: 1, vAxis: 0, norm: math3d.Vec3{X: 0, Y: 0, Z: -1}},
}

// Classic Minecraft/MagicaVoxel 4-neighbor corner AO shade multipliers for occlusion levels 0..3.
var voxelAOShade = [4]float32{1.0, 0.80, 0.62, 0.45}

type faceMaskCell struct {
	valid bool
	pal   uint16
	ao    [4]uint8 // corners in order: (0,0), (1,0), (1,1), (0,1)
}

func buildVoxelMesh(g *voxelArtGrid, palette []voxelRGB, greedy, bakedAO bool) (render3d.Mesh, []math3d.Vec4, int, int) {
	var (
		positions []math3d.Vec3
		normals   []math3d.Vec3
		uvs       []math3d.Vec2
		vcolors   []math3d.Vec4
		indices   []uint32
	)
	visibleQuads := 0
	outputQuads := 0

	emitQuad := func(dir voxelFaceDir, planeCoord, u0, v0, w, h int, cell faceMaskCell) {
		var p00, p10, p11, p01 cadcore.Vec3
		setCorner := func(dst *cadcore.Vec3, cu, cv int) {
			dst.SetAxis(dir.axis, g.origin.Axis(dir.axis)+float64(planeCoord)*g.cell)
			dst.SetAxis(dir.uAxis, g.origin.Axis(dir.uAxis)+float64(cu)*g.cell)
			dst.SetAxis(dir.vAxis, g.origin.Axis(dir.vAxis)+float64(cv)*g.cell)
		}
		setCorner(&p00, u0, v0)
		setCorner(&p10, u0+w, v0)
		setCorner(&p11, u0+w, v0+h)
		setCorner(&p01, u0, v0+h)

		rgb := palette[cell.pal]
		br := float32(rgb.r) / 255.0
		bg := float32(rgb.g) / 255.0
		bb := float32(rgb.b) / 255.0

		c00 := voxelAOShade[cell.ao[0]]
		c10 := voxelAOShade[cell.ao[1]]
		c11 := voxelAOShade[cell.ao[2]]
		c01 := voxelAOShade[cell.ao[3]]

		base := uint32(len(positions))
		positions = append(positions,
			math3d.Vec3{X: float32(p00.X), Y: float32(p00.Y), Z: float32(p00.Z)},
			math3d.Vec3{X: float32(p10.X), Y: float32(p10.Y), Z: float32(p10.Z)},
			math3d.Vec3{X: float32(p11.X), Y: float32(p11.Y), Z: float32(p11.Z)},
			math3d.Vec3{X: float32(p01.X), Y: float32(p01.Y), Z: float32(p01.Z)},
		)
		normals = append(normals, dir.norm, dir.norm, dir.norm, dir.norm)

		uMin := float32(u0) * float32(g.cell)
		uMax := float32(u0+w) * float32(g.cell)
		// The axes of a face turn counter-clockwise seen from outside and V points down in the image, so V runs against its axis.
		vMin := float32(-v0) * float32(g.cell)
		vMax := float32(-v0-h) * float32(g.cell)
		uvs = append(uvs,
			math3d.Vec2{X: uMin, Y: vMin},
			math3d.Vec2{X: uMax, Y: vMin},
			math3d.Vec2{X: uMax, Y: vMax},
			math3d.Vec2{X: uMin, Y: vMax},
		)

		vcolors = append(vcolors,
			math3d.Vec4{X: br * c00, Y: bg * c00, Z: bb * c00, W: 1},
			math3d.Vec4{X: br * c10, Y: bg * c10, Z: bb * c10, W: 1},
			math3d.Vec4{X: br * c11, Y: bg * c11, Z: bb * c11, W: 1},
			math3d.Vec4{X: br * c01, Y: bg * c01, Z: bb * c01, W: 1},
		)

		// Flip diagonal when AO is stronger on the (0,0)-(1,1) diagonal to avoid shading anisotropy.
		if int(cell.ao[0])+int(cell.ao[2]) > int(cell.ao[1])+int(cell.ao[3]) {
			indices = append(indices,
				base+0, base+1, base+3,
				base+1, base+2, base+3,
			)
		} else {
			indices = append(indices,
				base+0, base+1, base+2,
				base+0, base+2, base+3,
			)
		}
		outputQuads++
	}

	for _, dir := range voxelFaceDirs {
		nD := g.dims[dir.axis]
		nU := g.dims[dir.uAxis]
		nV := g.dims[dir.vAxis]
		mask := make([]faceMaskCell, nU*nV)

		for d := range nD {
			planeCoord := d
			if dir.sign > 0 {
				planeCoord = d + 1
			}
			clear(mask)

			for v := range nV {
				for u := range nU {
					var ijk [3]int
					ijk[dir.axis] = d
					ijk[dir.uAxis] = u
					ijk[dir.vAxis] = v
					id := g.Idx(ijk[0], ijk[1], ijk[2])
					if !g.occ[id] {
						continue
					}

					nb := ijk
					nb[dir.axis] += dir.sign
					if g.isOccupied(nb[0], nb[1], nb[2]) {
						continue
					}

					var ao [4]uint8
					if bakedAO {
						ao = computeFaceCornerAO(g, nb, dir.uAxis, dir.vAxis)
					}
					mask[u+nU*v] = faceMaskCell{
						valid: true,
						pal:   g.palIdx[id],
						ao:    ao,
					}
					visibleQuads++
				}
			}

			if !greedy {
				for v := range nV {
					for u := range nU {
						c := mask[u+nU*v]
						if !c.valid {
							continue
						}
						emitQuad(dir, planeCoord, u, v, 1, 1, c)
					}
				}
				continue
			}

			// 2D greedy rectangle merge across the slice.
			for v := range nV {
				for u := range nU {
					c := mask[u+nU*v]
					if !c.valid {
						continue
					}

					canMergeU := !bakedAO || (c.ao[0] == c.ao[1] && c.ao[3] == c.ao[2])
					w := 1
					if canMergeU {
						for u+w < nU && mask[(u+w)+nU*v] == c {
							w++
						}
					}

					canMergeV := !bakedAO || (c.ao[0] == c.ao[3] && c.ao[1] == c.ao[2])
					h := 1
					if canMergeV {
						for v+h < nV {
							rowOK := true
							for du := range w {
								if mask[(u+du)+nU*(v+h)] != c {
									rowOK = false
									break
								}
							}
							if !rowOK {
								break
							}
							h++
						}
					}

					for dv := range h {
						for du := range w {
							mask[(u+du)+nU*(v+dv)].valid = false
						}
					}
					emitQuad(dir, planeCoord, u, v, w, h, c)
				}
			}
		}
	}

	mesh := render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		UVs:          uvs,
		Indices:      indices,
		LinearColors: slices.Clone(vcolors),
	}
	return mesh, vcolors, visibleQuads, outputQuads
}

// computeFaceCornerAO evaluates 4-neighbor ambient occlusion in the adjacent air layer nb
// for corners (0,0), (1,0), (1,1), (0,1) along (uAxis, vAxis).
func computeFaceCornerAO(g *voxelArtGrid, nb [3]int, uAxis, vAxis int) [4]uint8 {
	sample := func(du, dv int) bool {
		p := nb
		p[uAxis] += du
		p[vAxis] += dv
		return g.isOccupied(p[0], p[1], p[2])
	}
	corner := func(du, dv int) uint8 {
		s1 := sample(du, 0)
		s2 := sample(0, dv)
		if s1 && s2 {
			return 3
		}
		var occ uint8
		if s1 {
			occ++
		}
		if s2 {
			occ++
		}
		if sample(du, dv) {
			occ++
		}
		return occ
	}
	return [4]uint8{
		corner(-1, -1), // (0, 0)
		corner(+1, -1), // (1, 0)
		corner(+1, +1), // (1, 1)
		corner(-1, +1), // (0, 1)
	}
}

func voxelOccupiedBounds(g *voxelArtGrid) cadcore.BBox {
	bb := cadcore.EmptyBBox()
	nx, ny, nz := g.dims[0], g.dims[1], g.dims[2]
	for k := range nz {
		for j := range ny {
			for i := range nx {
				if !g.occ[g.Idx(i, j, k)] {
					continue
				}
				minPt := cadcore.Vec3{
					X: g.origin.X + float64(i)*g.cell,
					Y: g.origin.Y + float64(j)*g.cell,
					Z: g.origin.Z + float64(k)*g.cell,
				}
				maxPt := cadcore.Vec3{
					X: minPt.X + g.cell,
					Y: minPt.Y + g.cell,
					Z: minPt.Z + g.cell,
				}
				bb.Expand(minPt)
				bb.Expand(maxPt)
			}
		}
	}
	return bb
}

func voxelClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}
