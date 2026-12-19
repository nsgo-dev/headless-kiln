package scenewrinkle

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"path"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// WrinkleRegionNames lists the wrinkle mask regions in channel order: the first four are the R, G, B and A channels of the first mask texture, the last four those of the second. _l is the character's left, +X in glTF.
var WrinkleRegionNames = []string{
	"forehead", "brow", "crowsFeet_l", "crowsFeet_r",
	"nasolabial_l", "nasolabial_r", "nose", "neck",
}

// WrinkleOptions configures BakeWrinkleMaps.
type WrinkleOptions struct {
	// Size is the width and height of every texture in texels (default 512).
	Size int
	// Targets keeps only the morph targets whose names match one of these path.Match patterns; empty analyses every target.
	Targets []string
	// Threshold is the compression, 1 minus the smallest principal stretch, below which a vertex counts as relaxed (default 0.02).
	Threshold float64
	// Period is the furrow spacing of the wrinkle normal map in UV units (default 0.025).
	Period float64
	// Normal also makes the procedural wrinkle normal map.
	Normal bool
}

// WrinkleStrain is one vertex's surface strain under a morph target at full weight, averaged over its triangles by rest area.
type WrinkleStrain struct {
	// AreaStrain is the relative change of surface area: negative where the surface compresses.
	AreaStrain float64
	// Compression is 1 minus the smallest principal stretch, 0 where nothing shortens.
	Compression float64
	// Stretch is the largest principal stretch minus 1, 0 where nothing lengthens.
	Stretch float64
	// Dir is the principal compression direction in UV space as a unit axis (its sign carries no meaning); zero where nothing compresses.
	Dir [2]float64
}

// WrinkleRegion reports one mask channel.
type WrinkleRegion struct {
	Name    string  `json:"name"`
	Texture int     `json:"texture"`
	Channel string  `json:"channel"`
	Peak    float64 `json:"peakCompression"`
	Texels  int     `json:"texels"`
}

// WrinkleTarget reports one morph target's strain and the regions it drives.
type WrinkleTarget struct {
	Name               string             `json:"name"`
	MaxCompression     float64            `json:"maxCompression"`
	MaxStretch         float64            `json:"maxStretch"`
	MinAreaStrain      float64            `json:"minAreaStrain"`
	CompressedVertices int                `json:"compressedVertices"`
	Regions            map[string]float64 `json:"regions,omitempty"`
}

// WrinkleClip is one clip's region weights, sampled at its keys.
type WrinkleClip struct {
	Name    string               `json:"name"`
	Times   []float64            `json:"times"`
	Regions map[string][]float64 `json:"regions,omitempty"`
}

// WrinkleMaps is what BakeWrinkleMaps makes: two RGBA region masks, the optional wrinkle normal map and the driver table that says how much each morph target's weight drives each region.
type WrinkleMaps struct {
	Size    int
	Masks   [2]*image.NRGBA
	Normal  *image.NRGBA
	Box     math3d.AABB
	Parts   int
	Regions []WrinkleRegion
	Targets []WrinkleTarget

	drawables []*scenemodel.Drawable
}

// WrinkleDriver is the JSON sidecar an engine reads: per region, mask channel * clamp(sum of morph weight * region weight, 0, 1) blends the compressed wrinkle normal map in.
type WrinkleDriver struct {
	Version int             `json:"version"`
	Size    int             `json:"size"`
	Masks   []string        `json:"masks"`
	Normal  string          `json:"normal,omitempty"`
	Box     [2][3]float64   `json:"box"`
	Regions []WrinkleRegion `json:"regions"`
	Targets []WrinkleTarget `json:"targets"`
	Clips   []WrinkleClip   `json:"clips,omitempty"`
}

var wrinkleChannels = [4]string{"r", "g", "b", "a"}

