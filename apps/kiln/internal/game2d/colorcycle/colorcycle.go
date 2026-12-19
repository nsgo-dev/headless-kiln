// Package colorcycle animates an indexed image by cycling ranges of its palette, the colour cycling of Deluxe Paint, GrafX2 and Aseprite and of Mark Ferrari's water and fire, for kiln colorcycle. Every pixel keeps its palette index; only the colours the indices name move, so one picture gives animated water, lava and shimmer. All arithmetic is on integers and exact fractions, so every frame is a pure function of the palette, the ranges and the frame rate. It depends on the standard library only.
package colorcycle

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
)

// Direction is which way a range's colours move.
type Direction int

// Directions: Forward moves each colour to the next index, Reverse to the previous one, and PingPong forward by one less than the range's length and back again.
const (
	Forward Direction = iota
	Reverse
	PingPong
)

// String names d as ParseRange reads it.
func (d Direction) String() string {
	switch d {
	case Reverse:
		return "rev"
	case PingPong:
		return "pingpong"
	default:
		return "fwd"
	}
}

// Limits on ranges and rates.
const (
	// DefaultRate is a range's rate in steps per second when it gives none.
	DefaultRate = 10
	// MaxRate bounds a range's rate in steps per second.
	MaxRate = 1000
	// rateScale is the denominator rates are kept over: a rate has at most three decimals.
	rateScale = 1000
	// MaxPalette is the most colours a palette holds.
	MaxPalette = 256
)

// Rate is a speed in steps per second, the exact fraction Num/Den.
type Rate struct {
	Num, Den int64
}

// Float returns r as a float64.
func (r Rate) Float() float64 { return float64(r.Num) / float64(r.Den) }

// String writes r as a decimal.
func (r Rate) String() string { return strconv.FormatFloat(r.Float(), 'f', -1, 64) }

// ParseRate reads a positive decimal of at most three decimals and at most MaxRate.
func ParseRate(s string) (Rate, error) {
	whole, frac, _ := strings.Cut(strings.TrimSpace(s), ".")
	if whole == "" && frac == "" || len(frac) > 3 || strings.ContainsAny(whole+frac, "+-") {
		return Rate{}, fmt.Errorf("rate %q is not a positive number of steps per second with at most three decimals", s)
	}
	n := int64(0)
	if whole != "" {
		w, err := strconv.ParseInt(whole, 10, 64)
		if err != nil || w > MaxRate {
			return Rate{}, fmt.Errorf("rate %q is not a number of steps per second up to %d", s, MaxRate)
		}
		n = w * rateScale
	}
	if frac != "" {
		f, err := strconv.ParseInt(frac, 10, 64)
		if err != nil {
			return Rate{}, fmt.Errorf("rate %q is not a number of steps per second", s)
		}
		for range 3 - len(frac) {
			f *= 10
		}
		n += f
	}
	if n <= 0 || n > MaxRate*rateScale {
		return Rate{}, fmt.Errorf("rate %q must lie above 0 and at most %d steps per second", s, MaxRate)
	}
	g := gcd(n, rateScale)
	return Rate{Num: n / g, Den: rateScale / g}, nil
}

// Range is a run of palette indices Start..End, both included, whose colours cycle at Rate steps per second in Dir.
type Range struct {
	Start, End int
	Rate       Rate
	Dir        Direction
}

// ParseRange reads start:end[:rate[:dir]], with dir fwd, rev or pingpong; the rate defaults to DefaultRate and the direction to fwd.
func ParseRange(s string) (Range, error) {
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 4 {
		return Range{}, fmt.Errorf("want start:end[:rate[:dir]], such as 16:23:8:fwd, got %q", s)
	}
	var r Range
	for i, p := range parts[:2] {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || v < 0 || v >= MaxPalette {
			return Range{}, fmt.Errorf("%q: %q is not a palette index 0..%d", s, p, MaxPalette-1)
		}
		if i == 0 {
			r.Start = v
		} else {
			r.End = v
		}
	}
	if r.End < r.Start {
		return Range{}, fmt.Errorf("%q: the end index %d is below the start %d", s, r.End, r.Start)
	}
	r.Rate = Rate{Num: DefaultRate, Den: 1}
	if len(parts) > 2 && strings.TrimSpace(parts[2]) != "" {
		v, err := ParseRate(parts[2])
		if err != nil {
			return Range{}, fmt.Errorf("%q: %w", s, err)
		}
		r.Rate = v
	}
	if len(parts) > 3 {
		switch strings.ToLower(strings.TrimSpace(parts[3])) {
		case "fwd", "forward", "":
			r.Dir = Forward
		case "rev", "reverse":
			r.Dir = Reverse
		case "pingpong", "ping-pong":
			r.Dir = PingPong
		default:
			return Range{}, fmt.Errorf("%q: direction %q is not fwd, rev or pingpong", s, parts[3])
		}
	}
	return r, nil
}

