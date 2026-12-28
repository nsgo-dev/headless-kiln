package sceneprop

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// Supported procedural game signage prop types for BuildSign.
const (
	SignTypeRoadSign    = "road-sign"
	SignTypeTavernSign  = "tavern-sign"
	SignTypeNeonSign    = "neon-sign"
	SignTypeWarBanner   = "war-banner"
	SignTypeNoticeBoard = "notice-board"
	SignTypeHoloKiosk   = "holo-kiosk"
	SignTypeMilestone   = "milestone"
)

// Default signage generation constants.
const (
	DefaultSignSeed             = int64(1)
	DefaultSignEmissiveAuto     = 2.0
	signDisplayTextureMaxPixels = 256
	signDisplayTextureMinPixels = 96
)

// SignDisplayMaterial names the material of a sign's display face, the overlay drawn a few millimetres in front of the board or panel behind it.
const SignDisplayMaterial = "sign_display"

// SignTypes returns all 7 supported procedural signage prop types in canonical order.
func SignTypes() []string {
	return []string{
		SignTypeRoadSign,
		SignTypeTavernSign,
		SignTypeNeonSign,
		SignTypeWarBanner,
		SignTypeNoticeBoard,
		SignTypeHoloKiosk,
		SignTypeMilestone,
	}
}

// SignSpec configures procedural game signage, banner, billboard, and wayfinding prop generation.
// All signs are bottom-center pivoted at (0, 0, 0) so they rest flush on Y = 0.
type SignSpec struct {
	Type             string  `json:"type"`
	Text             string  `json:"text,omitempty"`
	Icon             string  `json:"icon,omitempty"`
	BgColor          string  `json:"bgColor,omitempty"`
	FgColor          string  `json:"fgColor,omitempty"`
	Emissive         float64 `json:"emissive,omitempty"`
	EmissiveExplicit bool    `json:"-"` // when true, Emissive == 0 disables default emission on neon-sign/holo-kiosk
	Width            float64 `json:"width,omitempty"`
	Height           float64 `json:"height,omitempty"`
	Seed             int64   `json:"seed,omitempty"`
	// WindColors writes the war-banner's cloth wind-sway weights to COLOR_0, which glTF viewers multiply into the base colour.
	WindColors bool `json:"windColors,omitempty"`
	// DrawText, when set, draws the display text in place of the built-in bitmap font, as media.SignTextureOptions.DrawText.
	DrawText func(base, emis *image.NRGBA, rect image.Rectangle, fg, shadow color.NRGBA) `json:"-"`
}

// SignStats summarizes a generated procedural signage prop.
type SignStats struct {
	Type               string         `json:"type"`
	Text               string         `json:"text,omitempty"`
	Icon               string         `json:"icon"`
	Width              float64        `json:"width"`
	Height             float64        `json:"height"`
	Emissive           float64        `json:"emissive"`
	Seed               int64          `json:"seed"`
	Vertices           int            `json:"vertices"`
	Triangles          int            `json:"triangles"`
	Materials          []string       `json:"materials"`
	Bounds             scenecore4.Box `json:"bounds"`
	HasTangents        bool           `json:"hasTangents"`
	HasDisplayTexture  bool           `json:"hasDisplayTexture"`
	HasEmissiveTexture bool           `json:"hasEmissiveTexture"`
	HasWindColors      bool           `json:"hasWindColors"`
	TextureWidth       int            `json:"textureWidth"`
	TextureHeight      int            `json:"textureHeight"`
	FgColor            string         `json:"fgColor"`
	Faces              []SignFace     `json:"faces,omitempty"`
	TextBox            [4]float64     `json:"textBox"`
}

// SignFace is a flat display face of a sign in its model space: the texture point (u, v), with v down from the top, lies at TopLeft + u*U + v*V, and Normal is the unit direction the face is read from. A curved face (war-banner's cloth) is the plane in front of its furthest point.
type SignFace struct {
	TopLeft [3]float64 `json:"topLeft"`
	U       [3]float64 `json:"u"`
	V       [3]float64 `json:"v"`
	Normal  [3]float64 `json:"normal"`
}

// Point returns the model-space point of the face at texture coordinates (u, v).
func (f SignFace) Point(u, v float64) [3]float64 {
	var p [3]float64
	for i := range p {
		p[i] = f.TopLeft[i] + u*f.U[i] + v*f.V[i]
	}
	return p
}

type signTypeDefaults struct {
	width           float64
	height          float64
	bgColor         string
	fgColor         string
	defaultEmissive float64
}

func defaultsForSignType(t string) signTypeDefaults {
	switch t {
	case SignTypeRoadSign:
		return signTypeDefaults{width: 0.90, height: 0.42, bgColor: "#1f5e3b", fgColor: "#f5f5f0", defaultEmissive: 0}
	case SignTypeTavernSign:
		return signTypeDefaults{width: 0.90, height: 0.65, bgColor: "#4a2f1b", fgColor: "#f5d78e", defaultEmissive: 0}
	case SignTypeNeonSign:
		return signTypeDefaults{width: 1.40, height: 0.70, bgColor: "#141824", fgColor: "#ff3898", defaultEmissive: DefaultSignEmissiveAuto}
	case SignTypeWarBanner:
		return signTypeDefaults{width: 0.85, height: 1.65, bgColor: "#7a1c1c", fgColor: "#e8c45a", defaultEmissive: 0}
	case SignTypeNoticeBoard:
		return signTypeDefaults{width: 1.30, height: 0.85, bgColor: "#8c6b45", fgColor: "#2b1d12", defaultEmissive: 0}
	case SignTypeHoloKiosk:
		return signTypeDefaults{width: 0.90, height: 1.15, bgColor: "#0a1e2e", fgColor: "#33e6ff", defaultEmissive: DefaultSignEmissiveAuto}
	case SignTypeMilestone:
		return signTypeDefaults{width: 0.56, height: 0.72, bgColor: "#87847a", fgColor: "#2d2c28", defaultEmissive: 0}
	default:
		return signTypeDefaults{width: 0.90, height: 0.45, bgColor: "#2e3a46", fgColor: "#f2f2ee", defaultEmissive: 0}
	}
}

type resolvedSignSpec struct {
	signType  string
	text      string
	icon      string
	bgNRGBA   color.NRGBA
	bgLinear  math3d.Vec4
	fgNRGBA   color.NRGBA
	fgLinear  math3d.Vec4
	emissive  float64
	width     float64
	height    float64
	seed      int64
	texWidth  int
	texHeight int
}