// wrinkleSource is one mesh part that carries morph targets, in rest world space.
type wrinkleSource struct {
	d       *scenemodel.Drawable
	pos     [][3]float64
	uv      [][2]float64
	tris    [][3]int
	targets []wrinkleSourceTarget
	region  []int // per triangle
}

type wrinkleSourceTarget struct {
	name   string
	strain []WrinkleStrain // per vertex
	tri    []WrinkleStrain // per triangle
}

// MorphStrain measures the surface strain of every vertex of a triangle mesh deformed from rest to def, with uv giving the UV layout the compression directions are expressed in.
func MorphStrain(rest, def [][3]float64, uv [][2]float64, tris [][3]int) []WrinkleStrain {
	out, _ := morphStrain(rest, def, uv, tris)
	return out
}

// morphStrain is MorphStrain that also returns every triangle's own strain.
func morphStrain(rest, def [][3]float64, uv [][2]float64, tris [][3]int) ([]WrinkleStrain, []WrinkleStrain) {
	out := make([]WrinkleStrain, len(rest))
	perTri := make([]WrinkleStrain, len(tris))
	wsum := make([]float64, len(rest))
	dirs := make([][2]float64, len(rest))
	for ti, t := range tris {
		ts, area, ok := triangleStrain(rest[t[0]], rest[t[1]], rest[t[2]], def[t[0]], def[t[1]], def[t[2]], uv[t[0]], uv[t[1]], uv[t[2]])
		if !ok {
			continue
		}
		perTri[ti] = ts
		// The doubled angle averages axes whose sign is arbitrary.
		dd := [2]float64{ts.Dir[0]*ts.Dir[0] - ts.Dir[1]*ts.Dir[1], 2 * ts.Dir[0] * ts.Dir[1]}
		for _, v := range t {
			out[v].AreaStrain += area * ts.AreaStrain
			out[v].Compression += area * ts.Compression
			out[v].Stretch += area * ts.Stretch
			dirs[v][0] += area * ts.Compression * dd[0]
			dirs[v][1] += area * ts.Compression * dd[1]
			wsum[v] += area
		}
	}
	for v := range out {
		if wsum[v] == 0 {
			continue
		}
		out[v].AreaStrain /= wsum[v]
		out[v].Compression /= wsum[v]
		out[v].Stretch /= wsum[v]
		out[v].Dir = undoubleAngle(dirs[v])
	}
	return out, perTri
}

// undoubleAngle turns a doubled-angle vector back into a unit axis, zero when it has no length.
func undoubleAngle(d [2]float64) [2]float64 {
	if math.Hypot(d[0], d[1]) < 1e-12 {
		return [2]float64{}
	}
	a := math.Atan2(d[1], d[0]) / 2
	return [2]float64{math.Cos(a), math.Sin(a)}
}

