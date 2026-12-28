package authorsolidify

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultPBRSwatchCellSize is the default width and height in pixels of each swatch cell in the baked palette texture.
	DefaultPBRSwatchCellSize = 8
)

// PBRSwatchOptions configures BakePBRSwatchBuilt and BakePBRSwatchGLBFile.
type PBRSwatchOptions struct {
	CellSize int
	PackPBR  bool
}

// DefaultPBRSwatchOptions returns the default low-poly PBR color-palette atlas baking settings.
func DefaultPBRSwatchOptions() PBRSwatchOptions {
	return PBRSwatchOptions{
		CellSize: DefaultPBRSwatchCellSize,
		PackPBR:  true,
	}
}

// PBRSwatchReport summarizes draw-call, material, palette texture, and geometry metrics for a swatch bake.
type PBRSwatchReport struct {
	MaterialsBefore         int  `json:"materialsBefore"`
	MaterialsAfter          int  `json:"materialsAfter"`
	PrimitivesBefore        int  `json:"primitivesBefore"`
	PrimitivesAfter         int  `json:"primitivesAfter"`
	SwatchCount             int  `json:"swatchCount"`
	TextureWidth            int  `json:"textureWidth"`
	TextureHeight           int  `json:"textureHeight"`
	HasMetallicRoughnessMap bool `json:"hasMetallicRoughnessMap"`
	HasEmissiveMap          bool `json:"hasEmissiveMap"`
	Vertices                int  `json:"vertices"`
	Triangles               int  `json:"triangles"`
	// Flattened lists the materials, in the order they are first drawn, whose textures the palette reduces to one value.
	Flattened []SwatchFlattened `json:"-"`
}

// SwatchFlattened is a material whose swatch leaves out what its textures show.
type SwatchFlattened struct {
	Material string
	// Textures names the maps that hold more than one color or are not in the palette at all.
	Textures []string
}

type swatMatKey struct {
	r, g, b, a int32
	metallic   int32
	roughness  int32
	er, eg, eb int32
}

type swatEntry struct {
	baseColor math3d.Vec4
	metallic  float64
	roughness float64
	emissive  math3d.Vec3
}

type swatOpaquePart struct {
	part      scenemodel.Part
	swatchIdx int
}

