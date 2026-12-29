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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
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
	mgrdMaxSmooth          = 10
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
	// SolidBase closes the grid into a watertight slab when > 0: perimeter walls down to BaseY - SolidBase and a flat bottom cap there (>= 0, default 0; exclusive with SkirtDepth).
	SolidBase float64
	// Smooth is the number of Laplacian smoothing passes over the heightmap elevations before the mesh is built (range [0, 10], default 0).
	Smooth int
	// Invert samples the heightmap as 1 - h, turning peaks into pits.
	Invert bool
	// Color is the sRGB #RRGGBB base material colour (default "#889977", or white when an albedo texture is set and Color is empty).
	Color string
	// MaterialName is the glTF material name (default "terrain").
	MaterialName string
	// AlbedoPath is an optional PNG or JPEG embedded as the material's base colour texture.
	AlbedoPath string
	// Albedo is an optional decoded albedo texture that takes precedence over AlbedoPath.
	Albedo image.Image
	// Roughness is the PBR roughness factor in [0, 1], used when RoughnessSet is true; otherwise the roughness is 0.85.
	Roughness float64
	// RoughnessSet marks Roughness as given.
	RoughnessSet bool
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
	// SolidBase is the depth of the slab below BaseY, when -solid-base closed the grid.
	SolidBase float64 `json:"solidBase,omitempty"`
	// BaseTriangles counts the slab's wall and bottom cap triangles.
	BaseTriangles int     `json:"baseTriangles,omitempty"`
	MinY          float64 `json:"minY"`
	MaxY          float64 `json:"maxY"`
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
	solidBase     float64
	smooth        int
	invert        bool
	colorLin      [3]float32
	materialName  string
	albedo        image.Image
	albedoName    string
	roughness     float32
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
		return [3]float32{}, fmt.Errorf("gen mesh grid: base-color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("gen mesh grid: invalid hex color %q", s)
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
		return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: width must be finite and > 0, got %v", opts.Width)
	}
	if !mgrdIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: depth must be finite and > 0, got %v", opts.Depth)
	}
	if opts.SegsX < mgrdMinSegs || opts.SegsX > mgrdMaxSegs {
		return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: segs-x must be in [%d, %d], got %d", mgrdMinSegs, mgrdMaxSegs, opts.SegsX)
	}
	if opts.SegsZ < mgrdMinSegs || opts.SegsZ > mgrdMaxSegs {
		return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: segs-z must be in [%d, %d], got %d", mgrdMinSegs, mgrdMaxSegs, opts.SegsZ)
	}
	if !mgrdIsFinite(opts.HeightScale) || opts.HeightScale < 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: height-scale must be finite and >= 0, got %v", opts.HeightScale)
	}
	if !mgrdIsFinite(opts.BaseY) {
		return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: base-y must be finite, got %v", opts.BaseY)
	}
	if !mgrdIsFinite(opts.UVTileU) || opts.UVTileU <= 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: uv-tile-u must be finite and > 0, got %v", opts.UVTileU)
	}
	if !mgrdIsFinite(opts.UVTileV) || opts.UVTileV <= 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: uv-tile-v must be finite and > 0, got %v", opts.UVTileV)
	}
	if !mgrdIsFinite(opts.SkirtDepth) || opts.SkirtDepth < 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: skirt must be finite and >= 0, got %v", opts.SkirtDepth)
	}
	if !mgrdIsFinite(opts.SolidBase) || opts.SolidBase < 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: solid-base must be finite and >= 0, got %v", opts.SolidBase)
	}
	if opts.SkirtDepth > 0 && opts.SolidBase > 0 {
		return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: skirt and solid-base are mutually exclusive")
	}
	if opts.Smooth < 0 || opts.Smooth > mgrdMaxSmooth {
		return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: smooth must be in [0, %d], got %d", mgrdMaxSmooth, opts.Smooth)
	}
	roughness := float32(mgrdDefaultRoughness)
	if opts.RoughnessSet {
		if !mgrdIsFinite(opts.Roughness) || opts.Roughness < 0 || opts.Roughness > 1 {
			return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: roughness must be in [0, 1], got %v", opts.Roughness)
		}
		roughness = float32(opts.Roughness)
	}
	albedo, albedoName := opts.Albedo, "albedo.png"
	if albedoPath := strings.TrimSpace(opts.AlbedoPath); albedo == nil && albedoPath != "" {
		img, err := mgrdLoadImage(albedoPath, "albedo")
		if err != nil {
			return mgrdNormalizedOpts{}, err
		}
		if b := img.Bounds(); b.Dx() <= 0 || b.Dy() <= 0 {
			return mgrdNormalizedOpts{}, fmt.Errorf("gen mesh grid: albedo %s has empty dimensions %dx%d", albedoPath, b.Dx(), b.Dy())
		}
		albedo, albedoName = img, filepath.Base(albedoPath)
	}
	colorLin := [3]float32{1, 1, 1}
	if albedo == nil || strings.TrimSpace(opts.Color) != "" {
		var err error
		if colorLin, err = mgrdParseColor(opts.Color); err != nil {
			return mgrdNormalizedOpts{}, diag.Usagef("-base-color: %v", err)
		}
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
		solidBase:     opts.SolidBase,
		smooth:        opts.Smooth,
		invert:        opts.Invert,
		colorLin:      colorLin,
		materialName:  matName,
		albedo:        albedo,
		albedoName:    albedoName,
		roughness:     roughness,
	}, nil
}