// triangleStrain returns one triangle's strain, with Dir the UV-space direction across the furrows (normal to the pushed-forward furrow line), and its rest area.
func triangleStrain(p0, p1, p2, q0, q1, q2 [3]float64, u0, u1, u2 [2]float64) (WrinkleStrain, float64, bool) {
	e1, e2 := scenecore3.Sub3(p1, p0), scenecore3.Sub3(p2, p0)
	n := scenecore3.Cross3(e1, e2)
	area2 := wrinkleLen(n)
	l1 := wrinkleLen(e1)
	if area2 < 1e-14 || l1 < 1e-12 {
		return WrinkleStrain{}, 0, false
	}
	t := scenesculpt.Scale3(e1, 1/l1)
	b := scenesculpt.Scale3(scenecore3.Cross3(n, e1), 1/(area2*l1))
	// Rest edges in the triangle's own frame: Dm = [[a, c], [0, d]].
	a, c, d := l1, scenecore3.Dot3(e2, t), scenecore3.Dot3(e2, b)
	f1, f2 := scenecore3.Sub3(q1, q0), scenecore3.Sub3(q2, q0)
	g11, g12, g22 := scenecore3.Dot3(f1, f1), scenecore3.Dot3(f1, f2), scenecore3.Dot3(f2, f2)
	// C = Dm^-T G Dm^-1 with Dm^-1 = [[1/a, -c/(a d)], [0, 1/d]].
	i11, i12, i22 := 1/a, -c/(a*d), 1/d
	c11 := i11 * i11 * g11
	c12 := i11*i12*g11 + i11*i22*g12
	c22 := i12*i12*g11 + 2*i12*i22*g12 + i22*i22*g22
	mean, diff := (c11+c22)/2, math.Hypot((c11-c22)/2, c12)
	lmin, lmax := math.Max(mean-diff, 0), mean+diff
	smin, smax := math.Sqrt(lmin), math.Sqrt(lmax)
	var s WrinkleStrain
	s.AreaStrain = smin*smax - 1
	s.Compression = math.Max(0, 1-smin)
	s.Stretch = math.Max(0, smax-1)
	if s.Compression == 0 {
		return s, area2 / 2, true
	}
	// Eigenvector of the smallest eigenvalue, in the local frame.
	var ex, ey float64
	if math.Abs(c12) > 1e-15 {
		ex, ey = c12, lmin-c11
	} else if c11 <= c22 {
		ex, ey = 1, 0
	} else {
		ex, ey = 0, 1
	}
	el := math.Hypot(ex, ey)
	ex, ey = ex/el, ey/el
	// The furrow line runs across the compression; push it into UV with J = [du1 du2] Dm^-1, then take the UV normal to it.
	fx, fy := -ey, ex
	du1, du2 := [2]float64{u1[0] - u0[0], u1[1] - u0[1]}, [2]float64{u2[0] - u0[0], u2[1] - u0[1]}
	j11, j12 := du1[0]*i11, du1[0]*i12+du2[0]*i22
	j21, j22 := du1[1]*i11, du1[1]*i12+du2[1]*i22
	lu, lv := j11*fx+j12*fy, j21*fx+j22*fy
	ll := math.Hypot(lu, lv)
	if ll < 1e-15 {
		return s, area2 / 2, true
	}
	s.Dir = [2]float64{-lv / ll, lu / ll}
	return s, area2 / 2, true
}

// wrinkleRegion picks the region of a rest world point from where it sits in the box around every morph-displaced vertex.
func wrinkleRegion(p [3]float64, box math3d.AABB) int {
	cx := float64(box.Min.X+box.Max.X) / 2
	hw := math.Max(float64(box.Max.X-box.Min.X)/2, 1e-9)
	h := math.Max(float64(box.Max.Y-box.Min.Y), 1e-9)
	nx := (p[0] - cx) / hw
	ny := (p[1] - float64(box.Min.Y)) / h
	side := func(left, right int) int {
		if nx >= 0 {
			return left
		}
		return right
	}
	switch {
	case ny < 0.12:
		return 7
	case ny >= 0.80:
		return 0
	case ny >= 0.45 && math.Abs(nx) > 0.45:
		return side(2, 3)
	case ny >= 0.62:
		return 1
	case ny >= 0.40 && math.Abs(nx) <= 0.25:
		return 6
	default:
		return side(4, 5)
	}
}

