package mediatrimsheet

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Hair-card atlas limits and defaults. Tiles are equal-width columns, roots along the top edge and tips toward the bottom, so a card whose V runs root (0) to tip (1) maps straight onto a tile.
const (
	DefaultTexHairCardWidth     = 1024
	DefaultTexHairCardHeight    = 1024
	MinTexHairCardDim           = 16
	MaxTexHairCardDim           = 4096
	DefaultTexHairCardTiles     = 4
	MinTexHairCardTiles         = 1
	MaxTexHairCardTiles         = 16
	DefaultTexHairCardStrands   = 96
	MinTexHairCardStrands       = 1
	MaxTexHairCardStrands       = 2048
	DefaultTexHairCardClumps    = 3
	MinTexHairCardClumps        = 1
	MaxTexHairCardClumps        = 16
	DefaultTexHairCardClump     = 0.6
	DefaultTexHairCardKink      = 0.08
	DefaultTexHairCardKinkFreq  = 2.0
	MaxTexHairCardKinkFreq      = 16.0
	DefaultTexHairCardRoughness = 0.3
	DefaultTexHairCardLengthVar = 0.35
	DefaultTexHairCardThickness = 1.6
	MinTexHairCardThickness     = 0.3
	MaxTexHairCardThickness     = 16.0
	DefaultTexHairCardTaper     = 0.25
	DefaultTexHairCardJitter    = 0.12
	DefaultTexHairCardDilate    = 4
	MaxTexHairCardDilate        = 16
	DefaultTexHairCardRootColor = "#2b1a10"
	DefaultTexHairCardTipColor  = "#7a5236"
	DefaultTexHairCardSeed      = int64(1)
)

// TexHairCardOptions configures GenerateTexHairCard. Zero numeric fields are taken literally; callers start from the Default constants.
type TexHairCardOptions struct {
	Width, Height int
	Tiles         int
	// Strands is the strand count of each tile.
	Strands int
	// Clumps is the clump count of each tile; Clump in [0,1] pulls each strand's tip onto its clump's centre.
	Clumps int
	Clump  float64
	// Kink is the wave amplitude as a share of the tile width, growing toward the tip, with KinkFreq waves along a strand.
	Kink, KinkFreq float64
	// Roughness in [0,1] adds per-strand frizz on top of the wave.
	Roughness float64
	// LengthVar in [0,1] shortens strands at random by up to that share of the full length.
	LengthVar float64
	// Thickness is the root strand width in pixels; Taper in [0,1] the tip width as a share of it.
	Thickness, Taper float64
	// Jitter in [0,1] varies each strand's brightness.
	Jitter                                         float64
	Dilate                                         int
	RootColor                                      string
	TipColor                                       string
	Seed                                           int64
	OutAlpha, OutDepth, OutRootTip, OutID, OutFlow string
}

// TexHairCardMaps are the atlas images. RootTip is black at a strand's root and white at its tip; ID is a per-strand grey above zero; Depth is white for the nearest strand; Flow encodes the strand direction in image space as RG = 0.5 + 0.5 * (x, y). All but Albedo are zero where no strand covers the pixel.
type TexHairCardMaps struct {
	Albedo, Alpha, Depth, RootTip, ID, Flow *image.NRGBA
}

// TexHairCardTile is one tile's horizontal UV span.
type TexHairCardTile struct {
	Index   int     `json:"index"`
	U0      float64 `json:"u0"`
	U1      float64 `json:"u1"`
	Strands int     `json:"strands"`
}

// TexHairCardReport summarizes a generated hair-card atlas.
type TexHairCardReport struct {
	Output        string            `json:"output,omitempty"`
	OutAlpha      string            `json:"outAlpha,omitempty"`
	OutDepth      string            `json:"outDepth,omitempty"`
	OutRootTip    string            `json:"outRootTip,omitempty"`
	OutID         string            `json:"outId,omitempty"`
	OutFlow       string            `json:"outFlow,omitempty"`
	Width         int               `json:"width"`
	Height        int               `json:"height"`
	Seed          int64             `json:"seed"`
	StrandsDrawn  int               `json:"strandsDrawn"`
	AlphaCoverage float64           `json:"alphaCoverage"`
	Tiles         []TexHairCardTile `json:"tiles"`
}

type thcStrand struct {
	tile    int
	pts     [][2]float64
	width   float64
	depth   float64
	id      float64
	bright  float64
	tipFade float64
}

