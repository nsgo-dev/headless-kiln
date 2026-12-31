package landscape

import (
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/timber"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// Tree builds a tree with the bark of its species and leaves that have holes between them. A pine is a spruce with boughs of needles.
func Tree(spec scenevfx.TreeSpec) (*sceneclothedit1.Scene, scenevfx.TreeStats, error) {
	if spec.Preset == scenevfx.TreePresetPine {
		return conifer(spec)
	}
	spec.Textured = true
	sc, stats, err := scenevfx.BuildTree(spec)
	if err != nil {
		return nil, stats, err
	}
	return sc, stats, timber.DressTree(sc.Built, stats.Preset, spec.BarkColor, spec.LeafColor, spec.Seed)
}

const portraitW, portraitH = 192, 384

// portrait draws a model from the side into a part of a sheet that starts at x0, standing on its lower edge, and returns its width and height in metres.
func portrait(b *scenemodel.Built, sheet *image.NRGBA, x0 int) (wide, tall float64) {
	const over = 3 // samples to a texel along each side
	const w, h = portraitW * over, portraitH * over
	reach := 0.0
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			for _, q := range p.Mesh.Positions {
				reach, tall = max(reach, math.Abs(float64(q.X))), max(tall, float64(q.Y))
			}
		}
	}
	wide = 2 * reach
	depth := make([]float64, w*h)
	color := make([]Vec, w*h)
	for i := range depth {
		depth[i] = math.Inf(-1)
	}
	light := Unit(Vec{-0.45, 0.8, 0.5})
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			m := &p.Mesh
			own := Vec{float64(p.Material.BaseColor.X), float64(p.Material.BaseColor.Y), float64(p.Material.BaseColor.Z)}
			var tex *Canvas
			if t := p.Material.BaseColorTexture; t != nil && len(m.UVs) > 0 {
				tex = read(t.Image)
			}
			for t := 0; t+2 < len(m.Indices); t += 3 {
				tri := m.Indices[t : t+3]
				var q [3]Vec
				for k := range 3 {
					v := vec(m.Positions[tri[k]])
					q[k] = Vec{(v[0]/wide + 0.5) * w, (1 - v[1]/tall) * h, v[2]}
				}
				area := (q[1][0]-q[0][0])*(q[2][1]-q[0][1]) - (q[2][0]-q[0][0])*(q[1][1]-q[0][1])
				if math.Abs(area) < 1e-9 {
					continue
				}
				for y := max(0, int(min(q[0][1], q[1][1], q[2][1]))); y <= min(h-1, int(max(q[0][1], q[1][1], q[2][1]))); y++ {
					for x := max(0, int(min(q[0][0], q[1][0], q[2][0]))); x <= min(w-1, int(max(q[0][0], q[1][0], q[2][0]))); x++ {
						px, py := float64(x)+0.5, float64(y)+0.5
						var bc [3]float64
						bc[1] = ((px-q[0][0])*(q[2][1]-q[0][1]) - (q[2][0]-q[0][0])*(py-q[0][1])) / area
						bc[2] = ((q[1][0]-q[0][0])*(py-q[0][1]) - (px-q[0][0])*(q[1][1]-q[0][1])) / area
						bc[0] = 1 - bc[1] - bc[2]
						if bc[0] < 0 || bc[1] < 0 || bc[2] < 0 {
							continue
						}
						i := y*w + x
						z, u, v := 0.0, 0.0, 0.0
						var n, tint Vec
						for k, s := range bc {
							if len(m.LinearColors) > 0 {
								c := m.LinearColors[tri[k]]
								tint = Add(tint, Scale(Vec{float64(c.X), float64(c.Y), float64(c.Z)}, s))
							} else {
								tint = Add(tint, Scale(white, s))
							}
							z += s * q[k][2]
							n = Add(n, Scale(vec(m.Normals[tri[k]]), s))
							if tex != nil {
								u += s * float64(m.UVs[tri[k]].X)
								v += s * float64(m.UVs[tri[k]].Y)
							}
						}
						if z <= depth[i] {
							continue
						}
						c := own
						if tex != nil {
							k := Clampi(int((v-math.Floor(v))*float64(tex.H)), 0, tex.H-1)*tex.W + Clampi(int((u-math.Floor(u))*float64(tex.W)), 0, tex.W-1)
							if tex.Alpha[k] < 0.4 {
								continue
							}
							for j := range 3 {
								c[j] *= tex.Color[k][j]
							}
						}
						for j := range 3 {
							c[j] *= tint[j]
						}
						// What lies deep in the crown is dark. The light of the scene comes on top of this.
						in := Clamp((z/reach+1)/2, 0, 1)
						depth[i], color[i] = z, Scale(c, (0.7+0.5*max(Dot(Unit(n), light), 0))*Mix(0.6, 1.05, in))
					}
				}
			}
		}
	}
	var mean Vec
	count := 0.0
	for i, c := range color {
		if !math.IsInf(depth[i], -1) {
			mean, count = Add(mean, c), count+1
		}
	}
	mean = Scale(mean, 1/max(count, 1))
	for y := range portraitH {
		for x := range portraitW {
			var c Vec
			n := 0.0
			for k := range over * over {
				if i := (y*over+k/over)*w + x*over + k%over; !math.IsInf(depth[i], -1) {
					c, n = Add(c, color[i]), n+1
				}
			}
			if n > 0 {
				c = Scale(c, 1/n)
			} else {
				c = mean
			}
			setColor(sheet, x0+x, y, c)
			sheet.Pix[sheet.PixOffset(x0+x, y)+3] = uint8(math.Round(n / (over * over) * 255))
		}
	}
	return wide, tall
}

