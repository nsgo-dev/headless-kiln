package renderpasses

import (
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Extended AOV pass names accepted by -passes.
const (
	PassPosition   = "position"
	PassUV         = "uv"
	PassMaterialID = "material-id"
	PassMist       = "mist"
)

// IsExtraPass reports whether pass is one of the extended software G-buffer AOV passes.
func IsExtraPass(pass string) bool {
	switch NormalizePassName(pass) {
	case PassPosition, PassUV, PassMaterialID, PassMist,
		PassRoughness, PassMetallic, PassEmission, PassAlbedo,
		PassDiffuse, PassSpecular, PassVelocity,
		PassCryptomatte, PassVariance:
		return true
	default:
		return false
	}
}

// PassOptions configures software AOV pass rendering.
type PassOptions struct {
	W, H         int
	Region       image.Rectangle
	DepthNear    float32
	DepthFar     float32
	MistStart    float32
	MistDepth    float32
	MistFalloff  string
	Velocity     *VelocitySnapshot
	BeautyLinear *LinearImage
	BeautyImage  image.Image
}

// PassChannel is one named float32 scalar channel (such as "position.X", "uv.U", or "CryptoObject00.R") for multi-layer OpenEXR output.
type PassChannel struct {
	Name    string
	Data    []float32
	Float32 bool
}

// MaterialLabel returns a stable human-readable label for a drawable part's material.
func MaterialLabel(p *scenemodel.Part) string {
	if p == nil {
		return ""
	}
	if p.Material.Name != "" {
		return p.Material.Name
	}
	return fmt.Sprintf("material_%d", p.MaterialID)
}

// MaterialIDColor returns a deterministic, non-black opaque RGB color for a material label.
func MaterialIDColor(label string) color.RGBA {
	if label == "" {
		return color.RGBA{A: 255}
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte("kiln.material-id:" + label))
	v := h.Sum32()
	// Spread hue across [0, 360) with vivid saturation and value so distinct materials are clearly separated and never black.
	hue := float64(v&0xffff) / 65536.0 * 360.0
	sat := 0.62 + float64((v>>16)&0xff)/255.0*0.30
	val := 0.55 + float64((v>>24)&0xff)/255.0*0.40
	r, g, b := hsvToRGB(hue, sat, val)
	return color.RGBA{R: renderlookdev.ClampByte(r * 255), G: renderlookdev.ClampByte(g * 255), B: renderlookdev.ClampByte(b * 255), A: 255}
}

func hsvToRGB(h, s, v float64) (float64, float64, float64) {
	c := v * s
	hp := math.Mod(h/60.0, 6.0)
	x := c * (1 - math.Abs(math.Mod(hp, 2.0)-1))
	var r1, g1, b1 float64
	switch {
	case hp < 1:
		r1, g1, b1 = c, x, 0
	case hp < 2:
		r1, g1, b1 = x, c, 0
	case hp < 3:
		r1, g1, b1 = 0, c, x
	case hp < 4:
		r1, g1, b1 = 0, x, c
	case hp < 5:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}
	m := v - c
	return r1 + m, g1 + m, b1 + m
}

// MaterialIDMap returns a map from lowercase "#rrggbb" hex colours (as written by the material-id pass) to material labels for every rendered part in b.
func MaterialIDMap(b *scenemodel.Built) map[string]string {
	if b == nil {
		return nil
	}
	out := make(map[string]string)
	add := func(label string) {
		if label == "" {
			return
		}
		c := MaterialIDColor(label)
		hex := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
		out[hex] = label
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			add(MaterialLabel(&d.Parts[pi]))
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// RenderPass renders a single auxiliary AOV pass using the deterministic CPU G-buffer.
func RenderPass(b *scenemodel.Built, cam *scene3d.Camera, pass string, opts PassOptions) (*image.RGBA, error) {
	imgs, _, err := RenderSoftwarePasses(b, cam, []string{pass}, opts)
	if err != nil {
		return nil, err
	}
	return imgs[pass], nil
}

// RenderSoftwarePasses renders all requested auxiliary AOV passes in one G-buffer pass, returning both 8-bit PNG images and optional exact float32 channels for multi-layer EXR output.
func RenderSoftwarePasses(b *scenemodel.Built, cam *scene3d.Camera, passes []string, opts PassOptions) (map[string]*image.RGBA, map[string][]PassChannel, error) {
	if cam == nil {
		return nil, nil, fmt.Errorf("render: nil camera")
	}
	region := opts.Region
	if region.Empty() {
		region = image.Rect(0, 0, opts.W, opts.H)
	}
	needGB := false
	needVel := false
	for _, p := range passes {
		np := NormalizePassName(p)
		if np != PassAO && np != PassCryptomatte && np != PassVariance {
			needGB = true
		}
		if np == PassVelocity {
			needVel = true
		}
	}
	var gb *GBuffer
	if needGB {
		var vel *VelocitySnapshot
		if needVel {
			vel = opts.Velocity
		}
		gb = RenderGBufferWithVelocity(b, cam, opts.W, opts.H, region, vel)
	}
	imgs := make(map[string]*image.RGBA, len(passes))
	chans := make(map[string][]PassChannel)
	for _, p := range passes {
		switch NormalizePassName(p) {
		case PassAO:
			img, _ := renderlookdev.RenderAO(b, cam, opts.W, opts.H, region)
			imgs[p] = img
		case PassPosition:
			img, ch := renderPositionFromGBuffer(gb, b)
			imgs[p] = img
			chans[p] = ch
		case PassUV:
			img, ch := renderUVFromGBuffer(gb)
			imgs[p] = img
			chans[p] = ch
		case PassMaterialID:
			imgs[p] = renderMaterialIDFromGBuffer(gb)
		case PassMist:
			img, ch := renderMistFromGBuffer(gb, b, cam, opts.MistStart, opts.MistDepth, opts.MistFalloff)
			imgs[p] = img
			chans[p] = ch
		case PassRoughness:
			img, ch := renderRoughnessFromGBuffer(gb)
			imgs[p] = img
			chans[p] = ch
		case PassMetallic:
			img, ch := renderMetallicFromGBuffer(gb)
			imgs[p] = img
			chans[p] = ch
		case PassEmission:
			img, ch := renderEmissionFromGBuffer(gb)
			imgs[p] = img
			chans[p] = ch
		case PassAlbedo:
			img, ch := renderAlbedoFromGBuffer(gb)
			imgs[p] = img
			chans[p] = ch
		case PassDiffuse:
			img, ch := renderDiffuseFromGBuffer(gb, b)
			imgs[p] = img
			chans[p] = ch
		case PassSpecular:
			img, ch := renderSpecularFromGBuffer(gb, b, cam)
			imgs[p] = img
			chans[p] = ch
		case PassVelocity:
			img, ch := renderVelocityFromGBuffer(gb, cam, opts.Velocity, opts.W, opts.H, region)
			imgs[p] = img
			chans[p] = ch
		case PassCryptomatte:
			img, ch := RenderCryptomatte(b, cam, opts.W, opts.H, region)
			imgs[p] = img
			chans[p] = ch
		case PassVariance:
			var img *image.RGBA
			var ch []PassChannel
			switch {
			case opts.BeautyLinear != nil:
				img, ch = RenderVarianceFromLinear(opts.BeautyLinear)
			case opts.BeautyImage != nil:
				img, ch = RenderVarianceFromImage(opts.BeautyImage)
			default:
				img, ch = emptyVariancePass(region.Dx(), region.Dy())
			}
			imgs[p] = img
			chans[p] = ch
		case PassUnlit:
			imgs[p] = renderUnlitFromGBuffer(gb)
		case PassDepth:
			img, ch := renderDepthFromGBuffer(gb, cam, opts.DepthNear, opts.DepthFar)
			imgs[p] = img
			chans[p] = ch
		case PassNormal:
			img, ch := renderNormalFromGBuffer(gb)
			imgs[p] = img
			chans[p] = ch
		case PassID:
			imgs[p] = renderIDFromGBuffer(gb)
		default:
			return nil, nil, fmt.Errorf("render: unknown auxiliary pass %q", p)
		}
	}
	return imgs, chans, nil
}

func renderPositionFromGBuffer(gb *GBuffer, b *scenemodel.Built) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	xCh := make([]float32, n)
	yCh := make([]float32, n)
	zCh := make([]float32, n)

	// Determine normalization bounds for 8-bit PNG visualization from scene bounds (fallback to hit pixel bounds).
	var bMin, bMax math3d.Vec3
	hasBounds := false
	if b != nil {
		if wb, ok := b.WorldBounds(); ok {
			bMin, bMax = wb.Min, wb.Max
			hasBounds = true
		}
	}
	if !hasBounds {
		first := true
		for i := range n {
			if !gb.Hit[i] {
				continue
			}
			p := gb.Pos[i]
			if first {
				bMin, bMax = p, p
				first = false
			} else {
				bMin.X, bMax.X = min(bMin.X, p.X), max(bMax.X, p.X)
				bMin.Y, bMax.Y = min(bMin.Y, p.Y), max(bMax.Y, p.Y)
				bMin.Z, bMax.Z = min(bMin.Z, p.Z), max(bMax.Z, p.Z)
			}
		}
		hasBounds = !first
	}
	span := bMax.Sub(bMin)
	if span.X < 1e-4 {
		span.X = 1
	}
	if span.Y < 1e-4 {
		span.Y = 1
	}
	if span.Z < 1e-4 {
		span.Z = 1
	}

	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		p := gb.Pos[i]
		xCh[i], yCh[i], zCh[i] = p.X, p.Y, p.Z
		img.Pix[off+0] = renderlookdev.ClampByte(float64((p.X-bMin.X)/span.X) * 255)
		img.Pix[off+1] = renderlookdev.ClampByte(float64((p.Y-bMin.Y)/span.Y) * 255)
		img.Pix[off+2] = renderlookdev.ClampByte(float64((p.Z-bMin.Z)/span.Z) * 255)
		img.Pix[off+3] = 255
	}
	return img, []PassChannel{
		{Name: "position.X", Data: xCh},
		{Name: "position.Y", Data: yCh},
		{Name: "position.Z", Data: zCh},
	}
}

func renderUVFromGBuffer(gb *GBuffer) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	uCh := make([]float32, n)
	vCh := make([]float32, n)
	for i := range n {
		off := i * 4
		img.Pix[off+3] = 255
		if !gb.Hit[i] || !gb.HasUV[i] {
			continue
		}
		uv := gb.UV[i]
		uCh[i], vCh[i] = uv.X, uv.Y
		img.Pix[off+0] = renderlookdev.ClampByte(float64(uv.X) * 255)
		img.Pix[off+1] = renderlookdev.ClampByte(float64(uv.Y) * 255)
		img.Pix[off+2] = 0
	}
	return img, []PassChannel{
		{Name: "uv.U", Data: uCh},
		{Name: "uv.V", Data: vCh},
	}
}