// String writes r as ParseRange reads it.
func (r Range) String() string {
	return fmt.Sprintf("%d:%d:%s:%s", r.Start, r.End, r.Rate, r.Dir)
}

// Len is how many indices r holds.
func (r Range) Len() int { return r.End - r.Start + 1 }

// PeriodSteps is how many steps r takes to return to its start: its length forward or reversed, and twice one less than its length for ping-pong (1 for a range of one index, which never changes).
func (r Range) PeriodSteps() int64 {
	n := int64(r.Len())
	if r.Dir == PingPong {
		n = 2 * (n - 1)
	}
	return max(n, 1)
}

// PeriodSeconds is how long r takes to return to its start.
func (r Range) PeriodSeconds() float64 {
	return float64(r.PeriodSteps()) * float64(r.Rate.Den) / float64(r.Rate.Num)
}

// Cycle is a palette with cycling ranges, sampled at FPS frames per second. With Blend a range moves smoothly, each colour mixed between the two neighbours it lies between, as in Mark Ferrari's demos; without it, colours move a whole index at a time.
type Cycle struct {
	Palette []color.NRGBA
	Ranges  []Range
	FPS     int
	Blend   bool
}

// MaxFPS bounds Cycle.FPS.
const MaxFPS = 240

// Validate reports a cycle whose palette is empty or too large, whose frame rate is out of range, or whose ranges lie beyond the palette or overlap.
func (c Cycle) Validate() error {
	switch {
	case len(c.Palette) == 0:
		return errors.New("the palette is empty")
	case len(c.Palette) > MaxPalette:
		return fmt.Errorf("the palette holds %d colours, more than %d", len(c.Palette), MaxPalette)
	case c.FPS < 1 || c.FPS > MaxFPS:
		return fmt.Errorf("the frame rate %d must lie in 1..%d", c.FPS, MaxFPS)
	case len(c.Ranges) == 0:
		return errors.New("no ranges to cycle")
	}
	owner := make([]int, len(c.Palette))
	for i, r := range c.Ranges {
		if r.Start < 0 || r.End < r.Start || r.Rate.Num <= 0 || r.Rate.Den <= 0 {
			return fmt.Errorf("range %s is malformed", r)
		}
		if r.End >= len(c.Palette) {
			return fmt.Errorf("range %s reaches index %d, but the palette has %d colours (0..%d)", r, r.End, len(c.Palette), len(c.Palette)-1)
		}
		for j := r.Start; j <= r.End; j++ {
			if owner[j] != 0 {
				return fmt.Errorf("ranges %s and %s both hold index %d", c.Ranges[owner[j]-1], r, j)
			}
			owner[j] = i + 1
		}
	}
	return nil
}

// den is the denominator of a range's position in steps at a frame: the position at frame n is n*Num/(Den*FPS).
func (c Cycle) den(r Range) int64 { return r.Rate.Den * int64(c.FPS) }

// periodFrames is how many frames r takes to return to its start, as the reduced fraction p/q.
func (c Cycle) periodFrames(r Range) (p, q int64) {
	if r.Len() == 1 {
		return 1, 1
	}
	p, q = r.PeriodSteps()*c.den(r), r.Rate.Num
	g := gcd(p, q)
	return p / g, q / g
}

