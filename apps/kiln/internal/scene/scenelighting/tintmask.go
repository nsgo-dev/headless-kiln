package scenelighting

import (
	"errors"
	"fmt"
	"image"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// TintSource is where kiln tintmask reads which region every surface point belongs to.
type TintSource string

const (
	// TintSourceMaterial assigns regions by material slot name.
	TintSourceMaterial TintSource = "material"
	// TintSourcePart assigns regions by the name of the node that draws a part.
	TintSourcePart TintSource = "part"
	// TintSourceVColor assigns regions by COLOR_0 vertex colour IDs.
	TintSourceVColor TintSource = "vcolor"
	// TintSourceIDMap assigns regions by an ID map texture over the model's UVs, keeping its anti-aliased borders soft.
	TintSourceIDMap TintSource = "idmap"
)

// TintSources lists the region sources in the order the CLI documents them.
func TintSources() []string {
	return []string{string(TintSourceMaterial), string(TintSourcePart), string(TintSourceVColor), string(TintSourceIDMap)}
}

// ParseTintSource validates a region source name.
func ParseTintSource(s string) (TintSource, error) {
	v := TintSource(strings.ToLower(strings.TrimSpace(s)))
	if slices.Contains(TintSources(), string(v)) {
		return v, nil
	}
	return "", fmt.Errorf("unknown source %q (want %s)", s, strings.Join(TintSources(), ", "))
}

// TintChannelNames are the mask channels in texture order and TintChannelRoles the palette slot each one tints.
var (
	TintChannelNames = [4]string{"r", "g", "b", "a"}
	TintChannelRoles = [4]string{"primary", "secondary", "accent", "detail"}
)

// DefaultTintTolerance is how far, in sRGB units over the RGB cube, an ID colour may sit from a key colour (or the blend of two) and still count as it.
const DefaultTintTolerance = 0.1

// TintMaskOptions configures BakeTintMasks.
type TintMaskOptions struct {
	Source TintSource
	// Channels holds, per mask channel, the material or node names (path.Match globs) for the material and part sources, or the #rrggbb ID colours for vcolor and idmap. With every channel empty, the material and part sources take the first four regions in model order.
	Channels [4][]string
	// None lists the ID colours of vcolor and idmap that belong to no channel, such as an ID map's background, so blends towards them stay soft instead of unmatched.
	None []string
	// IDMap is the ID map the idmap source reads at each texel's UV, filtered bilinearly in its own (sRGB) values.
	IDMap image.Image
	// Tolerance is the ID colour match distance; 0 means DefaultTintTolerance.
	Tolerance float64
	Size      int
	// Margin is how many texels the regions grow past their UV islands, so mips do not bleed the background into them.
	Margin int
}

// TintChannel is one channel of the baked mask and the palette colour it defaults to.
type TintChannel struct {
	Channel string   `json:"channel"`
	Role    string   `json:"role"`
	Regions []string `json:"regions"`
	// Coverage is the share of the atlas the channel covers, weighted by its mask value, before the margin grows it.
	Coverage float64 `json:"coverage"`
	// Default is the region's mean original base colour, as #rrggbb sRGB, and DefaultLinear the same in linear light.
	Default       string     `json:"default"`
	DefaultLinear [3]float64 `json:"defaultLinear"`
}

// TintMaskResult is what BakeTintMasks produced.
type TintMaskResult struct {
	// Mask holds the channel weights, which sum to at most 1 per texel; Base is the tintable base colour (sRGB, with the original alpha).
	Mask     *image.NRGBA
	Base     *image.NRGBA
	Size     int
	Channels []TintChannel
	// Covered is how many texels the UV islands cover; Overlap how many of them two different regions claim.
	Covered int
	Overlap int
	// Unmatched is how many covered texels match no key colour within the tolerance.
	Unmatched int
	// Clipped is the share of tinted texels whose base had to clip to white, being brighter than their tint.
	Clipped float64
	// MaxError is the largest linear difference, over covered texels and channels, between the base multiplied by the default palette and the original base colour.
	MaxError    float64
	Diagnostics []diag.Diagnostic
}

// Palette is the channels' default colours in linear light.
func (r *TintMaskResult) Palette() [4][3]float64 {
	var p [4][3]float64
	for k := range p {
		p[k] = [3]float64{1, 1, 1}
	}
	for _, c := range r.Channels {
		p[strings.Index("rgba", c.Channel)] = c.DefaultLinear
	}
	return p
}

// tintKey is one ID colour (sRGB, 0..1) and the channel it stands for, -1 for none.
type tintKey struct {
	rgb [3]float64
	ch  int
}

// tintTri is one rasterized triangle: its part, mesh corners and, for the material and part sources, its region.
type tintTri struct {
	part   int
	idx    [3]int
	region int
}

type tintPart struct {
	p       *scenemodel.Part
	color   *texsample.Sampler
	vRegion []int // vcolor: per-vertex channel, -1 for none, -2 unmatched
}

// TintRegionNames lists the region names the material or part source finds in b, in model order.
func TintRegionNames(b *scenemodel.Built, source TintSource) []string {
	parts, _ := tintCollect(b, source)
	var names []string
	for _, tp := range parts {
		n := tintPartRegion(b, tp, source)
		if !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	return names
}

func tintPartRegion(b *scenemodel.Built, tp tintPart, source TintSource) string {
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			if &d.Parts[pi] != tp.p {
				continue
			}
			if source == TintSourcePart {
				n, _ := scenescatter.PartDisplayName(d, pi)
				return n
			}
			return scenescatter.ResolvedPartMaterialName(tp.p, nil)
		}
	}
	return ""
}