type thcRNG struct{ s uint64 }

func (r *thcRNG) next() float64 {
	// splitmix64: integer-only, so the strand plan is identical on every GOARCH.
	r.s += 0x9e3779b97f4a7c15
	z := r.s
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) / float64(1<<53)
}

func (r *thcRNG) rangef(lo, hi float64) float64 { return lo + (hi-lo)*r.next() }

func thcValidate(o TexHairCardOptions) error {
	checkInt := func(name string, v, lo, hi int) error {
		if v < lo || v > hi {
			return fmt.Errorf("%s must be in [%d..%d], got %d", name, lo, hi, v)
		}
		return nil
	}
	checkF := func(name string, v, lo, hi float64) error {
		if math.IsNaN(v) || v < lo || v > hi {
			return fmt.Errorf("%s must be in [%g..%g], got %g", name, lo, hi, v)
		}
		return nil
	}
	for _, err := range []error{
		checkInt("width", o.Width, MinTexHairCardDim, MaxTexHairCardDim),
		checkInt("height", o.Height, MinTexHairCardDim, MaxTexHairCardDim),
		checkInt("tiles", o.Tiles, MinTexHairCardTiles, MaxTexHairCardTiles),
		checkInt("strands", o.Strands, MinTexHairCardStrands, MaxTexHairCardStrands),
		checkInt("clumps", o.Clumps, MinTexHairCardClumps, MaxTexHairCardClumps),
		checkInt("dilate", o.Dilate, 0, MaxTexHairCardDilate),
		checkF("clump", o.Clump, 0, 1),
		checkF("kink", o.Kink, 0, 1),
		checkF("kink-freq", o.KinkFreq, 0, MaxTexHairCardKinkFreq),
		checkF("roughness", o.Roughness, 0, 1),
		checkF("length-var", o.LengthVar, 0, 1),
		checkF("thickness", o.Thickness, MinTexHairCardThickness, MaxTexHairCardThickness),
		checkF("taper", o.Taper, 0, 1),
		checkF("jitter", o.Jitter, 0, 1),
	} {
		if err != nil {
			return err
		}
	}
	if o.Width/o.Tiles < 4 {
		return fmt.Errorf("width %d is too narrow for %d tiles (want at least 4 pixels per tile)", o.Width, o.Tiles)
	}
	return nil
}