// BakePBRSwatchGLBFile loads a GLB file, bakes its opaque PBR materials into a single palette atlas,
// remaps UVs to swatch cell centers, merges opaque primitives into one draw call, and returns
// the resulting GLB bytes, the baked baseColor palette PNG bytes, and a PBRSwatchReport.
func BakePBRSwatchGLBFile(path string, opts PBRSwatchOptions) ([]byte, []byte, PBRSwatchReport, error) {
	built, err := swatLoadGLB(path)
	if err != nil {
		return nil, nil, PBRSwatchReport{}, fmt.Errorf("swatch: load %q: %w", path, err)
	}
	baked, palettePNG, rep, err := BakePBRSwatchBuilt(built, opts)
	if err != nil {
		return nil, nil, PBRSwatchReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(baked, nil)
	if err != nil {
		return nil, nil, PBRSwatchReport{}, fmt.Errorf("swatch: export GLB: %w", err)
	}
	return glbBytes, palettePNG, rep, nil
}

// BakePBRSwatchBuilt converts a multi-material built scene into a single-material palette-textured
// built scene (preserving any AlphaBlend transparent primitives separately) and returns the
// rebuilt scene, the encoded baseColor palette PNG bytes, and a PBRSwatchReport.
func BakePBRSwatchBuilt(built *scenemodel.Built, opts PBRSwatchOptions) (*scenemodel.Built, []byte, PBRSwatchReport, error) {
	if built == nil {
		return nil, nil, PBRSwatchReport{}, errors.New("swatch: nil built scene")
	}
	if opts.CellSize == 0 {
		opts.CellSize = DefaultPBRSwatchCellSize
	}
	if opts.CellSize < 1 {
		return nil, nil, PBRSwatchReport{}, fmt.Errorf("swatch: cell-size must be >= 1, got %d", opts.CellSize)
	}

	var (
		rep           PBRSwatchReport
		opaqueParts   []swatOpaquePart
		blendParts    []scenemodel.Part
		swatches      []swatEntry
		swatchByKey   = make(map[swatMatKey]int)
		seenMatIDs    = make(map[uint32]bool)
		seenZeroMats  = make(map[swatMatKey]bool)
		seenFlattened = make(map[string]bool)
		anyDoubleSide bool
	)

	for _, d := range built.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && (!d.Node.EffectiveVisible() || !d.Node.EffectiveEnabled()) {
			continue
		}
		worldMat := math3d.Mat4Identity()
		if d.Node != nil {
			worldMat = d.Node.WorldMatrix()
		}
		for pi := range d.Parts {
			p := d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			baked := swatBakePartWorld(p, worldMat)
			if len(baked.Mesh.Indices) < 3 {
				continue
			}

			rep.PrimitivesBefore++
			entry := swatExtractEntry(p.Material)
			key := swatMakeMatKey(entry)
			if p.MaterialID != 0 {
				if !seenMatIDs[p.MaterialID] {
					seenMatIDs[p.MaterialID] = true
					rep.MaterialsBefore++
				}
			} else if !seenZeroMats[key] {
				seenZeroMats[key] = true
				rep.MaterialsBefore++
			}

			if p.Material.AlphaMode == render3d.AlphaBlend {
				blendParts = append(blendParts, baked)
				continue
			}

			if name := p.MaterialExportName(); !seenFlattened[name] {
				seenFlattened[name] = true
				if maps := swatLostTextures(&p.Material); len(maps) > 0 {
					rep.Flattened = append(rep.Flattened, SwatchFlattened{Material: name, Textures: maps})
				}
			}

			if p.Material.DoubleSided {
				anyDoubleSide = true
			}
			idx, ok := swatchByKey[key]
			if !ok {
				idx = len(swatches)
				swatchByKey[key] = idx
				swatches = append(swatches, entry)
			}
			opaqueParts = append(opaqueParts, swatOpaquePart{
				part:      baked,
				swatchIdx: idx,
			})
		}
	}

	if rep.PrimitivesBefore == 0 {
		return nil, nil, PBRSwatchReport{}, errors.New("swatch: input contains no renderable triangles")
	}
	if len(opaqueParts) == 0 {
		return nil, nil, PBRSwatchReport{}, errors.New("swatch: input contains no opaque triangles")
	}

	swatchCount := len(swatches)
	grid := int(math.Ceil(math.Sqrt(float64(swatchCount))))
	if grid < 1 {
		grid = 1
	}
	texSize := swatNextPow2(grid * opts.CellSize)
	texW, texH := texSize, texSize

	hasEmissive := false
	maxEmissive := 1.0
	for _, s := range swatches {
		if s.emissive.X > 1e-6 || s.emissive.Y > 1e-6 || s.emissive.Z > 1e-6 {
			hasEmissive = true
			if float64(s.emissive.X) > maxEmissive {
				maxEmissive = float64(s.emissive.X)
			}
			if float64(s.emissive.Y) > maxEmissive {
				maxEmissive = float64(s.emissive.Y)
			}
			if float64(s.emissive.Z) > maxEmissive {
				maxEmissive = float64(s.emissive.Z)
			}
		}
	}

	baseImg := swatBakeBaseColorImage(swatches, grid, opts.CellSize, texW, texH)
	palettePNG, err := swatEncodePNG(baseImg)
	if err != nil {
		return nil, nil, PBRSwatchReport{}, fmt.Errorf("swatch: encode baseColor palette PNG: %w", err)
	}

	sampler := render3d.SamplerNearestClamp()
	paletteMat := scenemodel.Material{
		Name:        "swatch_palette",
		BaseColor:   math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Metallic:    0,
		Roughness:   1,
		IOR:         1.5,
		AlphaMode:   render3d.AlphaOpaque,
		DoubleSided: anyDoubleSide,
		BaseColorTexture: &scenemodel.Texture{
			Name:    "swatch_baseColor.png",
			Image:   baseImg,
			Sampler: sampler,
		},
	}

	if opts.PackPBR {
		mrImg := swatBakeMetallicRoughnessImage(swatches, grid, opts.CellSize, texW, texH)
		paletteMat.Metallic = 1
		paletteMat.Roughness = 1
		paletteMat.MetallicRoughnessTexture = &scenemodel.Texture{
			Name:    "swatch_metallicRoughness.png",
			Image:   mrImg,
			Sampler: sampler,
		}
	} else if swatchCount == 1 {
		paletteMat.Metallic = float32(swatches[0].metallic)
		paletteMat.Roughness = float32(swatches[0].roughness)
	}

	if hasEmissive {
		emImg := swatBakeEmissiveImage(swatches, grid, opts.CellSize, texW, texH, maxEmissive)
		paletteMat.Emissive = math3d.Vec3{
			X: float32(maxEmissive),
			Y: float32(maxEmissive),
			Z: float32(maxEmissive),
		}
		paletteMat.EmissiveTexture = &scenemodel.Texture{
			Name:    "swatch_emissive.png",
			Image:   emImg,
			Sampler: sampler,
		}
	}

	// Remap every opaque part's TEXCOORD_0 to the exact UV center of its swatch cell.
	for i := range opaqueParts {
		idx := opaqueParts[i].swatchIdx
		row := idx / grid
		col := idx % grid
		u := float32((float64(col) + 0.5) * float64(opts.CellSize) / float64(texW))
		v := float32((float64(row) + 0.5) * float64(opts.CellSize) / float64(texH))
		nVerts := len(opaqueParts[i].part.Mesh.Positions)
		uvs := make([]math3d.Vec2, nVerts)
		for vi := range nVerts {
			uvs[vi] = math3d.Vec2{X: u, Y: v}
		}
		opaqueParts[i].part.Mesh.UVs = uvs
	}

	mergedOpaque := swatMergeOpaqueParts(opaqueParts, paletteMat)
	finalParts := make([]scenemodel.Part, 0, 1+len(blendParts))
	finalParts = append(finalParts, mergedOpaque)

	nextMatID := uint32(2)
	blendMatIDs := make(map[uint32]uint32)
	for i := range blendParts {
		bp := blendParts[i]
		if bp.MaterialID != 0 {
			if mapped, ok := blendMatIDs[bp.MaterialID]; ok {
				bp.MaterialID = mapped
			} else {
				blendMatIDs[bp.MaterialID] = nextMatID
				bp.MaterialID = nextMatID
				nextMatID++
			}
		} else {
			bp.MaterialID = nextMatID
			nextMatID++
		}
		finalParts = append(finalParts, bp)
	}

	aabb := math3d.AABBEmpty()
	for i := range finalParts {
		finalParts[i].MeshID = uint32(i + 1)
		rep.Vertices += len(finalParts[i].Mesh.Positions)
		rep.Triangles += len(finalParts[i].Mesh.Indices) / 3
		for _, v := range finalParts[i].Mesh.Positions {
			aabb = aabb.ExpandPoint(v)
		}
	}

	rep.MaterialsAfter = int(nextMatID - 1)
	rep.PrimitivesAfter = len(finalParts)
	rep.SwatchCount = swatchCount
	rep.TextureWidth = texW
	rep.TextureHeight = texH
	rep.HasMetallicRoughnessMap = opts.PackPBR
	rep.HasEmissiveMap = hasEmissive

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("swatch")
	node.SetParent(root, false)
	node.SetLocalBounds(aabb)

	out := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"swatch": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "swatch",
			Parts:  finalParts,
		}},
		Meshes:    len(finalParts),
		Materials: rep.MaterialsAfter,
	}
	return out, palettePNG, rep, nil
}

