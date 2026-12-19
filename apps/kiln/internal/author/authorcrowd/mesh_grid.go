package authorcrowd

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mgrdDefaultWidth       = 10.0
	mgrdDefaultDepth       = 10.0
	mgrdDefaultSegsX       = 32
	mgrdDefaultSegsZ       = 32
	mgrdMinSegs            = 1
	mgrdMaxSegs            = 512
	mgrdDefaultHeightScale = 2.0
	mgrdDefaultBaseY       = 0.0
	mgrdDefaultUVTileU     = 1.0
	mgrdDefaultUVTileV     = 1.0
	mgrdDefaultSkirtDepth  = 0.0
	mgrdDefaultColor       = "#889977"
	mgrdDefaultMaterial    = "terrain"
	mgrdDefaultRoughness   = 0.85
	mgrdNormalEps          = 1e-12
)

// MeshGridOptions configures BuildMeshGrid and WriteMeshGridGLB.
type MeshGridOptions struct {
	// Width is the world X extent centered at 0 (> 0, default 10.0).
	Width float64
	// Depth is the world Z extent centered at 0 (> 0, default 10.0).
	Depth float64
	// SegsX is the number of quad subdivisions along X (range [1, 512], default 32).
	SegsX int
	// SegsZ is the number of quad subdivisions along Z (range [1, 512], default 32).
	SegsZ int
	// HeightmapPath is an optional PNG or JPEG heightmap path for vertical displacement.
	HeightmapPath string
	// Heightmap is an optional decoded heightmap that takes precedence over HeightmapPath; an elevation grid from sceneterraingen.LoadTerrainHeightmap is sampled at full precision.
	Heightmap image.Image
	// HeightScale is the maximum vertical displacement when HeightmapPath is set (>= 0, default 2.0).
	HeightScale float64
	// BaseY is the base elevation offset in metres (default 0).
	BaseY float64
	// UVTileU is the UV repeat count along U (> 0, default 1.0).
	UVTileU float64
	// UVTileV is the UV repeat count along V (> 0, default 1.0).
	UVTileV float64
	// SkirtDepth appends a downward perimeter skirt down to BaseY - SkirtDepth when > 0 (>= 0, default 0).
	SkirtDepth float64
	// Color is the sRGB #RRGGBB base material colour (default "#889977").
	Color string
	// MaterialName is the glTF material name (default "terrain").
	MaterialName string
}

// DefaultMeshGridOptions returns the default subdivided grid and terrain generator options.
func DefaultMeshGridOptions() MeshGridOptions {
	return MeshGridOptions{
		Width:        mgrdDefaultWidth,
		Depth:        mgrdDefaultDepth,
		SegsX:        mgrdDefaultSegsX,
		SegsZ:        mgrdDefaultSegsZ,
		HeightScale:  mgrdDefaultHeightScale,
		BaseY:        mgrdDefaultBaseY,
		UVTileU:      mgrdDefaultUVTileU,
		UVTileV:      mgrdDefaultUVTileV,
		SkirtDepth:   mgrdDefaultSkirtDepth,
		Color:        mgrdDefaultColor,
		MaterialName: mgrdDefaultMaterial,
	}
}

// MeshGridReport summarizes a BuildMeshGrid or WriteMeshGridGLB run.
type MeshGridReport struct {
	Output         string  `json:"output,omitempty"`
	Width          float64 `json:"width"`
	Depth          float64 `json:"depth"`
	SegsX          int     `json:"segsX"`
	SegsZ          int     `json:"segsZ"`
	UsedHeightmap  bool    `json:"usedHeightmap"`
	Vertices       int     `json:"vertices"`
	Triangles      int     `json:"triangles"`
	SkirtTriangles int     `json:"skirtTriangles"`
	MinY           float64 `json:"minY"`
	MaxY           float64 `json:"maxY"`
}

type mgrdNormalizedOpts struct {
	width         float64
	depth         float64
	segsX         int
	segsZ         int
	heightmapPath string
	heightmap     image.Image
	heightScale   float64
	baseY         float64
	uvTileU       float64
	uvTileV       float64
	skirtDepth    float64
	colorLin      [3]float32
	materialName  string
}

func mgrdIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgrdParseColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		raw = mgrdDefaultColor
	}
	hexStr := strings.TrimPrefix(raw, "#")
	if len(hexStr) != 6 {
		return [3]float32{}, fmt.Errorf("meshgrid: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("meshgrid: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(SrgbToLinear(r)),
		float32(SrgbToLinear(g)),
		float32(SrgbToLinear(b)),
	}, nil
}