// BakeWrinkleMaps measures the strain every morph target of b puts on its rest mesh and bakes the wrinkle region masks, the driver weights and, with opts.Normal, the wrinkle normal map. Every part that carries morph targets and UVs is drawn into one UV space.
func BakeWrinkleMaps(b *scenemodel.Built, opts WrinkleOptions) (*WrinkleMaps, error) {
	if opts.Size <= 0 {
		opts.Size = 512
	}
	if opts.Threshold <= 0 {
		opts.Threshold = 0.02
	}
	if opts.Period <= 0 {
		opts.Period = 0.025
	}
	for _, pat := range opts.Targets {
		if _, err := path.Match(pat, ""); err != nil {
			return nil, fmt.Errorf("wrinkle target pattern %q: %w", pat, err)
		}
	}
	keep := func(name string) bool {
		if len(opts.Targets) == 0 {
			return true
		}
		for _, pat := range opts.Targets {
			if ok, _ := path.Match(pat, name); ok {
				return true
			}
		}
		return false
	}
	if b == nil {
		return nil, fmt.Errorf("no model")
	}
	wm := &WrinkleMaps{Size: opts.Size}
	var srcs []*wrinkleSource
	haveBox := false
	var targetOrder []string
	seenTarget := map[string]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		names := d.MorphTargetNames()
		if len(names) == 0 {
			continue
		}
		m := d.Node.WorldMatrix()
		for pi := range d.Parts {
			mesh := d.Parts[pi].Mesh
			targets := d.MorphTargets(pi)
			n := len(mesh.Positions)
			if len(targets) == 0 || len(mesh.UVs) != n || n == 0 {
				continue
			}
			src := &wrinkleSource{d: d, pos: make([][3]float64, n), uv: make([][2]float64, n)}
			for i, p := range mesh.Positions {
				src.pos[i] = scenecore3.V64(m.TransformPoint(p))
				src.uv[i] = [2]float64{float64(mesh.UVs[i].X), float64(mesh.UVs[i].Y)}
			}
			if len(mesh.Indices) > 0 {
				for i := 0; i+2 < len(mesh.Indices); i += 3 {
					t := [3]int{int(mesh.Indices[i]), int(mesh.Indices[i+1]), int(mesh.Indices[i+2])}
					if t[0] < n && t[1] < n && t[2] < n {
						src.tris = append(src.tris, t)
					}
				}
			} else {
				for i := 0; i+2 < n; i += 3 {
					src.tris = append(src.tris, [3]int{i, i + 1, i + 2})
				}
			}
			moved := false
			for ti, t := range targets {
				if len(t.Positions) != n {
					continue
				}
				def := make([][3]float64, n)
				nonzero := false
				for i, p := range mesh.Positions {
					dp := t.Positions[i]
					if dp != (math3d.Vec3{}) {
						nonzero = true
						wp := m.TransformPoint(p)
						if !haveBox {
							wm.Box = math3d.AABB{Min: wp, Max: wp}
							haveBox = true
						} else {
							wm.Box = wm.Box.ExpandPoint(wp)
						}
					}
					def[i] = scenecore3.V64(m.TransformPoint(p.Add(dp)))
				}
				name := t.Name
				if name == "" && ti < len(names) {
					name = names[ti]
				}
				if !nonzero || !keep(name) {
					continue
				}
				moved = true
				vs, ts := morphStrain(src.pos, def, src.uv, src.tris)
				src.targets = append(src.targets, wrinkleSourceTarget{name: name, strain: vs, tri: ts})
				if !seenTarget[name] {
					seenTarget[name] = true
					targetOrder = append(targetOrder, name)
				}
			}
			if moved {
				srcs = append(srcs, src)
				if !slices.Contains(wm.drawables, d) {
					wm.drawables = append(wm.drawables, d)
				}
			}
		}
	}
	if len(srcs) == 0 {
		return nil, fmt.Errorf("no morph target with UVs moves any vertex")
	}
	wm.Parts = len(srcs)

	nr := len(WrinkleRegionNames)
	thr := opts.Threshold
	peak := make([]float64, nr)
	tpeak := map[string][]float64{}
	stats := map[string]*WrinkleTarget{}
	for _, name := range targetOrder {
		tpeak[name] = make([]float64, nr)
		stats[name] = &WrinkleTarget{Name: name}
	}
	for _, src := range srcs {
		src.region = make([]int, len(src.tris))
		for i, t := range src.tris {
			var c [3]float64
			for _, v := range t {
				c = scenecore1.Add3(c, src.pos[v])
			}
			src.region[i] = wrinkleRegion(scenesculpt.Scale3(c, 1.0/3), wm.Box)
		}
		for _, st := range src.targets {
			ts := stats[st.name]
			for _, s := range st.strain {
				ts.MaxCompression = math.Max(ts.MaxCompression, s.Compression)
				ts.MaxStretch = math.Max(ts.MaxStretch, s.Stretch)
				ts.MinAreaStrain = math.Min(ts.MinAreaStrain, s.AreaStrain)
				if s.Compression >= thr {
					ts.CompressedVertices++
				}
			}
			// Region peaks come from the triangles themselves, so a vertex shared with a neighbouring region does not carry strain across.
			tp := tpeak[st.name]
			for i, ts := range st.tri {
				if r := src.region[i]; ts.Compression >= thr && ts.Compression > tp[r] {
					tp[r] = ts.Compression
				}
			}
		}
	}
	for _, name := range targetOrder {
		for r, c := range tpeak[name] {
			peak[r] = math.Max(peak[r], c)
		}
	}
	for _, name := range targetOrder {
		ts := stats[name]
		for r, c := range tpeak[name] {
			if peak[r] == 0 {
				continue
			}
			if w := scenescatter.Round4(c / peak[r]); w >= 0.05 {
				if ts.Regions == nil {
					ts.Regions = map[string]float64{}
				}
				ts.Regions[WrinkleRegionNames[r]] = w
			}
		}
		ts.MaxCompression = scenescatter.Round6(ts.MaxCompression)
		ts.MaxStretch = scenescatter.Round6(ts.MaxStretch)
		ts.MinAreaStrain = scenescatter.Round6(ts.MinAreaStrain)
		wm.Targets = append(wm.Targets, *ts)
	}

	drives := func(name string, r int) bool {
		_, ok := stats[name].Regions[WrinkleRegionNames[r]]
		return ok
	}
	size := opts.Size
	mask := make([]float64, size*size*nr)
	dirs := make([]float64, size*size*2)
	covered := make([]bool, size*size)
	type regionField struct {
		comp []float64
		dd   [][2]float64
	}
	for _, src := range srcs {
		// Each region's mask follows only the targets that drive it.
		fields := make([]regionField, nr)
		vpeak := make([]float64, nr)
		for r := range nr {
			f := regionField{comp: make([]float64, len(src.pos)), dd: make([][2]float64, len(src.pos))}
			for _, st := range src.targets {
				if !drives(st.name, r) {
					continue
				}
				for v, s := range st.strain {
					if s.Compression < thr {
						continue
					}
					f.comp[v] = math.Max(f.comp[v], s.Compression)
					f.dd[v][0] += s.Compression * (s.Dir[0]*s.Dir[0] - s.Dir[1]*s.Dir[1])
					f.dd[v][1] += s.Compression * 2 * s.Dir[0] * s.Dir[1]
				}
			}
			fields[r] = f
		}
		for i, t := range src.tris {
			r := src.region[i]
			for _, v := range t {
				vpeak[r] = math.Max(vpeak[r], fields[r].comp[v])
			}
		}
		for i, t := range src.tris {
			r := src.region[i]
			f := fields[r]
			rasterWrinkleTriangle(size, src.uv[t[0]], src.uv[t[1]], src.uv[t[2]], func(o int, w [3]float64) {
				covered[o] = true
				if vpeak[r] <= thr {
					return
				}
				c := w[0]*f.comp[t[0]] + w[1]*f.comp[t[1]] + w[2]*f.comp[t[2]]
				val := math.Min((c-thr)/(vpeak[r]-thr), 1)
				if val <= 0 {
					return
				}
				if val > mask[o*nr+r] {
					mask[o*nr+r] = val
				}
				for k := range 2 {
					dirs[o*2+k] += w[0]*f.dd[t[0]][k] + w[1]*f.dd[t[1]][k] + w[2]*f.dd[t[2]][k]
				}
			})
		}
	}
	dilateWrinkle(size, covered, 4, [][]float64{mask, dirs}, []int{nr, 2})

	for r, name := range WrinkleRegionNames {
		reg := WrinkleRegion{Name: name, Texture: r / 4, Channel: wrinkleChannels[r%4], Peak: scenescatter.Round6(peak[r])}
		for o := range size * size {
			if mask[o*nr+r] > 0 {
				reg.Texels++
			}
		}
		wm.Regions = append(wm.Regions, reg)
	}
	for k := range 2 {
		img := image.NewNRGBA(image.Rect(0, 0, size, size))
		for o := range size * size {
			var px [4]uint8
			for c := range 4 {
				px[c] = scenecore1.Unit8(mask[o*nr+k*4+c])
			}
			img.SetNRGBA(o%size, o/size, color.NRGBA{px[0], px[1], px[2], px[3]})
		}
		wm.Masks[k] = img
	}
	if opts.Normal {
		img := image.NewNRGBA(image.Rect(0, 0, size, size))
		for o := range size * size {
			a := 0.0
			for r := range nr {
				a = math.Max(a, mask[o*nr+r])
			}
			g := undoubleAngle([2]float64{dirs[o*2], dirs[o*2+1]})
			// The axis has no sign, but the furrow profile does: point it along +u or +v, whichever it is closer to, so neighbouring texels agree.
			if (math.Abs(g[0]) >= math.Abs(g[1]) && g[0] < 0) || (math.Abs(g[1]) > math.Abs(g[0]) && g[1] < 0) {
				g = [2]float64{-g[0], -g[1]}
			}
			n := [3]float64{0, 0, 1}
			if a > 0 && g != ([2]float64{}) {
				u := (float64(o%size) + 0.5) / float64(size)
				v := (float64(o/size) + 0.5) / float64(size)
				s := (u*g[0] + v*g[1]) / opts.Period
				slope := 0.7 * a * math.Cos(2*math.Pi*s)
				// Tangent space is +X along +U and +Y up the image, against +V.
				n = [3]float64{-slope * g[0], slope * g[1], 1}
				l := wrinkleLen(n)
				n = scenesculpt.Scale3(n, 1/l)
			}
			img.SetNRGBA(o%size, o/size, color.NRGBA{scenecore1.Unit8(n[0]*0.5 + 0.5), scenecore1.Unit8(n[1]*0.5 + 0.5), scenecore1.Unit8(n[2]*0.5 + 0.5), 255})
		}
		wm.Normal = img
	}
	return wm, nil
}