// tintCollect returns the visible parts with UVs, hydrating material names first, and how many visible parts lack UVs.
func tintCollect(b *scenemodel.Built, source TintSource) ([]tintPart, int) {
	if b == nil {
		return nil, 0
	}
	if source == TintSourceMaterial {
		scenelod.HydrateMaterialNames(b)
	}
	var parts []tintPart
	noUV := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
				noUV++
				continue
			}
			parts = append(parts, tintPart{p: p})
		}
	}
	return parts, noUV
}

// BakeTintMasks bakes channel-packed region masks over b's UVs and the tintable base colour that, multiplied by the default palette (each region's mean colour), gives back the original base colour.
func BakeTintMasks(b *scenemodel.Built, opts TintMaskOptions) (TintMaskResult, error) {
	if !scenecore5.IsValidBakeSize(opts.Size) {
		return TintMaskResult{}, fmt.Errorf("tint mask size must be a power of two between 64 and %d, got %d", scenecore3.MaxTextureSize, opts.Size)
	}
	if opts.Margin < 0 || opts.Margin > 64 {
		return TintMaskResult{}, fmt.Errorf("tint mask margin must be between 0 and 64, got %d", opts.Margin)
	}
	tol := opts.Tolerance
	if tol == 0 {
		tol = DefaultTintTolerance
	}
	if math.IsNaN(tol) || tol < 0 {
		return TintMaskResult{}, fmt.Errorf("tint tolerance must be positive, got %v", tol)
	}
	// The masks and the new base colour take the place of the base colour texture, so they lie over the coordinates it is read at.
	left := sceneuvsets.ToFirst(b, nil)
	parts, noUV := tintCollect(b, opts.Source)
	if len(parts) == 0 {
		return TintMaskResult{}, errors.New("the model has no visible parts with UVs to bake tint masks over")
	}
	res := TintMaskResult{Size: opts.Size, Diagnostics: sceneuvsets.Diagnostics("", left)}
	if noUV > 0 {
		res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeTintNoUV,
			Stage:    diag.StageBake,
			Message:  fmt.Sprintf("%d visible part(s) have no UVs and are left out of the tint masks", noUV),
			Fix:      "unwrap the model first, for example with kiln uv",
		})
	}

	var regions [4][]string
	var keys []tintKey
	partCh := map[*scenemodel.Part]int{}
	switch opts.Source {
	case TintSourceMaterial, TintSourcePart:
		names := TintRegionNames(b, opts.Source)
		chans := opts.Channels
		if tintEmpty(chans) {
			for k := range min(4, len(names)) {
				chans[k] = []string{names[k]}
			}
		}
		for k, pats := range chans {
			for _, pat := range pats {
				if _, err := path.Match(pat, ""); err != nil {
					return TintMaskResult{}, fmt.Errorf("channel %s: bad pattern %q: %v", TintChannelNames[k], pat, err)
				}
				hit := false
				for _, n := range names {
					if ok, _ := path.Match(pat, n); ok {
						hit = true
					}
				}
				if !hit {
					return TintMaskResult{}, fmt.Errorf("channel %s: %q matches no %s (have %s)", TintChannelNames[k], pat, opts.Source, strings.Join(names, ", "))
				}
			}
		}
		for _, tp := range parts {
			n := tintPartRegion(b, tp, opts.Source)
			ch := -1
			for k, pats := range chans {
				if ch >= 0 {
					break
				}
				for _, pat := range pats {
					if ok, _ := path.Match(pat, n); ok {
						ch = k
						break
					}
				}
			}
			partCh[tp.p] = ch
			if ch >= 0 && !slices.Contains(regions[ch], n) {
				regions[ch] = append(regions[ch], n)
			}
		}
	case TintSourceVColor, TintSourceIDMap:
		if tintEmpty(opts.Channels) {
			return TintMaskResult{}, fmt.Errorf("the %s source needs the ID colour of at least one channel", opts.Source)
		}
		add := func(c string, ch int) error {
			rgb, err := sceneproctex.ParseHexColorRGB(c)
			if err != nil {
				return err
			}
			for _, k := range keys {
				if k.rgb == rgb {
					return fmt.Errorf("ID colour %s is given twice", c)
				}
			}
			keys = append(keys, tintKey{rgb: rgb, ch: ch})
			if ch >= 0 {
				regions[ch] = append(regions[ch], strings.ToLower(strings.TrimSpace(c)))
			}
			return nil
		}
		for k, cs := range opts.Channels {
			for _, c := range cs {
				if err := add(c, k); err != nil {
					return TintMaskResult{}, fmt.Errorf("channel %s: %w", TintChannelNames[k], err)
				}
			}
		}
		for _, c := range opts.None {
			if err := add(c, -1); err != nil {
				return TintMaskResult{}, fmt.Errorf("none: %w", err)
			}
		}
		if opts.Source == TintSourceIDMap && opts.IDMap == nil {
			return TintMaskResult{}, errors.New("the idmap source needs an ID map image")
		}
	default:
		return TintMaskResult{}, fmt.Errorf("unknown tint source %q", opts.Source)
	}
	if opts.Source != TintSourceIDMap && opts.IDMap != nil {
		return TintMaskResult{}, errors.New("an ID map needs the idmap source")
	}

	// Per-part base colour samplers, and for vcolor the channel of every vertex.
	for i := range parts {
		tp := &parts[i]
		if t := tp.p.Material.BaseColorTexture; t != nil {
			s, err := texsample.New(t)
			if err != nil {
				return TintMaskResult{}, fmt.Errorf("base colour texture %s: %w", scenecore1.TextureName(t), err)
			}
			tp.color = s
		}
		if opts.Source == TintSourceVColor {
			vc := tp.p.VertexColors
			tp.vRegion = make([]int, len(tp.p.Mesh.Positions))
			for v := range tp.vRegion {
				tp.vRegion[v] = -2
				if v < len(vc) {
					c := [3]float64{LinearToSRGB(float64(vc[v].X)), LinearToSRGB(float64(vc[v].Y)), LinearToSRGB(float64(vc[v].Z))}
					if w, ok := tintDecompose(c, keys, tol); ok {
						tp.vRegion[v] = tintDominant(w)
					}
				}
			}
		}
	}
	var idSampler *texsample.Sampler
	if opts.IDMap != nil {
		idSampler = texsample.FromImage(opts.IDMap, gpu.AddressRepeat, gpu.AddressRepeat, false)
	}

	// Rasterize every triangle's UVs at texel centres; the last triangle in model order owns a texel, as in rasterizeAtlas.
	size := opts.Size
	fs := float64(size)
	n := size * size
	owner := make([]int32, n)
	region := make([]int8, n) // material and part: the first claimant's channel + 1, to count overlaps
	for i := range owner {
		owner[i] = scenesculpt.AtlasUncovered
	}
	overlap := make([]bool, n)
	var tris []tintTri
	for pi, tp := range parts {
		m := &tp.p.Mesh
		nt := len(m.Positions) / 3
		if len(m.Indices) > 0 {
			nt = len(m.Indices) / 3
		}
		for t := range nt {
			at := scenesculpt.AtlasTri{Tri: t}
			for k := range 3 {
				at.Idx[k] = 3*t + k
				if len(m.Indices) > 0 {
					at.Idx[k] = int(m.Indices[3*t+k])
				}
			}
			px, py, area := scenesculpt.AtlasTriUV(fs, m, at)
			if math.Abs(area) < 1e-12 {
				continue
			}
			id := int32(len(tris))
			tris = append(tris, tintTri{part: pi, idx: at.Idx, region: partCh[tp.p]})
			x0 := max(int(math.Ceil(min(px[0], px[1], px[2])-0.5)), 0)
			x1 := min(int(math.Floor(max(px[0], px[1], px[2])-0.5)), size-1)
			y0 := max(int(math.Ceil(min(py[0], py[1], py[2])-0.5)), 0)
			y1 := min(int(math.Floor(max(py[0], py[1], py[2])-0.5)), size-1)
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					if _, in := scenesculpt.AtlasBary(px, py, area, x, y); !in {
						continue
					}
					o := y*size + x
					r := int8(partCh[tp.p] + 2)
					if region[o] != 0 && region[o] != r && (opts.Source == TintSourceMaterial || opts.Source == TintSourcePart) {
						overlap[o] = true
					}
					if region[o] == 0 {
						region[o] = r
					}
					owner[o] = id
				}
			}
		}
	}

	// Per-texel weights and original linear colour.
	w := make([]float32, 4*n)
	orig := make([]float32, 4*n)
	covered := make([]bool, n)
	for y := range size {
		for x := range size {
			o := y*size + x
			own := owner[o]
			if own == scenesculpt.AtlasUncovered {
				continue
			}
			covered[o] = true
			res.Covered++
			if overlap[o] {
				res.Overlap++
			}
			tt := tris[own]
			tp := parts[tt.part]
			m := &tp.p.Mesh
			px, py, area := scenesculpt.AtlasTriUV(fs, m, scenesculpt.AtlasTri{Idx: tt.idx})
			bw, _ := scenesculpt.AtlasBary(px, py, area, x, y)
			var uv [2]float64
			for k, vi := range tt.idx {
				uv[0] += bw[k] * float64(m.UVs[vi].X)
				uv[1] += bw[k] * float64(m.UVs[vi].Y)
			}
			var tw [4]float64
			switch opts.Source {
			case TintSourceMaterial, TintSourcePart:
				if tt.region >= 0 {
					tw[tt.region] = 1
				}
			case TintSourceVColor:
				best := 0
				for k := 1; k < 3; k++ {
					if bw[k] > bw[best] {
						best = k
					}
				}
				switch r := tp.vRegion[tt.idx[best]]; {
				case r >= 0:
					tw[r] = 1
				case r == -2:
					res.Unmatched++
				}
			case TintSourceIDMap:
				s := idSampler.Sample(uv[0], uv[1], false)
				if dw, ok := tintDecompose([3]float64{s[0], s[1], s[2]}, keys, tol); ok {
					tw = dw
				} else {
					res.Unmatched++
				}
			}
			c := tintOriginal(tp, tt.idx, bw, uv, opts.Source != TintSourceVColor)
			for k := range 4 {
				w[4*o+k] = float32(tw[k])
				orig[4*o+k] = float32(c[k])
			}
		}
	}

	// Default palette: each channel's weighted mean original colour.
	var sum [4][3]float64
	var wsum [4]float64
	for o := range n {
		if !covered[o] {
			continue
		}
		for k := range 4 {
			wk := float64(w[4*o+k])
			if wk == 0 {
				continue
			}
			wsum[k] += wk
			for c := range 3 {
				sum[k][c] += wk * float64(orig[4*o+c])
			}
		}
	}
	palette := [4][3]float64{{1, 1, 1}, {1, 1, 1}, {1, 1, 1}, {1, 1, 1}}
	for k := range 4 {
		if len(regions[k]) == 0 {
			continue
		}
		ch := TintChannel{Channel: TintChannelNames[k], Role: TintChannelRoles[k], Regions: regions[k], Coverage: wsum[k] / float64(n)}
		if wsum[k] > 0 {
			for c := range 3 {
				palette[k][c] = sum[k][c] / wsum[k]
			}
		}
		ch.DefaultLinear = palette[k]
		ch.Default = tintHex(palette[k])
		res.Channels = append(res.Channels, ch)
	}

	// Tintable base: inside the regions the luminance the tint needs to give back the original, outside them the original.
	base := make([]float32, 4*n)
	tinted, clipped := 0, 0
	for o := range n {
		if !covered[o] {
			continue
		}
		var tw [4]float64
		for k := range 4 {
			tw[k] = float64(w[4*o+k])
		}
		c := [3]float64{float64(orig[4*o]), float64(orig[4*o+1]), float64(orig[4*o+2])}
		tint, s := tintColor(tw, palette)
		out := c
		if s > 0 {
			tinted++
			g := 0.0
			if lt := tintLuma(tint); lt > 1e-6 {
				g = tintLuma(c) / lt
			}
			if g > 1 {
				g = 1
				clipped++
			}
			for k := range 3 {
				out[k] = (1-s)*c[k] + s*g
			}
		}
		for k := range 3 {
			base[4*o+k] = float32(out[k])
			res.MaxError = max(res.MaxError, math.Abs(out[k]*tint[k]-c[k]))
		}
		base[4*o+3] = orig[4*o+3]
	}
	if tinted > 0 {
		res.Clipped = float64(clipped) / float64(tinted)
	}

	// Grow the regions into the UV padding from their nearest covered texel, then encode.
	src := tintDilate(size, covered, opts.Margin)
	var mean [4]float64
	if res.Covered > 0 {
		for o := range n {
			if covered[o] {
				for k := range 4 {
					mean[k] += float64(base[4*o+k])
				}
			}
		}
		for k := range mean {
			mean[k] /= float64(res.Covered)
		}
	} else {
		mean = [4]float64{1, 1, 1, 1}
	}
	res.Mask = image.NewNRGBA(image.Rect(0, 0, size, size))
	res.Base = image.NewNRGBA(image.Rect(0, 0, size, size))
	for o := range n {
		mp := res.Mask.Pix[4*o : 4*o+4 : 4*o+4]
		bp := res.Base.Pix[4*o : 4*o+4 : 4*o+4]
		s := int(src[o])
		if s < 0 {
			for k := range 3 {
				bp[k] = scenesculpt.LinearToSRGBByte(mean[k])
			}
			bp[3] = uint8(math.Round(scenesculpt.ClampF64(mean[3], 0, 1) * 255))
			continue
		}
		tintMaskBytes(mp, w[4*s:4*s+4])
		for k := range 3 {
			bp[k] = scenesculpt.LinearToSRGBByte(float64(base[4*s+k]))
		}
		bp[3] = uint8(math.Round(scenesculpt.ClampF64(float64(base[4*s+3]), 0, 1) * 255))
	}

	if res.Overlap > 0 {
		res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeTintRegionOverlap,
			Stage:    diag.StageBake,
			Message:  fmt.Sprintf("%d texels are claimed by two different regions whose UVs overlap, so one mask texel cannot tell them apart", res.Overlap),
			Fix:      "unwrap the regions into one atlas without overlaps, for example with kiln uv",
		})
	}
	if res.Unmatched > 0 {
		res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeTintColorUnmatched,
			Stage:    diag.StageBake,
			Message:  fmt.Sprintf("%d covered texels match no ID colour within the tolerance and stay untinted", res.Unmatched),
			Fix:      "list the missing colours on a channel or in -none, or raise -tolerance",
		})
	}
	if res.Clipped > 0.01 {
		res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeTintBaseClipped,
			Stage:    diag.StageBake,
			Message:  fmt.Sprintf("%.1f%% of the tinted texels are brighter than their region's mean colour, so the tintable base clips them to white and the default palette gives them back darker (max error %.3f)", res.Clipped*100, res.MaxError),
			Fix:      "split regions whose brightness varies widely into separate channels",
		})
	}
	return res, nil
}

