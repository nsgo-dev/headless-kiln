package meshdu

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshdunktankCommand = &clikit.Command{
	Name:    "meshdunktank",
	Summary: "Generate procedural fairground dunk-tank booth GLBs (carnival, medieval, boardwalk)",
	Define:  mdktDefine,
}

const (
	mdktStyleCarnival  = "carnival"
	mdktStyleMedieval  = "medieval"
	mdktStyleBoardwalk = "boardwalk"

	mdktDefaultStyle  = mdktStyleCarnival
	mdktDefaultWidth  = 3.2
	mdktDefaultDepth  = 2.0
	mdktDefaultHeight = 2.8
	mdktDefaultSeed   = int64(1)
)

type mdktOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Dropped bool
	Seed    int64
}

type mdktReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Dropped   bool       `json:"dropped"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

type mdktResult struct {
	clikit.Result
	mdktReport
}

func mdktDefaultOptions() mdktOptions {
	return mdktOptions{
		Style:   mdktDefaultStyle,
		Width:   mdktDefaultWidth,
		Depth:   mdktDefaultDepth,
		Height:  mdktDefaultHeight,
		Dropped: false,
		Seed:    mdktDefaultSeed,
	}
}

func mdktDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mdktDefaultOptions()
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		dropped bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "dunk tank `style`: carnival, medieval, or boardwalk")
	fs.Float64Var(&width, "width", defaults.Width, "overall booth `width` in meters (1.5..8.0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall tank and booth `depth` in meters (1.0..6.0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall booth `height` in meters (1.8..6.0)")
	fs.BoolVar(&dropped, "dropped", defaults.Dropped, "pose the hinged drop-seat bench in its dropped position")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for water ripples and prop placement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh dunktank takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh dunktank needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mdktStyleCarnival, mdktStyleMedieval, mdktStyleBoardwalk:
		default:
			return clikit.Usagef("-style must be carnival, medieval, or boardwalk, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 1.5 || width > 8.0 {
			return clikit.Usagef("-width must be finite and in [1.5, 8.0], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 1.0 || depth > 6.0 {
			return clikit.Usagef("-depth must be finite and in [1.0, 6.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 1.8 || height > 6.0 {
			return clikit.Usagef("-height must be finite and in [1.8, 6.0], got %v", height)
		}

		opts := mdktOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Dropped: dropped,
			Seed:    seed,
		}

		rep, err := mdktWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdktResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshdunktank"},
			mdktReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, dropped=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Dropped, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdktWriteGLB(outPath string, opts mdktOptions) (mdktReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdktReport{}, errors.New("gen mesh dunktank: output path is required")
	}
	built, rep, err := mdktBuildScene(opts)
	if err != nil {
		return mdktReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdktReport{}, fmt.Errorf("gen mesh dunktank: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdktReport{}, fmt.Errorf("gen mesh dunktank: mkdir: %w", err)
	}
	if err := mdktWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdktReport{}, fmt.Errorf("gen mesh dunktank: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mdktWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-mdkt-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}

// --- Geometry primitives and submesh builder ---

type mdktSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mdktVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mdktSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mdktAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mdktScale(v math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: v.X * f, Y: v.Y * f, Z: v.Z * f}
}

func mdktCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mdktNormalize(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-9 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func (m *mdktSubmesh) addTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	e1 := mdktSub(p1, p0)
	e2 := mdktSub(p2, p0)
	c := mdktCross(e1, e2)
	if math.Sqrt(float64(c.X*c.X+c.Y*c.Y+c.Z*c.Z)) < 1e-10 {
		return
	}
	n := mdktNormalize(c)
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mdktSubmesh) addQuad(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	e1 := mdktSub(p1, p0)
	e2 := mdktSub(p2, p0)
	c := mdktCross(e1, e2)
	if math.Sqrt(float64(c.X*c.X+c.Y*c.Y+c.Z*c.Z)) < 1e-10 {
		return
	}
	n := mdktNormalize(c)
	base := uint32(len(m.positions))
	m.positions = append(m.positions, p0, p1, p2, p3)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs, uv0, uv1, uv2, uv3)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mdktSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	uX, uY, uZ := float32(sx), float32(sy), float32(sz)
	// +Z front
	m.addQuad(
		mdktVec3(x0, y0, z1), mdktVec3(x1, y0, z1), mdktVec3(x1, y1, z1), mdktVec3(x0, y1, z1),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uY}, math3d.Vec2{X: 0, Y: uY},
	)
	// -Z back
	m.addQuad(
		mdktVec3(x1, y0, z0), mdktVec3(x0, y0, z0), mdktVec3(x0, y1, z0), mdktVec3(x1, y1, z0),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uY}, math3d.Vec2{X: 0, Y: uY},
	)
	// +X right
	m.addQuad(
		mdktVec3(x1, y0, z1), mdktVec3(x1, y0, z0), mdktVec3(x1, y1, z0), mdktVec3(x1, y1, z1),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uZ, Y: 0}, math3d.Vec2{X: uZ, Y: uY}, math3d.Vec2{X: 0, Y: uY},
	)
	// -X left
	m.addQuad(
		mdktVec3(x0, y0, z0), mdktVec3(x0, y0, z1), mdktVec3(x0, y1, z1), mdktVec3(x0, y1, z0),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uZ, Y: 0}, math3d.Vec2{X: uZ, Y: uY}, math3d.Vec2{X: 0, Y: uY},
	)
	// +Y top
	m.addQuad(
		mdktVec3(x0, y1, z1), mdktVec3(x1, y1, z1), mdktVec3(x1, y1, z0), mdktVec3(x0, y1, z0),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uZ}, math3d.Vec2{X: 0, Y: uZ},
	)
	// -Y bottom
	m.addQuad(
		mdktVec3(x0, y0, z0), mdktVec3(x1, y0, z0), mdktVec3(x1, y0, z1), mdktVec3(x0, y0, z1),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uZ}, math3d.Vec2{X: 0, Y: uZ},
	)
}

// addOrientedBox adds a box centered at center with orthonormal local axes u, v, w (right-handed: u x v = w).
func (m *mdktSubmesh) addOrientedBox(center, u, v, w math3d.Vec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	u = mdktNormalize(u)
	v = mdktNormalize(v)
	w = mdktNormalize(mdktCross(u, v))
	v = mdktNormalize(mdktCross(w, u))

	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(du, dv, dw float64) math3d.Vec3 {
		return mdktAdd(center, mdktAdd(mdktAdd(mdktScale(u, du), mdktScale(v, dv)), mdktScale(w, dw)))
	}

	uX, uY, uZ := float32(sx), float32(sy), float32(sz)
	// +w
	m.addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uY}, math3d.Vec2{X: 0, Y: uY})
	// -w
	m.addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uY}, math3d.Vec2{X: 0, Y: uY})
	// +u
	m.addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uZ, Y: 0}, math3d.Vec2{X: uZ, Y: uY}, math3d.Vec2{X: 0, Y: uY})
	// -u
	m.addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uZ, Y: 0}, math3d.Vec2{X: uZ, Y: uY}, math3d.Vec2{X: 0, Y: uY})
	// +v
	m.addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uZ}, math3d.Vec2{X: 0, Y: uZ})
	// -v
	m.addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uX, Y: 0}, math3d.Vec2{X: uX, Y: uZ}, math3d.Vec2{X: 0, Y: uZ})
}

// addCylinderAlong adds a cylinder/frustum between p0 and p1 with radii r0 and r1.
func (m *mdktSubmesh) addCylinderAlong(p0, p1 math3d.Vec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mdktSub(p1, p0)
	length := math.Sqrt(float64(axis.X*axis.X + axis.Y*axis.Y + axis.Z*axis.Z))
	if length < 1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dir := mdktNormalize(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mdktNormalize(mdktCross(ref, dir))
	v := mdktNormalize(mdktCross(dir, u))

	slope := (r0 - r1) / length
	base := uint32(len(m.positions))
	for i := 0; i <= segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mdktAdd(mdktScale(u, ca), mdktScale(v, sa))
		nrm := mdktNormalize(mdktAdd(radial, mdktScale(dir, slope)))
		q0 := mdktAdd(p0, mdktScale(radial, r0))
		q1 := mdktAdd(p1, mdktScale(radial, r1))
		uf := float32(float64(i) / float64(segs))
		m.positions = append(m.positions, q0, q1)
		m.normals = append(m.normals, nrm, nrm)
		m.uvs = append(m.uvs, math3d.Vec2{X: uf, Y: 0}, math3d.Vec2{X: uf, Y: float32(length)})
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		m.indices = append(m.indices, i0, i2, i3, i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mdktScale(dir, -1)
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, p0)
		m.normals = append(m.normals, n0)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mdktAdd(mdktScale(u, ca), mdktScale(v, sa))
			m.positions = append(m.positions, mdktAdd(p0, mdktScale(radial, r0)))
			m.normals = append(m.normals, n0)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i+1), cIdx+1+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := dir
		cIdx := uint32(len(m.positions))
		m.positions = append(m.positions, p1)
		m.normals = append(m.normals, n1)
		m.uvs = append(m.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mdktAdd(mdktScale(u, ca), mdktScale(v, sa))
			m.positions = append(m.positions, mdktAdd(p1, mdktScale(radial, r1)))
			m.normals = append(m.normals, n1)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, cIdx+1+uint32(i), cIdx+1+uint32(i+1))
		}
	}
}

func (m *mdktSubmesh) addSphere(cx, cy, cz, r float64, stacks, slices int) {
	if r <= 1e-6 || stacks < 3 || slices < 4 {
		return
	}
	base := uint32(len(m.positions))
	for i := 0; i <= stacks; i++ {
		v := float64(i) / float64(stacks)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= slices; j++ {
			u := float64(j) / float64(slices)
			theta := 2.0 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			m.positions = append(m.positions, mdktVec3(cx+r*nx, cy+r*ny, cz+r*nz))
			m.normals = append(m.normals, mdktNormalize(mdktVec3(nx, ny, nz)))
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(slices + 1)
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			if i != 0 {
				m.indices = append(m.indices, a, d, b)
			}
			if i != stacks-1 {
				m.indices = append(m.indices, d, c, b)
			}
		}
	}
}

// addRingDisc adds a thick concentric ring (or full disc when rInner == 0) in an oriented plane.
// The ring lies in the (u, v) plane and extrudes along +w by thickness.
func (m *mdktSubmesh) addRingDisc(center, u, v, w math3d.Vec3, rInner, rOuter, thickness float64, segs int) {
	if rOuter <= rInner+1e-6 || thickness <= 1e-6 || segs < 6 {
		return
	}
	u = mdktNormalize(u)
	v = mdktNormalize(v)
	w = mdktNormalize(mdktCross(u, v))
	v = mdktNormalize(mdktCross(w, u))

	halfT := thickness * 0.5
	pt := func(r, ang, dw float64) math3d.Vec3 {
		ca, sa := math.Cos(ang), math.Sin(ang)
		return mdktAdd(center, mdktAdd(mdktAdd(mdktScale(u, r*ca), mdktScale(v, r*sa)), mdktScale(w, dw)))
	}

	for i := 0; i < segs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		u0 := float32(float64(i) / float64(segs))
		u1 := float32(float64(i+1) / float64(segs))

		// Outer rim
		m.addQuad(
			pt(rOuter, a0, -halfT), pt(rOuter, a0, halfT), pt(rOuter, a1, halfT), pt(rOuter, a1, -halfT),
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u1, Y: 0},
		)

		if rInner <= 1e-6 {
			cF := mdktAdd(center, mdktScale(w, halfT))
			cB := mdktAdd(center, mdktScale(w, -halfT))
			m.addTri(cF, pt(rOuter, a0, halfT), pt(rOuter, a1, halfT),
				math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1})
			m.addTri(cB, pt(rOuter, a1, -halfT), pt(rOuter, a0, -halfT),
				math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		} else {
			// Inner rim
			m.addQuad(
				pt(rInner, a1, -halfT), pt(rInner, a1, halfT), pt(rInner, a0, halfT), pt(rInner, a0, -halfT),
				math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u0, Y: 0},
			)
			// Front face (+w)
			m.addQuad(
				pt(rInner, a0, halfT), pt(rOuter, a0, halfT), pt(rOuter, a1, halfT), pt(rInner, a1, halfT),
				math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u1, Y: 0},
			)
			// Back face (-w)
			m.addQuad(
				pt(rInner, a1, -halfT), pt(rOuter, a1, -halfT), pt(rOuter, a0, -halfT), pt(rInner, a0, -halfT),
				math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u0, Y: 0},
			)
		}
	}
}

// addStarPad adds a multi-pointed star extrusion in the (u, v) plane along w.
func (m *mdktSubmesh) addStarPad(center, u, v, w math3d.Vec3, points int, rInner, rOuter, thickness float64) {
	if points < 3 || rOuter <= rInner || thickness <= 1e-6 {
		return
	}
	u = mdktNormalize(u)
	v = mdktNormalize(v)
	w = mdktNormalize(mdktCross(u, v))
	v = mdktNormalize(mdktCross(w, u))

	total := points * 2
	halfT := thickness * 0.5
	ringF := make([]math3d.Vec3, total)
	ringB := make([]math3d.Vec3, total)
	for i := 0; i < total; i++ {
		ang := math.Pi*0.5 + 2.0*math.Pi*float64(i)/float64(total)
		r := rOuter
		if i%2 == 1 {
			r = rInner
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		off := mdktAdd(mdktScale(u, r*ca), mdktScale(v, r*sa))
		ringF[i] = mdktAdd(center, mdktAdd(off, mdktScale(w, halfT)))
		ringB[i] = mdktAdd(center, mdktAdd(off, mdktScale(w, -halfT)))
	}
	cF := mdktAdd(center, mdktScale(w, halfT))
	cB := mdktAdd(center, mdktScale(w, -halfT))
	for i := 0; i < total; i++ {
		j := (i + 1) % total
		u0 := float32(float64(i) / float64(total))
		u1 := float32(float64(i+1) / float64(total))
		m.addTri(cF, ringF[i], ringF[j], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u0, Y: 1}, math3d.Vec2{X: u1, Y: 1})
		m.addTri(cB, ringB[j], ringB[i], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
		m.addQuad(ringB[i], ringB[j], ringF[j], ringF[i],
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1})
	}
}

// addWaterVolume builds a rippled translucent water surface plus side walls down to yBot.
func (m *mdktSubmesh) addWaterVolume(x0, x1, z0, z1, yBot, yTop float64, nx, nz int, dropped bool, rng *rand.Rand) {
	if x1 <= x0 || z1 <= z0 || yTop <= yBot || nx < 2 || nz < 2 {
		return
	}
	phase1 := rng.Float64() * 2.0 * math.Pi
	phase2 := rng.Float64() * 2.0 * math.Pi
	cx, cz := (x0+x1)*0.5, (z0+z1)*0.5

	heightAt := func(x, z float64) float64 {
		h := yTop + 0.009*math.Sin(x*7.5+phase1)*math.Cos(z*6.5+phase2)
		if dropped {
			r := math.Hypot(x-cx, z-cz)
			h += 0.032 * math.Cos(r*18.0-0.6) * math.Exp(-r*2.4)
		}
		return h
	}

	grid := make([][]math3d.Vec3, nx+1)
	for i := 0; i <= nx; i++ {
		grid[i] = make([]math3d.Vec3, nz+1)
		fx := float64(i) / float64(nx)
		x := x0 + (x1-x0)*fx
		for j := 0; j <= nz; j++ {
			fz := float64(j) / float64(nz)
			z := z0 + (z1-z0)*fz
			grid[i][j] = mdktVec3(x, heightAt(x, z), z)
		}
	}

	base := uint32(len(m.positions))
	stride := uint32(nz + 1)
	eps := 0.015
	for i := 0; i <= nx; i++ {
		fx := float64(i) / float64(nx)
		for j := 0; j <= nz; j++ {
			fz := float64(j) / float64(nz)
			p := grid[i][j]
			dhdx := (heightAt(float64(p.X)+eps, float64(p.Z)) - heightAt(float64(p.X)-eps, float64(p.Z))) / (2 * eps)
			dhdz := (heightAt(float64(p.X), float64(p.Z)+eps) - heightAt(float64(p.X), float64(p.Z)-eps)) / (2 * eps)
			n := mdktNormalize(mdktVec3(-dhdx, 1.0, -dhdz))
			m.positions = append(m.positions, p)
			m.normals = append(m.normals, n)
			m.uvs = append(m.uvs, math3d.Vec2{X: float32(fx), Y: float32(fz)})
		}
	}
	for i := 0; i < nx; i++ {
		for j := 0; j < nz; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			m.indices = append(m.indices, a, d, c, a, c, b)
		}
	}

	// Front (+Z), back (-Z), left (-X), right (+X) water skirts so the water volume is visible through the front window.
	for i := 0; i < nx; i++ {
		u0 := float32(float64(i) / float64(nx))
		u1 := float32(float64(i+1) / float64(nx))
		// +Z wall
		pTop0 := grid[i][nz]
		pTop1 := grid[i+1][nz]
		m.addQuad(
			mdktVec3(float64(pTop0.X), yBot, z1), mdktVec3(float64(pTop1.X), yBot, z1), pTop1, pTop0,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1},
		)
		// -Z wall
		bTop0 := grid[i+1][0]
		bTop1 := grid[i][0]
		m.addQuad(
			mdktVec3(float64(bTop0.X), yBot, z0), mdktVec3(float64(bTop1.X), yBot, z0), bTop1, bTop0,
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u1, Y: 1}, math3d.Vec2{X: u0, Y: 1},
		)
	}
	for j := 0; j < nz; j++ {
		v0 := float32(float64(j) / float64(nz))
		v1 := float32(float64(j+1) / float64(nz))
		// +X wall
		rTop0 := grid[nx][j+1]
		rTop1 := grid[nx][j]
		m.addQuad(
			mdktVec3(x1, yBot, float64(rTop0.Z)), mdktVec3(x1, yBot, float64(rTop1.Z)), rTop1, rTop0,
			math3d.Vec2{X: v0, Y: 0}, math3d.Vec2{X: v1, Y: 0}, math3d.Vec2{X: v1, Y: 1}, math3d.Vec2{X: v0, Y: 1},
		)
		// -X wall
		lTop0 := grid[0][j]
		lTop1 := grid[0][j+1]
		m.addQuad(
			mdktVec3(x0, yBot, float64(lTop0.Z)), mdktVec3(x0, yBot, float64(lTop1.Z)), lTop1, lTop0,
			math3d.Vec2{X: v0, Y: 0}, math3d.Vec2{X: v1, Y: 0}, math3d.Vec2{X: v1, Y: 1}, math3d.Vec2{X: v0, Y: 1},
		)
	}

	// Splash droplets when the bench has dropped.
	if dropped {
		for k := 0; k < 10; k++ {
			ang := float64(k)*2.0*math.Pi/10.0 + rng.Float64()*0.35
			rad := 0.14 + rng.Float64()*0.26
			dy := 0.08 + rng.Float64()*0.20
			dr := 0.02 + rng.Float64()*0.022
			m.addSphere(cx+math.Cos(ang)*rad, yTop+dy, cz+math.Sin(ang)*rad, dr, 6, 8)
		}
	}
}

// --- Material palette & builder ---

type mdktSlotDef struct {
	name         string
	color        [4]float64
	roughness    float32
	metallic     float32
	emissive     math3d.Vec3
	transmission float32
	ior          float32
	alphaBlend   bool
	doubleSided  bool
	sub          *mdktSubmesh
}

type mdktBuilder struct {
	steelBlue   *mdktSubmesh
	steelRed    *mdktSubmesh
	steelYellow *mdktSubmesh
	white       *mdktSubmesh
	darkIron    *mdktSubmesh
	chrome      *mdktSubmesh
	water       *mdktSubmesh
	acrylic     *mdktSubmesh
	oakWood     *mdktSubmesh
	rope        *mdktSubmesh
	seatPad     *mdktSubmesh
	bulbWarm    *mdktSubmesh
	tealTrim    *mdktSubmesh
	clownAccent *mdktSubmesh
	rng         *rand.Rand
}

func mdktNewBuilder(seed int64) *mdktBuilder {
	return &mdktBuilder{
		steelBlue:   &mdktSubmesh{},
		steelRed:    &mdktSubmesh{},
		steelYellow: &mdktSubmesh{},
		white:       &mdktSubmesh{},
		darkIron:    &mdktSubmesh{},
		chrome:      &mdktSubmesh{},
		water:       &mdktSubmesh{},
		acrylic:     &mdktSubmesh{},
		oakWood:     &mdktSubmesh{},
		rope:        &mdktSubmesh{},
		seatPad:     &mdktSubmesh{},
		bulbWarm:    &mdktSubmesh{},
		tealTrim:    &mdktSubmesh{},
		clownAccent: &mdktSubmesh{},
		rng:         rand.New(rand.NewSource(seed*7919 + 104729)),
	}
}

func mdktBuildScene(opts mdktOptions) (*scenemodel.Built, mdktReport, error) {
	b := mdktNewBuilder(opts.Seed)

	switch opts.Style {
	case mdktStyleCarnival:
		mdktBuildCarnival(b, opts)
	case mdktStyleMedieval:
		mdktBuildMedieval(b, opts)
	case mdktStyleBoardwalk:
		mdktBuildBoardwalk(b, opts)
	default:
		return nil, mdktReport{}, fmt.Errorf("gen mesh dunktank: unsupported style %q", opts.Style)
	}

	slots := []mdktSlotDef{
		{name: "carnival_blue_steel", color: [4]float64{0.10, 0.34, 0.72, 1.0}, roughness: 0.36, metallic: 0.35, sub: b.steelBlue},
		{name: "carnival_red_steel", color: [4]float64{0.78, 0.13, 0.14, 1.0}, roughness: 0.34, metallic: 0.30, sub: b.steelRed},
		{name: "carnival_yellow_trim", color: [4]float64{0.93, 0.74, 0.12, 1.0}, roughness: 0.34, metallic: 0.25, sub: b.steelYellow},
		{name: "gloss_white", color: [4]float64{0.94, 0.94, 0.93, 1.0}, roughness: 0.40, metallic: 0.05, sub: b.white},
		{name: "dark_iron", color: [4]float64{0.16, 0.17, 0.19, 1.0}, roughness: 0.52, metallic: 0.82, sub: b.darkIron},
		{name: "chrome_hardware", color: [4]float64{0.76, 0.79, 0.83, 1.0}, roughness: 0.24, metallic: 0.88, sub: b.chrome},
		{name: "tank_water", color: [4]float64{0.10, 0.68, 0.76, 0.62}, roughness: 0.08, metallic: 0.0, transmission: 0.65, ior: 1.333, alphaBlend: true, doubleSided: true, sub: b.water},
		{name: "acrylic_window", color: [4]float64{0.86, 0.96, 0.98, 0.24}, roughness: 0.05, metallic: 0.0, transmission: 0.88, ior: 1.49, alphaBlend: true, doubleSided: true, sub: b.acrylic},
		{name: "aged_oak_wood", color: [4]float64{0.42, 0.27, 0.15, 1.0}, roughness: 0.78, metallic: 0.02, sub: b.oakWood},
		{name: "hemp_rope", color: [4]float64{0.68, 0.56, 0.38, 1.0}, roughness: 0.90, metallic: 0.0, sub: b.rope},
		{name: "bench_pad", color: [4]float64{0.18, 0.19, 0.22, 1.0}, roughness: 0.72, metallic: 0.05, sub: b.seatPad},
		{name: "marquee_bulb", color: [4]float64{1.0, 0.92, 0.68, 1.0}, roughness: 0.15, metallic: 0.05, emissive: math3d.Vec3{X: 1.35, Y: 1.05, Z: 0.45}, sub: b.bulbWarm},
		{name: "boardwalk_teal", color: [4]float64{0.12, 0.64, 0.62, 1.0}, roughness: 0.42, metallic: 0.08, sub: b.tealTrim},
		{name: "clown_coral_accent", color: [4]float64{0.95, 0.36, 0.10, 1.0}, roughness: 0.38, metallic: 0.08, sub: b.clownAccent},
	}

	// Ground cleanly on Y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, v := range sl.sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.sub.positions {
				sl.sub.positions[i].Y += shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sl.name,
			BaseColor: math3d.Vec4{
				X: float32(sl.color[0]),
				Y: float32(sl.color[1]),
				Z: float32(sl.color[2]),
				W: float32(sl.color[3]),
			},
			Roughness:    sl.roughness,
			Metallic:     sl.metallic,
			Emissive:     sl.emissive,
			Transmission: sl.transmission,
			IOR:          sl.ior,
			DoubleSided:  sl.doubleSided,
		}
		if sl.alphaBlend {
			mat.AlphaMode = render3d.AlphaBlend
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dunktank")
	if err := root.AddChild(node); err != nil {
		return nil, mdktReport{}, fmt.Errorf("gen mesh dunktank: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dunktank": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dunktank",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
	}

	rep := mdktReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Dropped:   opts.Dropped,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

// --- Shared fairground sub-assemblies ---

// mdktAddDropSeat builds a hinged drop-seat bench mounted on a rear hinge line at (cx, hingeY, hingeZ).
// When dropped is true, the seat rotates ~78 degrees downward into the water tank.
func mdktAddDropSeat(b *mdktBuilder, seatMat, trimMat *mdktSubmesh, cx, hingeY, hingeZ, seatW, seatD, seatT float64, dropped bool) {
	// Rear iron hinge brackets and pin.
	bracketOff := seatW * 0.34
	for _, sx := range []float64{-1, 1} {
		b.darkIron.addBox(cx+sx*bracketOff, hingeY, hingeZ-0.025, 0.055, 0.08, 0.07)
	}
	b.chrome.addCylinderAlong(
		mdktVec3(cx-seatW*0.44, hingeY, hingeZ),
		mdktVec3(cx+seatW*0.44, hingeY, hingeZ),
		0.016, 0.016, 10, true, true,
	)

	// Seat rotation angle around X axis (positive angle pitches +Z edge downward toward -Y).
	angle := 0.0
	if dropped {
		angle = 78.0 * math.Pi / 180.0
	}
	ca, sa := math.Cos(angle), math.Sin(angle)
	u := math3d.Vec3{X: 1, Y: 0, Z: 0}
	w := math3d.Vec3{X: 0, Y: float32(-sa), Z: float32(ca)}
	v := math3d.Vec3{X: 0, Y: float32(ca), Z: float32(sa)}

	// Seat plank center shifted forward along w from the rear hinge.
	seatCenter := mdktAdd(mdktVec3(cx, hingeY, hingeZ), mdktScale(w, seatD*0.5+0.02))
	seatMat.addOrientedBox(seatCenter, u, v, w, seatW, seatT, seatD)

	// Front safety edge trim strip.
	edgeCenter := mdktAdd(mdktVec3(cx, hingeY, hingeZ), mdktScale(w, seatD+0.015))
	trimMat.addOrientedBox(edgeCenter, u, v, w, seatW+0.01, seatT*0.85, 0.035)

	// Under-seat iron support ribs.
	for _, sx := range []float64{-1, 1} {
		ribC := mdktAdd(
			mdktAdd(mdktVec3(cx+sx*bracketOff, hingeY, hingeZ), mdktScale(w, seatD*0.48+0.02)),
			mdktScale(v, -seatT*0.5-0.016),
		)
		b.darkIron.addOrientedBox(ribC, u, v, w, 0.035, 0.032, seatD*0.86)
	}

	// Trigger latch tongue on the +X side of the seat.
	latchC := mdktAdd(
		mdktAdd(mdktVec3(cx+seatW*0.5+0.05, hingeY, hingeZ), mdktScale(w, seatD*0.35)),
		mdktScale(v, -seatT*0.4),
	)
	b.chrome.addOrientedBox(latchC, u, v, w, 0.11, 0.025, 0.04)
}

// mdktAddWireMeshPanel builds a rectangular protective wire-mesh panel between two horizontal endpoints and y0..y1. Its upright wires start at firstCol, 1 for a panel that joins another at its first corner and shares that one's wire.
func mdktAddWireMeshPanel(sub *mdktSubmesh, x0, z0, x1, z1, y0, y1 float64, firstCol, cols, rows int, wireR float64) {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	for i := firstCol; i <= cols; i++ {
		t := float64(i) / float64(cols)
		x := x0 + (x1-x0)*t
		z := z0 + (z1-z0)*t
		sub.addCylinderAlong(mdktVec3(x, y0, z), mdktVec3(x, y1, z), wireR, wireR, 6, false, false)
	}
	for j := 0; j <= rows; j++ {
		t := float64(j) / float64(rows)
		y := y0 + (y1-y0)*t
		sub.addCylinderAlong(mdktVec3(x0, y, z0), mdktVec3(x1, y, z1), wireR, wireR, 6, false, false)
	}
}

// mdktAddBallBucket builds a tapered bucket with a metal rim and throwing baseballs inside.
func mdktAddBallBucket(b *mdktBuilder, bucketMat *mdktSubmesh, cx, baseY, cz, rBot, rTop, h float64) {
	// Outer tapered shell & bottom.
	bucketMat.addCylinderAlong(mdktVec3(cx, baseY, cz), mdktVec3(cx, baseY+h, cz), rBot, rTop, 16, true, false)
	// Chrome top rim ring.
	b.chrome.addRingDisc(
		mdktVec3(cx, baseY+h, cz),
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		rTop-0.014, rTop+0.012, 0.022, 16,
	)
	// Wire bail handle resting along the side.
	for i := 0; i < 8; i++ {
		a0 := math.Pi * float64(i) / 8.0
		a1 := math.Pi * float64(i+1) / 8.0
		p0 := mdktVec3(cx+math.Cos(a0)*(rTop+0.02), baseY+h-0.02-math.Sin(a0)*0.11, cz+math.Sin(a0)*(rTop+0.02)*0.45)
		p1 := mdktVec3(cx+math.Cos(a1)*(rTop+0.02), baseY+h-0.02-math.Sin(a1)*0.11, cz+math.Sin(a1)*(rTop+0.02)*0.45)
		b.chrome.addCylinderAlong(p0, p1, 0.006, 0.006, 6, false, false)
	}
	// Throwing baseballs piled near the top of the bucket.
	ballR := 0.038
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + (b.rng.Float64()-0.5)*0.35
		rad := rTop * (0.34 + b.rng.Float64()*0.26)
		bx := cx + math.Cos(ang)*rad
		bz := cz + math.Sin(ang)*rad
		by := baseY + h - ballR*0.55 + b.rng.Float64()*0.025
		b.white.addSphere(bx, by, bz, ballR, 8, 10)
	}
	// One baseball perched on top center.
	b.white.addSphere(cx+(b.rng.Float64()-0.5)*0.02, baseY+h+ballR*0.25, cz+(b.rng.Float64()-0.5)*0.02, ballR, 8, 10)
}

// --- Style 1: Carnival Fairground Dunk Tank ---

func mdktBuildCarnival(b *mdktBuilder, opts mdktOptions) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	// Tank occupies the left ~68% of total width; side target lever occupies the right ~32%.
	tankW := W * 0.64
	tankD := D * 0.86
	tankCX := -W*0.5 + tankW*0.5 + W*0.04
	tankCZ := 0.0

	skidH := 0.11
	tankH := H * 0.44
	tankY0 := skidH
	tankY1 := tankY0 + tankH
	wallT := 0.075

	// 1. Trailer skids & steel undercarriage frame.
	skidLen := W * 0.94
	skidZOff := tankD * 0.42
	for _, sz := range []float64{-1, 1} {
		b.darkIron.addBox(0, skidH*0.5, sz*skidZOff, skidLen, skidH, 0.11)
		// Top flange lip
		b.darkIron.addBox(0, skidH-0.012, sz*skidZOff, skidLen+0.04, 0.024, 0.14)
	}
	// Cross-beams and corner leveling pads.
	for i := 0; i < 4; i++ {
		fx := -skidLen*0.44 + skidLen*0.88*float64(i)/3.0
		b.darkIron.addBox(fx, skidH*0.55, 0, 0.08, skidH*0.75, skidZOff*2.0)
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.chrome.addCylinderAlong(
				mdktVec3(sx*skidLen*0.46, 0, sz*(skidZOff+0.09)),
				mdktVec3(sx*skidLen*0.46, skidH*1.35, sz*(skidZOff+0.09)),
				0.025, 0.025, 8, true, true,
			)
			b.darkIron.addBox(sx*skidLen*0.46, 0.015, sz*(skidZOff+0.09), 0.11, 0.03, 0.11)
		}
	}
	// Folded A-frame trailer hitch tongue on the -X end.
	hitchX0 := -skidLen * 0.48
	hitchX1 := -W * 0.50
	b.darkIron.addCylinderAlong(mdktVec3(hitchX0, skidH*0.55, -skidZOff*0.7), mdktVec3(hitchX1, skidH*0.55, 0), 0.028, 0.024, 8, true, true)
	b.darkIron.addCylinderAlong(mdktVec3(hitchX0, skidH*0.55, skidZOff*0.7), mdktVec3(hitchX1, skidH*0.55, 0), 0.028, 0.024, 8, true, true)
	b.chrome.addSphere(hitchX1, skidH*0.55, 0, 0.038, 8, 10)

	// 2. Painted blue steel tank walls (floor, back, left, right, and windowed front).
	// Floor
	b.steelBlue.addBox(tankCX, tankY0+wallT*0.5, tankCZ, tankW, wallT, tankD)
	// Back wall (-Z)
	b.steelBlue.addBox(tankCX, tankY0+tankH*0.5, tankCZ-tankD*0.5+wallT*0.5, tankW, tankH, wallT)
	// Left wall (-X)
	b.steelBlue.addBox(tankCX-tankW*0.5+wallT*0.5, tankY0+tankH*0.5, tankCZ, wallT, tankH, tankD-wallT*2)
	// Right wall (+X)
	b.steelBlue.addBox(tankCX+tankW*0.5-wallT*0.5, tankY0+tankH*0.5, tankCZ, wallT, tankH, tankD-wallT*2)

	// Front wall (+Z) built around a large viewing window cutout.
	frontZ := tankCZ + tankD*0.5 - wallT*0.5
	winMarginX := tankW * 0.13
	winMarginBot := tankH * 0.16
	winMarginTop := tankH * 0.14
	winW := tankW - 2*winMarginX
	winH := tankH - winMarginBot - winMarginTop
	winCY := tankY0 + winMarginBot + winH*0.5

	// Bottom sill, top lintel, left & right jambs.
	b.steelBlue.addBox(tankCX, tankY0+winMarginBot*0.5, frontZ, tankW, winMarginBot, wallT)
	b.steelBlue.addBox(tankCX, tankY1-winMarginTop*0.5, frontZ, tankW, winMarginTop, wallT)
	b.steelBlue.addBox(tankCX-tankW*0.5+winMarginX*0.5, winCY, frontZ, winMarginX, winH, wallT)
	b.steelBlue.addBox(tankCX+tankW*0.5-winMarginX*0.5, winCY, frontZ, winMarginX, winH, wallT)

	// Yellow steel window bezel frame + chrome bolts.
	bezelT := 0.045
	bezelZ := tankCZ + tankD*0.5 + 0.012
	b.steelYellow.addBox(tankCX, winCY+winH*0.5+bezelT*0.35, bezelZ, winW+bezelT*2, bezelT, 0.032)
	b.steelYellow.addBox(tankCX, winCY-winH*0.5-bezelT*0.35, bezelZ, winW+bezelT*2, bezelT, 0.032)
	b.steelYellow.addBox(tankCX-winW*0.5-bezelT*0.35, winCY, bezelZ, bezelT, winH, 0.032)
	b.steelYellow.addBox(tankCX+winW*0.5+bezelT*0.35, winCY, bezelZ, bezelT, winH, 0.032)
	for i := 0; i <= 5; i++ {
		bx := tankCX - winW*0.5 + winW*float64(i)/5.0
		b.chrome.addSphere(bx, winCY+winH*0.5+bezelT*0.35, bezelZ+0.018, 0.012, 6, 8)
		b.chrome.addSphere(bx, winCY-winH*0.5-bezelT*0.35, bezelZ+0.018, 0.012, 6, 8)
	}

	// Clear acrylic front viewing window pane.
	b.acrylic.addBox(tankCX, winCY, frontZ+0.01, winW+0.02, winH+0.02, 0.022)

	// Yellow-and-red top safety rim around the tank opening.
	rimH := 0.055
	b.steelYellow.addBox(tankCX, tankY1+rimH*0.5, tankCZ+tankD*0.5-wallT*0.5, tankW+0.05, rimH, wallT+0.04)
	b.steelYellow.addBox(tankCX, tankY1+rimH*0.5, tankCZ-tankD*0.5+wallT*0.5, tankW+0.05, rimH, wallT+0.04)
	b.steelYellow.addBox(tankCX-tankW*0.5+wallT*0.5, tankY1+rimH*0.5, tankCZ, wallT+0.04, rimH, tankD)
	b.steelYellow.addBox(tankCX+tankW*0.5-wallT*0.5, tankY1+rimH*0.5, tankCZ, wallT+0.04, rimH, tankD)

	// 3. Translucent turquoise tank water visible through the front window and top.
	waterLevel := tankY0 + tankH*0.78
	b.water.addWaterVolume(
		tankCX-tankW*0.5+wallT+0.01,
		tankCX+tankW*0.5-wallT-0.01,
		tankCZ-tankD*0.5+wallT+0.01,
		tankCZ+tankD*0.5-wallT-0.01,
		tankY0+wallT+0.01,
		waterLevel,
		10, 8,
		opts.Dropped,
		b.rng,
	)

	// 4. Hinged drop-seat bench perched above the water.
	seatY := tankY1 + 0.18
	seatW := tankW * 0.46
	seatD := tankD * 0.34
	seatHingeZ := tankCZ - tankD*0.5 + wallT + 0.06
	mdktAddDropSeat(b, b.seatPad, b.steelYellow, tankCX, seatY, seatHingeZ, seatW, seatD, 0.055, opts.Dropped)

	// 5. Protective wire-mesh backstop cage rising from the tank rim.
	cageTopY := H * 0.84
	postR := 0.026
	lx := tankCX - tankW*0.5 + 0.03
	rx := tankCX + tankW*0.5 - 0.03
	bz := tankCZ - tankD*0.5 + 0.03
	fz := tankCZ + tankD*0.5 - 0.03

	// Four main corner posts + mid-back post.
	for _, px := range []float64{lx, rx} {
		for _, pz := range []float64{bz, fz} {
			b.steelRed.addCylinderAlong(mdktVec3(px, tankY1, pz), mdktVec3(px, cageTopY, pz), postR, postR, 10, true, true)
		}
	}
	b.steelRed.addCylinderAlong(mdktVec3(tankCX, tankY1, bz), mdktVec3(tankCX, cageTopY, bz), postR*0.85, postR*0.85, 8, true, true)
	// Top perimeter frame rails.
	b.steelRed.addCylinderAlong(mdktVec3(lx, cageTopY, bz), mdktVec3(rx, cageTopY, bz), postR*0.9, postR*0.9, 8, true, true)
	b.steelRed.addCylinderAlong(mdktVec3(lx, cageTopY, fz), mdktVec3(rx, cageTopY, fz), postR*0.9, postR*0.9, 8, true, true)
	b.steelRed.addCylinderAlong(mdktVec3(lx, cageTopY, bz), mdktVec3(lx, cageTopY, fz), postR*0.9, postR*0.9, 8, true, true)
	b.steelRed.addCylinderAlong(mdktVec3(rx, cageTopY, bz), mdktVec3(rx, cageTopY, fz), postR*0.9, postR*0.9, 8, true, true)

	// Wire-mesh grids on back wall, left side, and right side (protecting dunkee from wild throws).
	mdktAddWireMeshPanel(b.darkIron, lx+0.02, bz+0.02, rx-0.02, bz+0.02, tankY1+0.05, cageTopY-0.04, 0, 10, 7, 0.007)
	mdktAddWireMeshPanel(b.darkIron, lx+0.02, bz+0.02, lx+0.02, fz-0.02, tankY1+0.05, cageTopY-0.04, 1, 6, 7, 0.007)
	mdktAddWireMeshPanel(b.darkIron, rx-0.02, bz+0.02, rx-0.02, fz-0.02, tankY1+0.05, cageTopY-0.04, 1, 6, 7, 0.007)

	// 6. Striped overhead awning header spanning the tank cage.
	awningW := tankW + 0.24
	awningD := tankD + 0.34
	awningH := H - cageTopY
	stripes := 8
	stripeW := awningW / float64(stripes)
	slopeAngle := math.Atan2(awningH*0.58, awningD)
	ca, sa := math.Cos(slopeAngle), math.Sin(slopeAngle)
	roofLen := math.Hypot(awningD, awningH*0.58)

	uRoof := math3d.Vec3{X: 1, Y: 0, Z: 0}
	wRoof := math3d.Vec3{X: 0, Y: float32(-sa), Z: float32(ca)}
	vRoof := math3d.Vec3{X: 0, Y: float32(ca), Z: float32(sa)}
	roofCY := cageTopY + awningH*0.58
	for i := 0; i < stripes; i++ {
		sx := tankCX - awningW*0.5 + stripeW*(float64(i)+0.5)
		mat := b.steelRed
		if i%2 == 1 {
			mat = b.white
		}
		mat.addOrientedBox(mdktVec3(sx, roofCY, tankCZ+0.04), uRoof, vRoof, wRoof, stripeW+0.004, 0.045, roofLen)
		// Hanging front valance flap
		mat.addBox(sx, cageTopY+0.06, tankCZ+awningD*0.5+0.02, stripeW+0.004, 0.14, 0.025)
	}
	// Yellow marquee header trim bar across front of awning.
	b.steelYellow.addBox(tankCX, cageTopY+0.15, tankCZ+awningD*0.5+0.04, awningW+0.04, 0.055, 0.035)

	// 7. Side lever-arm red-and-white circular bullseye target pad (+X side).
	targetX := tankCX + tankW*0.5 + W*0.18
	targetY := tankY1 + (cageTopY-tankY1)*0.42
	targetZ := tankCZ + tankD*0.12
	if opts.Dropped {
		targetZ -= 0.10
	}

	// Vertical stanchion & mechanical pivot box rising from right skid.
	stanchionX := tankCX + tankW*0.5 + W*0.12
	b.darkIron.addBox(stanchionX, skidH+(seatY-skidH)*0.5, tankCZ, 0.08, seatY-skidH, 0.08)
	b.steelYellow.addBox(stanchionX, seatY, tankCZ, 0.14, 0.16, 0.14)
	// Horizontal release rod linking pivot box to the drop-seat latch.
	b.chrome.addCylinderAlong(
		mdktVec3(tankCX+seatW*0.5+0.03, seatY-0.02, seatHingeZ+seatD*0.35),
		mdktVec3(stanchionX, seatY, tankCZ),
		0.016, 0.016, 8, true, true,
	)
	// Lever arm from pivot box up to the target pad.
	b.darkIron.addCylinderAlong(
		mdktVec3(stanchionX, seatY, tankCZ),
		mdktVec3(targetX, targetY, targetZ-0.05),
		0.024, 0.020, 10, true, true,
	)

	// Concentric red-and-white bullseye target disc facing +Z (tilted slightly back when dropped).
	tilt := 0.0
	if opts.Dropped {
		tilt = -18.0 * math.Pi / 180.0
	}
	tU := math3d.Vec3{X: 1, Y: 0, Z: 0}
	tV := math3d.Vec3{X: 0, Y: float32(math.Cos(tilt)), Z: float32(-math.Sin(tilt))}
	tW := math3d.Vec3{X: 0, Y: float32(math.Sin(tilt)), Z: float32(math.Cos(tilt))}
	tR := math.Min(W*0.12, 0.36)
	tCenter := mdktVec3(targetX, targetY, targetZ)
	// Steel backing plate
	b.darkIron.addRingDisc(mdktAdd(tCenter, mdktScale(tW, -0.022)), tU, tV, tW, 0, tR*1.06, 0.022, 24)
	// Outer red ring, white ring, inner red ring, white center, red bullseye dot.
	b.steelRed.addRingDisc(tCenter, tU, tV, tW, tR*0.72, tR, 0.030, 24)
	b.white.addRingDisc(tCenter, tU, tV, tW, tR*0.46, tR*0.72, 0.032, 24)
	b.steelRed.addRingDisc(tCenter, tU, tV, tW, tR*0.22, tR*0.46, 0.034, 24)
	b.white.addRingDisc(tCenter, tU, tV, tW, 0, tR*0.22, 0.036, 20)
	b.chrome.addSphere(float64(tCenter.X)+float64(tW.X)*0.022, float64(tCenter.Y)+float64(tW.Y)*0.022, float64(tCenter.Z)+float64(tW.Z)*0.022, 0.022, 6, 8)

	// 8. Bucket of throwing baseballs on the front-right ground.
	mdktAddBallBucket(b, b.clownAccent, targetX+0.02, 0.0, tankCZ+tankD*0.48, 0.14, 0.18, 0.32)
}

// --- Style 2: Medieval Festival Wooden Tub Dunking Stool ---

func mdktBuildMedieval(b *mdktBuilder, opts mdktOptions) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	// Tub centered slightly left of center to leave room for the hanging rope target on +X and steps on -X.
	tubR := math.Min(W*0.26, D*0.44)
	tubCX := 0.0
	tubCZ := 0.0
	baseH := 0.10
	tubH := H * 0.42
	tubY0 := baseH
	tubY1 := tubY0 + tubH

	// 1. Heavy oak foundation skids.
	for _, sz := range []float64{-1, 1} {
		b.oakWood.addBox(tubCX, baseH*0.5, sz*tubR*0.62, W*0.92, baseH, 0.14)
	}
	b.oakWood.addCylinderAlong(mdktVec3(tubCX, baseH, tubCZ), mdktVec3(tubCX, baseH+0.06, tubCZ), tubR*1.04, tubR*1.04, 20, true, true)

	// 2. Iron-banded oak stave barrel tub (20 individual oak staves with slight barrel bulge).
	staves := 20
	staveW := 2.0 * math.Pi * tubR / float64(staves) * 0.96
	staveT := 0.065
	for i := 0; i < staves; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(staves)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Slight barrel bulge via two stacked tilted stave segments.
		rMid := tubR * 1.04
		pBot := mdktVec3(tubCX+ca*tubR, tubY0, tubCZ+sa*tubR)
		pMid := mdktVec3(tubCX+ca*rMid, tubY0+tubH*0.5, tubCZ+sa*rMid)
		pTop := mdktVec3(tubCX+ca*tubR, tubY1, tubCZ+sa*tubR)
		tang := mdktNormalize(mdktVec3(-sa, 0, ca))

		// Lower stave half
		vLo := mdktNormalize(mdktSub(pMid, pBot))
		wLo := mdktNormalize(mdktCross(tang, vLo))
		cLo := mdktScale(mdktAdd(pBot, pMid), 0.5)
		lenLo := math.Hypot(rMid-tubR, tubH*0.5)
		b.oakWood.addOrientedBox(cLo, tang, vLo, wLo, staveW, lenLo+0.01, staveT)

		// Upper stave half
		vHi := mdktNormalize(mdktSub(pTop, pMid))
		wHi := mdktNormalize(mdktCross(tang, vHi))
		cHi := mdktScale(mdktAdd(pMid, pTop), 0.5)
		lenHi := math.Hypot(tubR-rMid, tubH*0.5)
		b.oakWood.addOrientedBox(cHi, tang, vHi, wHi, staveW, lenHi+0.01, staveT)
	}

	// 4 wrought-iron barrel hoops with bolted clasps.
	hoopFracs := []float64{0.14, 0.38, 0.64, 0.88}
	for _, f := range hoopFracs {
		hy := tubY0 + tubH*f
		bulge := 1.0 + 0.04*(1.0-math.Abs(f*2.0-1.0))
		hr := tubR*bulge + staveT*0.52
		b.darkIron.addRingDisc(
			mdktVec3(tubCX, hy, tubCZ),
			math3d.Vec3{X: 1, Y: 0, Z: 0},
			math3d.Vec3{X: 0, Y: 0, Z: 1},
			math3d.Vec3{X: 0, Y: 1, Z: 0},
			hr-0.012, hr+0.014, 0.048, 24,
		)
		// Riveted clasp lug on the front.
		b.darkIron.addBox(tubCX, hy, tubCZ+hr+0.015, 0.08, 0.06, 0.04)
		b.chrome.addSphere(tubCX-0.02, hy, tubCZ+hr+0.035, 0.01, 6, 6)
		b.chrome.addSphere(tubCX+0.02, hy, tubCZ+hr+0.035, 0.01, 6, 6)
	}

	// Translucent turquoise water inside the circular oak barrel.
	waterY := tubY0 + tubH*0.80
	inR := tubR * 0.88
	b.water.addWaterVolume(
		tubCX-inR*0.72, tubCX+inR*0.72,
		tubCZ-inR*0.72, tubCZ+inR*0.72,
		tubY0+0.08, waterY,
		8, 8,
		opts.Dropped,
		b.rng,
	)

	// 3. Timber gallows frame & gable header rising behind the tub.
	postX := tubR * 0.95
	postZ := tubCZ - tubR*0.88
	frameTopY := H * 0.88
	for _, sx := range []float64{-1, 1} {
		b.oakWood.addBox(tubCX+sx*postX, baseH+(frameTopY-baseH)*0.5, postZ, 0.12, frameTopY-baseH, 0.12)
		// Diagonal knee braces
		b.oakWood.addCylinderAlong(
			mdktVec3(tubCX+sx*postX, frameTopY-0.45, postZ),
			mdktVec3(tubCX+sx*(postX-0.38), frameTopY-0.06, postZ),
			0.035, 0.035, 8, true, true,
		)
		// Iron corner straps
		b.darkIron.addBox(tubCX+sx*postX, frameTopY-0.08, postZ, 0.14, 0.09, 0.14)
	}
	// Heavy top crossbeam extending out to +X for the hanging rope target.
	beamL := tubCX - postX - 0.18
	beamR := W * 0.44
	b.oakWood.addBox((beamL+beamR)*0.5, frameTopY, postZ, beamR-beamL, 0.14, 0.14)

	// Medieval festive cloth bunting pennants along the top beam.
	pennants := 7
	for i := 0; i < pennants; i++ {
		px0 := beamL + 0.10 + (beamR-beamL-0.20)*float64(i)/float64(pennants)
		px1 := beamL + 0.10 + (beamR-beamL-0.20)*float64(i+1)/float64(pennants)
		pxM := (px0 + px1) * 0.5
		mat := b.steelRed
		if i%2 == 1 {
			mat = b.steelYellow
		}
		mat.addTri(
			mdktVec3(px0, frameTopY-0.07, postZ+0.08),
			mdktVec3(pxM, frameTopY-0.34, postZ+0.10),
			mdktVec3(px1, frameTopY-0.07, postZ+0.08),
			math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 1, Y: 0},
		)
		mat.addTri(
			mdktVec3(px1, frameTopY-0.07, postZ+0.08),
			mdktVec3(pxM, frameTopY-0.34, postZ+0.10),
			mdktVec3(px0, frameTopY-0.07, postZ+0.08),
			math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1}, math3d.Vec2{X: 0, Y: 0},
		)
	}

	// 4. Elevated timber tipping-plank seat perched over the barrel.
	seatY := tubY1 + 0.24
	// Horizontal perch beam between rear posts supporting the seat hinge.
	b.oakWood.addBox(tubCX, seatY-0.05, postZ+0.08, postX*2.0, 0.10, 0.14)
	mdktAddDropSeat(b, b.oakWood, b.darkIron, tubCX, seatY, postZ+0.14, tubR*0.92, tubR*0.85, 0.065, opts.Dropped)

	// 5. Wooden steps climbing up on the -X side of the tub.
	stepX0 := -W * 0.46
	stepX1 := tubCX - tubR*1.02
	stepZ := tubCZ - tubR*0.22
	stepW := 0.44
	numSteps := 4
	// Angled oak stringers
	for _, sz := range []float64{-1, 1} {
		b.oakWood.addCylinderAlong(
			mdktVec3(stepX0, baseH, stepZ+sz*stepW*0.46),
			mdktVec3(stepX1, seatY-0.08, stepZ+sz*stepW*0.46),
			0.036, 0.036, 8, true, true,
		)
	}
	for i := 0; i < numSteps; i++ {
		f := float64(i+1) / float64(numSteps+1)
		tx := stepX0 + (stepX1-stepX0)*f
		ty := baseH + (seatY-0.08-baseH)*f
		b.oakWood.addBox(tx, ty, stepZ, 0.16, 0.045, stepW)
	}
	// Handrail post & angled rail.
	b.oakWood.addBox(stepX0, baseH+0.42, stepZ+stepW*0.46, 0.06, 0.84, 0.06)
	b.oakWood.addCylinderAlong(
		mdktVec3(stepX0, baseH+0.82, stepZ+stepW*0.46),
		mdktVec3(stepX1, seatY+0.55, stepZ+stepW*0.46),
		0.025, 0.025, 8, true, true,
	)

	// 6. Hanging rope target lever on the +X gallows arm.
	targX := beamR - 0.16
	targY := tubY1 + (frameTopY-tubY1)*0.44
	targZ := postZ + 0.18
	if opts.Dropped {
		targZ -= 0.14
	}

	// Pulley wheel & hemp rope running from the tipping-plank latch up to the beam and down to the target shield.
	b.darkIron.addRingDisc(
		mdktVec3(targX, frameTopY-0.12, postZ+0.02),
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		0.025, 0.075, 0.035, 16,
	)
	b.rope.addCylinderAlong(mdktVec3(targX, frameTopY-0.12, postZ+0.02), mdktVec3(targX, targY+0.24, targZ), 0.015, 0.015, 8, true, true)
	b.rope.addCylinderAlong(mdktVec3(targX, frameTopY-0.12, postZ+0.02), mdktVec3(tubCX+postX*0.65, seatY+0.04, postZ+0.14), 0.014, 0.014, 8, true, true)

	// Hanging painted medieval round target shield.
	tR := math.Min(W*0.11, 0.32)
	tilt := 0.0
	if opts.Dropped {
		tilt = -20.0 * math.Pi / 180.0
	}
	tU := math3d.Vec3{X: 1, Y: 0, Z: 0}
	tV := math3d.Vec3{X: 0, Y: float32(math.Cos(tilt)), Z: float32(-math.Sin(tilt))}
	tW := math3d.Vec3{X: 0, Y: float32(math.Sin(tilt)), Z: float32(math.Cos(tilt))}
	tCenter := mdktVec3(targX, targY, targZ)

	b.oakWood.addRingDisc(mdktAdd(tCenter, mdktScale(tW, -0.02)), tU, tV, tW, 0, tR*1.08, 0.035, 20)
	b.darkIron.addRingDisc(tCenter, tU, tV, tW, tR*0.96, tR*1.08, 0.038, 20)
	b.steelRed.addRingDisc(tCenter, tU, tV, tW, tR*0.58, tR*0.96, 0.024, 20)
	b.white.addRingDisc(tCenter, tU, tV, tW, tR*0.26, tR*0.58, 0.026, 20)
	b.steelYellow.addRingDisc(tCenter, tU, tV, tW, 0, tR*0.26, 0.028, 16)

	// 7. Bucket of throwing balls on the front-right ground.
	mdktAddBallBucket(b, b.oakWood, targX-0.04, 0.0, tubCZ+tubR*0.85, 0.14, 0.17, 0.30)
}

// --- Style 3: Boardwalk Clown-Target Splash Tank ---

func mdktBuildBoardwalk(b *mdktBuilder, opts mdktOptions) {
	W, D, H := opts.Width, opts.Depth, opts.Height

	// 1. Slatted timber boardwalk deck base.
	deckH := 0.14
	planks := 7
	plankD := D / float64(planks)
	for i := 0; i < planks; i++ {
		pz := -D*0.5 + plankD*(float64(i)+0.5)
		b.oakWood.addBox(0, deckH-0.022, pz, W, 0.044, plankD*0.94)
	}
	// Supporting stringers & front seaside teal fascia.
	for _, sx := range []float64{-0.44, 0.0, 0.44} {
		b.oakWood.addBox(sx*W, (deckH-0.044)*0.5, 0, 0.10, deckH-0.044, D*0.94)
	}
	b.tealTrim.addBox(0, deckH*0.5, D*0.5-0.02, W, deckH, 0.04)

	// 2. Seaside painted tank housing on the left-center of the deck.
	tankW := W * 0.60
	tankD := D * 0.78
	tankCX := -W*0.5 + tankW*0.5 + W*0.06
	tankCZ := -D * 0.04
	tankH := H * 0.42
	tankY0 := deckH
	tankY1 := tankY0 + tankH
	wallT := 0.07

	// Tank walls in bright boardwalk teal with white lower trim.
	b.tealTrim.addBox(tankCX, tankY0+wallT*0.5, tankCZ, tankW, wallT, tankD)
	b.tealTrim.addBox(tankCX, tankY0+tankH*0.5, tankCZ-tankD*0.5+wallT*0.5, tankW, tankH, wallT)
	b.tealTrim.addBox(tankCX-tankW*0.5+wallT*0.5, tankY0+tankH*0.5, tankCZ, wallT, tankH, tankD-wallT*2)
	b.tealTrim.addBox(tankCX+tankW*0.5-wallT*0.5, tankY0+tankH*0.5, tankCZ, wallT, tankH, tankD-wallT*2)

	// Front wall (+Z) with wide acrylic viewing window.
	frontZ := tankCZ + tankD*0.5 - wallT*0.5
	winMarginX := tankW * 0.12
	winMarginBot := tankH * 0.15
	winMarginTop := tankH * 0.14
	winW := tankW - 2*winMarginX
	winH := tankH - winMarginBot - winMarginTop
	winCY := tankY0 + winMarginBot + winH*0.5

	b.tealTrim.addBox(tankCX, tankY0+winMarginBot*0.5, frontZ, tankW, winMarginBot, wallT)
	b.tealTrim.addBox(tankCX, tankY1-winMarginTop*0.5, frontZ, tankW, winMarginTop, wallT)
	b.tealTrim.addBox(tankCX-tankW*0.5+winMarginX*0.5, winCY, frontZ, winMarginX, winH, wallT)
	b.tealTrim.addBox(tankCX+tankW*0.5-winMarginX*0.5, winCY, frontZ, winMarginX, winH, wallT)

	// White & yellow seaside window trim + clear acrylic pane.
	bezelZ := tankCZ + tankD*0.5 + 0.012
	b.white.addBox(tankCX, winCY+winH*0.5+0.02, bezelZ, winW+0.09, 0.045, 0.03)
	b.white.addBox(tankCX, winCY-winH*0.5-0.02, bezelZ, winW+0.09, 0.045, 0.03)
	b.white.addBox(tankCX-winW*0.5-0.02, winCY, bezelZ, 0.045, winH, 0.03)
	b.white.addBox(tankCX+winW*0.5+0.02, winCY, bezelZ, 0.045, winH, 0.03)
	b.acrylic.addBox(tankCX, winCY, frontZ+0.01, winW+0.02, winH+0.02, 0.022)

	// Top yellow-painted coping rim.
	b.steelYellow.addBox(tankCX, tankY1+0.028, tankCZ+tankD*0.5-wallT*0.5, tankW+0.05, 0.055, wallT+0.04)
	b.steelYellow.addBox(tankCX, tankY1+0.028, tankCZ-tankD*0.5+wallT*0.5, tankW+0.05, 0.055, wallT+0.04)
	b.steelYellow.addBox(tankCX-tankW*0.5+wallT*0.5, tankY1+0.028, tankCZ, wallT+0.04, 0.055, tankD)
	b.steelYellow.addBox(tankCX+tankW*0.5-wallT*0.5, tankY1+0.028, tankCZ, wallT+0.04, 0.055, tankD)

	// Translucent turquoise water volume.
	waterY := tankY0 + tankH*0.80
	b.water.addWaterVolume(
		tankCX-tankW*0.5+wallT+0.01,
		tankCX+tankW*0.5-wallT-0.01,
		tankCZ-tankD*0.5+wallT+0.01,
		tankCZ+tankD*0.5-wallT-0.01,
		tankY0+wallT+0.01,
		waterY,
		10, 8,
		opts.Dropped,
		b.rng,
	)

	// 3. Clear acrylic splash guards flanking the tank opening.
	guardH := (H - tankY1) * 0.42
	for _, sx := range []float64{-1, 1} {
		gx := tankCX + sx*(tankW*0.5+0.03)
		b.acrylic.addBox(gx, tankY1+guardH*0.5, tankCZ+tankD*0.18, 0.022, guardH, tankD*0.64)
		b.chrome.addBox(gx, tankY1+guardH+0.015, tankCZ+tankD*0.18, 0.035, 0.03, tankD*0.66)
	}
	// Low front lip splash shield above window.
	b.acrylic.addBox(tankCX, tankY1+0.16, tankCZ+tankD*0.5-0.02, tankW*0.92, 0.24, 0.022)

	// 4. Hinged drop-seat bench.
	seatY := tankY1 + 0.20
	seatW := tankW * 0.46
	seatD := tankD * 0.34
	seatHingeZ := tankCZ - tankD*0.5 + wallT + 0.06
	mdktAddDropSeat(b, b.steelRed, b.white, tankCX, seatY, seatHingeZ, seatW, seatD, 0.055, opts.Dropped)

	// 5. Coastal white-painted wire-mesh backstop cage.
	cageTopY := H * 0.78
	lx := tankCX - tankW*0.5 + 0.03
	rx := tankCX + tankW*0.5 - 0.03
	bz := tankCZ - tankD*0.5 + 0.03
	fz := tankCZ + tankD*0.5 - 0.03
	for _, px := range []float64{lx, rx} {
		b.white.addCylinderAlong(mdktVec3(px, tankY1, bz), mdktVec3(px, cageTopY, bz), 0.026, 0.026, 10, true, true)
		b.white.addCylinderAlong(mdktVec3(px, tankY1, fz), mdktVec3(px, cageTopY, fz), 0.026, 0.026, 10, true, true)
	}
	mdktAddWireMeshPanel(b.chrome, lx+0.02, bz+0.02, rx-0.02, bz+0.02, tankY1+0.06, cageTopY-0.04, 0, 10, 6, 0.007)
	mdktAddWireMeshPanel(b.chrome, lx+0.02, bz+0.02, lx+0.02, fz-0.02, tankY1+0.06, cageTopY-0.04, 1, 6, 6, 0.007)
	mdktAddWireMeshPanel(b.chrome, rx-0.02, bz+0.02, rx-0.02, fz-0.02, tankY1+0.06, cageTopY-0.04, 1, 6, 6, 0.007)

	// 6. Glowing boardwalk carnival marquee bulb arch spanning the full booth width.
	archL := -W * 0.46
	archR := W * 0.46
	archZ := tankCZ + tankD*0.5 + 0.04
	colTopY := H * 0.72
	// Side marquee columns with vertical rows of glowing bulbs.
	for _, px := range []float64{archL, archR} {
		b.steelRed.addBox(px, deckH+(colTopY-deckH)*0.5, archZ, 0.14, colTopY-deckH, 0.14)
		b.steelYellow.addBox(px, deckH+(colTopY-deckH)*0.5, archZ+0.075, 0.10, colTopY-deckH-0.08, 0.02)
		for k := 0; k < 5; k++ {
			by := deckH + 0.25 + (colTopY-deckH-0.45)*float64(k)/4.0
			b.bulbWarm.addSphere(px, by, archZ+0.098, 0.032, 8, 10)
		}
	}

	// Semicircular / elliptical marquee arch header with glowing bulbs.
	archRX := (archR - archL) * 0.5
	archRY := H - colTopY - 0.08
	archSegs := 14
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		am := (a0 + a1) * 0.5
		p0 := mdktVec3(-math.Cos(a0)*archRX, colTopY+math.Sin(a0)*archRY, archZ)
		p1 := mdktVec3(-math.Cos(a1)*archRX, colTopY+math.Sin(a1)*archRY, archZ)
		segDir := mdktNormalize(mdktSub(p1, p0))
		segLen := math.Sqrt(float64((p1.X-p0.X)*(p1.X-p0.X) + (p1.Y-p0.Y)*(p1.Y-p0.Y)))
		segW := math3d.Vec3{X: 0, Y: 0, Z: 1}
		segV := mdktNormalize(mdktCross(segW, segDir))
		segC := mdktScale(mdktAdd(p0, p1), 0.5)

		mat := b.steelRed
		if i%2 == 1 {
			mat = b.steelYellow
		}
		mat.addOrientedBox(segC, segDir, segV, segW, segLen+0.02, 0.18, 0.14)
		// Glowing marquee bulb centered on each arch segment.
		bx := -math.Cos(am) * archRX
		by := colTopY + math.Sin(am)*archRY
		b.bulbWarm.addSphere(bx, by, archZ+0.095, 0.036, 8, 10)
	}

	// 7. Clown / star target paddle on the +X lever arm.
	targetX := tankCX + tankW*0.5 + W*0.17
	targetY := tankY1 + (colTopY-tankY1)*0.44
	targetZ := tankCZ + tankD*0.14
	if opts.Dropped {
		targetZ -= 0.10
	}

	stanchionX := tankCX + tankW*0.5 + W*0.11
	b.white.addBox(stanchionX, deckH+(seatY-deckH)*0.5, tankCZ, 0.08, seatY-deckH, 0.08)
	b.steelYellow.addBox(stanchionX, seatY, tankCZ, 0.14, 0.15, 0.14)
	b.chrome.addCylinderAlong(
		mdktVec3(tankCX+seatW*0.5+0.03, seatY-0.02, seatHingeZ+seatD*0.35),
		mdktVec3(stanchionX, seatY, tankCZ),
		0.016, 0.016, 8, true, true,
	)
	b.chrome.addCylinderAlong(
		mdktVec3(stanchionX, seatY, tankCZ),
		mdktVec3(targetX, targetY, targetZ-0.05),
		0.022, 0.018, 10, true, true,
	)

	tilt := 0.0
	if opts.Dropped {
		tilt = -18.0 * math.Pi / 180.0
	}
	tU := math3d.Vec3{X: 1, Y: 0, Z: 0}
	tV := math3d.Vec3{X: 0, Y: float32(math.Cos(tilt)), Z: float32(-math.Sin(tilt))}
	tW := math3d.Vec3{X: 0, Y: float32(math.Sin(tilt)), Z: float32(math.Cos(tilt))}
	tR := math.Min(W*0.12, 0.35)
	tCenter := mdktVec3(targetX, targetY, targetZ)

	// 8-point yellow star backing behind the clown target face.
	b.steelYellow.addStarPad(mdktAdd(tCenter, mdktScale(tW, -0.022)), tU, tV, tW, 8, tR*0.72, tR*1.16, 0.026)
	// Red outer ring + white clown face disc.
	b.steelRed.addRingDisc(tCenter, tU, tV, tW, tR*0.68, tR*0.86, 0.030, 24)
	b.white.addRingDisc(tCenter, tU, tV, tW, 0, tR*0.68, 0.032, 24)
	// Clown eyes (blue steel buttons) and bright 3D coral-red nose sphere.
	eyeOffX := tR * 0.24
	eyeOffY := tR * 0.20
	for _, sx := range []float64{-1, 1} {
		ep := mdktAdd(tCenter, mdktAdd(mdktAdd(mdktScale(tU, sx*eyeOffX), mdktScale(tV, eyeOffY)), mdktScale(tW, 0.02)))
		b.steelBlue.addSphere(float64(ep.X), float64(ep.Y), float64(ep.Z), tR*0.10, 6, 8)
	}
	noseP := mdktAdd(tCenter, mdktScale(tW, 0.036))
	b.clownAccent.addSphere(float64(noseP.X), float64(noseP.Y), float64(noseP.Z), tR*0.18, 8, 10)

	// 8. Seaside ball bucket resting on the front-right boardwalk deck.
	mdktAddBallBucket(b, b.steelRed, targetX+0.02, deckH, tankCZ+tankD*0.42, 0.13, 0.17, 0.30)
}
