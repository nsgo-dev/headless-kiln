package authorcrowd

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultHeightmapWidth is the default terrain extent along X in metres.
	DefaultHeightmapWidth = 20.0
	// DefaultHeightmapDepth is the default terrain extent along Z in metres.
	DefaultHeightmapDepth = 20.0
	// DefaultHeightmapHeight is the default peak elevation in metres for luminance 1.0.
	DefaultHeightmapHeight = 5.0
	// DefaultHeightmapResolution is the default grid cell count per axis.
	DefaultHeightmapResolution = 64
	// MinHeightmapResolution is the minimum grid cell count per axis.
	MinHeightmapResolution = 4
	// MaxHeightmapResolution is the maximum grid cell count per axis.
	MaxHeightmapResolution = 256
	// DefaultHeightmapSmooth is the default Laplacian heightfield smoothing pass count.
	DefaultHeightmapSmooth = 0
	// MinHeightmapSmooth is the minimum smoothing pass count.
	MinHeightmapSmooth = 0
	// MaxHeightmapSmooth is the maximum smoothing pass count.
	MaxHeightmapSmooth = 10
	// DefaultHeightmapSkirt is the default downward border skirt depth in metres.
	DefaultHeightmapSkirt = 0.0
	// DefaultHeightmapSolidBase is the default solid slab base depth below y = 0 in metres.
	DefaultHeightmapSolidBase = 0.0
	// DefaultHeightmapColor is the fallback sRGB hex material colour when -albedo is not set.
	DefaultHeightmapColor = "#a8a298"
	// DefaultHeightmapRoughness is the default PBR roughness factor.
	DefaultHeightmapRoughness = 0.85
)

// HeightmapMeshOptions configures GenerateHeightmapMesh and GenerateHeightmapBuilt.
type HeightmapMeshOptions struct {
	// Heightmap is an optional pre-decoded heightmap image (takes precedence over HeightmapPath).
	Heightmap image.Image
	// HeightmapPath is the path to an 8-bit or 16-bit grayscale/RGB PNG heightmap.
	HeightmapPath string
	// Width is the grid extent along X in metres (> 0, default 20.0).
	Width float64
	// Depth is the grid extent along Z in metres (> 0, default 20.0).
	Depth float64
	// Height is the peak elevation in metres for luminance 1.0 (> 0, default 5.0).
	Height float64
	// Resolution is the number of grid cells per axis (default 64, clamped 4..256).
	Resolution int
	// Smooth is the number of Laplacian heightfield smoothing passes (default 0, clamped 0..10).
	Smooth int
	// Skirt extrudes downward vertical edge skirts around all 4 borders in metres (>= 0, default 0).
	Skirt float64
	// SolidBase closes the bottom at y = -SolidBase with side walls and a flat cap (>= 0, default 0).
	SolidBase float64
	// Albedo is an optional pre-decoded albedo image (takes precedence over AlbedoPath).
	Albedo image.Image
	// AlbedoPath is an optional PNG file embedded as the glTF material's baseColorTexture.
	AlbedoPath string
	// Invert inverts normalized height values (1 - h) before smoothing and scaling.
	Invert bool
	// Color is an optional sRGB hex material colour (#RRGGBB).
	Color string
	// Roughness is the PBR roughness factor in [0, 1] (default 0.85 when unset).
	Roughness    float64
	RoughnessSet bool
}

// HeightmapMeshBounds records an axis-aligned bounding box in metres.
type HeightmapMeshBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// HeightmapMeshReport summarizes the generated heightmap terrain or relief mesh.
type HeightmapMeshReport struct {
	InputWidth   int                 `json:"inputWidth"`
	InputHeight  int                 `json:"inputHeight"`
	Resolution   int                 `json:"resolution"`
	Width        float64             `json:"width"`
	Depth        float64             `json:"depth"`
	HeightScale  float64             `json:"heightScale"`
	MinElevation float64             `json:"minElevation"`
	MaxElevation float64             `json:"maxElevation"`
	Skirt        float64             `json:"skirt"`
	SolidBase    float64             `json:"solidBase"`
	HasAlbedo    bool                `json:"hasAlbedo"`
	Vertices     int                 `json:"vertices"`
	Triangles    int                 `json:"triangles"`
	Bounds       HeightmapMeshBounds `json:"bounds"`
}

