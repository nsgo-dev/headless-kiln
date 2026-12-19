package mediasprite

import (
	"fmt"
	"image"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// TexLayerVersion is the only spec version TexLayerBake accepts.
const TexLayerVersion = 1

// TexLayer size bounds and defaults.
const (
	TexLayerMinSize     = 16
	TexLayerMaxSize     = 4096
	TexLayerDefaultSize = 512
	TexLayerMaxLayers   = 16
)

// TexLayerSpec is a declarative layered PBR material: a base surface and the layers mixed over it, as Blender's Mix Shader chains over Principled BSDFs are baked down to one glTF texture set.
type TexLayerSpec struct {
	Version int    `yaml:"version"`
	Name    string `yaml:"name"`
	// Size is the square output resolution; 0 takes the first map's width, else TexLayerDefaultSize.
	Size   int              `yaml:"size"`
	Base   TexLayerMaterial `yaml:"base"`
	Layers []TexLayerLayer  `yaml:"layers"`
	// AlphaMode, AlphaCutoff and DoubleSided carry Principled BSDF's blend settings into the written material: opaque, cutout, hash or blend.
	AlphaMode   string   `yaml:"alphaMode"`
	AlphaCutoff *float64 `yaml:"alphaCutoff"`
	DoubleSided bool     `yaml:"doubleSided"`
}

// TexLayerMaterial is one surface's Principled BSDF inputs, each a constant or a map.
type TexLayerMaterial struct {
	Color          string   `yaml:"color"`
	ColorMap       string   `yaml:"colorMap"`
	Alpha          *float64 `yaml:"alpha"`
	Roughness      *float64 `yaml:"roughness"`
	RoughnessMap   string   `yaml:"roughnessMap"`
	Metallic       *float64 `yaml:"metallic"`
	MetallicMap    string   `yaml:"metallicMap"`
	ORMMap         string   `yaml:"ormMap"`
	NormalMap      string   `yaml:"normalMap"`
	NormalStrength *float64 `yaml:"normalStrength"`
	DirectX        bool     `yaml:"directx"`
	// Height and HeightMap give the surface relief; a layer with neither leaves the relief below it.
	Height           *float64 `yaml:"height"`
	HeightMap        string   `yaml:"heightMap"`
	Bump             *TexBump `yaml:"bump"`
	Emissive         string   `yaml:"emissive"`
	EmissiveMap      string   `yaml:"emissiveMap"`
	EmissiveStrength *float64 `yaml:"emissiveStrength"`
	// Tile repeats this surface's maps across the output, as a Mapping node's scale; 0 is 1.
	Tile float64 `yaml:"tile"`
}

// TexBump is Blender's Bump node: the height map's slope times Distance perturbs the normal, mixed in by Strength.
type TexBump struct {
	Strength *float64 `yaml:"strength"`
	Distance *float64 `yaml:"distance"`
}

// TexLayerLayer is one Mix Shader step: its surface replaces the stack below where its mask is white.
type TexLayerLayer struct {
	Name     string           `yaml:"name"`
	Material TexLayerMaterial `yaml:"material"`
	// Blend is the Mix Color mode the layer's base color mixes with: mix, multiply, screen, overlay, soft-light, add, subtract, darken or lighten.
	Blend   string       `yaml:"blend"`
	Opacity *float64     `yaml:"opacity"`
	Mask    TexLayerMask `yaml:"mask"`
	// HeightBlend is the transition width of a height-aware mix against the stack's height, 0 for a plain mix.
	HeightBlend float64 `yaml:"heightBlend"`
	// Normal is mix (lerp toward the layer's normal) or rnm (the layer's normal laid over the stack's as detail).
	Normal string `yaml:"normal"`
}

// TexLayerMask is a layer's factor: a source, then invert, breakup noise and a Color Ramp, in that order.
type TexLayerMask struct {
	// From is constant, file, curvature (convex, Blender's Pointiness), cavity (concave), ao (Ambient Occlusion of the stack's height, white where open), height (the stack's height) or noise.
	From    string   `yaml:"from"`
	Value   *float64 `yaml:"value"`
	File    string   `yaml:"file"`
	Channel string   `yaml:"channel"`
	// Radius is the curvature or AO sample radius in texels.
	Radius   int      `yaml:"radius"`
	Strength *float64 `yaml:"strength"`
	// Type, Scale and Seed configure a noise source.
	Type    string          `yaml:"type"`
	Scale   int             `yaml:"scale"`
	Seed    int64           `yaml:"seed"`
	Invert  bool            `yaml:"invert"`
	Breakup *TexMaskBreakup `yaml:"breakup"`
	// Ramp is a two-stop Color Ramp [black, white] remapping the mask.
	Ramp   []float64 `yaml:"ramp"`
	Interp string    `yaml:"interp"`
}

// TexMaskBreakup multiplies a mask by tileable noise, Amount 0 leaving it whole and 1 by the noise itself.
type TexMaskBreakup struct {
	Type   string  `yaml:"type"`
	Scale  int     `yaml:"scale"`
	Seed   int64   `yaml:"seed"`
	Amount float64 `yaml:"amount"`
}

// TexLayerResult holds the baked glTF PBR texture set.
type TexLayerResult struct {
	Albedo   *image.NRGBA // sRGB base color, alpha in A
	Normal   *image.NRGBA // OpenGL tangent-space normal
	ORM      *image.NRGBA // R occlusion, G roughness, B metallic
	Height   *image.NRGBA
	Emissive *image.NRGBA // nil when nothing glows; sRGB color scaled by 1/EmissiveScale
	// EmissiveScale is the largest emission strength, which the material's emissiveMap strength restores.
	EmissiveScale float64
	Masks         []*image.NRGBA
	Report        TexLayerReport
}

// TexLayerReport summarizes a bake.
type TexLayerReport struct {
	Name          string                `json:"name"`
	Size          int                   `json:"size"`
	Layers        []TexLayerLayerReport `json:"layers"`
	MeanRoughness float64               `json:"meanRoughness"`
	MeanMetallic  float64               `json:"meanMetallic"`
	MeanAlpha     float64               `json:"meanAlpha"`
	Emissive      bool                  `json:"emissive"`
}

// TexLayerLayerReport gives how much of the surface a layer took.
type TexLayerLayerReport struct {
	Name string `json:"name"`
	From string `json:"from"`
	// Coverage is the mean final mix factor, after opacity and height blending.
	Coverage float64 `json:"coverage"`
}

// texlSurface is a material sampled at the output resolution, colors in linear light.
type texlSurface struct {
	col, emis      []float64 // 3 per texel
	nrm            []float64 // 3 per texel, unit
	alpha, rough   []float64
	metal, ao, hgt []float64
	glows          bool
	// hasHeight is false when the material sets neither height nor heightMap, so mixing it in keeps the relief below, as paint over a bumped plate does.
	hasHeight   bool
	emissiveMax float64
}

// TexLayerBake evaluates spec bottom to top; relative map paths resolve against dir.
func TexLayerBake(spec *TexLayerSpec, dir string) (*TexLayerResult, error) {
	if spec == nil {
		return nil, fmt.Errorf("media: nil texlayer spec")
	}
	if spec.Version != TexLayerVersion {
		return nil, fmt.Errorf("version must be %d, got %d", TexLayerVersion, spec.Version)
	}
	if len(spec.Layers) > TexLayerMaxLayers {
		return nil, fmt.Errorf("layers: at most %d, got %d", TexLayerMaxLayers, len(spec.Layers))
	}
	switch spec.AlphaMode {
	case "", "opaque", "cutout", "hash", "blend":
	default:
		return nil, fmt.Errorf("alphaMode %q: want opaque, cutout, hash or blend", spec.AlphaMode)
	}
	if spec.AlphaCutoff != nil {
		if spec.AlphaMode != "cutout" {
			return nil, fmt.Errorf("alphaCutoff needs alphaMode: cutout")
		}
		if err := texlRange("alphaCutoff", *spec.AlphaCutoff, 0, 1); err != nil {
			return nil, err
		}
	}
	cache := map[string]*image.NRGBA{}
	load := func(p string) (*image.NRGBA, error) {
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, filepath.FromSlash(p))
		}
		if img, ok := cache[p]; ok {
			return img, nil
		}
		raw, err := thblDecodeFile(p)
		if err != nil {
			return nil, err
		}
		img := mediatexpack.InternalToNRGBA(raw)
		if img.Bounds().Dx() == 0 || img.Bounds().Dy() == 0 {
			return nil, fmt.Errorf("media: %s is empty", p)
		}
		cache[p] = img
		return img, nil
	}
	size := spec.Size
	if size == 0 {
		size = TexLayerDefaultSize
		if first := texlFirstMap(spec); first != "" {
			img, err := load(first)
			if err != nil {
				return nil, err
			}
			size = img.Bounds().Dx()
		}
	}
	if size < TexLayerMinSize || size > TexLayerMaxSize {
		return nil, fmt.Errorf("size must be between %d and %d, got %d", TexLayerMinSize, TexLayerMaxSize, size)
	}

	acc, err := texlSample(&spec.Base, size, load, "base")
	if err != nil {
		return nil, err
	}
	res := &TexLayerResult{Report: TexLayerReport{Name: spec.Name, Size: size}}
	emax := acc.emissiveMax
	glows := acc.glows
	n := size * size
	for li := range spec.Layers {
		l := &spec.Layers[li]
		field := fmt.Sprintf("layers[%d]", li)
		mode := TexBlendMix
		if l.Blend != "" {
			m, err := ParseTexBlendMode(l.Blend)
			if err != nil || m == TexBlendNormalRNM {
				return nil, fmt.Errorf("%s.blend %q: want mix, multiply, screen, overlay, soft-light, add, subtract, darken or lighten", field, l.Blend)
			}
			mode = m
		}
		switch l.Normal {
		case "", "mix", "rnm":
		default:
			return nil, fmt.Errorf("%s.normal %q: want mix or rnm", field, l.Normal)
		}
		opacity := 1.0
		if l.Opacity != nil {
			opacity = *l.Opacity
			if err := texlRange(field+".opacity", opacity, 0, 1); err != nil {
				return nil, err
			}
		}
		if err := texlRange(field+".heightBlend", l.HeightBlend, 0, 1); err != nil {
			return nil, err
		}
		surf, err := texlSample(&l.Material, size, load, field+".material")
		if err != nil {
			return nil, err
		}
		mask, err := texlMask(&l.Mask, acc, size, load, field+".mask")
		if err != nil {
			return nil, err
		}
		glows = glows || surf.glows
		emax = math.Max(emax, surf.emissiveMax)
		maskImg := image.NewNRGBA(image.Rect(0, 0, size, size))
		sum := 0.0
		for i := range n {
			m := mask[i] * opacity
			t := m
			if l.HeightBlend > 0 {
				t = texlHeightMix(acc.hgt[i], surf.hgt[i], m, l.HeightBlend)
			}
			sum += t
			v := texlU8(t)
			maskImg.Pix[i*4], maskImg.Pix[i*4+1], maskImg.Pix[i*4+2], maskImg.Pix[i*4+3] = v, v, v, 255
			if t <= 0 {
				continue
			}
			for c := range 3 {
				a, b := acc.col[i*3+c], surf.col[i*3+c]
				acc.col[i*3+c] = texlLerp(a, txblBlendChannel(mode, a, b), t)
				acc.emis[i*3+c] = texlLerp(acc.emis[i*3+c], surf.emis[i*3+c], t)
			}
			acc.alpha[i] = texlLerp(acc.alpha[i], surf.alpha[i], t)
			acc.rough[i] = texlLerp(acc.rough[i], surf.rough[i], t)
			acc.metal[i] = texlLerp(acc.metal[i], surf.metal[i], t)
			acc.ao[i] = texlLerp(acc.ao[i], surf.ao[i], t)
			if surf.hasHeight {
				acc.hgt[i] = texlLerp(acc.hgt[i], surf.hgt[i], t)
			}
			ax, ay, az := acc.nrm[i*3], acc.nrm[i*3+1], acc.nrm[i*3+2]
			bx, by, bz := surf.nrm[i*3], surf.nrm[i*3+1], surf.nrm[i*3+2]
			var rx, ry, rz float64
			if l.Normal == "rnm" {
				dx, dy, dz := txblNormalize3(bx*t, by*t, bz*t+(1-t))
				rx, ry, rz = texlRNM(ax, ay, az, dx, dy, dz)
			} else {
				rx, ry, rz = txblNormalize3(texlLerp(ax, bx, t), texlLerp(ay, by, t), texlLerp(az, bz, t))
			}
			acc.nrm[i*3], acc.nrm[i*3+1], acc.nrm[i*3+2] = rx, ry, rz
		}
		res.Masks = append(res.Masks, maskImg)
		name := l.Name
		if name == "" {
			name = fmt.Sprintf("layer%d", li)
		}
		from := l.Mask.From
		if from == "" {
			from = texlDefaultFrom(&l.Mask)
		}
		res.Report.Layers = append(res.Report.Layers, TexLayerLayerReport{Name: name, From: from, Coverage: texlRound6(sum / float64(n))})
	}

	res.Albedo = image.NewNRGBA(image.Rect(0, 0, size, size))
	res.Normal = image.NewNRGBA(image.Rect(0, 0, size, size))
	res.ORM = image.NewNRGBA(image.Rect(0, 0, size, size))
	res.Height = image.NewNRGBA(image.Rect(0, 0, size, size))
	if glows {
		res.Emissive = image.NewNRGBA(image.Rect(0, 0, size, size))
		if emax <= 1 {
			emax = 1
		}
		res.EmissiveScale = texlRound6(emax)
	}
	var sr, sm, sa float64
	for i := range n {
		o := i * 4
		for c := range 3 {
			res.Albedo.Pix[o+c] = texlU8(mediatrimsheet.LinearToSRGB(mediatexpack.Clamp01(acc.col[i*3+c])))
			res.Normal.Pix[o+c] = texlU8(acc.nrm[i*3+c]*0.5 + 0.5)
			if res.Emissive != nil {
				res.Emissive.Pix[o+c] = texlU8(mediatrimsheet.LinearToSRGB(mediatexpack.Clamp01(acc.emis[i*3+c] / emax)))
			}
		}
		res.Albedo.Pix[o+3] = texlU8(acc.alpha[i])
		res.Normal.Pix[o+3] = 255
		res.ORM.Pix[o], res.ORM.Pix[o+1], res.ORM.Pix[o+2], res.ORM.Pix[o+3] = texlU8(acc.ao[i]), texlU8(acc.rough[i]), texlU8(acc.metal[i]), 255
		h := texlU8(acc.hgt[i])
		res.Height.Pix[o], res.Height.Pix[o+1], res.Height.Pix[o+2], res.Height.Pix[o+3] = h, h, h, 255
		if res.Emissive != nil {
			res.Emissive.Pix[o+3] = 255
		}
		sr += acc.rough[i]
		sm += acc.metal[i]
		sa += acc.alpha[i]
	}
	res.Report.MeanRoughness = texlRound6(sr / float64(n))
	res.Report.MeanMetallic = texlRound6(sm / float64(n))
	res.Report.MeanAlpha = texlRound6(sa / float64(n))
	res.Report.Emissive = glows
	return res, nil
}