func swatLoadGLB(path string) (*scenemodel.Built, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, err
	}
	dir := filepath.Dir(absPath)
	base := filepath.Base(absPath)
	wrapper := filepath.Join(dir, "_kiln_swatch_wrapper.scene.yaml")
	sc, _, err := sceneclothedit1.LoadWrappedModel(wrapper, path, scenecore8.WrapModelYAML("asset", "asset", base), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil {
		return nil, err
	}
	return sc.Built, nil
}

func swatExtractEntry(m scenemodel.Material) swatEntry {
	bc := m.BaseColor
	if m.BaseColorTexture != nil && m.BaseColorTexture.Image != nil {
		avg := swatAverageSRGBImageLinear(m.BaseColorTexture.Image)
		bc = math3d.Vec4{
			X: bc.X * avg.X,
			Y: bc.Y * avg.Y,
			Z: bc.Z * avg.Z,
			W: bc.W * avg.W,
		}
	}
	bc = math3d.Vec4{
		X: float32(swatClamp01(float64(bc.X))),
		Y: float32(swatClamp01(float64(bc.Y))),
		Z: float32(swatClamp01(float64(bc.Z))),
		W: float32(swatClamp01(float64(bc.W))),
	}
	em := math3d.Vec3{
		X: float32(math.Max(0, float64(m.Emissive.X))),
		Y: float32(math.Max(0, float64(m.Emissive.Y))),
		Z: float32(math.Max(0, float64(m.Emissive.Z))),
	}
	if m.EmissiveTexture != nil && m.EmissiveTexture.Image != nil {
		avg := swatAverageSRGBImageLinear(m.EmissiveTexture.Image)
		em = math3d.Vec3{X: em.X * avg.X, Y: em.Y * avg.Y, Z: em.Z * avg.Z}
	}
	metallic, roughness := float64(m.Metallic), float64(m.Roughness)
	if m.MetallicRoughnessTexture != nil && m.MetallicRoughnessTexture.Image != nil {
		g, b := swatAverageGB(m.MetallicRoughnessTexture.Image)
		roughness *= g
		metallic *= b
	}
	return swatEntry{
		baseColor: bc,
		metallic:  swatClamp01(metallic),
		roughness: swatClamp01(roughness),
		emissive:  em,
	}
}