type hmapNormalizedOpts struct {
	heightImg  image.Image
	albedoImg  image.Image
	albedoName string
	width      float64
	depth      float64
	height     float64
	resolution int
	smooth     int
	skirt      float64
	solidBase  float64
	invert     bool
	colorLin   [3]float32
	roughness  float64
}

// ParseHeightmapColor parses an sRGB #RRGGBB (or RRGGBB) hex string into linear RGB [0, 1].
func ParseHeightmapColor(s string) ([3]float32, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("heightmap: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("heightmap: invalid hex color %q", s)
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

// GenerateHeightmapBuilt builds a complete single-mesh scenemodel.Built and HeightmapMeshReport from opts.
func GenerateHeightmapBuilt(opts HeightmapMeshOptions) (*scenemodel.Built, HeightmapMeshReport, error) {
	cfg, err := hmapNormalizeOptions(opts)
	if err != nil {
		return nil, HeightmapMeshReport{}, err
	}
	mesh, rep, err := hmapBuildMesh(cfg)
	if err != nil {
		return nil, HeightmapMeshReport{}, err
	}

	const (
		meshID   uint32 = 1
		matID    uint32 = 1
		matName         = "heightmap_terrain"
		nodeName        = "heightmap_terrain"
	)

	mat := scenemodel.Material{
		Name:      matName,
		BaseColor: math3d.Vec4{X: cfg.colorLin[0], Y: cfg.colorLin[1], Z: cfg.colorLin[2], W: 1},
		Metallic:  0.0,
		Roughness: float32(cfg.roughness),
	}
	if cfg.albedoImg != nil {
		mat.BaseColorTexture = &scenemodel.Texture{
			Name:    cfg.albedoName,
			Image:   cfg.albedoImg,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
	}

	root := scene3d.NewNode("main")
	n := scene3d.NewNode(nodeName)
	_ = root.AddChild(n)

	d := &scenemodel.Drawable{
		Node: n,
		Parts: []scenemodel.Part{
			{
				Mesh:       mesh,
				MeshID:     meshID,
				Material:   mat,
				MaterialID: matID,
			},
		},
	}

	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{nodeName: n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	scenelod.NameMaterials(b, map[uint32]string{matID: matName})
	return b, rep, nil
}

// GenerateHeightmapMesh builds a standalone render3d.Mesh and HeightmapMeshReport from opts.
func GenerateHeightmapMesh(opts HeightmapMeshOptions) (render3d.Mesh, HeightmapMeshReport, error) {
	cfg, err := hmapNormalizeOptions(opts)
	if err != nil {
		return render3d.Mesh{}, HeightmapMeshReport{}, err
	}
	return hmapBuildMesh(cfg)
}

func hmapNormalizeOptions(o HeightmapMeshOptions) (hmapNormalizedOpts, error) {
	var cfg hmapNormalizedOpts

	if o.Heightmap != nil {
		cfg.heightImg = o.Heightmap
	} else if strings.TrimSpace(o.HeightmapPath) != "" {
		img, err := hmapLoadPNG(o.HeightmapPath, "heightmap")
		if err != nil {
			return cfg, err
		}
		cfg.heightImg = img
	} else {
		return cfg, errors.New("heightmap: input PNG heightmap is required")
	}

	hb := cfg.heightImg.Bounds()
	if hb.Dx() <= 0 || hb.Dy() <= 0 {
		return cfg, errors.New("heightmap: input heightmap image has empty bounds")
	}

	if o.Albedo != nil {
		cfg.albedoImg = o.Albedo
		cfg.albedoName = "albedo.png"
	} else if strings.TrimSpace(o.AlbedoPath) != "" {
		img, err := hmapLoadPNG(o.AlbedoPath, "albedo")
		if err != nil {
			return cfg, err
		}
		ab := img.Bounds()
		if ab.Dx() <= 0 || ab.Dy() <= 0 {
			return cfg, errors.New("heightmap: albedo image has empty bounds")
		}
		cfg.albedoImg = img
		cfg.albedoName = filepath.Base(o.AlbedoPath)
		if cfg.albedoName == "" || cfg.albedoName == "." {
			cfg.albedoName = "albedo.png"
		}
	}

	width := o.Width
	if width == 0 {
		width = DefaultHeightmapWidth
	}
	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return cfg, fmt.Errorf("heightmap: width must be > 0, got %v", width)
	}
	cfg.width = width

	depth := o.Depth
	if depth == 0 {
		depth = DefaultHeightmapDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return cfg, fmt.Errorf("heightmap: depth must be > 0, got %v", depth)
	}
	cfg.depth = depth

	height := o.Height
	if height == 0 {
		height = DefaultHeightmapHeight
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return cfg, fmt.Errorf("heightmap: height must be > 0, got %v", height)
	}
	cfg.height = height

	res := o.Resolution
	if res == 0 {
		res = DefaultHeightmapResolution
	}
	if res < MinHeightmapResolution {
		res = MinHeightmapResolution
	}
	if res > MaxHeightmapResolution {
		res = MaxHeightmapResolution
	}
	cfg.resolution = res

	smooth := o.Smooth
	if smooth < MinHeightmapSmooth {
		smooth = MinHeightmapSmooth
	}
	if smooth > MaxHeightmapSmooth {
		smooth = MaxHeightmapSmooth
	}
	cfg.smooth = smooth

	if math.IsNaN(o.Skirt) || math.IsInf(o.Skirt, 0) || o.Skirt < 0 {
		return cfg, fmt.Errorf("heightmap: skirt must be >= 0, got %v", o.Skirt)
	}
	cfg.skirt = o.Skirt

	if math.IsNaN(o.SolidBase) || math.IsInf(o.SolidBase, 0) || o.SolidBase < 0 {
		return cfg, fmt.Errorf("heightmap: solid-base must be >= 0, got %v", o.SolidBase)
	}
	cfg.solidBase = o.SolidBase

	if cfg.skirt > 0 && cfg.solidBase > 0 {
		return cfg, errors.New("heightmap: skirt and solid-base are mutually exclusive")
	}

	cfg.invert = o.Invert

	if strings.TrimSpace(o.Color) != "" {
		lin, err := ParseHeightmapColor(o.Color)
		if err != nil {
			return cfg, err
		}
		cfg.colorLin = lin
	} else if cfg.albedoImg != nil {
		// Neutral white factor so the embedded albedo texture is untinted.
		cfg.colorLin = [3]float32{1, 1, 1}
	} else {
		lin, _ := ParseHeightmapColor(DefaultHeightmapColor)
		cfg.colorLin = lin
	}

	roughness := o.Roughness
	if !o.RoughnessSet && roughness == 0 {
		roughness = DefaultHeightmapRoughness
	}
	if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
		return cfg, fmt.Errorf("heightmap: roughness must be in [0, 1], got %v", roughness)
	}
	cfg.roughness = roughness

	return cfg, nil
}

func hmapLoadPNG(path, role string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("heightmap: open %s PNG %s: %w", role, path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("heightmap: decode %s PNG %s: %w", role, path, err)
	}
	return img, nil
}

func hmapExtractLuma(img image.Image) (w, h int, luma []float64) {
	b := img.Bounds()
	w, h = b.Dx(), b.Dy()
	luma = make([]float64, w*h)

	if g16, ok := img.(*image.Gray16); ok {
		for y := range h {
			for x := range w {
				luma[y*w+x] = float64(g16.Gray16At(b.Min.X+x, b.Min.Y+y).Y) / 65535.0
			}
		}
		return w, h, luma
	}

	for y := range h {
		for x := range w {
			c := color.NRGBA64Model.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA64)
			luma[y*w+x] = (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 65535.0
		}
	}
	return w, h, luma
}

func hmapSampleBilinear(luma []float64, w, h int, u, v float64) float64 {
	u = hmapClamp01(u)
	v = hmapClamp01(v)

	fx := u * float64(w-1)
	fy := v * float64(h-1)

	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	x1 := x0 + 1
	if x1 >= w {
		x1 = w - 1
	}
	y1 := y0 + 1
	if y1 >= h {
		y1 = h - 1
	}

	tx := fx - float64(x0)
	ty := fy - float64(y0)

	c00 := luma[y0*w+x0]
	c10 := luma[y0*w+x1]
	c01 := luma[y1*w+x0]
	c11 := luma[y1*w+x1]

	c0 := c00 + tx*(c10-c00)
	c1 := c01 + tx*(c11-c01)
	return hmapClamp01(c0 + ty*(c1-c0))
}

func hmapSmoothGrid(elev []float64, cols, rows, passes int) {
	if passes <= 0 {
		return
	}
	buf := make([]float64, len(elev))
	for range passes {
		for iz := range rows {
			izU := iz - 1
			if izU < 0 {
				izU = 0
			}
			izD := iz + 1
			if izD >= rows {
				izD = rows - 1
			}
			for ix := range cols {
				ixL := ix - 1
				if ixL < 0 {
					ixL = 0
				}
				ixR := ix + 1
				if ixR >= cols {
					ixR = cols - 1
				}
				center := elev[iz*cols+ix]
				avg := 0.25 * (elev[iz*cols+ixL] + elev[iz*cols+ixR] + elev[izU*cols+ix] + elev[izD*cols+ix])
				buf[iz*cols+ix] = 0.5*center + 0.5*avg
			}
		}
		copy(elev, buf)
	}
}

func hmapBuildMesh(cfg hmapNormalizedOpts) (render3d.Mesh, HeightmapMeshReport, error) {
	inW, inH, luma := hmapExtractLuma(cfg.heightImg)

	res := cfg.resolution
	cols := res + 1
	rows := res + 1
	elev := make([]float64, cols*rows)

	for iz := range rows {
		v := float64(iz) / float64(res)
		for ix := range cols {
			u := float64(ix) / float64(res)
			val := hmapSampleBilinear(luma, inW, inH, u, v)
			if cfg.invert {
				val = 1.0 - val
			}
			elev[iz*cols+ix] = val * cfg.height
		}
	}

	hmapSmoothGrid(elev, cols, rows, cfg.smooth)

	minElev := math.Inf(1)
	maxElev := math.Inf(-1)
	for _, y := range elev {
		if y < minElev {
			minElev = y
		}
		if y > maxElev {
			maxElev = y
		}
	}

	halfW := cfg.width * 0.5
	halfD := cfg.depth * 0.5
	dx := cfg.width / float64(res)
	dz := cfg.depth / float64(res)

	topVerts := cols * rows
	topTris := res * res * 2
	extraVerts := 0
	extraTris := 0
	if cfg.skirt > 0 {
		extraVerts = 8 * cols
		extraTris = 8 * res
	} else if cfg.solidBase > 0 {
		extraVerts = 8*cols + 4*res + 1
		extraTris = 8*res + 4*res
	}

	positions := make([]math3d.Vec3, 0, topVerts+extraVerts)
	normals := make([]math3d.Vec3, 0, topVerts+extraVerts)
	uvs := make([]math3d.Vec2, 0, topVerts+extraVerts)
	indices := make([]uint32, 0, (topTris+extraTris)*3)

	// Emit top heightfield surface vertices with central-difference unit normals.
	for iz := range rows {
		v := float64(iz) / float64(res)
		z := -halfD + v*cfg.depth
		izU := iz - 1
		if izU < 0 {
			izU = 0
		}
		izD := iz + 1
		if izD >= rows {
			izD = rows - 1
		}
		dzSpan := float64(izD-izU) * dz

		for ix := range cols {
			u := float64(ix) / float64(res)
			x := -halfW + u*cfg.width
			y := elev[iz*cols+ix]

			ixL := ix - 1
			if ixL < 0 {
				ixL = 0
			}
			ixR := ix + 1
			if ixR >= cols {
				ixR = cols - 1
			}
			dxSpan := float64(ixR-ixL) * dx

			dhdx := (elev[iz*cols+ixR] - elev[iz*cols+ixL]) / dxSpan
			dhdz := (elev[izD*cols+ix] - elev[izU*cols+ix]) / dzSpan
			n := hmapNormalize3([3]float64{-dhdx, 1.0, -dhdz})

			positions = append(positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			normals = append(normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	// Emit top surface triangles (CCW upward +Y).
	for iz := range res {
		for ix := range res {
			v00 := uint32(iz*cols + ix)
			v10 := uint32(iz*cols + ix + 1)
			v01 := uint32((iz+1)*cols + ix)
			v11 := uint32((iz+1)*cols + ix + 1)
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}

	// Emit downward edge skirts or solid slab side walls + bottom cap.
	if cfg.skirt > 0 || cfg.solidBase > 0 {
		botY := func(topY float64) float64 {
			if cfg.solidBase > 0 {
				return -cfg.solidBase
			}
			return topY - cfg.skirt
		}

		addWall := func(nrm math3d.Vec3, flip bool, count int, sample func(i int) (x, yTop, z, u, v float64)) {
			base := uint32(len(positions))
			for i := range count {
				x, yTop, z, u, v := sample(i)
				yBot := botY(yTop)
				positions = append(positions,
					math3d.Vec3{X: float32(x), Y: float32(yTop), Z: float32(z)},
					math3d.Vec3{X: float32(x), Y: float32(yBot), Z: float32(z)},
				)
				normals = append(normals, nrm, nrm)
				uvs = append(uvs,
					math3d.Vec2{X: float32(u), Y: float32(v)},
					math3d.Vec2{X: float32(u), Y: float32(v)},
				)
			}
			for i := range count - 1 {
				p0 := base + uint32(2*i)
				b0 := base + uint32(2*i+1)
				p1 := base + uint32(2*(i+1))
				b1 := base + uint32(2*(i+1)+1)
				if flip {
					indices = append(indices, p0, b0, b1, p0, b1, p1)
				} else {
					indices = append(indices, p0, p1, b1, p0, b1, b0)
				}
			}
		}

		// North border (iz = 0, outward -Z): (p0, p1, b1), (p0, b1, b0)
		addWall(math3d.Vec3{X: 0, Y: 0, Z: -1}, false, cols, func(ix int) (float64, float64, float64, float64, float64) {
			u := float64(ix) / float64(res)
			return -halfW + u*cfg.width, elev[ix], -halfD, u, 0
		})
		// South border (iz = res, outward +Z): (p0, b0, b1), (p0, b1, p1)
		addWall(math3d.Vec3{X: 0, Y: 0, Z: 1}, true, cols, func(ix int) (float64, float64, float64, float64, float64) {
			u := float64(ix) / float64(res)
			return -halfW + u*cfg.width, elev[res*cols+ix], halfD, u, 1
		})
		// West border (ix = 0, outward -X): (p0, b0, b1), (p0, b1, p1)
		addWall(math3d.Vec3{X: -1, Y: 0, Z: 0}, true, rows, func(iz int) (float64, float64, float64, float64, float64) {
			v := float64(iz) / float64(res)
			return -halfW, elev[iz*cols], -halfD + v*cfg.depth, 0, v
		})
		// East border (ix = res, outward +X): (p0, p1, b1), (p0, b1, b0)
		addWall(math3d.Vec3{X: 1, Y: 0, Z: 0}, false, rows, func(iz int) (float64, float64, float64, float64, float64) {
			v := float64(iz) / float64(res)
			return halfW, elev[iz*cols+res], -halfD + v*cfg.depth, 1, v
		})
	}

	// Emit flat bottom cap for solid-base slab (outward -Y, watertight fan matching perimeter segments).
	if cfg.solidBase > 0 {
		yCap := float32(-cfg.solidBase)
		downN := math3d.Vec3{X: 0, Y: -1, Z: 0}
		centerIdx := uint32(len(positions))
		positions = append(positions, math3d.Vec3{X: 0, Y: yCap, Z: 0})
		normals = append(normals, downN)
		uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 0.5})

		ringStart := uint32(len(positions))
		// Perimeter ring in clockwise order from above so (center, ring[i], ring[i+1]) faces -Y:
		// North: ix = 0..res-1, iz = 0
		for ix := range res {
			u := float64(ix) / float64(res)
			positions = append(positions, math3d.Vec3{X: float32(-halfW + u*cfg.width), Y: yCap, Z: float32(-halfD)})
			normals = append(normals, downN)
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: 0})
		}
		// East: ix = res, iz = 0..res-1
		for iz := range res {
			v := float64(iz) / float64(res)
			positions = append(positions, math3d.Vec3{X: float32(halfW), Y: yCap, Z: float32(-halfD + v*cfg.depth)})
			normals = append(normals, downN)
			uvs = append(uvs, math3d.Vec2{X: 1, Y: float32(v)})
		}
		// South: ix = res..1, iz = res
		for ix := res; ix > 0; ix-- {
			u := float64(ix) / float64(res)
			positions = append(positions, math3d.Vec3{X: float32(-halfW + u*cfg.width), Y: yCap, Z: float32(halfD)})
			normals = append(normals, downN)
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: 1})
		}
		// West: ix = 0, iz = res..1
		for iz := res; iz > 0; iz-- {
			v := float64(iz) / float64(res)
			positions = append(positions, math3d.Vec3{X: float32(-halfW), Y: yCap, Z: float32(-halfD + v*cfg.depth)})
			normals = append(normals, downN)
			uvs = append(uvs, math3d.Vec2{X: 0, Y: float32(v)})
		}

		ringCount := uint32(4 * res)
		for i := range ringCount {
			a := ringStart + i
			b := ringStart + (i+1)%ringCount
			indices = append(indices, centerIdx, a, b)
		}
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	hmapEnsureTangents(&mesh)

	bounds := hmapComputeBounds(positions)
	rep := HeightmapMeshReport{
		InputWidth:   inW,
		InputHeight:  inH,
		Resolution:   res,
		Width:        cfg.width,
		Depth:        cfg.depth,
		HeightScale:  cfg.height,
		MinElevation: minElev,
		MaxElevation: maxElev,
		Skirt:        cfg.skirt,
		SolidBase:    cfg.solidBase,
		HasAlbedo:    cfg.albedoImg != nil,
		Vertices:     len(positions),
		Triangles:    len(indices) / 3,
		Bounds:       bounds,
	}
	return mesh, rep, nil
}

func hmapEnsureTangents(m *render3d.Mesh) {
	if len(m.Positions) == 0 {
		return
	}
	if err := authorcore.GenerateGLTFAwareTangents(m); err != nil || len(m.Tangents) != len(m.Positions) {
		m.Tangents = make([]math3d.Vec4, len(m.Positions))
	}
	for i, tg := range m.Tangents {
		l := math.Sqrt(float64(tg.X)*float64(tg.X) + float64(tg.Y)*float64(tg.Y) + float64(tg.Z)*float64(tg.Z))
		if math.IsNaN(l) || math.IsInf(l, 0) || l < 1e-4 || math.IsNaN(float64(tg.W)) {
			n := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
			up := [3]float64{0, 1, 0}
			if math.Abs(n[1]) > 0.9 {
				up = [3]float64{1, 0, 0}
			}
			t := hmapNormalize3(hmapCross3(up, n))
			m.Tangents[i] = math3d.Vec4{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: 1}
		}
	}
}

func hmapComputeBounds(pos []math3d.Vec3) HeightmapMeshBounds {
	if len(pos) == 0 {
		return HeightmapMeshBounds{}
	}
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range pos {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if x < bMin[0] {
			bMin[0] = x
		}
		if y < bMin[1] {
			bMin[1] = y
		}
		if z < bMin[2] {
			bMin[2] = z
		}
		if x > bMax[0] {
			bMax[0] = x
		}
		if y > bMax[1] {
			bMax[1] = y
		}
		if z > bMax[2] {
			bMax[2] = z
		}
	}
	return HeightmapMeshBounds{
		Min:  bMin,
		Max:  bMax,
		Size: [3]float64{bMax[0] - bMin[0], bMax[1] - bMin[1], bMax[2] - bMin[2]},
	}
}

func hmapClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func hmapCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func hmapNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}