func tintEmpty(chans [4][]string) bool {
	for _, c := range chans {
		if len(c) > 0 {
			return false
		}
	}
	return true
}

// tintOriginal is the linear RGBA base colour the renderer draws at barycentric bw of a triangle: the material's factor, its texture at uv and, unless they carry region IDs, the vertex colours.
func tintOriginal(tp tintPart, idx [3]int, bw [3]float64, uv [2]float64, vertexColors bool) [4]float64 {
	f := tp.p.Material.BaseColor
	c := [4]float64{float64(f.X), float64(f.Y), float64(f.Z), float64(f.W)}
	if tp.color != nil {
		t := tp.color.Sample(uv[0], uv[1], true)
		for k := range 4 {
			c[k] *= t[k]
		}
	}
	if vc := tp.p.VertexColors; vertexColors && len(vc) == len(tp.p.Mesh.Positions) {
		var v math3d.Vec4
		for k, vi := range idx {
			v = v.Add(vc[vi].Scale(float32(bw[k])))
		}
		c[0] *= float64(v.X)
		c[1] *= float64(v.Y)
		c[2] *= float64(v.Z)
		c[3] *= float64(v.W)
	}
	return c
}

// tintDecompose expresses an ID colour as one key colour or the blend of two, whichever fits closest, and returns the channel weights; it reports false when no fit lies within tol.
func tintDecompose(c [3]float64, keys []tintKey, tol float64) ([4]float64, bool) {
	var w [4]float64
	best := math.Inf(1)
	var bi, bj int
	var bt float64
	for i := range keys {
		if d := tintDist(c, keys[i].rgb); d < best {
			best, bi, bj, bt = d, i, i, 0
		}
	}
	for i := range keys {
		for j := i + 1; j < len(keys); j++ {
			a, b := keys[i].rgb, keys[j].rgb
			var ab, ac float64
			for k := range 3 {
				ab += (b[k] - a[k]) * (b[k] - a[k])
				ac += (c[k] - a[k]) * (b[k] - a[k])
			}
			if ab < 1e-12 {
				continue
			}
			t := ac / ab
			if t <= 0 || t >= 1 {
				continue
			}
			var p [3]float64
			for k := range 3 {
				p[k] = a[k] + t*(b[k]-a[k])
			}
			// A blend must fit clearly better than the nearest single key, so noise around a flat ID colour stays hard.
			if d := tintDist(c, p); d < best-1e-9 {
				best, bi, bj, bt = d, i, j, t
			}
		}
	}
	if len(keys) == 0 || best > tol {
		return w, false
	}
	if ch := keys[bi].ch; ch >= 0 {
		w[ch] += 1 - bt
	}
	if ch := keys[bj].ch; ch >= 0 && bt > 0 {
		w[ch] += bt
	}
	return w, true
}