func renderMaterialIDFromGBuffer(gb *GBuffer) *image.RGBA {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		c := gb.MatCol[i]
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = c.R, c.G, c.B, 255
	}
	return img
}

func renderMistFromGBuffer(gb *GBuffer, b *scenemodel.Built, cam *scene3d.Camera, start, depth float32, falloff string) (*image.RGBA, []PassChannel) {
	if falloff == "" {
		falloff = rendercore.MistFalloffQuadratic
	}
	// Auto-fit mist range from scene bounds (projected into camera view space) or hit pixel depth when unset.
	if depth <= 0 {
		minZ, maxZ := float32(math.Inf(1)), float32(0)
		if b != nil && cam != nil {
			if wb, ok := b.WorldBounds(); ok {
				view := cam.ViewMatrix()
				corners := [8]math3d.Vec3{
					{X: wb.Min.X, Y: wb.Min.Y, Z: wb.Min.Z},
					{X: wb.Max.X, Y: wb.Min.Y, Z: wb.Min.Z},
					{X: wb.Min.X, Y: wb.Max.Y, Z: wb.Min.Z},
					{X: wb.Max.X, Y: wb.Max.Y, Z: wb.Min.Z},
					{X: wb.Min.X, Y: wb.Min.Y, Z: wb.Max.Z},
					{X: wb.Max.X, Y: wb.Min.Y, Z: wb.Max.Z},
					{X: wb.Min.X, Y: wb.Max.Y, Z: wb.Max.Z},
					{X: wb.Max.X, Y: wb.Max.Y, Z: wb.Max.Z},
				}
				for _, c := range corners {
					vz := -view.TransformPoint(c).Z
					if vz < minZ {
						minZ = vz
					}
					if vz > maxZ {
						maxZ = vz
					}
				}
			}
		}
		if math.IsInf(float64(minZ), 1) || maxZ <= 0 {
			for i := range gb.Hit {
				if !gb.Hit[i] {
					continue
				}
				vz := gb.ViewZ[i]
				if vz < minZ {
					minZ = vz
				}
				if vz > maxZ {
					maxZ = vz
				}
			}
		}
		if math.IsInf(float64(minZ), 1) {
			minZ, maxZ = 0, 10
		}
		if start <= 0 {
			start = max(float32(0), minZ)
		}
		depth = max(float32(0.01), maxZ-start)
	}

	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	yCh := make([]float32, n)
	invDepth := 1 / depth
	for i := range n {
		off := i * 4
		var m float32 = 1.0
		if gb.Hit[i] {
			t := (gb.ViewZ[i] - start) * invDepth
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
			if falloff == rendercore.MistFalloffLinear {
				m = t
			} else {
				m = t * t
			}
		}
		yCh[i] = m
		g := renderlookdev.ClampByte(float64(m) * 255)
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = g, g, g, 255
	}
	return img, []PassChannel{{Name: "mist.Y", Data: yCh}}
}