func resolveSignSpec(spec SignSpec) (resolvedSignSpec, error) {
	signType := strings.ToLower(strings.TrimSpace(spec.Type))
	if signType == "" {
		signType = SignTypeRoadSign
	}
	validType := false
	for _, t := range SignTypes() {
		if signType == t {
			validType = true
			break
		}
	}
	if !validType {
		return resolvedSignSpec{}, fmt.Errorf("scene: unsupported sign type %q (want one of: %s)", spec.Type, strings.Join(SignTypes(), ", "))
	}

	icon := strings.ToLower(strings.TrimSpace(spec.Icon))
	if icon == "" {
		icon = mediatrimsheet.SignIconNone
	}
	if !mediatrimsheet.ValidSignIcon(icon) {
		return resolvedSignSpec{}, fmt.Errorf("scene: unsupported sign icon %q (want one of: %s)", spec.Icon, strings.Join(mediatrimsheet.SignIcons(), ", "))
	}

	def := defaultsForSignType(signType)

	width := spec.Width
	if width == 0 {
		width = def.width
	}
	if !IsPositiveFinite(width) {
		return resolvedSignSpec{}, fmt.Errorf("scene: sign width must be positive, got %v", spec.Width)
	}

	height := spec.Height
	if height == 0 {
		height = def.height
	}
	if !IsPositiveFinite(height) {
		return resolvedSignSpec{}, fmt.Errorf("scene: sign height must be positive, got %v", spec.Height)
	}

	emissive := spec.Emissive
	if math.IsNaN(emissive) || math.IsInf(emissive, 0) || emissive < 0 {
		return resolvedSignSpec{}, fmt.Errorf("scene: sign emissive must be non-negative, got %v", spec.Emissive)
	}
	if emissive == 0 && !spec.EmissiveExplicit {
		emissive = def.defaultEmissive
	}

	bgRaw := strings.TrimSpace(spec.BgColor)
	if bgRaw == "" {
		bgRaw = def.bgColor
	}
	bgNRGBA, bgLin, err := parseSignHexColor(bgRaw, "bg-color")
	if err != nil {
		return resolvedSignSpec{}, err
	}

	fgRaw := strings.TrimSpace(spec.FgColor)
	if fgRaw == "" {
		fgRaw = def.fgColor
	}
	fgNRGBA, fgLin, err := parseSignHexColor(fgRaw, "fg-color")
	if err != nil {
		return resolvedSignSpec{}, err
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultSignSeed
	}

	texW, texH := signTextureDims(width, height)

	return resolvedSignSpec{
		signType:  signType,
		text:      spec.Text,
		icon:      icon,
		bgNRGBA:   bgNRGBA,
		bgLinear:  bgLin,
		fgNRGBA:   fgNRGBA,
		fgLinear:  fgLin,
		emissive:  emissive,
		width:     width,
		height:    height,
		seed:      seed,
		texWidth:  texW,
		texHeight: texH,
	}, nil
}

func signTextureDims(w, h float64) (int, int) {
	if w >= h {
		tw := signDisplayTextureMaxPixels
		th := int(math.Round(float64(tw) * (h / w)))
		th = max(signDisplayTextureMinPixels, min(signDisplayTextureMaxPixels, th))
		th = (th + 3) &^ 3
		return tw, th
	}
	th := signDisplayTextureMaxPixels
	tw := int(math.Round(float64(th) * (w / h)))
	tw = max(signDisplayTextureMinPixels, min(signDisplayTextureMaxPixels, tw))
	tw = (tw + 3) &^ 3
	return tw, th
}

func parseSignHexColor(s, label string) (color.NRGBA, math3d.Vec4, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(raw, 16, 32)
	if len(raw) != 6 || err != nil {
		return color.NRGBA{}, math3d.Vec4{}, fmt.Errorf("scene: %s must be an sRGB '#rrggbb', got %q", label, s)
	}
	r := uint8(v >> 16)
	g := uint8(v >> 8)
	b := uint8(v)
	return color.NRGBA{R: r, G: g, B: b, A: 255}, math3d.Vec4{
		X: scenesculpt.SrgbByteToLinear(r),
		Y: scenesculpt.SrgbByteToLinear(g),
		Z: scenesculpt.SrgbByteToLinear(b),
		W: 1,
	}, nil
}

func DefaultClampSampler() render3d.SamplerOptions {
	return render3d.SamplerOptions{
		MinFilter:    gpu.FilterLinear,
		MagFilter:    gpu.FilterLinear,
		MipmapFilter: gpu.FilterLinear,
		AddressU:     gpu.AddressClampToEdge,
		AddressV:     gpu.AddressClampToEdge,
	}
}

// signMeshBuilder extends propMeshBuilder with UV-mapped display quads and optional vertex colors.
type signMeshBuilder struct {
	PropMeshBuilder
	colors []math3d.Vec4
	faces  []SignFace
}

// addDisplayQuad emits a planar display quad with explicit [0..1]x[0..1] UVs:
// p0=bottom-left (0,1), p1=bottom-right (1,1), p2=top-right (1,0), p3=top-left (0,0).
func (b *signMeshBuilder) addDisplayQuad(p0, p1, p2, p3, n [3]float64) {
	base := uint32(len(b.Pos))
	nf := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	b.Pos = append(b.Pos,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	b.Nrm = append(b.Nrm, nf, nf, nf, nf)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: 0, Y: 1},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0, Y: 0},
	)
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
	sub := func(a, c [3]float64) [3]float64 { return [3]float64{a[0] - c[0], a[1] - c[1], a[2] - c[2]} }
	b.faces = append(b.faces, SignFace{TopLeft: p3, U: sub(p2, p3), V: sub(p0, p3), Normal: n})
}

// addTaperedBox emits a frustum box whose bottom rect (bx0..bx1, bz0..bz1) at y0
// tapers smoothly to top rect (tx0..tx1, tz0..tz1) at y1.
func (b *signMeshBuilder) AddTaperedBox(bx0, bx1, bz0, bz1, y0, tx0, tx1, tz0, tz1, y1 float64) {
	p000 := [3]float64{bx0, y0, bz0}
	p100 := [3]float64{bx1, y0, bz0}
	p101 := [3]float64{bx1, y0, bz1}
	p001 := [3]float64{bx0, y0, bz1}
	p010 := [3]float64{tx0, y1, tz0}
	p110 := [3]float64{tx1, y1, tz0}
	p111 := [3]float64{tx1, y1, tz1}
	p011 := [3]float64{tx0, y1, tz1}

	quadN := func(a, c, d [3]float64) [3]float64 {
		e1 := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
		e2 := [3]float64{d[0] - a[0], d[1] - a[1], d[2] - a[2]}
		return scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
	}

	// Bottom (-Y) and Top (+Y).
	b.AddQuad(p000, p100, p101, p001, [3]float64{0, -1, 0})
	b.AddQuad(p011, p111, p110, p010, [3]float64{0, 1, 0})
	// Front (+Z).
	b.AddQuad(p001, p101, p111, p011, quadN(p001, p101, p011))
	// Back (-Z).
	b.AddQuad(p100, p000, p010, p110, quadN(p100, p000, p110))
	// Right (+X).
	b.AddQuad(p101, p100, p110, p111, quadN(p101, p100, p111))
	// Left (-X).
	b.AddQuad(p000, p001, p011, p010, quadN(p000, p001, p010))
}