func tintDist(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

// tintDominant is the channel with the largest weight, -1 when none has any.
func tintDominant(w [4]float64) int {
	best := -1
	for k := range 4 {
		if w[k] > 0 && (best < 0 || w[k] > w[best]) {
			best = k
		}
	}
	return best
}

// tintColor is the multiply tint the engine snippets compute from mask weights w and a linear palette: white blended towards each channel's colour by its weight. It also returns the total weight.
func tintColor(w [4]float64, palette [4][3]float64) ([3]float64, float64) {
	s := min(w[0]+w[1]+w[2]+w[3], 1)
	t := [3]float64{1 - s, 1 - s, 1 - s}
	for k := range 4 {
		for c := range 3 {
			t[c] += w[k] * palette[k][c]
		}
	}
	return t, s
}

func tintLuma(c [3]float64) float64 { return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2] }

// tintMaskBytes quantizes channel weights so the four bytes never sum past 255, keeping the shaders' (1 - sum) white share non-negative.
func tintMaskBytes(dst []uint8, w []float32) {
	total := 0
	for k := range 4 {
		v := int(math.Round(scenesculpt.ClampF64(float64(w[k]), 0, 1) * 255))
		v = min(v, 255-total)
		dst[k] = uint8(v)
		total += v
	}
}