// swatAverageGB returns the mean green and blue of a linear image, the roughness and the metalness of a glTF metallic-roughness map.
func swatAverageGB(img image.Image) (g, b float64) {
	r := img.Bounds()
	if r.Empty() {
		return 1, 1
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			g += float64(c.G) / 255
			b += float64(c.B) / 255
		}
	}
	n := float64(r.Dx() * r.Dy())
	return g / n, b / n
}

// swatLostTextures names m's maps whose content a swatch cannot hold: all but those that are one color throughout, which the palette takes over whole or, for a normal or an occlusion map, change nothing.
func swatLostTextures(m *scenemodel.Material) []string {
	var lost []string
	for _, t := range sceneuvsets.AllTextures(m) {
		if tex := *t.Field; tex.Image == nil || !swatOneColor(tex.Image) {
			lost = append(lost, t.Name+" map")
		}
	}
	return lost
}

func swatOneColor(img image.Image) bool {
	r := img.Bounds()
	if r.Empty() {
		return true
	}
	first := color.NRGBAModel.Convert(img.At(r.Min.X, r.Min.Y))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if color.NRGBAModel.Convert(img.At(x, y)) != first {
				return false
			}
		}
	}
	return true
}

func swatAverageSRGBImageLinear(img image.Image) math3d.Vec4 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	}
	var sumR, sumG, sumB, sumA float64
	count := float64(w * h)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			sumR += swatSRGBToLinear(float64(c.R) / 255.0)
			sumG += swatSRGBToLinear(float64(c.G) / 255.0)
			sumB += swatSRGBToLinear(float64(c.B) / 255.0)
			sumA += float64(c.A) / 255.0
		}
	}
	return math3d.Vec4{
		X: float32(sumR / count),
		Y: float32(sumG / count),
		Z: float32(sumB / count),
		W: float32(sumA / count),
	}
}