// texlFirstMap returns the first map path spec names, in base then layer order.
func texlFirstMap(spec *TexLayerSpec) string {
	mats := []*TexLayerMaterial{&spec.Base}
	for i := range spec.Layers {
		mats = append(mats, &spec.Layers[i].Material)
	}
	for _, m := range mats {
		for _, p := range []string{m.ColorMap, m.ORMMap, m.RoughnessMap, m.MetallicMap, m.NormalMap, m.HeightMap, m.EmissiveMap} {
			if p != "" {
				return p
			}
		}
	}
	return ""
}

// texlSample evaluates m at every output texel.
func texlSample(m *TexLayerMaterial, size int, load func(string) (*image.NRGBA, error), field string) (*texlSurface, error) {
	n := size * size
	s := &texlSurface{
		col: make([]float64, 3*n), emis: make([]float64, 3*n), nrm: make([]float64, 3*n),
		alpha: make([]float64, n), rough: make([]float64, n), metal: make([]float64, n), ao: make([]float64, n), hgt: make([]float64, n),
	}
	tile := m.Tile
	if tile == 0 {
		tile = 1
	}
	if math.IsNaN(tile) || tile < 0 || tile > 64 {
		return nil, fmt.Errorf("%s.tile must be in (0, 64], got %v", field, m.Tile)
	}
	if m.Color != "" && m.ColorMap != "" {
		return nil, fmt.Errorf("%s: set color or colorMap, not both", field)
	}
	if m.ORMMap != "" && (m.RoughnessMap != "" || m.MetallicMap != "") {
		return nil, fmt.Errorf("%s: ormMap already holds roughness and metallic; remove roughnessMap and metallicMap", field)
	}
	if m.Emissive != "" && m.EmissiveMap != "" {
		return nil, fmt.Errorf("%s: set emissive or emissiveMap, not both", field)
	}
	cr, cg, cb := 0.8, 0.8, 0.8
	if m.Color != "" {
		r, g, b, err := mediatrimsheet.TgrmpParseHexRRGGBB(m.Color)
		if err != nil {
			return nil, fmt.Errorf("%s.color: %w", field, err)
		}
		cr, cg, cb = mediatrimsheet.SrgbToLinear(r), mediatrimsheet.SrgbToLinear(g), mediatrimsheet.SrgbToLinear(b)
	}
	alpha, rough, metal, hgt := 1.0, 0.5, 0.0, 0.5
	for _, f := range []struct {
		name string
		v    *float64
		dst  *float64
	}{{"alpha", m.Alpha, &alpha}, {"roughness", m.Roughness, &rough}, {"metallic", m.Metallic, &metal}, {"height", m.Height, &hgt}} {
		if f.v != nil {
			if err := texlRange(field+"."+f.name, *f.v, 0, 1); err != nil {
				return nil, err
			}
			*f.dst = *f.v
		}
	}
	estr := 1.0
	if m.EmissiveStrength != nil {
		estr = *m.EmissiveStrength
		if err := texlRange(field+".emissiveStrength", estr, 0, 1000); err != nil {
			return nil, err
		}
	}
	er, eg, eb := 0.0, 0.0, 0.0
	if m.Emissive != "" {
		r, g, b, err := mediatrimsheet.TgrmpParseHexRRGGBB(m.Emissive)
		if err != nil {
			return nil, fmt.Errorf("%s.emissive: %w", field, err)
		}
		er, eg, eb = mediatrimsheet.SrgbToLinear(r), mediatrimsheet.SrgbToLinear(g), mediatrimsheet.SrgbToLinear(b)
	}
	nstr := 1.0
	if m.NormalStrength != nil {
		nstr = *m.NormalStrength
		if err := texlRange(field+".normalStrength", nstr, 0, 10); err != nil {
			return nil, err
		}
	}
	maps := map[string]*image.NRGBA{}
	for _, p := range []struct{ key, path string }{{"color", m.ColorMap}, {"rough", m.RoughnessMap}, {"metal", m.MetallicMap}, {"orm", m.ORMMap}, {"normal", m.NormalMap}, {"height", m.HeightMap}, {"emis", m.EmissiveMap}} {
		if p.path == "" {
			continue
		}
		img, err := load(p.path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", field, err)
		}
		maps[p.key] = img
	}
	inv := 1 / float64(size)
	for y := range size {
		v := (float64(y) + 0.5) * inv * tile
		for x := range size {
			u := (float64(x) + 0.5) * inv * tile
			i := y*size + x
			r, g, b, a := cr, cg, cb, alpha
			if img := maps["color"]; img != nil {
				sr, sg, sb, sa := txblSampleBilinear(img, texlFrac(u), texlFrac(v), true)
				r, g, b, a = mediatrimsheet.SrgbToLinear(sr), mediatrimsheet.SrgbToLinear(sg), mediatrimsheet.SrgbToLinear(sb), sa*alpha
			}
			s.col[i*3], s.col[i*3+1], s.col[i*3+2], s.alpha[i] = r, g, b, a
			s.rough[i], s.metal[i], s.ao[i], s.hgt[i] = rough, metal, 1, hgt
			if img := maps["orm"]; img != nil {
				o, ro, me, _ := txblSampleBilinear(img, texlFrac(u), texlFrac(v), true)
				s.ao[i], s.rough[i], s.metal[i] = o, ro, me
			}
			if img := maps["rough"]; img != nil {
				s.rough[i] = texlLumaAt(img, u, v)
			}
			if img := maps["metal"]; img != nil {
				s.metal[i] = texlLumaAt(img, u, v)
			}
			if img := maps["height"]; img != nil {
				s.hgt[i] = texlLumaAt(img, u, v)
			}
			nx, ny, nz := 0.0, 0.0, 1.0
			if img := maps["normal"]; img != nil {
				sr, sg, sb, _ := txblSampleBilinear(img, texlFrac(u), texlFrac(v), true)
				nx, ny, nz = sr*2-1, sg*2-1, sb*2-1
				if m.DirectX {
					ny = -ny
				}
				nx, ny, nz = txblNormalize3(nx*nstr, ny*nstr, math.Max(nz, 0))
			}
			s.nrm[i*3], s.nrm[i*3+1], s.nrm[i*3+2] = nx, ny, nz
			er2, eg2, eb2 := er, eg, eb
			if img := maps["emis"]; img != nil {
				sr, sg, sb, _ := txblSampleBilinear(img, texlFrac(u), texlFrac(v), true)
				er2, eg2, eb2 = mediatrimsheet.SrgbToLinear(sr), mediatrimsheet.SrgbToLinear(sg), mediatrimsheet.SrgbToLinear(sb)
			}
			s.emis[i*3], s.emis[i*3+1], s.emis[i*3+2] = er2*estr, eg2*estr, eb2*estr
		}
	}
	s.glows = estr > 0 && (m.Emissive != "" || m.EmissiveMap != "")
	s.hasHeight = m.Height != nil || m.HeightMap != ""
	if s.glows {
		s.emissiveMax = estr
	}
	if m.Bump != nil {
		if err := texlBump(s, m.Bump, size, field+".bump"); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// texlBump perturbs s.nrm by the slope of s.hgt, as Blender's Bump node fed the Normal Map node's output: Distance scales the height, Strength mixes the bumped normal in.
func texlBump(s *texlSurface, b *TexBump, size int, field string) error {
	strength, distance := 1.0, 1.0
	if b.Strength != nil {
		strength = *b.Strength
		if err := texlRange(field+".strength", strength, 0, 1); err != nil {
			return err
		}
	}
	if b.Distance != nil {
		distance = *b.Distance
		if err := texlRange(field+".distance", distance, 0, 100); err != nil {
			return err
		}
	}
	// Slopes are in height units per tile so the look holds across output sizes; size/16 keeps distance 1 close to texheight2normal's default.
	k := distance * float64(size) / 16
	at := func(x, y int) float64 { return s.hgt[((y+size)%size)*size+(x+size)%size] }
	out := make([]float64, len(s.nrm))
	for y := range size {
		for x := range size {
			dx := (at(x+1, y) - at(x-1, y)) * 0.5 * k
			dy := (at(x, y+1) - at(x, y-1)) * 0.5 * k
			// Image rows run down while OpenGL +Y runs up the texture, so a height rising toward lower rows tilts the normal toward +Y.
			bx, by, bz := txblNormalize3(-dx*strength, dy*strength, 1)
			i := y*size + x
			rx, ry, rz := texlRNM(s.nrm[i*3], s.nrm[i*3+1], s.nrm[i*3+2], bx, by, bz)
			out[i*3], out[i*3+1], out[i*3+2] = rx, ry, rz
		}
	}
	s.nrm = out
	return nil
}

// texlDefaultFrom is the mask source an unset from picks.
func texlDefaultFrom(m *TexLayerMask) string {
	switch {
	case m.File != "":
		return "file"
	case m.Type != "":
		return "noise"
	default:
		return "constant"
	}
}

// texlMask evaluates a layer's factor against the stack below it.
func texlMask(m *TexLayerMask, acc *texlSurface, size int, load func(string) (*image.NRGBA, error), field string) ([]float64, error) {
	n := size * size
	out := make([]float64, n)
	from := m.From
	if from == "" {
		from = texlDefaultFrom(m)
	}
	strength := 1.0
	if m.Strength != nil {
		strength = *m.Strength
		if err := texlRange(field+".strength", strength, 0, 16); err != nil {
			return nil, err
		}
	}
	radius := m.Radius
	switch from {
	case "constant":
		v := 1.0
		if m.Value != nil {
			v = *m.Value
			if err := texlRange(field+".value", v, 0, 1); err != nil {
				return nil, err
			}
		}
		for i := range out {
			out[i] = v
		}
	case "file":
		if m.File == "" {
			return nil, fmt.Errorf("%s: from: file needs file", field)
		}
		img, err := load(m.File)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", field, err)
		}
		ch := m.Channel
		if ch == "" {
			ch = "luma"
		}
		if ch != "luma" && ch != "r" && ch != "g" && ch != "b" && ch != "a" {
			return nil, fmt.Errorf("%s.channel %q: want luma, r, g, b or a", field, ch)
		}
		inv := 1 / float64(size)
		for y := range size {
			for x := range size {
				r, g, b, a := txblSampleBilinear(img, (float64(x)+0.5)*inv, (float64(y)+0.5)*inv, true)
				out[y*size+x] = mediatrimsheet.TgrmpSampleSource(ch, r, g, b, a)
			}
		}
	case "curvature", "cavity":
		if radius == 0 {
			radius = 1
		}
		if radius < TexCurvatureMinRadius || radius > TexCurvatureMaxRadius {
			return nil, fmt.Errorf("%s.radius must be between %d and %d, got %d", field, TexCurvatureMinRadius, TexCurvatureMaxRadius, radius)
		}
		nimg := image.NewNRGBA(image.Rect(0, 0, size, size))
		for i := range n {
			nimg.Pix[i*4], nimg.Pix[i*4+1], nimg.Pix[i*4+2], nimg.Pix[i*4+3] = texlU8(acc.nrm[i*3]*0.5+0.5), texlU8(acc.nrm[i*3+1]*0.5+0.5), texlU8(acc.nrm[i*3+2]*0.5+0.5), 255
		}
		opts := DefaultTexCurvatureOptions()
		opts.Mode = TexCurvatureModeConvex
		if from == "cavity" {
			opts.Mode = TexCurvatureModeConcave
		}
		opts.Radius, opts.Strength = radius, strength
		img, _, err := TexCurvature(nimg, opts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", field, err)
		}
		for i := range n {
			out[i] = float64(img.Pix[i*4]) / 255
		}
	case "ao":
		if radius == 0 {
			radius = 12
		}
		if radius < 1 || radius > 64 {
			return nil, fmt.Errorf("%s.radius must be between 1 and 64, got %d", field, radius)
		}
		himg := texlGray(acc.hgt, size)
		opts := mediatexpack.DefaultTexAOOptions()
		opts.Radius, opts.RadiusSet = radius, true
		opts.Strength, opts.StrengthSet = strength, true
		img, _, err := mediatexpack.BakeTexAO(himg, opts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", field, err)
		}
		for i := range n {
			out[i] = float64(img.Pix[i*4]) / 255
		}
	case "height":
		copy(out, acc.hgt)
	case "noise":
		img, err := texlNoise(m.Type, m.Scale, m.Seed, size, field)
		if err != nil {
			return nil, err
		}
		for i := range n {
			out[i] = float64(img.Pix[i*4]) / 255
		}
	default:
		return nil, fmt.Errorf("%s.from %q: want constant, file, curvature, cavity, ao, height or noise", field, m.From)
	}
	if m.Invert {
		for i := range out {
			out[i] = 1 - out[i]
		}
	}
	if b := m.Breakup; b != nil {
		if err := texlRange(field+".breakup.amount", b.Amount, 0, 1); err != nil {
			return nil, err
		}
		img, err := texlNoise(b.Type, b.Scale, b.Seed, size, field+".breakup")
		if err != nil {
			return nil, err
		}
		for i := range out {
			out[i] *= 1 - b.Amount*(1-float64(img.Pix[i*4])/255)
		}
	}
	if len(m.Ramp) > 0 {
		if len(m.Ramp) != 2 || math.IsNaN(m.Ramp[0]) || math.IsNaN(m.Ramp[1]) || m.Ramp[0] < 0 || m.Ramp[1] > 1 || m.Ramp[0] > m.Ramp[1] {
			return nil, fmt.Errorf("%s.ramp must be [black, white] with 0 <= black <= white <= 1, got %v", field, m.Ramp)
		}
		lo, hi := m.Ramp[0], m.Ramp[1]
		interp := m.Interp
		if interp == "" {
			interp = "linear"
		}
		if interp != "linear" && interp != "smooth" && interp != "constant" {
			return nil, fmt.Errorf("%s.interp %q: want linear, smooth or constant", field, m.Interp)
		}
		for i, v := range out {
			var t float64
			switch {
			case interp == "constant" || hi == lo:
				if v >= hi {
					t = 1
				}
			default:
				t = mediatexpack.Clamp01((v - lo) / (hi - lo))
				if interp == "smooth" {
					t = t * t * (3 - 2*t)
				}
			}
			out[i] = t
		}
	} else if m.Interp != "" {
		return nil, fmt.Errorf("%s.interp needs ramp", field)
	}
	for i := range out {
		out[i] = mediatexpack.Clamp01(out[i])
	}
	return out, nil
}

// texlNoise generates tileable grayscale noise for a mask source or breakup.
func texlNoise(typ string, scale int, seed int64, size int, field string) (*image.NRGBA, error) {
	opts := DefaultTexNoiseOptions()
	if typ != "" {
		t, err := ParseTexNoiseType(typ)
		if err != nil {
			return nil, fmt.Errorf("%s.type: %w", field, err)
		}
		opts.Type = t
	}
	if scale != 0 {
		if scale < MinTexNoiseScale || scale > MaxTexNoiseScale {
			return nil, fmt.Errorf("%s.scale must be between %d and %d, got %d", field, MinTexNoiseScale, MaxTexNoiseScale, scale)
		}
		opts.Scale = scale
	}
	opts.Seed = seed
	opts.Width, opts.Height = size, size
	img, _, err := GenerateTexNoise(opts)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return img, nil
}

// texlHeightMix is texheightblend's height-aware factor: the layer wins where its height plus m tops the stack's height plus 1 - m, over a band contrast wide.
func texlHeightMix(hA, hB, m, contrast float64) float64 {
	switch {
	case m <= 0:
		return 0
	case m >= 1:
		return 1
	}
	eA := hA + (1 - m)
	eB := hB + m
	ma := math.Max(eA, eB) - contrast
	wA := math.Max(eA-ma, 0)
	wB := math.Max(eB-ma, 0)
	if sum := wA + wB; sum > 0 {
		return mediatexpack.Clamp01(wB / sum)
	}
	return m
}

// texlRNM lays unit detail normal d over unit base normal b by Reoriented Normal Mapping.
func texlRNM(bx, by, bz, dx, dy, dz float64) (float64, float64, float64) {
	tx, ty, tz := bx, by, bz+1
	ux, uy, uz := -dx, -dy, dz
	if tz < 1e-8 {
		tz = 1e-8
	}
	s := (tx*ux + ty*uy + tz*uz) / tz
	return txblNormalize3(tx*s-ux, ty*s-uy, tz*s-uz)
}

func texlGray(v []float64, size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for i, h := range v {
		g := texlU8(h)
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = g, g, g, 255
	}
	return img
}

func texlLumaAt(img *image.NRGBA, u, v float64) float64 {
	r, g, b, _ := txblSampleBilinear(img, texlFrac(u), texlFrac(v), true)
	return txblLuma(r, g, b)
}

func texlFrac(v float64) float64 { return v - math.Floor(v) }

func texlLerp(a, b, t float64) float64 { return a + (b-a)*t }

func texlU8(v float64) uint8 { return uint8(math.Round(mediatexpack.Clamp01(v) * 255)) }

func texlRound6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

func texlRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

// TexLayerMaskName is the file name -masks writes layer i's final mix factor to.
func TexLayerMaskName(i int, name string) string {
	if name == "" {
		name = fmt.Sprintf("layer%d", i)
	}
	clean := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return '-'
	}, name)
	return fmt.Sprintf("mask-%02d-%s.png", i, clean)
}