func tintHex(lin [3]float64) string {
	return fmt.Sprintf("#%02x%02x%02x", scenesculpt.LinearToSRGBByte(lin[0]), scenesculpt.LinearToSRGBByte(lin[1]), scenesculpt.LinearToSRGBByte(lin[2]))
}

// tintDilate returns, for every texel, the covered texel whose values it takes: itself when covered, its nearest covered neighbour within passes texels (cardinals before diagonals, in a fixed order), or -1.
func tintDilate(size int, covered []bool, passes int) []int32 {
	src := make([]int32, size*size)
	for o := range src {
		src[o] = -1
		if covered[o] {
			src[o] = int32(o)
		}
	}
	dirs := [8][2]int{{0, -1}, {-1, 0}, {1, 0}, {0, 1}, {-1, -1}, {1, -1}, {-1, 1}, {1, 1}}
	type fill struct{ o, s int32 }
	var fills []fill
	for range passes {
		fills = fills[:0]
		for y := range size {
			for x := range size {
				o := y*size + x
				if src[o] >= 0 {
					continue
				}
				for _, d := range dirs {
					nx, ny := x+d[0], y+d[1]
					if nx < 0 || nx >= size || ny < 0 || ny >= size {
						continue
					}
					if s := src[ny*size+nx]; s >= 0 {
						fills = append(fills, fill{int32(o), s})
						break
					}
				}
			}
		}
		if len(fills) == 0 {
			break
		}
		for _, f := range fills {
			src[f.o] = f.s
		}
	}
	return src
}