func mgrdNormalizeOptions(opts MeshGridOptions) (mgrdNormalizedOpts, error) {
	if !mgrdIsFinite(opts.Width) || opts.Width <= 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("meshgrid: width must be finite and > 0, got %v", opts.Width)
	}
	if !mgrdIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("meshgrid: depth must be finite and > 0, got %v", opts.Depth)
	}
	if opts.SegsX < mgrdMinSegs || opts.SegsX > mgrdMaxSegs {
		return mgrdNormalizedOpts{}, fmt.Errorf("meshgrid: segs-x must be in [%d, %d], got %d", mgrdMinSegs, mgrdMaxSegs, opts.SegsX)
	}
	if opts.SegsZ < mgrdMinSegs || opts.SegsZ > mgrdMaxSegs {
		return mgrdNormalizedOpts{}, fmt.Errorf("meshgrid: segs-z must be in [%d, %d], got %d", mgrdMinSegs, mgrdMaxSegs, opts.SegsZ)
	}
	if !mgrdIsFinite(opts.HeightScale) || opts.HeightScale < 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("meshgrid: height-scale must be finite and >= 0, got %v", opts.HeightScale)
	}
	if !mgrdIsFinite(opts.BaseY) {
		return mgrdNormalizedOpts{}, fmt.Errorf("meshgrid: base-y must be finite, got %v", opts.BaseY)
	}
	if !mgrdIsFinite(opts.UVTileU) || opts.UVTileU <= 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("meshgrid: uv-tile-u must be finite and > 0, got %v", opts.UVTileU)
	}
	if !mgrdIsFinite(opts.UVTileV) || opts.UVTileV <= 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("meshgrid: uv-tile-v must be finite and > 0, got %v", opts.UVTileV)
	}
	if !mgrdIsFinite(opts.SkirtDepth) || opts.SkirtDepth < 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("meshgrid: skirt must be finite and >= 0, got %v", opts.SkirtDepth)
	}
	colorLin, err := mgrdParseColor(opts.Color)
	if err != nil {
		return mgrdNormalizedOpts{}, err
	}
	matName := strings.TrimSpace(opts.MaterialName)
	if matName == "" {
		matName = mgrdDefaultMaterial
	}
	return mgrdNormalizedOpts{
		width:         opts.Width,
		depth:         opts.Depth,
		segsX:         opts.SegsX,
		segsZ:         opts.SegsZ,
		heightmapPath: strings.TrimSpace(opts.HeightmapPath),
		heightmap:     opts.Heightmap,
		heightScale:   opts.HeightScale,
		baseY:         opts.BaseY,
		uvTileU:       opts.UVTileU,
		uvTileV:       opts.UVTileV,
		skirtDepth:    opts.SkirtDepth,
		colorLin:      colorLin,
		materialName:  matName,
	}, nil
}

func mgrdLoadHeightmap(path string) ([]float64, int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("meshgrid: open heightmap %s: %w", path, err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("meshgrid: decode heightmap %s: %w", path, err)
	}
	return mgrdHeightGrid(img, path)
}

// mgrdHeightGrid reads a heightmap's samples in [0, 1]; name identifies it in errors.
func mgrdHeightGrid(img image.Image, name string) ([]float64, int, int, error) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, 0, 0, fmt.Errorf("meshgrid: heightmap %s has empty dimensions %dx%d", name, w, h)
	}

	grid := make([]float64, w*h)
	const (
		inv65535 = 1.0 / 65535.0
		inv255   = 1.0 / 255.0
	)

	switch src := img.(type) {
	case interface{ NormalizedAt(x, y int) float64 }:
		for y := range h {
			for x := range w {
				grid[y*w+x] = src.NormalizedAt(b.Min.X+x, b.Min.Y+y)
			}
		}
	case *image.Gray16:
		for y := range h {
			row := y * w
			sy := b.Min.Y + y
			for x := range w {
				grid[row+x] = float64(src.Gray16At(b.Min.X+x, sy).Y) * inv65535
			}
		}
	case *image.Gray:
		for y := range h {
			row := y * w
			sy := b.Min.Y + y
			for x := range w {
				grid[row+x] = float64(src.GrayAt(b.Min.X+x, sy).Y) * inv255
			}
		}
	default:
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
	}
	return grid, w, h, nil
}