// BakeWrinkleClips samples each clip's morph weight channels on the analysed meshes into region weights, clamp(sum of weight * driver weight, 0, 1) at every key, keeping the largest over meshes.
func (wm *WrinkleMaps) BakeWrinkleClips(anims []scenemodel.GLBAnimation) []WrinkleClip {
	drv := map[string]map[string]float64{}
	for _, t := range wm.Targets {
		drv[t.Name] = t.Regions
	}
	var out []WrinkleClip
	for _, a := range anims {
		clip := WrinkleClip{Name: a.Name, Times: make([]float64, len(a.Times))}
		for i, t := range a.Times {
			clip.Times[i] = scenescatter.Round6(float64(t))
		}
		vals := map[string][]float64{}
		for _, ch := range a.Channels {
			if ch.Path != scenemodel.GLBPathWeights || len(ch.Weights) != len(a.Times) {
				continue
			}
			for _, d := range wm.drawables {
				if d.Node != ch.Node {
					continue
				}
				names := d.MorphTargetNames()
				for k, ws := range ch.Weights {
					for _, rn := range WrinkleRegionNames {
						sum := 0.0
						for ti, w := range ws {
							if ti < len(names) {
								sum += float64(w) * drv[names[ti]][rn]
							}
						}
						sum = math.Min(math.Max(sum, 0), 1)
						if sum == 0 {
							continue
						}
						if vals[rn] == nil {
							vals[rn] = make([]float64, len(a.Times))
						}
						vals[rn][k] = math.Max(vals[rn][k], scenescatter.Round4(sum))
					}
				}
			}
		}
		if len(vals) > 0 {
			clip.Regions = vals
		}
		out = append(out, clip)
	}
	return out
}