func renderUnlitFromGBuffer(gb *GBuffer) *image.RGBA {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	bg := rendercore.Rgba8(rendercore.ClearColor)
	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = bg.R, bg.G, bg.B, 255
			continue
		}
		c := gb.Unlit[i]
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = c.R, c.G, c.B, 255
	}
	return img
}

func renderDepthFromGBuffer(gb *GBuffer, cam *scene3d.Camera, near, far float32) (*image.RGBA, []PassChannel) {
	if far <= near {
		near = cam.Projection.Near
		far = cam.Projection.Far
		if far <= near {
			near, far = 0.1, 100
		}
	}
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	zCh := make([]float32, n)
	invSpan := 1 / (far - near)
	for i := range n {
		off := i * 4
		var d float32 = 1.0
		if gb.Hit[i] {
			d = (gb.ViewZ[i] - near) * invSpan
			if d < 0 {
				d = 0
			} else if d > 1 {
				d = 1
			}
		}
		zCh[i] = d
		g := renderlookdev.ClampByte(float64(d) * 255)
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = g, g, g, 255
	}
	return img, []PassChannel{{Name: "depth.Z", Data: zCh}}
}

func renderNormalFromGBuffer(gb *GBuffer) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	xCh := make([]float32, n)
	yCh := make([]float32, n)
	zCh := make([]float32, n)
	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		nr := gb.Normal[i]
		xCh[i], yCh[i], zCh[i] = nr.X, nr.Y, nr.Z
		img.Pix[off+0] = renderlookdev.ClampByte(float64(nr.X*0.5+0.5) * 255)
		img.Pix[off+1] = renderlookdev.ClampByte(float64(nr.Y*0.5+0.5) * 255)
		img.Pix[off+2] = renderlookdev.ClampByte(float64(nr.Z*0.5+0.5) * 255)
		img.Pix[off+3] = 255
	}
	return img, []PassChannel{
		{Name: "normal.X", Data: xCh},
		{Name: "normal.Y", Data: yCh},
		{Name: "normal.Z", Data: zCh},
	}
}

func renderIDFromGBuffer(gb *GBuffer) *image.RGBA {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		c := gb.ObjCol[i]
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = c.R, c.G, c.B, 255
	}
	return img
}