func mgrdSampleBilinear(grid []float64, w, h int, u, v float64) float64 {
	if u < 0 {
		u = 0
	} else if u > 1 {
		u = 1
	}
	if v < 0 {
		v = 0
	} else if v > 1 {
		v = 1
	}

	fx := u * float64(w-1)
	fy := v * float64(h-1)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	x1 := x0 + 1
	y1 := y0 + 1
	if x1 >= w {
		x1 = w - 1
	}
	if y1 >= h {
		y1 = h - 1
	}
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	h00 := grid[y0*w+x0]
	h10 := grid[y0*w+x1]
	h01 := grid[y1*w+x0]
	h11 := grid[y1*w+x1]

	top := h00*(1-tx) + h10*tx
	bot := h01*(1-tx) + h11*tx
	return top*(1-ty) + bot*ty
}

// BuildMeshGrid builds a subdivided floor/terrain grid scenemodel.Built and MeshGridReport.
func BuildMeshGrid(opts MeshGridOptions) (*scenemodel.Built, MeshGridReport, error) {
	cfg, err := mgrdNormalizeOptions(opts)
	if err != nil {
		return nil, MeshGridReport{}, err
	}

	var (
		hGrid         []float64
		hW, hH        int
		usedHeightmap bool
	)
	switch {
	case cfg.heightmap != nil:
		hGrid, hW, hH, err = mgrdHeightGrid(cfg.heightmap, cfg.heightmapPath)
		if err != nil {
			return nil, MeshGridReport{}, err
		}
		usedHeightmap = true
	case cfg.heightmapPath != "":
		hGrid, hW, hH, err = mgrdLoadHeightmap(cfg.heightmapPath)
		if err != nil {
			return nil, MeshGridReport{}, err
		}
		usedHeightmap = true
	}

	cols := cfg.segsX + 1
	rows := cfg.segsZ + 1
	topVertCount := cols * rows
	topTriCount := cfg.segsX * cfg.segsZ * 2

	skirtVertCount := 0
	skirtTriCount := 0
	if cfg.skirtDepth > 0 {
		skirtVertCount = 2 * (cols + cols + rows + rows)
		skirtTriCount = 4 * (cfg.segsX + cfg.segsZ)
	}

	positions := make([]math3d.Vec3, topVertCount, topVertCount+skirtVertCount)
	normals := make([]math3d.Vec3, topVertCount, topVertCount+skirtVertCount)
	uvs := make([]math3d.Vec2, topVertCount, topVertCount+skirtVertCount)
	indices := make([]uint32, 0, (topTriCount+skirtTriCount)*3)

	// Keep float64 coordinates for exact area-weighted normal computation.
	topPos64 := make([][3]float64, topVertCount)

	for iz := range rows {
		vNorm := float64(iz) / float64(cfg.segsZ)
		z := (vNorm - 0.5) * cfg.depth
		for ix := range cols {
			uNorm := float64(ix) / float64(cfg.segsX)
			x := (uNorm - 0.5) * cfg.width
			y := cfg.baseY
			if usedHeightmap {
				y += mgrdSampleBilinear(hGrid, hW, hH, uNorm, vNorm) * cfg.heightScale
			}
			vi := iz*cols + ix
			topPos64[vi] = [3]float64{x, y, z}
			positions[vi] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
			uvs[vi] = math3d.Vec2{X: float32(uNorm * cfg.uvTileU), Y: float32(vNorm * cfg.uvTileV)}
		}
	}

	// Build top-surface triangles (CCW looking from +Y) and accumulate area-weighted normals.
	normAccum := make([][3]float64, topVertCount)
	addTopTri := func(i0, i1, i2 int) {
		indices = append(indices, uint32(i0), uint32(i1), uint32(i2))
		p0, p1, p2 := topPos64[i0], topPos64[i1], topPos64[i2]
		e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
		e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
		cx := e1y*e2z - e1z*e2y
		cy := e1z*e2x - e1x*e2z
		cz := e1x*e2y - e1y*e2x
		normAccum[i0][0] += cx
		normAccum[i0][1] += cy
		normAccum[i0][2] += cz
		normAccum[i1][0] += cx
		normAccum[i1][1] += cy
		normAccum[i1][2] += cz
		normAccum[i2][0] += cx
		normAccum[i2][1] += cy
		normAccum[i2][2] += cz
	}

	for iz := range cfg.segsZ {
		for ix := range cfg.segsX {
			v00 := iz*cols + ix
			v10 := v00 + 1
			v01 := v00 + cols
			v11 := v01 + 1
			addTopTri(v00, v01, v10)
			addTopTri(v10, v01, v11)
		}
	}

	for i := range topVertCount {
		nx, ny, nz := normAccum[i][0], normAccum[i][1], normAccum[i][2]
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if l > mgrdNormalEps {
			normals[i] = math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}
		} else {
			normals[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
		}
	}

	// Optional perimeter skirt down to BaseY - SkirtDepth with crisp outward normals.
	if cfg.skirtDepth > 0 {
		skirtY := cfg.baseY - cfg.skirtDepth
		appendSkirtStrip := func(edgeIndices []int, outward math3d.Vec3, flipWinding bool, spanLen, uvTile float64) {
			n := len(edgeIndices)
			base := len(positions)
			for i, srcIdx := range edgeIndices {
				p := topPos64[srcIdx]
				uCoord := (float64(i) / float64(n-1)) * uvTile
				dropV := ((p[1] - skirtY) / spanLen) * uvTile
				positions = append(positions,
					math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])},
					math3d.Vec3{X: float32(p[0]), Y: float32(skirtY), Z: float32(p[2])},
				)
				normals = append(normals, outward, outward)
				uvs = append(uvs,
					math3d.Vec2{X: float32(uCoord), Y: 0},
					math3d.Vec2{X: float32(uCoord), Y: float32(dropV)},
				)
			}
			for i := range n - 1 {
				t0 := uint32(base + 2*i)
				b0 := t0 + 1
				t1 := uint32(base + 2*(i+1))
				b1 := t1 + 1
				if flipWinding {
					indices = append(indices, t0, b0, t1, t1, b0, b1)
				} else {
					indices = append(indices, t0, t1, b0, t1, b1, b0)
				}
			}
		}

		// North edge (iz = 0, outward -Z): (t0, t1, b0), (t1, b1, b0)
		north := make([]int, cols)
		for ix := range cols {
			north[ix] = ix
		}
		appendSkirtStrip(north, math3d.Vec3{X: 0, Y: 0, Z: -1}, false, cfg.depth, cfg.uvTileU)

		// South edge (iz = segsZ, outward +Z): (t0, b0, t1), (t1, b0, b1)
		south := make([]int, cols)
		for ix := range cols {
			south[ix] = cfg.segsZ*cols + ix
		}
		appendSkirtStrip(south, math3d.Vec3{X: 0, Y: 0, Z: 1}, true, cfg.depth, cfg.uvTileU)

		// West edge (ix = 0, outward -X): (t0, b0, t1), (t1, b0, b1)
		west := make([]int, rows)
		for iz := range rows {
			west[iz] = iz * cols
		}
		appendSkirtStrip(west, math3d.Vec3{X: -1, Y: 0, Z: 0}, true, cfg.width, cfg.uvTileV)

		// East edge (ix = segsX, outward +X): (t0, t1, b0), (t1, b1, b0)
		east := make([]int, rows)
		for iz := range rows {
			east[iz] = iz*cols + cfg.segsX
		}
		appendSkirtStrip(east, math3d.Vec3{X: 1, Y: 0, Z: 0}, false, cfg.width, cfg.uvTileV)
	}

	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, p := range positions {
		y := float64(p.Y)
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}

	const (
		meshID   uint32 = 1
		matID    uint32 = 1
		nodeName        = "mesh_grid"
	)

	mat := scenemodel.Material{
		Name:      cfg.materialName,
		BaseColor: math3d.Vec4{X: cfg.colorLin[0], Y: cfg.colorLin[1], Z: cfg.colorLin[2], W: 1},
		Metallic:  0.0,
		Roughness: mgrdDefaultRoughness,
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshGridReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts: []scenemodel.Part{
					{
						Mesh:       mesh,
						MeshID:     meshID,
						Material:   mat,
						MaterialID: matID,
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	scenelod.NameMaterials(built, map[uint32]string{matID: cfg.materialName})

	report := MeshGridReport{
		Width:          cfg.width,
		Depth:          cfg.depth,
		SegsX:          cfg.segsX,
		SegsZ:          cfg.segsZ,
		UsedHeightmap:  usedHeightmap,
		Vertices:       len(positions),
		Triangles:      len(indices) / 3,
		SkirtTriangles: skirtTriCount,
		MinY:           minY,
		MaxY:           maxY,
	}
	return built, report, nil
}

// WriteMeshGridGLB generates a subdivided terrain/floor grid and writes it as a binary glTF (.glb) file.
func WriteMeshGridGLB(outPath string, opts MeshGridOptions) (MeshGridReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshGridReport{}, fmt.Errorf("meshgrid: output path is empty")
	}
	built, report, err := BuildMeshGrid(opts)
	if err != nil {
		return MeshGridReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGridReport{}, fmt.Errorf("meshgrid: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGridReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshGridReport{}, err
	}
	report.Output = outPath
	return report, nil
}