// Driver returns the JSON sidecar, naming the textures as written.
func (wm *WrinkleMaps) Driver(masks []string, normal string, clips []WrinkleClip) WrinkleDriver {
	return WrinkleDriver{
		Version: 1,
		Size:    wm.Size,
		Masks:   slices.Clone(masks),
		Normal:  normal,
		Box: [2][3]float64{
			{scenescatter.Round6(float64(wm.Box.Min.X)), scenescatter.Round6(float64(wm.Box.Min.Y)), scenescatter.Round6(float64(wm.Box.Min.Z))},
			{scenescatter.Round6(float64(wm.Box.Max.X)), scenescatter.Round6(float64(wm.Box.Max.Y)), scenescatter.Round6(float64(wm.Box.Max.Z))},
		},
		Regions: wm.Regions,
		Targets: wm.Targets,
		Clips:   clips,
	}
}

// rasterWrinkleTriangle calls fn for every texel whose centre lies in the UV triangle, with the centre's barycentric weights; v runs down the image as in glTF, and nothing wraps.
func rasterWrinkleTriangle(size int, a, b, c [2]float64, fn func(o int, w [3]float64)) {
	s := float64(size)
	ax, ay, bx, by, cx, cy := a[0]*s, a[1]*s, b[0]*s, b[1]*s, c[0]*s, c[1]*s
	den := (by-cy)*(ax-cx) + (cx-bx)*(ay-cy)
	if math.Abs(den) < 1e-12 {
		return
	}
	x0 := max(0, int(math.Floor(min(ax, bx, cx))))
	x1 := min(size-1, int(math.Ceil(max(ax, bx, cx))))
	y0 := max(0, int(math.Floor(min(ay, by, cy))))
	y1 := min(size-1, int(math.Ceil(max(ay, by, cy))))
	const eps = 1e-9
	for y := y0; y <= y1; y++ {
		py := float64(y) + 0.5
		for x := x0; x <= x1; x++ {
			px := float64(x) + 0.5
			w0 := ((by-cy)*(px-cx) + (cx-bx)*(py-cy)) / den
			w1 := ((cy-ay)*(px-cx) + (ax-cx)*(py-cy)) / den
			w2 := 1 - w0 - w1
			if w0 < -eps || w1 < -eps || w2 < -eps {
				continue
			}
			fn(y*size+x, [3]float64{w0, w1, w2})
		}
	}
}