// BuildSign generates a deterministic, bottom-center-pivoted procedural game signage prop
// with a UV-mapped display face, embedded synthesized bitmap text/icon texture, clean normals,
// glTF tangents, and (for war-banner, with spec.WindColors) vertex-color wind-sway weights.
func BuildSign(spec SignSpec) (*sceneclothedit1.Scene, SignStats, error) {
	norm, err := resolveSignSpec(spec)
	if err != nil {
		return nil, SignStats{}, err
	}
	if spec.WindColors && norm.signType != SignTypeWarBanner {
		return nil, SignStats{}, fmt.Errorf("scene: wind colors are the cloth sway weights of the %s type, got type %q", SignTypeWarBanner, norm.signType)
	}

	texSet, err := mediatrimsheet.RenderSignTexture(mediatrimsheet.SignTextureOptions{
		Text:     norm.text,
		Icon:     norm.icon,
		Style:    norm.signType,
		Width:    norm.texWidth,
		Height:   norm.texHeight,
		BgColor:  norm.bgNRGBA,
		FgColor:  norm.fgNRGBA,
		Emissive: norm.emissive,
		Seed:     norm.seed,
		DrawText: spec.DrawText,
	})
	if err != nil {
		return nil, SignStats{}, fmt.Errorf("scene: sign texture: %w", err)
	}

	rng := NewPropRNG(norm.seed)
	var woodB, metalB, stoneB, paperB, accentEmissiveB, displayB signMeshBuilder
	displayDoubleSided := false

	switch norm.signType {
	case SignTypeRoadSign:
		buildSignRoadSign(&woodB, &metalB, &displayB, norm.width, norm.height, rng)
	case SignTypeTavernSign:
		buildSignTavern(&woodB, &metalB, &displayB, norm.width, norm.height, rng)
	case SignTypeNeonSign:
		buildSignNeon(&metalB, &accentEmissiveB, &displayB, norm.width, norm.height, rng)
	case SignTypeWarBanner:
		buildSignWarBanner(&woodB, &metalB, &displayB, norm.width, norm.height, rng)
		displayDoubleSided = true
	case SignTypeNoticeBoard:
		buildSignNoticeBoard(&woodB, &metalB, &paperB, &displayB, norm.width, norm.height, rng)
	case SignTypeHoloKiosk:
		buildSignHoloKiosk(&metalB, &accentEmissiveB, &displayB, norm.width, norm.height, rng)
		displayDoubleSided = true
	case SignTypeMilestone:
		buildSignMilestone(&stoneB, &displayB, norm.width, norm.height, rng)
	}

	// Material colors for structural parts.
	woodColor, _ := scenescatter.ParseCurveColor(DefaultPropWoodColor)
	metalColor, _ := scenescatter.ParseCurveColor(DefaultPropMetalColor)
	stoneColor, _ := scenescatter.ParseCurveColor(DefaultPropStoneColor)
	paperColor, _ := scenescatter.ParseCurveColor("#e7dcc0")
	if norm.signType == SignTypeNeonSign || norm.signType == SignTypeHoloKiosk {
		metalColor, _ = scenescatter.ParseCurveColor("#262b33")
	}

	accentGlow := float32(max(1.5, norm.emissive))
	accentEmissive := math3d.Vec3{
		X: norm.fgLinear.X * accentGlow,
		Y: norm.fgLinear.Y * accentGlow,
		Z: norm.fgLinear.Z * accentGlow,
	}

	displayRoughness := float32(0.72)
	if norm.signType == SignTypeNeonSign || norm.signType == SignTypeHoloKiosk {
		displayRoughness = 0.20
	} else if norm.signType == SignTypeMilestone {
		displayRoughness = 0.88
	} else if norm.signType == SignTypeWarBanner {
		displayRoughness = 0.86
	}

	displayMat := scenemodel.Material{
		Name:        SignDisplayMaterial,
		BaseColor:   math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness:   displayRoughness,
		Metallic:    0,
		DoubleSided: displayDoubleSided,
		BaseColorTexture: &scenemodel.Texture{
			Name:    "sign_display_base.png",
			Image:   texSet.BaseColor,
			Mipmaps: true,
			Sampler: DefaultClampSampler(),
		},
	}
	hasEmissiveTex := false
	if norm.emissive > 0 && texSet.Emissive != nil {
		em := float32(norm.emissive)
		displayMat.Emissive = math3d.Vec3{X: em, Y: em, Z: em}
		displayMat.EmissiveTexture = &scenemodel.Texture{
			Name:    "sign_display_emissive.png",
			Image:   texSet.Emissive,
			Mipmaps: true,
			Sampler: DefaultClampSampler(),
		}
		hasEmissiveTex = true
	}

	type slotSpec struct {
		name    string
		builder *signMeshBuilder
		mat     scenemodel.Material
	}
	slots := []slotSpec{
		{
			name:    "wood",
			builder: &woodB,
			mat: scenemodel.Material{
				Name:        "wood",
				DoubleSided: true,
				BaseColor:   woodColor,
				Roughness:   propWoodRoughness,
				Metallic:    0,
			},
		},
		{
			name:    "metal",
			builder: &metalB,
			mat: scenemodel.Material{
				Name:      "metal",
				BaseColor: metalColor,
				Roughness: propMetalRoughness,
				Metallic:  propMetalMetallic,
			},
		},
		{
			name:    "stone",
			builder: &stoneB,
			mat: scenemodel.Material{
				Name:      "stone",
				BaseColor: stoneColor,
				Roughness: propStoneRoughness,
				Metallic:  0,
			},
		},
		{
			name:    "parchment",
			builder: &paperB,
			mat: scenemodel.Material{
				Name:      "parchment",
				BaseColor: paperColor,
				Roughness: 0.90,
				Metallic:  0,
			},
		},
		{
			name:    "emissive_trim",
			builder: &accentEmissiveB,
			mat: scenemodel.Material{
				Name:      "emissive_trim",
				BaseColor: norm.fgLinear,
				Roughness: 0.15,
				Metallic:  0,
				Emissive:  accentEmissive,
			},
		},
		{
			name:    SignDisplayMaterial,
			builder: &displayB,
			mat:     displayMat,
		},
	}

	var (
		parts         []scenemodel.Part
		matNames      = make(map[uint32]string)
		usedMats      []string
		totalVerts    int
		totalTris     int
		hasTangents   = true
		hasWindColors = false
		bounds        = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		mesh := render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   sl.builder.Idx,
		}
		if spec.WindColors && len(sl.builder.colors) == len(sl.builder.Pos) {
			mesh.LinearColors = sl.builder.colors
			hasWindColors = true
		}
		mesh = sceneuvupright.Mesh(mesh)
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, SignStats{}, fmt.Errorf("scene: sign %s %s tangents: %w", norm.signType, sl.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}

		parts = append(parts, scenemodel.Part{
			Mesh:         mesh,
			MeshID:       nextID,
			MaterialID:   nextID,
			Material:     sl.mat,
			VertexColors: mesh.LinearColors,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, SignStats{}, fmt.Errorf("scene: sign %q produced no geometry", norm.signType)
	}

	nodeName := "sign_" + strings.ReplaceAll(norm.signType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, SignStats{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := SignStats{
		Type:               norm.signType,
		Text:               norm.text,
		Icon:               norm.icon,
		Width:              norm.width,
		Height:             norm.height,
		Emissive:           norm.emissive,
		Seed:               norm.seed,
		Vertices:           totalVerts,
		Triangles:          totalTris,
		Materials:          usedMats,
		Bounds:             bounds,
		HasTangents:        hasTangents,
		HasDisplayTexture:  true,
		HasEmissiveTexture: hasEmissiveTex,
		HasWindColors:      hasWindColors,
		TextureWidth:       texSet.Width,
		TextureHeight:      texSet.Height,
		FgColor:            fmt.Sprintf("#%02x%02x%02x", norm.fgNRGBA.R, norm.fgNRGBA.G, norm.fgNRGBA.B),
		Faces:              displayB.faces,
	}
	if r := texSet.TextRect; !r.Empty() {
		tw, th := float64(texSet.Width), float64(texSet.Height)
		stats.TextBox = [4]float64{float64(r.Min.X) / tw, float64(r.Min.Y) / th, float64(r.Max.X) / tw, float64(r.Max.Y) / th}
	}
	return sc, stats, nil
}

// 1. road-sign: vertical metal post + base flange + main sign plate with UV display face + lower directional plank.
func buildSignRoadSign(wood, metal, display *signMeshBuilder, w, h float64, rng *PropRNG) {
	postH := max(1.85, h+1.45)
	postR := 0.042

	// Grounded steel base plate and mounting collar at Y = 0.
	metal.AddBox(-0.14, 0.14, 0.0, 0.03, -0.14, 0.14)
	metal.AddCylinder(0, 0, 0.03, postH, postR, 12)
	// Post top cap.
	metal.AddCylinder(0, 0, postH, postH+0.025, postR*1.25, 12)
	// Corner anchor bolts on base flange.
	for _, sx := range []float64{-0.10, 0.10} {
		for _, sz := range []float64{-0.10, 0.10} {
			metal.AddCylinder(sx, sz, 0.03, 0.052, 0.012, 6)
		}
	}

	// Main sign backing plate mounted near top of post, facing +Z.
	yTop := postH - 0.08
	yBot := yTop - h
	yMid := 0.5 * (yTop + yBot)
	zBack := postR + 0.012
	plateThick := 0.032
	zFront := zBack + plateThick
	framePad := 0.025

	metal.AddBox(-w*0.5-framePad, w*0.5+framePad, yBot-framePad, yTop+framePad, zBack, zFront)
	// Two mounting bracket clamps wrapping the post behind the plate.
	for _, cy := range []float64{yBot + h*0.25, yBot + h*0.75} {
		metal.AddBox(-postR-0.02, postR+0.02, cy-0.025, cy+0.025, -postR-0.015, zBack+0.005)
	}

	// Front UV-mapped display face [0..1]x[0..1].
	zDisp := zFront + 0.002
	display.addDisplayQuad(
		[3]float64{-w * 0.5, yBot, zDisp},
		[3]float64{w * 0.5, yBot, zDisp},
		[3]float64{w * 0.5, yTop, zDisp},
		[3]float64{-w * 0.5, yTop, zDisp},
		[3]float64{0, 0, 1},
	)

	// Secondary wooden directional arrow plank mounted slightly lower on the post.
	subY := max(0.75, yBot-0.28)
	subH := min(0.20, h*0.48)
	subW := min(0.68, w*0.76)
	yaw := rng.RangeF(-0.35, 0.35)
	dir := 1.0
	if rng.Intn(2) == 0 {
		dir = -1.0
	}
	axX := [3]float64{math.Cos(yaw) * dir, 0, -math.Sin(yaw) * dir}
	axY := [3]float64{0, 1, 0}
	axZ := scenescatter.CVecNormalize(scenescatter.SVecCross(axX, axY))
	plankCenter := PVecAdd([3]float64{0, subY, 0}, PVecScale(axX, subW*0.32))
	plankCenter = PVecAdd(plankCenter, PVecScale(axZ, -(postR+0.02)))
	wood.AddOrientedBox(plankCenter, axX, axY, axZ, subW, subH, 0.028)

	// Pointed arrow tip on the outer end of the wooden plank.
	tipBase := PVecAdd(plankCenter, PVecScale(axX, subW*0.5))
	tipApex := PVecAdd(tipBase, PVecScale(axX, subH*0.55))
	halfH := subH * 0.5
	halfT := 0.014
	for _, s := range []float64{-1, 1} {
		n := PVecScale(axZ, s)
		a := PVecAdd(PVecAdd(tipBase, PVecScale(axY, -halfH)), PVecScale(axZ, s*halfT))
		b := PVecAdd(PVecAdd(tipBase, PVecScale(axY, halfH)), PVecScale(axZ, s*halfT))
		c := PVecAdd(tipApex, PVecScale(axZ, s*halfT))
		if s > 0 {
			wood.AddTri(a, c, b, n)
		} else {
			wood.AddTri(a, b, c, n)
		}
	}
	_ = yMid
}

// 2. tavern-sign: wrought-iron wall bracket + hanging torus chains + framed wooden signboard (front & back display).
func buildSignTavern(wood, metal, display *signMeshBuilder, w, h float64, rng *PropRNG) {
	frameW := 0.055
	boardThick := 0.05
	yBot := 0.0
	yTop := h + 2*frameW
	halfW := w*0.5 + frameW

	// Wooden backing panel.
	wood.AddBox(-w*0.5, w*0.5, frameW, frameW+h, -boardThick*0.5, boardThick*0.5)
	// Outer wooden frame rails (top, bottom, left, right).
	wood.AddBox(-halfW, halfW, yBot, frameW, -boardThick*0.65, boardThick*0.65)
	wood.AddBox(-halfW, halfW, yTop-frameW, yTop, -boardThick*0.65, boardThick*0.65)
	wood.AddBox(-halfW, -w*0.5, frameW, yTop-frameW, -boardThick*0.65, boardThick*0.65)
	wood.AddBox(w*0.5, halfW, frameW, yTop-frameW, -boardThick*0.65, boardThick*0.65)

	// Decorative wrought-iron corner straps on the signboard frame.
	strapLen := min(0.14, min(w, h)*0.22)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{yBot, yTop} {
			x0 := sx * (halfW - strapLen)
			x1 := sx * (halfW + 0.008)
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			by0 := sy - 0.018
			by1 := sy + 0.018
			if sy == yBot {
				by0 = yBot
				by1 = yBot + 0.04
			} else {
				by0 = yTop - 0.04
				by1 = yTop + 0.008
			}
			metal.AddBox(x0, x1, by0, by1, -boardThick*0.72, boardThick*0.72)
		}
	}

	// Front (+Z) and back (-Z) UV-mapped display faces.
	zDisp := boardThick*0.5 + 0.003
	display.addDisplayQuad(
		[3]float64{-w * 0.5, frameW, zDisp},
		[3]float64{w * 0.5, frameW, zDisp},
		[3]float64{w * 0.5, frameW + h, zDisp},
		[3]float64{-w * 0.5, frameW + h, zDisp},
		[3]float64{0, 0, 1},
	)
	display.addDisplayQuad(
		[3]float64{w * 0.5, frameW, -zDisp},
		[3]float64{-w * 0.5, frameW, -zDisp},
		[3]float64{-w * 0.5, frameW + h, -zDisp},
		[3]float64{w * 0.5, frameW + h, -zDisp},
		[3]float64{0, 0, -1},
	)

	// Hanging iron chains (two vertical chains of alternating torus links).
	chainLen := 0.24 + rng.RangeF(0, 0.04)
	armY := yTop + chainLen
	chainXs := []float64{-w * 0.34, w * 0.34}
	linkMajor := 0.022
	linkMinor := 0.0065
	linkStep := linkMajor * 1.55
	nLinks := max(3, int(math.Round(chainLen/linkStep)))
	for _, cx := range chainXs {
		// Eyelets on top of sign frame and underside of bracket arm.
		metal.AddBox(cx-0.018, cx+0.018, yTop, yTop+0.025, -0.018, 0.018)
		for li := range nLinks {
			ly := yTop + 0.025 + (float64(li)+0.5)*(chainLen-0.035)/float64(nLinks)
			if li%2 == 0 {
				metal.AddTorus([3]float64{cx, ly, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, linkMajor, linkMinor, 10, 6)
			} else {
				metal.AddTorus([3]float64{cx, ly, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, [3]float64{-1, 0, 0}, linkMajor, linkMinor, 10, 6)
			}
		}
	}

	// Wrought-iron horizontal bracket arm, wall-mounting plate on -X, and diagonal scroll brace.
	wallX := -(halfW + 0.18)
	armTipX := halfW + 0.12
	metal.AddBox(wallX, armTipX, armY, armY+0.045, -0.024, 0.024)
	// Decorative spear/scroll finial at the free tip of the arm.
	metal.AddTorus([3]float64{armTipX + 0.04, armY + 0.022, 0}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.042, 0.010, 12, 6)

	// Vertical wall-mount plate on the left (-X).
	plateY0 := max(0.0, yTop-0.35)
	plateY1 := armY + 0.32
	metal.AddBox(wallX-0.035, wallX, plateY0, plateY1, -0.065, 0.065)

	// Diagonal wrought-iron support strut from lower wall plate up to the horizontal arm.
	strutStart := [3]float64{wallX, plateY0 + 0.08, 0}
	strutEnd := [3]float64{wallX + (armTipX-wallX)*0.45, armY, 0}
	strutDir := scenescatter.CVecNormalize([3]float64{strutEnd[0] - strutStart[0], strutEnd[1] - strutStart[1], 0})
	strutLen := scenecore1.CVecDist(strutStart, strutEnd)
	strutUp := [3]float64{-strutDir[1], strutDir[0], 0}
	strutMid := scenecore1.CVecLerp(strutStart, strutEnd, 0.5)
	metal.AddOrientedBox(strutMid, strutDir, strutUp, [3]float64{0, 0, 1}, strutLen, 0.028, 0.024)

	// Decorative wrought-iron scroll ring tucked inside the bracket triangle.
	scrollCenter := [3]float64{wallX + 0.14, armY - 0.11, 0}
	metal.AddTorus(scrollCenter, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.075, 0.011, 14, 6)
}

// 3. neon-sign: dark metal backing cabinet + emissive neon perimeter tubes + power conduit & transformer box.
func buildSignNeon(metal, emissiveTrim, display *signMeshBuilder, w, h float64, rng *PropRNG) {
	framePad := 0.065
	depth := 0.14
	yBot := 0.0
	yTop := h + 2*framePad
	halfW := w*0.5 + framePad

	// Main metal backing cabinet resting flush on Y = 0.
	metal.AddBox(-halfW, halfW, yBot, yTop, -depth*0.5, depth*0.5)
	// Rear mounting rails.
	for _, rx := range []float64{-halfW * 0.65, halfW * 0.65} {
		metal.AddBox(rx-0.025, rx+0.025, yBot+0.04, yTop-0.04, -depth*0.5-0.045, -depth*0.5)
	}

	// Front display quad slightly recessed/proud on +Z face.
	zDisp := depth*0.5 + 0.004
	display.addDisplayQuad(
		[3]float64{-w * 0.5, framePad, zDisp},
		[3]float64{w * 0.5, framePad, zDisp},
		[3]float64{w * 0.5, framePad + h, zDisp},
		[3]float64{-w * 0.5, framePad + h, zDisp},
		[3]float64{0, 0, 1},
	)

	// Emissive neon border tube framing the display on +Z.
	tubeR := 0.016
	tubeZ := depth*0.5 + 0.028
	tx0, tx1 := -w*0.5-0.022, w*0.5+0.022
	ty0, ty1 := framePad-0.022, framePad+h+0.022

	// Horizontal top & bottom neon tubes.
	emissiveTrim.AddOrientedBox([3]float64{0, ty0, tubeZ}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, tx1-tx0, tubeR*2, tubeR*2)
	emissiveTrim.AddOrientedBox([3]float64{0, ty1, tubeZ}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, tx1-tx0, tubeR*2, tubeR*2)
	// Vertical left & right neon tubes.
	emissiveTrim.AddOrientedBox([3]float64{tx0, 0.5 * (ty0 + ty1), tubeZ}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, tubeR*2, ty1-ty0+tubeR*2, tubeR*2)
	emissiveTrim.AddOrientedBox([3]float64{tx1, 0.5 * (ty0 + ty1), tubeZ}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, tubeR*2, ty1-ty0+tubeR*2, tubeR*2)

	// Standoff clips holding the neon tubes to the cabinet.
	for _, cx := range []float64{tx0, 0, tx1} {
		metal.AddBox(cx-0.01, cx+0.01, ty0-0.01, ty0+0.01, depth*0.5, tubeZ)
		metal.AddBox(cx-0.01, cx+0.01, ty1-0.01, ty1+0.01, depth*0.5, tubeZ)
	}

	// Side power conduit pipe and junction transformer box on +X.
	conduitX := halfW + 0.045
	boxH := min(0.24, yTop*0.35)
	metal.AddBox(halfW, halfW+0.11, yBot, yBot+boxH, -0.055, 0.055)
	// Conduit pipe rising from junction box and elbowing into cabinet side.
	conduitTop := yBot + boxH + (yTop-yBot-boxH)*rng.RangeF(0.45, 0.72)
	metal.AddCylinder(conduitX, 0, yBot+boxH, conduitTop, 0.015, 8)
	metal.AddBox(halfW, conduitX+0.015, conduitTop-0.015, conduitTop+0.015, -0.015, 0.015)
}

// 4. war-banner: vertical flagpole + spear finial + crossbar + draped swallowtail cloth banner
// with vertex-color wind-sway weights (R=0 at top crossbar -> R=1 at bottom swallowtail tips).
func buildSignWarBanner(wood, metal, display *signMeshBuilder, w, h float64, rng *PropRNG) {
	poleR := 0.032
	clearance := 0.25
	bannerTopY := clearance + h
	poleTopY := bannerTopY + 0.34
	crossbarR := 0.022
	crossbarHalf := w*0.5 + 0.14

	// Metal base ferrule resting on Y = 0 and wooden flagpole.
	metal.AddCylinder(0, 0, 0.0, 0.12, poleR*1.35, 12)
	wood.AddCylinder(0, 0, 0.12, poleTopY-0.18, poleR, 12)

	// Spearhead finial at top of pole.
	finialBase := poleTopY - 0.18
	metal.AddLathe([]LatheRing{
		{Y: finialBase, R: poleR * 1.3},
		{Y: finialBase + 0.04, R: poleR * 1.55},
		{Y: finialBase + 0.07, R: poleR * 0.9},
		{Y: finialBase + 0.14, R: poleR * 1.45},
		{Y: poleTopY + 0.10, R: 0.002},
	}, 10, true, false)

	// Horizontal crossbar behind the banner top + ornate end caps.
	crossZ := poleR + crossbarR + 0.01
	wood.AddOrientedBox([3]float64{0, bannerTopY + crossbarR, crossZ}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, crossbarHalf*2, crossbarR*2, crossbarR*2)
	metal.AddBox(-0.055, 0.055, bannerTopY-0.03, bannerTopY+crossbarR*2+0.03, -poleR-0.015, crossZ+crossbarR+0.015)
	for _, sx := range []float64{-1, 1} {
		metal.AddBox(sx*crossbarHalf-0.035, sx*crossbarHalf+0.035, bannerTopY-0.01, bannerTopY+crossbarR*2+0.01, crossZ-0.03, crossZ+0.03)
	}

	// Hanging iron rings along the crossbar.
	for _, rx := range []float64{-w * 0.42, -w * 0.15, w * 0.15, w * 0.42} {
		metal.AddTorus([3]float64{rx, bannerTopY + crossbarR, crossZ}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, crossbarR*1.35, 0.006, 10, 6)
	}

	// Subdivided draped swallowtail cloth banner with vertex-color wind-sway weights.
	const cols = 12
	const rows = 16
	notchDepth := h * 0.18
	billowAmp := 0.065 + rng.RangeF(0, 0.025)
	wavePhase := rng.RangeF(0, math.Pi*2)
	clothZ := crossZ + 0.012

	gridPos := make([][3]float64, (rows+1)*(cols+1))
	gridUV := make([][2]float64, (rows+1)*(cols+1))
	gridCol := make([]math3d.Vec4, (rows+1)*(cols+1))

	for r := 0; r <= rows; r++ {
		v := float64(r) / float64(rows) // 0 at top crossbar, 1 at bottom swallowtail edge
		// Wind-sway weight in red channel: strictly 0 at top, smoothly increasing to 1 at bottom.
		windR := math.Pow(v, 1.2)
		for c := 0; c <= cols; c++ {
			u := float64(c) / float64(cols) // 0 left .. 1 right
			x := (u - 0.5) * w

			// Swallowtail V-notch along the bottom edge: center rises by notchDepth, outer corners reach full length.
			centerFactor := 1.0 - math.Min(1.0, math.Abs(u-0.5)*2.0) // 1 at center, 0 at left/right edges
			localH := h - notchDepth*centerFactor
			y := bannerTopY - v*localH

			// Smooth cloth billow and vertical pleat ripples increasing with windR.
			billow := windR * (billowAmp*math.Sin(v*math.Pi*1.15+0.2) + 0.018*math.Sin(u*math.Pi*3.0+wavePhase))
			z := clothZ + billow

			idx := r*(cols+1) + c
			gridPos[idx] = [3]float64{x, y, z}
			gridUV[idx] = [2]float64{u, v}
			// Vertex color: R = vertical wind sway [0..1], G = edge flutter [0..1], B = horizontal phase, A = 1.
			edgeFlutter := math.Abs(u-0.5) * 2.0 * windR
			gridCol[idx] = math3d.Vec4{
				X: float32(windR),
				Y: float32(edgeFlutter),
				Z: float32(u),
				W: 1,
			}
		}
	}

	// Compute smooth per-vertex normals from grid finite differences.
	gridNrm := make([][3]float64, (rows+1)*(cols+1))
	for r := 0; r <= rows; r++ {
		r0, r1 := max(0, r-1), min(rows, r+1)
		for c := 0; c <= cols; c++ {
			c0, c1 := max(0, c-1), min(cols, c+1)
			pL := gridPos[r*(cols+1)+c0]
			pR := gridPos[r*(cols+1)+c1]
			pU := gridPos[r0*(cols+1)+c]
			pD := gridPos[r1*(cols+1)+c]
			tU := [3]float64{pR[0] - pL[0], pR[1] - pL[1], pR[2] - pL[2]}
			tV := [3]float64{pU[0] - pD[0], pU[1] - pD[1], pU[2] - pD[2]} // upward tangent (+Y)
			n := scenescatter.CVecNormalize(scenescatter.SVecCross(tU, tV))
			if n[2] < 0 {
				n = PVecScale(n, -1)
			}
			gridNrm[r*(cols+1)+c] = n
		}
	}

	// The cloth's face for a flat overlay: the plane in front of its furthest point, spanning its width and, so text centred on it lands where the texture puts it, the height of its centre column above the notch.
	front := clothZ
	for _, p := range gridPos {
		front = max(front, p[2])
	}
	display.faces = append(display.faces, SignFace{TopLeft: [3]float64{-w * 0.5, bannerTopY, front}, U: [3]float64{w, 0, 0}, V: [3]float64{0, -(h - notchDepth), 0}, Normal: [3]float64{0, 0, 1}})

	base := uint32(len(display.Pos))
	for i := range gridPos {
		p := gridPos[i]
		n := gridNrm[i]
		uv := gridUV[i]
		display.Pos = append(display.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		display.Nrm = append(display.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
		display.Uv = append(display.Uv, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
		display.colors = append(display.colors, gridCol[i])
	}
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			i00 := base + uint32(r*(cols+1)+c)
			i10 := base + uint32(r*(cols+1)+c+1)
			i01 := base + uint32((r+1)*(cols+1)+c)
			i11 := base + uint32((r+1)*(cols+1)+c+1)
			// CCW winding when viewed from +Z: (bottom-left, bottom-right, top-right) and (bottom-left, top-right, top-left).
			display.Idx = append(display.Idx, i01, i11, i10, i01, i10, i00)
		}
	}
}

// 5. notice-board: roofed wooden village bulletin board + support posts + pinned parchment notes + display face.
func buildSignNoticeBoard(wood, metal, paper, display *signMeshBuilder, w, h float64, rng *PropRNG) {
	postW := 0.095
	boardBotY := 0.88
	boardTopY := boardBotY + h
	framePad := 0.06
	halfBoardW := w*0.5 + framePad
	postX := halfBoardW + postW*0.45
	roofEaveY := boardTopY + framePad + 0.08
	roofPeakY := roofEaveY + 0.30
	roofHalfZ := 0.36
	roofHalfX := postX + postW*0.5 + 0.16

	// Two sturdy wooden support posts grounded at Y = 0 with base footing blocks.
	for _, sx := range []float64{-1, 1} {
		px := sx * postX
		wood.AddBox(px-postW*0.5, px+postW*0.5, 0.0, roofEaveY+0.04, -postW*0.5, postW*0.5)
		wood.AddBox(px-postW*0.85, px+postW*0.85, 0.0, 0.08, -postW*1.3, postW*1.3)
	}

	// Main wooden bulletin backing and recessed frame rails.
	wood.AddBox(-halfBoardW, halfBoardW, boardBotY-framePad, boardTopY+framePad, -0.04, 0.03)
	wood.AddBox(-halfBoardW, halfBoardW, boardBotY-framePad, boardBotY, 0.03, 0.07)
	wood.AddBox(-halfBoardW, halfBoardW, boardTopY, boardTopY+framePad, 0.03, 0.07)
	wood.AddBox(-halfBoardW, -w*0.5, boardBotY, boardTopY, 0.03, 0.07)
	wood.AddBox(w*0.5, halfBoardW, boardBotY, boardTopY, 0.03, 0.07)

	// UV-mapped display face inside the frame.
	zDisp := 0.033
	display.addDisplayQuad(
		[3]float64{-w * 0.5, boardBotY, zDisp},
		[3]float64{w * 0.5, boardBotY, zDisp},
		[3]float64{w * 0.5, boardTopY, zDisp},
		[3]float64{-w * 0.5, boardTopY, zDisp},
		[3]float64{0, 0, 1},
	)

	// Pinned parchment notes around the lower/outer corners (kept near edges so centered text stays legible).
	noteSpecs := [][4]float64{
		{-w * 0.38, boardBotY + h*0.18, 0.16, 0.20},
		{w * 0.37, boardBotY + h*0.20, 0.17, 0.21},
		{w * 0.39, boardBotY + h*0.78, 0.14, 0.17},
	}
	for _, ns := range noteSpecs {
		nx, ny, nw, nh := ns[0], ns[1], min(ns[2], w*0.22), min(ns[3], h*0.30)
		ang := rng.RangeF(-0.14, 0.14)
		ca, sa := math.Cos(ang), math.Sin(ang)
		axX := [3]float64{ca, sa, 0}
		axY := [3]float64{-sa, ca, 0}
		axZ := [3]float64{0, 0, 1}
		paper.AddOrientedBox([3]float64{nx, ny, zDisp + 0.008}, axX, axY, axZ, nw, nh, 0.006)
		// Tiny metal thumbtack pin at top center of each note.
		pinPos := PVecAdd([3]float64{nx, ny, zDisp + 0.013}, PVecScale(axY, nh*0.38))
		metal.AddBox(pinPos[0]-0.010, pinPos[0]+0.010, pinPos[1]-0.010, pinPos[1]+0.010, pinPos[2]-0.006, pinPos[2]+0.008)
	}

	// Pitched wooden shelter roof (two angled roof planks + ridge cap).
	slopeLen := math.Hypot(roofHalfZ, roofPeakY-roofEaveY)
	for _, sz := range []float64{-1, 1} {
		// From ridge (0, roofPeakY) down to eave (sz*roofHalfZ, roofEaveY).
		dirZ := scenescatter.CVecNormalize([3]float64{0, roofEaveY - roofPeakY, sz * roofHalfZ})
		nrm := scenescatter.CVecNormalize(scenescatter.SVecCross([3]float64{1, 0, 0}, dirZ))
		if nrm[1] < 0 {
			nrm = PVecScale(nrm, -1)
		}
		mid := [3]float64{0, 0.5 * (roofPeakY + roofEaveY), sz * roofHalfZ * 0.5}
		wood.AddOrientedBox(mid, [3]float64{1, 0, 0}, nrm, dirZ, roofHalfX*2, 0.045, slopeLen+0.04)
	}
	// Ridge beam.
	wood.AddBox(-roofHalfX-0.02, roofHalfX+0.02, roofPeakY-0.02, roofPeakY+0.045, -0.045, 0.045)
}

// 6. holo-kiosk: sci-fi beveled pedestal + angled emitter console + glowing holographic display screen.
func buildSignHoloKiosk(metal, emissiveTrim, display *signMeshBuilder, w, h float64, rng *PropRNG) {
	pedH := 0.85
	baseW := max(0.56, w*0.72)
	baseD := 0.44

	// Stepped beveled sci-fi pedestal base resting flush on Y = 0.
	metal.AddTaperedBox(-baseW*0.55, baseW*0.55, -baseD*0.55, baseD*0.55, 0.0, -baseW*0.46, baseW*0.46, -baseD*0.46, baseD*0.46, 0.12)
	// Tapered central kiosk column.
	metal.AddTaperedBox(-baseW*0.36, baseW*0.36, -baseD*0.32, baseD*0.32, 0.12, -baseW*0.42, baseW*0.42, -baseD*0.36, baseD*0.36, pedH)

	// Glowing vertical status accent strips on pedestal sides.
	for _, sx := range []float64{-1, 1} {
		ex := sx * (baseW*0.39 + 0.008)
		emissiveTrim.AddBox(ex-0.012, ex+0.012, 0.22, pedH-0.10, -0.025, 0.025)
	}

	// Angled sci-fi emitter console head on top of the pedestal.
	consoleCenter := [3]float64{0, pedH + 0.08, 0.04}
	tilt := 0.28 + rng.RangeF(-0.04, 0.04)
	ct, st := math.Cos(tilt), math.Sin(tilt)
	axX := [3]float64{1, 0, 0}
	axY := [3]float64{0, ct, st}
	axZ := [3]float64{0, -st, ct}
	metal.AddOrientedBox(consoleCenter, axX, axY, axZ, w+0.12, 0.14, 0.34)

	// Glowing holographic emitter lens bar along the top of the console.
	emissiveTrim.AddBox(-w*0.46, w*0.46, pedH+0.13, pedH+0.17, -0.045, 0.045)

	// Side holographic projector pylons flanking the lower edges of the floating screen.
	screenBotY := pedH + 0.24
	screenTopY := screenBotY + h
	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 + 0.045)
		metal.AddBox(px-0.028, px+0.028, pedH+0.10, screenBotY+h*0.28, -0.035, 0.035)
		emissiveTrim.AddBox(px-0.012, px+0.012, screenBotY, screenBotY+h*0.24, 0.032, 0.048)
	}

	// Floating glowing holographic display screen mapped [0..1]x[0..1] UV (double-sided).
	display.addDisplayQuad(
		[3]float64{-w * 0.5, screenBotY, 0.0},
		[3]float64{w * 0.5, screenBotY, 0.0},
		[3]float64{w * 0.5, screenTopY, 0.0},
		[3]float64{-w * 0.5, screenTopY, 0.0},
		[3]float64{0, 0, 1},
	)
}

// 7. milestone: carved roadside stone obelisk/waystone with stepped plinth, pyramidal cap, and recessed inscription face.
func buildSignMilestone(stone, display *signMeshBuilder, w, h float64, rng *PropRNG) {
	plinthH := 0.22
	bodyW := w + 0.18
	bodyD := max(0.32, bodyW*0.58)
	bodyBotY := plinthH
	bodyTopY := bodyBotY + h + 0.26
	capH := 0.22 + rng.RangeF(0, 0.05)

	// Stepped rectangular stone plinth resting flush on Y = 0.
	stone.AddTaperedBox(-bodyW*0.64, bodyW*0.64, -bodyD*0.64, bodyD*0.64, 0.0, -bodyW*0.58, bodyW*0.58, -bodyD*0.58, bodyD*0.58, plinthH*0.55)
	stone.AddTaperedBox(-bodyW*0.56, bodyW*0.56, -bodyD*0.56, bodyD*0.56, plinthH*0.55, -bodyW*0.52, bodyW*0.52, -bodyD*0.52, bodyD*0.52, plinthH)

	// Gently tapered carved stone monolith shaft.
	taper := 0.92
	stone.AddTaperedBox(-bodyW*0.5, bodyW*0.5, -bodyD*0.5, bodyD*0.5, bodyBotY, -bodyW*0.5*taper, bodyW*0.5*taper, -bodyD*0.5*taper, bodyD*0.5*taper, bodyTopY)

	// Chamfered pyramidal waystone cap.
	stone.AddTaperedBox(-bodyW*0.5*taper, bodyW*0.5*taper, -bodyD*0.5*taper, bodyD*0.5*taper, bodyTopY, -bodyW*0.14, bodyW*0.14, -bodyD*0.14, bodyD*0.14, bodyTopY+capH)

	// Recessed carved stone bezel ledges framing the front (+Z) inscription face.
	faceBotY := bodyBotY + 0.13
	faceTopY := faceBotY + h
	// Compute front Z of tapered shaft at face mid-height.
	midT := ((0.5*(faceBotY+faceTopY) - bodyBotY) / (bodyTopY - bodyBotY))
	frontZ := bodyD * 0.5 * (1.0*(1.0-midT) + taper*midT)
	bezelThick := 0.032
	bezelW := 0.042

	stone.AddBox(-w*0.5-bezelW, w*0.5+bezelW, faceBotY-bezelW, faceBotY, frontZ-0.01, frontZ+bezelThick)
	stone.AddBox(-w*0.5-bezelW, w*0.5+bezelW, faceTopY, faceTopY+bezelW, frontZ-0.01, frontZ+bezelThick)
	stone.AddBox(-w*0.5-bezelW, -w*0.5, faceBotY, faceTopY, frontZ-0.01, frontZ+bezelThick)
	stone.AddBox(w*0.5, w*0.5+bezelW, faceBotY, faceTopY, frontZ-0.01, frontZ+bezelThick)

	// Recessed UV-mapped inscription display quad sitting neatly inside the carved stone frame.
	zDisp := frontZ + 0.008
	display.addDisplayQuad(
		[3]float64{-w * 0.5, faceBotY, zDisp},
		[3]float64{w * 0.5, faceBotY, zDisp},
		[3]float64{w * 0.5, faceTopY, zDisp},
		[3]float64{-w * 0.5, faceTopY, zDisp},
		[3]float64{0, 0, 1},
	)
}