func mgrdLoadHeightmap(path string) ([]float64, int, int, error) {
	img, err := mgrdLoadImage(path, "heightmap")
	if err != nil {
		return nil, 0, 0, err
	}
	return mgrdHeightGrid(img, path)
}

// mgrdLoadImage decodes the PNG or JPEG at path; role names it in errors.
func mgrdLoadImage(path, role string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("gen mesh grid: open %s %s: %w", role, path, err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("gen mesh grid: decode %s %s: %w", role, path, err)
	}
	return img, nil
}

// mgrdSmoothGrid runs passes of Laplacian smoothing over a cols x rows elevation grid, moving each sample halfway to the average of its four neighbours, with clamped borders.
func mgrdSmoothGrid(elev []float64, cols, rows, passes int) {
	if passes <= 0 {
		return
	}
	buf := make([]float64, len(elev))
	for range passes {
		for iz := range rows {
			izU, izD := max(iz-1, 0), min(iz+1, rows-1)
			for ix := range cols {
				ixL, ixR := max(ix-1, 0), min(ix+1, cols-1)
				avg := 0.25 * (elev[iz*cols+ixL] + elev[iz*cols+ixR] + elev[izU*cols+ix] + elev[izD*cols+ix])
				buf[iz*cols+ix] = 0.5*elev[iz*cols+ix] + 0.5*avg
			}
		}
		copy(elev, buf)
	}
}