// GenerateTexHairCard renders clumped, kinked strands into a hair-card atlas of equal-width tiles, each tile a different groom of the same seed.
func GenerateTexHairCard(o TexHairCardOptions) (TexHairCardMaps, TexHairCardReport, error) {
	if err := thcValidate(o); err != nil {
		return TexHairCardMaps{}, TexHairCardReport{}, err
	}
	rr, rg, rb, err := ParseHexColor(o.RootColor)
	if err != nil {
		return TexHairCardMaps{}, TexHairCardReport{}, diag.Usagef("-root-color: %v", err)
	}
	tr, tg, tb, err := ParseHexColor(o.TipColor)
	if err != nil {
		return TexHairCardMaps{}, TexHairCardReport{}, diag.Usagef("-tip-color: %v", err)
	}
	root := [3]float64{SrgbToLinear(rr), SrgbToLinear(rg), SrgbToLinear(rb)}
	tip := [3]float64{SrgbToLinear(tr), SrgbToLinear(tg), SrgbToLinear(tb)}

	W, H := o.Width, o.Height
	rng := thcRNG{s: uint64(o.Seed)*0x2545f4914f6cdd1d + 0x68616972}
	var strands []thcStrand
	tiles := make([]TexHairCardTile, o.Tiles)
	for k := range o.Tiles {
		x0 := k * W / o.Tiles
		x1 := (k + 1) * W / o.Tiles
		tw := float64(x1 - x0)
		tiles[k] = TexHairCardTile{Index: k, U0: thcRound6(float64(x0) / float64(W)), U1: thcRound6(float64(x1) / float64(W)), Strands: o.Strands}
		// Each tile gets its own spread, so the atlas holds wide sheets and narrow wisps for the cards to pick from.
		spread := rng.rangef(0.45, 0.9)
		margin := max(1, float64(H)*0.02)
		full := float64(H) - 2*margin
		centres := make([]float64, o.Clumps)
		for c := range centres {
			centres[c] = float64(x0) + tw*(0.5+spread*((float64(c)+0.5)/float64(o.Clumps)-0.5)) + tw*rng.rangef(-0.04, 0.04)
		}
		samples := max(8, min(256, H/3))
		for range o.Strands {
			rootX := float64(x0) + tw*(0.5+spread*(rng.next()-0.5))
			rootY := margin + rng.next()*full*0.04
			length := full * (1 - o.LengthVar*rng.next())
			centre := centres[0]
			for _, c := range centres[1:] {
				if math.Abs(c-rootX) < math.Abs(centre-rootX) {
					centre = c
				}
			}
			clump := o.Clump * rng.rangef(0.75, 1)
			phase := rng.next() * 2 * math.Pi
			freq := o.KinkFreq * rng.rangef(0.85, 1.15)
			amp := o.Kink * tw * rng.rangef(0.6, 1)
			roughPhase := rng.next() * 2 * math.Pi
			roughFreq := rng.rangef(5, 11)
			rough := o.Roughness * tw * 0.04
			bend := tw * rng.rangef(-0.06, 0.06)
			pts := make([][2]float64, samples+1)
			for i := range pts {
				t := float64(i) / float64(samples)
				x := rootX + (centre-rootX)*clump*math.Pow(t, 1.5) + amp*t*math.Sin(2*math.Pi*freq*t+phase) + rough*t*math.Sin(2*math.Pi*roughFreq*t+roughPhase) + bend*t*t
				pts[i] = [2]float64{x, rootY + t*length}
			}
			strands = append(strands, thcStrand{
				tile:    k,
				pts:     pts,
				width:   o.Thickness * rng.rangef(0.7, 1.15),
				depth:   rng.rangef(0.02, 1),
				id:      rng.rangef(1.0/255, 1),
				bright:  1 + o.Jitter*rng.rangef(-1, 1),
				tipFade: rng.rangef(0.08, 0.2),
			})
		}
	}
	// Far strands first, so nearer ones composite over them and own the per-strand maps.
	slices.SortStableFunc(strands, func(a, b thcStrand) int {
		switch {
		case a.depth < b.depth:
			return -1
		case a.depth > b.depth:
			return 1
		}
		return 0
	})

	n := W * H
	premul := make([][3]float64, n)
	alpha := make([]float64, n)
	depth := make([]float64, n)
	rootTip := make([]float64, n)
	id := make([]float64, n)
	flow := make([][2]float64, n)
	owned := make([]bool, n)

	// Per-strand scratch: the max coverage of the strand's capsules at each pixel, with its t and direction, so overlapping capsule joints do not double-blend.
	cov := make([]float64, n)
	covT := make([]float64, n)
	covDir := make([][2]float64, n)
	var touched []int
	for _, s := range strands {
		x0 := s.tile * W / o.Tiles
		x1 := (s.tile + 1) * W / o.Tiles
		touched = touched[:0]
		last := len(s.pts) - 1
		for i := range last {
			a, b := s.pts[i], s.pts[i+1]
			ta, tb := float64(i)/float64(last), float64(i+1)/float64(last)
			ra := 0.5 * s.width * (1 - (1-o.Taper)*ta)
			rb := 0.5 * s.width * (1 - (1-o.Taper)*tb)
			rmax := max(ra, rb) + 1
			dx, dy := b[0]-a[0], b[1]-a[1]
			l2 := dx*dx + dy*dy
			if l2 == 0 {
				continue
			}
			inv := 1 / math.Sqrt(l2)
			dir := [2]float64{dx * inv, dy * inv}
			px0 := max(x0, int(math.Floor(min(a[0], b[0])-rmax)))
			px1 := min(x1-1, int(math.Ceil(max(a[0], b[0])+rmax)))
			py0 := max(0, int(math.Floor(min(a[1], b[1])-rmax)))
			py1 := min(H-1, int(math.Ceil(max(a[1], b[1])+rmax)))
			for py := py0; py <= py1; py++ {
				for px := px0; px <= px1; px++ {
					cx, cy := float64(px)+0.5, float64(py)+0.5
					u := ((cx-a[0])*dx + (cy-a[1])*dy) / l2
					u = max(0, min(1, u))
					qx, qy := a[0]+u*dx-cx, a[1]+u*dy-cy
					d := math.Sqrt(qx*qx + qy*qy)
					t := ta + u*(tb-ta)
					r := ra + u*(rb-ra)
					// A strand thinner than a pixel covers it partially rather than vanishing.
					c := max(0, min(1, r+0.5-d)) * min(1, 2*r)
					c *= max(0, min(1, (1-t)/s.tipFade))
					if c <= 0 {
						continue
					}
					p := py*W + px
					if cov[p] == 0 {
						touched = append(touched, p)
					}
					if c > cov[p] {
						cov[p], covT[p], covDir[p] = c, t, dir
					}
				}
			}
		}
		shade := s.bright * (0.55 + 0.45*s.depth)
		for _, p := range touched {
			c, t := cov[p], covT[p]
			for ch := range 3 {
				col := (root[ch] + (tip[ch]-root[ch])*t) * shade
				premul[p][ch] = col*c + premul[p][ch]*(1-c)
			}
			alpha[p] = c + alpha[p]*(1-c)
			if c >= 0.5 || !owned[p] {
				owned[p] = true
				depth[p], rootTip[p], id[p], flow[p] = s.depth, t, s.id, covDir[p]
			}
			cov[p] = 0
		}
	}

	maps := TexHairCardMaps{
		Albedo:  image.NewNRGBA(image.Rect(0, 0, W, H)),
		Alpha:   image.NewNRGBA(image.Rect(0, 0, W, H)),
		Depth:   image.NewNRGBA(image.Rect(0, 0, W, H)),
		RootTip: image.NewNRGBA(image.Rect(0, 0, W, H)),
		ID:      image.NewNRGBA(image.Rect(0, 0, W, H)),
		Flow:    image.NewNRGBA(image.Rect(0, 0, W, H)),
	}
	q := func(v float64) uint8 { return uint8(math.Round(max(0, min(1, v)) * 255)) }
	grey := func(img *image.NRGBA, p int, v float64) {
		g := q(v)
		copy(img.Pix[4*p:4*p+4], []uint8{g, g, g, 255})
	}
	covered := 0
	for p := range n {
		a := alpha[p]
		ca := q(a)
		if ca > 0 {
			covered++
			px := maps.Albedo.Pix[4*p : 4*p+4]
			for ch := range 3 {
				px[ch] = q(LinearToSRGB(premul[p][ch] / a))
			}
			px[3] = ca
		}
		grey(maps.Alpha, p, a)
		// A coverage that rounds to zero alpha owns nothing, so the per-strand maps stay empty exactly where the albedo is transparent.
		if owned[p] && ca > 0 {
			grey(maps.Depth, p, depth[p])
			grey(maps.RootTip, p, rootTip[p])
			grey(maps.ID, p, id[p])
			copy(maps.Flow.Pix[4*p:4*p+4], []uint8{q(0.5 + 0.5*flow[p][0]), q(0.5 + 0.5*flow[p][1]), 128, 255})
		} else {
			for _, img := range []*image.NRGBA{maps.Depth, maps.RootTip, maps.ID} {
				img.Pix[4*p+3] = 255
			}
			copy(maps.Flow.Pix[4*p:4*p+4], []uint8{128, 128, 128, 255})
		}
	}
	if o.Dilate > 0 && covered > 0 {
		tfgcDilateRGB(maps.Albedo, o.Dilate)
	}
	return maps, TexHairCardReport{
		Width:         W,
		Height:        H,
		Seed:          o.Seed,
		StrandsDrawn:  len(strands),
		AlphaCoverage: thcRound6(float64(covered) / float64(n)),
		Tiles:         tiles,
	}, nil
}

// GenerateTexHairCardFile renders the atlas and writes the albedo to outPath and each companion map whose path is set.
func GenerateTexHairCardFile(outPath string, o TexHairCardOptions) (TexHairCardReport, error) {
	maps, report, err := GenerateTexHairCard(o)
	if err != nil {
		return report, err
	}
	report.Output = outPath
	report.OutAlpha, report.OutDepth, report.OutRootTip, report.OutID, report.OutFlow = o.OutAlpha, o.OutDepth, o.OutRootTip, o.OutID, o.OutFlow
	for _, f := range []struct {
		path string
		img  *image.NRGBA
	}{
		{outPath, maps.Albedo}, {o.OutAlpha, maps.Alpha}, {o.OutDepth, maps.Depth},
		{o.OutRootTip, maps.RootTip}, {o.OutID, maps.ID}, {o.OutFlow, maps.Flow},
	} {
		if f.path == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			return report, err
		}
		if err := mediaexr.WritePNG(f.path, f.img); err != nil {
			return report, err
		}
	}
	return report, nil
}

func thcRound6(v float64) float64 { return math.Round(v*1e6) / 1e6 }