// dilateWrinkle grows the covered texels passes times, each uncovered texel next to covered ones taking their mean in every layer, so filtering across UV seams does not pull in the background. Loops run in a fixed order, so the result depends only on the inputs.
func dilateWrinkle(size int, covered []bool, passes int, layers [][]float64, widths []int) {
	cov := slices.Clone(covered)
	for range passes {
		var grown []int
		for y := range size {
			for x := range size {
				o := y*size + x
				if cov[o] {
					continue
				}
				n := 0
				var nbrs [8]int
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						nx, ny := x+dx, y+dy
						if (dx == 0 && dy == 0) || nx < 0 || ny < 0 || nx >= size || ny >= size || !cov[ny*size+nx] {
							continue
						}
						nbrs[n] = ny*size + nx
						n++
					}
				}
				if n == 0 {
					continue
				}
				for li, l := range layers {
					w := widths[li]
					for c := range w {
						sum := 0.0
						for _, q := range nbrs[:n] {
							sum += l[q*w+c]
						}
						l[o*w+c] = sum / float64(n)
					}
				}
				grown = append(grown, o)
			}
		}
		for _, o := range grown {
			cov[o] = true
		}
	}
}

func wrinkleLen(a [3]float64) float64 { return math.Sqrt(scenecore3.Dot3(a, a)) }