func swatMakeMatKey(e swatEntry) swatMatKey {
	q := func(v float64) int32 {
		return int32(math.Round(v * 1e5))
	}
	return swatMatKey{
		r:         q(float64(e.baseColor.X)),
		g:         q(float64(e.baseColor.Y)),
		b:         q(float64(e.baseColor.Z)),
		a:         q(float64(e.baseColor.W)),
		metallic:  q(e.metallic),
		roughness: q(e.roughness),
		er:        q(float64(e.emissive.X)),
		eg:        q(float64(e.emissive.Y)),
		eb:        q(float64(e.emissive.Z)),
	}
}

func swatBakeBaseColorImage(swatches []swatEntry, grid, cellSize, texW, texH int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, texW, texH))
	for y := 0; y < texH; y++ {
		row := y / cellSize
		if row >= grid {
			row = grid - 1
		}
		for x := 0; x < texW; x++ {
			col := x / cellSize
			if col >= grid {
				col = grid - 1
			}
			idx := row*grid + col
			if idx >= len(swatches) {
				idx = len(swatches) - 1
			}
			bc := swatches[idx].baseColor
			img.SetNRGBA(x, y, color.NRGBA{
				R: swatLinearToSRGB(float64(bc.X)),
				G: swatLinearToSRGB(float64(bc.Y)),
				B: swatLinearToSRGB(float64(bc.Z)),
				A: swatLinearToByte(float64(bc.W)),
			})
		}
	}
	return img
}

func swatBakeMetallicRoughnessImage(swatches []swatEntry, grid, cellSize, texW, texH int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, texW, texH))
	for y := 0; y < texH; y++ {
		row := y / cellSize
		if row >= grid {
			row = grid - 1
		}
		for x := 0; x < texW; x++ {
			col := x / cellSize
			if col >= grid {
				col = grid - 1
			}
			idx := row*grid + col
			if idx >= len(swatches) {
				idx = len(swatches) - 1
			}
			s := swatches[idx]
			img.SetNRGBA(x, y, color.NRGBA{
				R: 255,
				G: swatLinearToByte(s.roughness),
				B: swatLinearToByte(s.metallic),
				A: 255,
			})
		}
	}
	return img
}

func swatBakeEmissiveImage(swatches []swatEntry, grid, cellSize, texW, texH int, maxEmissive float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, texW, texH))
	invMax := 1.0 / maxEmissive
	for y := 0; y < texH; y++ {
		row := y / cellSize
		if row >= grid {
			row = grid - 1
		}
		for x := 0; x < texW; x++ {
			col := x / cellSize
			if col >= grid {
				col = grid - 1
			}
			idx := row*grid + col
			if idx >= len(swatches) {
				idx = len(swatches) - 1
			}
			em := swatches[idx].emissive
			img.SetNRGBA(x, y, color.NRGBA{
				R: swatLinearToSRGB(float64(em.X) * invMax),
				G: swatLinearToSRGB(float64(em.Y) * invMax),
				B: swatLinearToSRGB(float64(em.Z) * invMax),
				A: 255,
			})
		}
	}
	return img
}

func swatEncodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func swatMergeOpaqueParts(parts []swatOpaquePart, mat scenemodel.Material) scenemodel.Part {
	totalVerts := 0
	totalIdx := 0
	anyNormals := false
	for i := range parts {
		m := &parts[i].part.Mesh
		totalVerts += len(m.Positions)
		totalIdx += len(m.Indices)
		if len(m.Normals) == len(m.Positions) && len(m.Positions) > 0 {
			anyNormals = true
		}
	}

	pos := make([]math3d.Vec3, 0, totalVerts)
	uvs := make([]math3d.Vec2, 0, totalVerts)
	var nrm []math3d.Vec3
	if anyNormals {
		nrm = make([]math3d.Vec3, 0, totalVerts)
	}
	idx := make([]uint32, 0, totalIdx)

	for i := range parts {
		m := &parts[i].part.Mesh
		base := uint32(len(pos))
		pos = append(pos, m.Positions...)
		uvs = append(uvs, m.UVs...)
		if anyNormals {
			if len(m.Normals) == len(m.Positions) {
				nrm = append(nrm, m.Normals...)
			} else {
				nrm = append(nrm, swatComputeVertexNormals(m.Positions, m.Indices)...)
			}
		}
		for _, vi := range m.Indices {
			idx = append(idx, base+vi)
		}
	}

	return scenemodel.Part{
		MeshID:     1,
		MaterialID: 1,
		Material:   mat,
		Mesh: render3d.Mesh{
			Positions: pos,
			Normals:   nrm,
			UVs:       uvs,
			Indices:   idx,
		},
	}
}