// mgrdHeightGrid reads a heightmap's samples in [0, 1]; name identifies it in errors.
func mgrdHeightGrid(img image.Image, name string) ([]float64, int, int, error) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, 0, 0, fmt.Errorf("gen mesh grid: heightmap %s has empty dimensions %dx%d", name, w, h)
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

	// The skirt and the solid base share the perimeter walls; the solid base adds a bottom cap fan of a centre and one ring vertex per perimeter segment.
	wallDepth := cfg.skirtDepth
	if cfg.solidBase > 0 {
		wallDepth = cfg.solidBase
	}
	skirtVertCount := 0
	skirtTriCount := 0
	baseTriCount := 0
	if wallDepth > 0 {
		skirtVertCount = 2 * (cols + cols + rows + rows)
		skirtTriCount = 4 * (cfg.segsX + cfg.segsZ)
	}
	if cfg.solidBase > 0 {
		ring := 2 * (cfg.segsX + cfg.segsZ)
		skirtVertCount += 1 + ring
		baseTriCount = skirtTriCount + ring
		skirtTriCount = 0
	}

	positions := make([]math3d.Vec3, topVertCount, topVertCount+skirtVertCount)
	normals := make([]math3d.Vec3, topVertCount, topVertCount+skirtVertCount)
	uvs := make([]math3d.Vec2, topVertCount, topVertCount+skirtVertCount)
	indices := make([]uint32, 0, (topTriCount+skirtTriCount+baseTriCount)*3)

	// Keep float64 coordinates for exact area-weighted normal computation.
	topPos64 := make([][3]float64, topVertCount)

	// Heightmap elevations above BaseY, inverted and smoothed before the vertices take them.
	var elev []float64
	if usedHeightmap {
		elev = make([]float64, topVertCount)
		for iz := range rows {
			vNorm := float64(iz) / float64(cfg.segsZ)
			for ix := range cols {
				h := mgrdSampleBilinear(hGrid, hW, hH, float64(ix)/float64(cfg.segsX), vNorm)
				if cfg.invert {
					h = 1 - h
				}
				elev[iz*cols+ix] = h * cfg.heightScale
			}
		}
		mgrdSmoothGrid(elev, cols, rows, cfg.smooth)
	}

	for iz := range rows {
		vNorm := float64(iz) / float64(cfg.segsZ)
		z := (vNorm - 0.5) * cfg.depth
		for ix := range cols {
			uNorm := float64(ix) / float64(cfg.segsX)
			x := (uNorm - 0.5) * cfg.width
			y := cfg.baseY
			if usedHeightmap {
				y += elev[iz*cols+ix]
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

	// Optional perimeter skirt or solid-base walls down to BaseY - depth with crisp outward normals.
	if wallDepth > 0 {
		skirtY := cfg.baseY - wallDepth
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

	// Solid base: a flat bottom cap at the walls' foot, fanned from the centre over a ring that walks the perimeter so each (centre, ring[i], ring[i+1]) faces -Y.
	if cfg.solidBase > 0 {
		capY := float32(cfg.baseY - cfg.solidBase)
		down := math3d.Vec3{X: 0, Y: -1, Z: 0}
		centre := uint32(len(positions))
		positions = append(positions, math3d.Vec3{X: 0, Y: capY, Z: 0})
		normals = append(normals, down)
		uvs = append(uvs, math3d.Vec2{X: float32(0.5 * cfg.uvTileU), Y: float32(0.5 * cfg.uvTileV)})
		ringStart := uint32(len(positions))
		addRing := func(ix, iz int) {
			uNorm := float64(ix) / float64(cfg.segsX)
			vNorm := float64(iz) / float64(cfg.segsZ)
			positions = append(positions, math3d.Vec3{X: float32((uNorm - 0.5) * cfg.width), Y: capY, Z: float32((vNorm - 0.5) * cfg.depth)})
			normals = append(normals, down)
			uvs = append(uvs, math3d.Vec2{X: float32(uNorm * cfg.uvTileU), Y: float32(vNorm * cfg.uvTileV)})
		}
		for ix := range cfg.segsX {
			addRing(ix, 0)
		}
		for iz := range cfg.segsZ {
			addRing(cfg.segsX, iz)
		}
		for ix := cfg.segsX; ix > 0; ix-- {
			addRing(ix, cfg.segsZ)
		}
		for iz := cfg.segsZ; iz > 0; iz-- {
			addRing(0, iz)
		}
		ringCount := uint32(2 * (cfg.segsX + cfg.segsZ))
		for i := range ringCount {
			indices = append(indices, centre, ringStart+i, ringStart+(i+1)%ringCount)
		}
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

	mesh := sceneuvupright.Mesh(render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	})

	const (
		meshID   uint32 = 1
		matID    uint32 = 1
		nodeName        = "mesh_grid"
	)

	mat := scenemodel.Material{
		Name:      cfg.materialName,
		BaseColor: math3d.Vec4{X: cfg.colorLin[0], Y: cfg.colorLin[1], Z: cfg.colorLin[2], W: 1},
		Metallic:  0.0,
		Roughness: cfg.roughness,
	}
	if cfg.albedo != nil {
		mat.BaseColorTexture = &scenemodel.Texture{
			Name:    cfg.albedoName,
			Image:   cfg.albedo,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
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
		SolidBase:      cfg.solidBase,
		BaseTriangles:  baseTriCount,
		MinY:           minY,
		MaxY:           maxY,
	}
	return built, report, nil
}

// WriteMeshGridGLB generates a subdivided terrain/floor grid and writes it as a binary glTF (.glb) file.
func WriteMeshGridGLB(outPath string, opts MeshGridOptions) (MeshGridReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshGridReport{}, fmt.Errorf("gen mesh grid: output path is empty")
	}
	built, report, err := BuildMeshGrid(opts)
	if err != nil {
		return MeshGridReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshGridReport{}, fmt.Errorf("gen mesh grid: export GLB: %w", err)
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