// read is an image as linear colours.
func read(img image.Image) *Canvas {
	b := img.Bounds()
	c := NewCanvas(b.Dx(), b.Dy(), white, 1)
	var lin [256]float64
	for i := range lin {
		v := float64(i) / 255
		if v <= 0.04045 {
			lin[i] = v / 12.92
		} else {
			lin[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	src, ok := img.(*image.NRGBA)
	for y := range c.H {
		for x := range c.W {
			var p [4]uint8
			if ok {
				copy(p[:], src.Pix[src.PixOffset(b.Min.X+x, b.Min.Y+y):])
			} else {
				r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				p = [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), uint8(a >> 8)}
			}
			i := y*c.W + x
			c.Color[i], c.Alpha[i] = Vec{lin[p[0]], lin[p[1]], lin[p[2]]}, float64(p[3])/255
		}
	}
	return c
}

// Woods stands trees beyond the edge of the level, each two crossed pictures of one of the level's own trees. The object has no triangles where nothing grows.
func (st *Style) Woods(name string, trees []*scenemodel.Built, count int, seed int64) (Object, error) {
	if len(trees) == 0 {
		return Object{}, fmt.Errorf("%s needs a tree", name)
	}
	l := st.Land
	sheet := image.NewNRGBA(image.Rect(0, 0, portraitW*len(trees), portraitH))
	size := make([][2]float64, len(trees))
	for i, t := range trees {
		size[i][0], size[i][1] = portrait(t, sheet, i*portraitW)
	}
	s := &surface{mat: plantMaterial(name, sheet)}
	s.mat.AlphaCutoff = 0.3
	r := NewRand(seed + 6)
	const nearest, furthest = 1.03, 5.5
	seen := make([]bool, len(st.Views))
	for range count * 4 {
		// Evenly over the picture rather than the ground: thinner further out.
		f := nearest * math.Pow(furthest/nearest, math.Pow(r.F(), 0.8))
		x, z := l.ring(r.F(), f)
		roll, k, yaw, tall, tone := r.F(), r.N(len(trees)), r.F()*math.Pi, r.In(0.75, 1.3), r.In(0.75, 1.15)
		if len(s.pos) >= count*8 {
			break
		}
		// Nothing stands beside a camera or between it and the level.
		if z > st.Front || slices.ContainsFunc(st.Views, func(v View) bool { return math.Hypot(x-v.Eye[0], z-v.Eye[2]) < 28*l.scale }) {
			continue
		}
		p := l.Look(x, z)
		if l.HasWater && p.Dry < 0.05 || roll > st.Forest(&p) {
			continue
		}
		w, h := size[k][0]*tall/2, size[k][1]*tall
		u0, u1 := (float64(k)+0.004)/float64(len(trees)), (float64(k)+0.996)/float64(len(trees))
		low := math.Inf(1)
		for i := range 4 {
			sin, cos := math.Sincos(float64(i) * math.Pi / 2)
			low = min(low, l.Height(x+cos*0.5, z+sin*0.5))
		}
		if slices.ContainsFunc(st.Views, func(v View) bool {
			return !v.Among && min(v.at(Vec{x, low, z})[2], v.at(Vec{x, low + h, z})[2]) < 1.5*w+1
		}) {
			continue
		}
		for i, v := range st.Views {
			// The middle of the crown lies in the square middle of a picture 45 degrees high.
			at := v.at(Vec{x, low + 0.6*h, z})
			seen[i] = seen[i] || v.Among || max(math.Abs(at[0]), math.Abs(at[1])) < 0.41*at[2]
		}
		for i := range 2 {
			sin, cos := math.Sincos(yaw + float64(i)*math.Pi/2)
			corner := func(side, up, u, v float64) uint32 {
				n := Unit(Vec{cos * side * 0.8, 0.55 + 0.5*up, sin * side * 0.8})
				return s.add(Vec{x + cos*side*w, low - 0.15 + up*h, z + sin*side*w}, n, u, v)
			}
			s.card(corner(-1, 0, u0, 1), corner(1, 0, u1, 1), corner(1, 1, u1, 0), corner(-1, 1, u0, 0))
		}
		s.tint(Scale(white, tone), 1)
	}
	if slices.Contains(seen, false) {
		return Object{}, nil
	}
	return object(name, s)
}