func swatComputeVertexNormals(positions []math3d.Vec3, indices []uint32) []math3d.Vec3 {
	nrm := make([]math3d.Vec3, len(positions))
	for i := 0; i+2 < len(indices); i += 3 {
		i0, i1, i2 := indices[i], indices[i+1], indices[i+2]
		if int(i0) >= len(positions) || int(i1) >= len(positions) || int(i2) >= len(positions) {
			continue
		}
		e1 := positions[i1].Sub(positions[i0])
		e2 := positions[i2].Sub(positions[i0])
		fn := e1.Cross(e2)
		nrm[i0] = nrm[i0].Add(fn)
		nrm[i1] = nrm[i1].Add(fn)
		nrm[i2] = nrm[i2].Add(fn)
	}
	for i := range nrm {
		if l := nrm[i].Len(); l > 1e-12 {
			nrm[i] = nrm[i].Scale(1 / l)
		} else {
			nrm[i] = math3d.Vec3{Y: 1}
		}
	}
	return nrm
}

func swatBakePartWorld(p scenemodel.Part, world math3d.Mat4) scenemodel.Part {
	out := scenemodel.Part{
		MeshID:     p.MeshID,
		MaterialID: p.MaterialID,
		Material:   p.Material,
	}

	src := p.Mesh
	nVerts := len(src.Positions)
	identity := world.ApproxEqual(math3d.Mat4Identity(), 1e-6)
	flipWinding := !identity && world.Det() < 0

	pos := make([]math3d.Vec3, nVerts)
	if identity {
		copy(pos, src.Positions)
	} else {
		for i, v := range src.Positions {
			pos[i] = world.TransformPoint(v)
		}
	}

	var nrm []math3d.Vec3
	if len(src.Normals) == nVerts {
		nrm = make([]math3d.Vec3, nVerts)
		if identity {
			copy(nrm, src.Normals)
		} else {
			nMat := world
			if inv, ok := world.Inverse(); ok {
				nMat = inv.Transpose()
			}
			for i, v := range src.Normals {
				n := nMat.TransformDir(v)
				if l := n.Len(); l > 1e-12 {
					n = n.Scale(1 / l)
				}
				nrm[i] = n
			}
		}
	}

	var uvs []math3d.Vec2
	if len(src.UVs) == nVerts {
		uvs = make([]math3d.Vec2, nVerts)
		copy(uvs, src.UVs)
	}

	var idx []uint32
	if len(src.Indices) > 0 {
		triLen := (len(src.Indices) / 3) * 3
		idx = make([]uint32, triLen)
		copy(idx, src.Indices[:triLen])
	} else {
		triLen := (nVerts / 3) * 3
		idx = make([]uint32, triLen)
		for i := range triLen {
			idx[i] = uint32(i)
		}
	}
	if flipWinding {
		for i := 0; i+2 < len(idx); i += 3 {
			idx[i+1], idx[i+2] = idx[i+2], idx[i+1]
		}
	}

	out.Mesh = render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		UVs:       uvs,
		Indices:   idx,
	}
	return out
}

func swatNextPow2(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

func swatClamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func swatLinearToByte(v float64) uint8 {
	return uint8(math.Round(swatClamp01(v) * 255.0))
}

func swatLinearToSRGB(c float64) uint8 {
	c = swatClamp01(c)
	var s float64
	if c <= 0.0031308 {
		s = 12.92 * c
	} else {
		s = 1.055*math.Pow(c, 1.0/2.4) - 0.055
	}
	return uint8(math.Round(swatClamp01(s) * 255.0))
}

func swatSRGBToLinear(s float64) float64 {
	s = swatClamp01(s)
	if s <= 0.04045 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}