// ApplyTintPalette recolours a tintable base with a mask and a linear palette as the engine snippets do, returning the sRGB base colour a material can use directly.
func ApplyTintPalette(base, mask *image.NRGBA, palette [4][3]float64) *image.NRGBA {
	out := image.NewNRGBA(base.Rect)
	for o := 0; o+3 < len(base.Pix); o += 4 {
		var w [4]float64
		for k := range 4 {
			w[k] = float64(mask.Pix[o+k]) / 255
		}
		t, _ := tintColor(w, palette)
		for k := range 3 {
			out.Pix[o+k] = scenesculpt.LinearToSRGBByte(float64(texsample.Linear(base.Pix[o+k])) * t[k])
		}
		out.Pix[o+3] = base.Pix[o+3]
	}
	return out
}

// ApplyTintTexture makes every visible part of b with UVs draw img, which already holds the alpha, as its base colour with a white factor, so a recoloured variant can be previewed. It returns the maps b cannot keep beside it.
func ApplyTintTexture(b *scenemodel.Built, img *image.NRGBA, name string) []sceneuvsets.Left {
	left := sceneuvsets.ToFirst(b, nil)
	parts, _ := tintCollect(b, "")
	tex := &scenemodel.Texture{Name: name, Image: img, Sampler: render3d.SamplerLinearRepeat()}
	for _, tp := range parts {
		tp.p.Material.BaseColorTexture = tex
		tp.p.Material.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		tp.p.VertexColors = nil
	}
	return left
}