// LoopFrames returns the fewest frames after which every range is back where it started, so the frames repeat seamlessly: the least common multiple of the ranges' periods in frames, whole. When that exceeds limit it returns limit and false.
func (c Cycle) LoopFrames(limit int) (int, bool) {
	// The periods are reduced fractions p/q. Their least common multiple is lcm(p)/gcd(q), already reduced since no prime of gcd(q) divides any p, and the smallest whole multiple of a reduced P/Q is P.
	var num int64 = 1
	for _, r := range c.Ranges {
		p, _ := c.periodFrames(r)
		l, ok := lcm(num, p, int64(limit))
		if !ok {
			return limit, false
		}
		num = l
	}
	return int(num), true
}

// LoopSeconds is how long LoopFrames(limit) frames last.
func (c Cycle) LoopSeconds(limit int) float64 {
	n, _ := c.LoopFrames(limit)
	return float64(n) / float64(c.FPS)
}

// Offset returns how far range r has moved at frame n, in 1/D steps where D is Rate.Den*FPS: in 0..L*D-1 forward, its negative reversed, and in 0..(L-1)*D for ping-pong, where L is the range's length. Without blend it is a whole number of steps.
func (c Cycle) Offset(r Range, n int) (o, d int64) {
	d = c.den(r)
	if r.Len() == 1 {
		return 0, d
	}
	u := int64(n) * r.Rate.Num
	if !c.Blend {
		u -= u % d
	}
	span := r.PeriodSteps() * d
	m := u % span
	switch r.Dir {
	case Reverse:
		return -m, d
	case PingPong:
		if half := int64(r.Len()-1) * d; m > half {
			m = span - m
		}
	}
	return m, d
}

// PaletteAt returns the palette as frame n shows it. Indices outside every range keep their colour.
func (c Cycle) PaletteAt(n int) []color.NRGBA {
	out := make([]color.NRGBA, len(c.Palette))
	copy(out, c.Palette)
	for _, r := range c.Ranges {
		o, d := c.Offset(r, n)
		l := int64(r.Len())
		for i := range l {
			// The colour at index Start+i comes from position i-o of the original range, between two of its colours when the position is fractional.
			x := ((i*d-o)%(l*d) + l*d) % (l * d)
			a, f := x/d, x%d
			c0 := c.Palette[r.Start+int(a)]
			if f == 0 {
				out[r.Start+int(i)] = c0
				continue
			}
			c1 := c.Palette[r.Start+int((a+1)%l)]
			out[r.Start+int(i)] = mix(c0, c1, f, d)
		}
	}
	return out
}

// mix returns a + (b-a)*f/d per channel, rounded to nearest, so every channel lies between a's and b's.
func mix(a, b color.NRGBA, f, d int64) color.NRGBA {
	ch := func(x, y uint8) uint8 { return uint8((int64(x)*(d-f) + int64(y)*f + d/2) / d) }
	return color.NRGBA{R: ch(a.R, b.R), G: ch(a.G, b.G), B: ch(a.B, b.B), A: ch(a.A, b.A)}
}

// Render returns img's pixels coloured by pal, each palette index looked up in pal. Indices beyond pal are transparent.
func Render(img *image.Paletted, pal []color.NRGBA) *image.NRGBA {
	b := img.Rect
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		row := img.Pix[img.PixOffset(b.Min.X, b.Min.Y+y):][:b.Dx()]
		for x, i := range row {
			if int(i) < len(pal) {
				c, p := pal[i], out.Pix[out.PixOffset(x, y):][:4]
				p[0], p[1], p[2], p[3] = c.R, c.G, c.B, c.A
			}
		}
	}
	return out
}

// Frames returns frames 0..n-1 of img under c.
func (c Cycle) Frames(img *image.Paletted, n int) []*image.NRGBA {
	out := make([]*image.NRGBA, n)
	for i := range n {
		out[i] = Render(img, c.PaletteAt(i))
	}
	return out
}

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	if a < 0 {
		return -a
	}
	return a
}

// lcm returns the least common multiple of a and b, and false once it would exceed bound.
func lcm(a, b, bound int64) (int64, bool) {
	g := gcd(a, b)
	if g == 0 {
		return 0, true
	}
	q := a / g
	if b != 0 && q > math.MaxInt64/b {
		return 0, false
	}
	v := q * b
	return v, v <= bound
}
