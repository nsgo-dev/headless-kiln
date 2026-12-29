package meshmi

import (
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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mmcsPresetVintage   = "vintage"
	mmcsPresetBoom      = "boom"
	mmcsPresetStudio    = "studio"
	mmcsPresetBroadcast = "broadcast"
	mmcsPresetOverhead  = "overhead"
	mmcsPresetBoxing    = "boxing"

	mmcsFinishChrome = "chrome"
	mmcsFinishBlack  = "black"
	mmcsFinishGold   = "gold"
	mmcsFinishBrass  = "brass"
	mmcsFinishRetro  = "retro"

	mmcsMinScale = 0.05
	mmcsMaxScale = 20.0
	mmcsEps      = 1e-12
)

var MeshmicstandCommand = &clikit.Command{
	Name:    "meshmicstand",
	Summary: "Generate procedural stage, studio, broadcast, overhead, and boxing microphone stand GLBs",
	Define:  mmcsDefine,
}

type mmcsOptions struct {
	Preset    string
	Scale     float64
	PopFilter bool
	Cable     bool
	Finish    string
	Seed      int64
}

type mmcsReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	PopFilter bool       `json:"popFilter"`
	Cable     bool       `json:"cable"`
	Finish    string     `json:"finish"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmcsResult struct {
	clikit.Result
	mmcsReport
}

func mmcsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath   string
		preset    string
		scale     float64
		popFilter bool
		cable     bool
		finish    string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mmcsPresetVintage, "microphone stand `style`: vintage, boom, studio, broadcast, overhead, or boxing")
	fs.Float64Var(&scale, "scale", 1.0, "uniform `scale` factor (0.05..20.0)")
	fs.BoolVar(&popFilter, "popfilter", false, "include gooseneck circular mesh pop filter")
	fs.BoolVar(&cable, "cable", true, "include coiled XLR microphone cable at base")
	fs.StringVar(&finish, "finish", mmcsFinishChrome, "hardware `finish`: chrome, black, gold, brass, or retro")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed` for subtle cable and angle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh micstand takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh micstand needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mmcsValidPreset(preset) {
			return clikit.Usagef("-style must be vintage, boom, studio, broadcast, overhead, or boxing, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mmcsMinScale || scale > mmcsMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.2f, %.1f], got %v", mmcsMinScale, mmcsMaxScale, scale)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if !mmcsValidFinish(finish) {
			return clikit.Usagef("-finish must be chrome, black, gold, brass, or retro, got %q", finish)
		}

		opts := mmcsOptions{
			Preset:    preset,
			Scale:     scale,
			PopFilter: popFilter,
			Cable:     cable,
			Finish:    finish,
			Seed:      seed,
		}

		rep, err := mmcsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmcsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmicstand"},
			mmcsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, popfilter=%t, cable=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.PopFilter, rep.Cable,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmcsValidPreset(p string) bool {
	switch p {
	case mmcsPresetVintage, mmcsPresetBoom, mmcsPresetStudio, mmcsPresetBroadcast, mmcsPresetOverhead, mmcsPresetBoxing:
		return true
	default:
		return false
	}
}

func mmcsValidFinish(f string) bool {
	switch f {
	case mmcsFinishChrome, mmcsFinishBlack, mmcsFinishGold, mmcsFinishBrass, mmcsFinishRetro:
		return true
	default:
		return false
	}
}

type mmcsVec3 struct {
	x, y, z float64
}

func (v mmcsVec3) add(o mmcsVec3) mmcsVec3  { return mmcsVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mmcsVec3) sub(o mmcsVec3) mmcsVec3  { return mmcsVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mmcsVec3) scale(s float64) mmcsVec3 { return mmcsVec3{v.x * s, v.y * s, v.z * s} }
func (v mmcsVec3) dot(o mmcsVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mmcsVec3) cross(o mmcsVec3) mmcsVec3 {
	return mmcsVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}
func (v mmcsVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mmcsVec3) norm() mmcsVec3 {
	l := v.len()
	if l < mmcsEps {
		return mmcsVec3{0, 1, 0}
	}
	return mmcsVec3{v.x / l, v.y / l, v.z / l}
}

type mmcsMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mmcsMeshBuf) addVertex(p, n mmcsVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	nn := n.norm()
	b.normals = append(b.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mmcsMeshBuf) addQuad(p0, p1, p2, p3 mmcsVec3) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.len() < mmcsEps {
		n = p2.sub(p0).cross(p3.sub(p0))
	}
	if n.len() < mmcsEps {
		return
	}
	nn := n.norm()
	i0 := b.addVertex(p0, nn, 0, 0)
	i1 := b.addVertex(p1, nn, 1, 0)
	i2 := b.addVertex(p2, nn, 1, 1)
	i3 := b.addVertex(p3, nn, 0, 1)
	b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
}

func (b *mmcsMeshBuf) addBox(c mmcsVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := c.x-hx, c.x+hx
	y0, y1 := c.y-hy, c.y+hy
	z0, z1 := c.z-hz, c.z+hz

	b.addQuad(mmcsVec3{x0, y0, z1}, mmcsVec3{x1, y0, z1}, mmcsVec3{x1, y1, z1}, mmcsVec3{x0, y1, z1})
	b.addQuad(mmcsVec3{x1, y0, z0}, mmcsVec3{x0, y0, z0}, mmcsVec3{x0, y1, z0}, mmcsVec3{x1, y1, z0})
	b.addQuad(mmcsVec3{x1, y0, z1}, mmcsVec3{x1, y0, z0}, mmcsVec3{x1, y1, z0}, mmcsVec3{x1, y1, z1})
	b.addQuad(mmcsVec3{x0, y0, z0}, mmcsVec3{x0, y0, z1}, mmcsVec3{x0, y1, z1}, mmcsVec3{x0, y1, z0})
	b.addQuad(mmcsVec3{x0, y1, z1}, mmcsVec3{x1, y1, z1}, mmcsVec3{x1, y1, z0}, mmcsVec3{x0, y1, z0})
	b.addQuad(mmcsVec3{x0, y0, z0}, mmcsVec3{x1, y0, z0}, mmcsVec3{x1, y0, z1}, mmcsVec3{x0, y0, z1})
}

func (b *mmcsMeshBuf) addOrientedBox(c, ux, uy, uz mmcsVec3, sx, sy, sz float64) {
	ux = ux.norm()
	uy = uy.norm()
	uz = uz.norm()
	hx := ux.scale(sx * 0.5)
	hy := uy.scale(sy * 0.5)
	hz := uz.scale(sz * 0.5)

	p := func(ax, ay, az float64) mmcsVec3 {
		return c.add(hx.scale(ax)).add(hy.scale(ay)).add(hz.scale(az))
	}

	b.addQuad(p(-1, -1, 1), p(1, -1, 1), p(1, 1, 1), p(-1, 1, 1))
	b.addQuad(p(1, -1, -1), p(-1, -1, -1), p(-1, 1, -1), p(1, 1, -1))
	b.addQuad(p(1, -1, 1), p(1, -1, -1), p(1, 1, -1), p(1, 1, 1))
	b.addQuad(p(-1, -1, -1), p(-1, -1, 1), p(-1, 1, 1), p(-1, 1, -1))
	b.addQuad(p(-1, 1, 1), p(1, 1, 1), p(1, 1, -1), p(-1, 1, -1))
	b.addQuad(p(-1, -1, -1), p(1, -1, -1), p(1, -1, 1), p(-1, -1, 1))
}

func mmcsOrthoBasis(dir mmcsVec3) (mmcsVec3, mmcsVec3) {
	d := dir.norm()
	ref := mmcsVec3{0, 0, 1}
	if math.Abs(d.dot(ref)) > 0.9 {
		ref = mmcsVec3{1, 0, 0}
	}
	u := d.cross(ref).norm()
	v := d.cross(u).norm()
	return u, v
}

func (b *mmcsMeshBuf) addCylinder(a, end mmcsVec3, rA, rB float64, segs int, capEnds bool) {
	axis := end.sub(a)
	length := axis.len()
	if length < mmcsEps || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	uAxis, vAxis := mmcsOrthoBasis(dir)

	ringA := make([]mmcsVec3, segs)
	ringB := make([]mmcsVec3, segs)
	norms := make([]mmcsVec3, segs)
	slope := (rA - rB) / length
	for i := range segs {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		cs, sn := math.Cos(ang), math.Sin(ang)
		radDir := uAxis.scale(cs).add(vAxis.scale(sn))
		ringA[i] = a.add(radDir.scale(rA))
		ringB[i] = end.add(radDir.scale(rB))
		norms[i] = radDir.add(dir.scale(slope)).norm()
	}

	for i := range segs {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i0 := b.addVertex(ringA[i], norms[i], u0, 0)
		i1 := b.addVertex(ringA[j], norms[j], u1, 0)
		i2 := b.addVertex(ringB[j], norms[j], u1, 1)
		i3 := b.addVertex(ringB[i], norms[i], u0, 1)
		b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
	}

	if capEnds {
		if rA > mmcsEps {
			negDir := dir.scale(-1)
			cA := b.addVertex(a, negDir, 0.5, 0.5)
			capA := make([]uint32, segs)
			for i := range segs {
				ang := 2.0 * math.Pi * float64(i) / float64(segs)
				capA[i] = b.addVertex(ringA[i], negDir, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
			}
			for i := range segs {
				j := (i + 1) % segs
				b.indices = append(b.indices, cA, capA[j], capA[i])
			}
		}
		if rB > mmcsEps {
			cB := b.addVertex(end, dir, 0.5, 0.5)
			capB := make([]uint32, segs)
			for i := range segs {
				ang := 2.0 * math.Pi * float64(i) / float64(segs)
				capB[i] = b.addVertex(ringB[i], dir, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
			}
			for i := range segs {
				j := (i + 1) % segs
				b.indices = append(b.indices, cB, capB[i], capB[j])
			}
		}
	}
}

func (b *mmcsMeshBuf) addEllipsoid(c mmcsVec3, rx, ry, rz float64, rings, segs int) {
	if rings < 4 || segs < 6 || rx < mmcsEps || ry < mmcsEps || rz < mmcsEps {
		return
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := math.Pi * v
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := 2.0 * math.Pi * u
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			p := mmcsVec3{c.x + rx*nx, c.y + ry*ny, c.z + rz*nz}
			n := mmcsVec3{nx / rx, ny / ry, nz / rz}.norm()
			row[s] = b.addVertex(p, n, u, v)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			d := grid[r][s+1]
			cIdx := grid[r+1][s+1]
			bIdx := grid[r+1][s]
			if r > 0 {
				b.indices = append(b.indices, a, d, bIdx)
			}
			if r < rings-1 {
				b.indices = append(b.indices, d, cIdx, bIdx)
			}
		}
	}
}

func (b *mmcsMeshBuf) addTorus(c, axis mmcsVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR < mmcsEps || minorR < mmcsEps {
		return
	}
	a := axis.norm()
	uAxis, vAxis := mmcsOrthoBasis(a)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * u
		radDir := uAxis.scale(math.Cos(theta)).add(vAxis.scale(math.Sin(theta)))
		ringCenter := c.add(radDir.scale(majorR))
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * v
			n := radDir.scale(math.Cos(phi)).add(a.scale(math.Sin(phi))).norm()
			p := ringCenter.add(n.scale(minorR))
			row[j] = b.addVertex(p, n, u, v)
		}
		grid[i] = row
	}

	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i0 := grid[i][j]
			i1 := grid[i+1][j]
			i2 := grid[i+1][j+1]
			i3 := grid[i][j+1]
			b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
		}
	}
}

func (b *mmcsMeshBuf) addTubePath(pts []mmcsVec3, radius float64, segs int, capEnds bool) {
	if len(pts) < 2 || radius < mmcsEps || segs < 4 {
		return
	}
	nPts := len(pts)
	tangents := make([]mmcsVec3, nPts)
	for i := range nPts {
		var t mmcsVec3
		switch {
		case i == 0:
			t = pts[1].sub(pts[0])
		case i == nPts-1:
			t = pts[nPts-1].sub(pts[nPts-2])
		default:
			t = pts[i+1].sub(pts[i-1])
		}
		tangents[i] = t.norm()
	}

	uVec, vVec := mmcsOrthoBasis(tangents[0])
	rings := make([][]uint32, nPts)
	ringPos := make([][]mmcsVec3, nPts)
	for i := range nPts {
		if i > 0 {
			// Parallel-transport frame to prevent twisting along curves.
			t := tangents[i]
			uProj := uVec.sub(t.scale(uVec.dot(t)))
			if uProj.len() < 1e-6 {
				uVec, vVec = mmcsOrthoBasis(t)
			} else {
				uVec = uProj.norm()
				vVec = t.cross(uVec).norm()
			}
		}
		vCoord := float64(i) / float64(nPts-1)
		row := make([]uint32, segs+1)
		posRow := make([]mmcsVec3, segs)
		for s := 0; s <= segs; s++ {
			uCoord := float64(s) / float64(segs)
			ang := 2.0 * math.Pi * uCoord
			n := uVec.scale(math.Cos(ang)).add(vVec.scale(math.Sin(ang))).norm()
			p := pts[i].add(n.scale(radius))
			row[s] = b.addVertex(p, n, uCoord, vCoord)
			if s < segs {
				posRow[s] = p
			}
		}
		rings[i] = row
		ringPos[i] = posRow
	}

	for i := 0; i < nPts-1; i++ {
		for s := 0; s < segs; s++ {
			i0 := rings[i][s]
			i1 := rings[i][s+1]
			i2 := rings[i+1][s+1]
			i3 := rings[i+1][s]
			b.indices = append(b.indices, i0, i1, i2, i0, i2, i3)
		}
	}

	if capEnds {
		startN := tangents[0].scale(-1)
		cStart := b.addVertex(pts[0], startN, 0.5, 0.5)
		capStart := make([]uint32, segs)
		for s := range segs {
			capStart[s] = b.addVertex(ringPos[0][s], startN, 0.5, 0.5)
		}
		for s := range segs {
			next := (s + 1) % segs
			b.indices = append(b.indices, cStart, capStart[next], capStart[s])
		}

		endN := tangents[nPts-1]
		cEnd := b.addVertex(pts[nPts-1], endN, 0.5, 0.5)
		capEnd := make([]uint32, segs)
		for s := range segs {
			capEnd[s] = b.addVertex(ringPos[nPts-1][s], endN, 0.5, 0.5)
		}
		for s := range segs {
			next := (s + 1) % segs
			b.indices = append(b.indices, cEnd, capEnd[s], capEnd[next])
		}
	}
}

// addCurvedPanel builds a thick vertical cylindrical arc centered at (cx, yMid, cz)
// spanning angles [angStart, angEnd] around +Y (0 = +Z, +pi/2 = +X).
func (b *mmcsMeshBuf) addCurvedPanel(cx, yBot, yTop, cz, innerR, outerR, angStart, angEnd float64, segs int) {
	if segs < 4 || yTop <= yBot || outerR <= innerR {
		return
	}
	inBot := make([]mmcsVec3, segs+1)
	inTop := make([]mmcsVec3, segs+1)
	outBot := make([]mmcsVec3, segs+1)
	outTop := make([]mmcsVec3, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := angStart + (angEnd-angStart)*t
		sx, sz := math.Sin(ang), math.Cos(ang)
		inBot[i] = mmcsVec3{cx + innerR*sx, yBot, cz + innerR*sz}
		inTop[i] = mmcsVec3{cx + innerR*sx, yTop, cz + innerR*sz}
		outBot[i] = mmcsVec3{cx + outerR*sx, yBot, cz + outerR*sz}
		outTop[i] = mmcsVec3{cx + outerR*sx, yTop, cz + outerR*sz}
	}

	for i := 0; i < segs; i++ {
		// Outer face
		b.addQuad(outBot[i], outBot[i+1], outTop[i+1], outTop[i])
		// Inner face
		b.addQuad(inBot[i+1], inBot[i], inTop[i], inTop[i+1])
		// Top rim
		b.addQuad(inTop[i], outTop[i], outTop[i+1], inTop[i+1])
		// Bottom rim
		b.addQuad(outBot[i], inBot[i], inBot[i+1], outBot[i+1])
	}
	// Side caps
	b.addQuad(inBot[0], outBot[0], outTop[0], inTop[0])
	b.addQuad(outBot[segs], inBot[segs], inTop[segs], outTop[segs])
}

func (b *mmcsMeshBuf) scaleAndTranslate(s float64, offset mmcsVec3) {
	for i, p := range b.positions {
		b.positions[i] = math3d.Vec3{
			X: float32(float64(p.X)*s + offset.x),
			Y: float32(float64(p.Y)*s + offset.y),
			Z: float32(float64(p.Z)*s + offset.z),
		}
	}
}

func (b *mmcsMeshBuf) mesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   authorwinding.FaceOutward(b.positions, b.normals, b.indices),
	})
}

type mmcsBuilders struct {
	tube   mmcsMeshBuf
	base   mmcsMeshBuf
	grille mmcsMeshBuf
	foam   mmcsMeshBuf
	cable  mmcsMeshBuf
	shield mmcsMeshBuf
}

func (bs *mmcsBuilders) allBufs() []*mmcsMeshBuf {
	return []*mmcsMeshBuf{
		&bs.tube,
		&bs.base,
		&bs.grille,
		&bs.foam,
		&bs.cable,
		&bs.shield,
	}
}

// mmcsBuildRoundBase adds a weighted cast-iron round stage base with rubber foot ring.
func mmcsBuildRoundBase(bs *mmcsBuilders, radius, height float64) {
	// Rubber anti-slip ring on y=0.
	bs.foam.addCylinder(mmcsVec3{0, 0, 0}, mmcsVec3{0, 0.006, 0}, radius*0.98, radius*0.99, 28, true)
	// Weighted domed cast-iron base tiers.
	bs.base.addCylinder(mmcsVec3{0, 0.006, 0}, mmcsVec3{0, height * 0.45, 0}, radius, radius*0.95, 28, true)
	bs.base.addCylinder(mmcsVec3{0, height * 0.45, 0}, mmcsVec3{0, height * 0.82, 0}, radius*0.95, radius*0.62, 28, true)
	bs.base.addCylinder(mmcsVec3{0, height * 0.82, 0}, mmcsVec3{0, height, 0}, radius*0.62, radius*0.26, 28, true)
	// Center chrome ferrule collar.
	bs.tube.addCylinder(mmcsVec3{0, height, 0}, mmcsVec3{0, height + 0.032, 0}, 0.022, 0.017, 18, true)
}

// mmcsBuildTripodBase adds a folding 3-leg stage or studio tripod base grounded on y=0.
func mmcsBuildTripodBase(bs *mmcsBuilders, legSpan, hubY, legRadius float64, yawOffset float64) {
	// Central die-cast hub.
	bs.base.addCylinder(mmcsVec3{0, hubY - 0.035, 0}, mmcsVec3{0, hubY + 0.055, 0}, 0.030, 0.026, 18, true)
	// Locking thumbscrew on hub.
	bs.foam.addCylinder(mmcsVec3{0.026, hubY + 0.015, 0}, mmcsVec3{0.062, hubY + 0.015, 0}, 0.011, 0.011, 12, true)
	// Bottom rubber bumper on center post.
	bs.foam.addCylinder(mmcsVec3{0, hubY - 0.050, 0}, mmcsVec3{0, hubY - 0.035, 0}, 0.016, 0.018, 14, true)

	for i := range 3 {
		ang := yawOffset + float64(i)*2.0*math.Pi/3.0
		dx, dz := math.Sin(ang), math.Cos(ang)
		footCenter := mmcsVec3{dx * legSpan, 0.014, dz * legSpan}
		hubAttach := mmcsVec3{dx * 0.022, hubY + 0.012, dz * 0.022}
		// Main tubular leg.
		bs.tube.addCylinder(hubAttach, footCenter, legRadius, legRadius, 12, true)
		// Hinged collar brace from lower hub to mid-leg.
		braceStart := mmcsVec3{dx * 0.018, hubY - 0.022, dz * 0.018}
		braceEnd := hubAttach.add(footCenter.sub(hubAttach).scale(0.42))
		bs.base.addCylinder(braceStart, braceEnd, legRadius*0.65, legRadius*0.65, 10, true)
		// Rubber end-cap foot grounded at y=0.
		bs.foam.addCylinder(
			mmcsVec3{dx * legSpan, 0.0, dz * legSpan},
			mmcsVec3{dx * (legSpan + 0.018), 0.024, dz * (legSpan + 0.018)},
			legRadius*1.45, legRadius*1.35, 12, true,
		)
	}
}

// mmcsBuildVerticalShaft builds a two-stage telescoping vertical mic stand shaft with clutch collar.
func mmcsBuildVerticalShaft(bs *mmcsBuilders, yStart, yClutch, yTop, lowerR, upperR float64) {
	bs.tube.addCylinder(mmcsVec3{0, yStart, 0}, mmcsVec3{0, yClutch, 0}, lowerR, lowerR, 16, true)
	// Twist clutch sleeve.
	bs.foam.addCylinder(mmcsVec3{0, yClutch - 0.030, 0}, mmcsVec3{0, yClutch + 0.042, 0}, lowerR*1.65, lowerR*1.55, 16, true)
	bs.tube.addCylinder(mmcsVec3{0, yClutch + 0.042, 0}, mmcsVec3{0, yClutch + 0.056, 0}, lowerR*1.35, upperR*1.25, 16, true)
	// Upper telescoping tube.
	bs.tube.addCylinder(mmcsVec3{0, yClutch + 0.056, 0}, mmcsVec3{0, yTop, 0}, upperR, upperR, 16, true)
}

// mmcsBuildCoiledFloorCable adds a coiled XLR cable loop resting on y=0 and rising to xlrEnd.
func mmcsBuildCoiledFloorCable(bs *mmcsBuilders, xlrEnd, dropAnchor mmcsVec3, coilCenter mmcsVec3, coilR float64, rng *rand.Rand) {
	phase := rng.Float64() * 2.0 * math.Pi
	cableR := 0.0042

	// Floor coil (2.25 neat loops on y = cableR).
	coilPts := make([]mmcsVec3, 0, 56)
	const coilSteps = 54
	for i := range coilSteps {
		t := float64(i) / float64(coilSteps-1)
		ang := phase + t*2.25*2.0*math.Pi
		r := coilR * (0.82 + 0.24*t)
		y := cableR + 0.002*math.Max(0, t-0.55)
		coilPts = append(coilPts, mmcsVec3{
			coilCenter.x + r*math.Cos(ang),
			y,
			coilCenter.z + r*math.Sin(ang),
		})
	}
	bs.cable.addTubePath(coilPts, cableR, 8, true)

	// Lead from outer coil end up to dropAnchor and into xlrEnd.
	startPt := coilPts[len(coilPts)-1]
	midLow := mmcsVec3{
		(startPt.x + dropAnchor.x) * 0.5,
		math.Max(0.08, dropAnchor.y*0.35),
		(startPt.z + dropAnchor.z) * 0.5,
	}
	midHigh := mmcsVec3{
		(dropAnchor.x + xlrEnd.x) * 0.5,
		math.Min(dropAnchor.y, xlrEnd.y) - 0.06,
		(dropAnchor.z + xlrEnd.z) * 0.5,
	}
	leadPts := mmcsSampleCatmull([]mmcsVec3{startPt, midLow, dropAnchor, midHigh, xlrEnd}, 24)
	bs.cable.addTubePath(leadPts, cableR, 8, true)

	// XLR plug connector boot at xlrEnd.
	plugDir := xlrEnd.sub(midHigh).norm()
	bs.base.addCylinder(xlrEnd.sub(plugDir.scale(0.036)), xlrEnd, 0.0095, 0.0095, 12, true)
	bs.foam.addCylinder(xlrEnd.sub(plugDir.scale(0.052)), xlrEnd.sub(plugDir.scale(0.036)), 0.0072, 0.0092, 10, true)
}

func mmcsSampleCatmull(ctrl []mmcsVec3, samples int) []mmcsVec3 {
	if len(ctrl) < 2 || samples < 2 {
		return ctrl
	}
	out := make([]mmcsVec3, 0, samples)
	segs := len(ctrl) - 1
	for i := range samples {
		u := float64(i) / float64(samples-1) * float64(segs)
		seg := int(math.Floor(u))
		if seg >= segs {
			seg = segs - 1
		}
		t := u - float64(seg)
		p0 := ctrl[max(0, seg-1)]
		p1 := ctrl[seg]
		p2 := ctrl[min(len(ctrl)-1, seg+1)]
		p3 := ctrl[min(len(ctrl)-1, seg+2)]
		out = append(out, mmcsCatmullPoint(p0, p1, p2, p3, t))
	}
	return out
}

func mmcsCatmullPoint(p0, p1, p2, p3 mmcsVec3, t float64) mmcsVec3 {
	t2 := t * t
	t3 := t2 * t
	eval := func(a, b, c, d float64) float64 {
		return 0.5 * ((2 * b) +
			(-a+c)*t +
			(2*a-5*b+4*c-d)*t2 +
			(-a+3*b-3*c+d)*t3)
	}
	return mmcsVec3{
		x: eval(p0.x, p1.x, p2.x, p3.x),
		y: eval(p0.y, p1.y, p2.y, p3.y),
		z: eval(p0.z, p1.z, p2.z, p3.z),
	}
}

// mmcsBuildPopFilter attaches a gooseneck circular mesh pop filter from clampPos to face front of micPos.
func mmcsBuildPopFilter(bs *mmcsBuilders, clampPos, micPos, forward mmcsVec3) {
	fwd := forward.norm()
	right := mmcsVec3{0, 1, 0}.cross(fwd)
	if right.len() < 1e-4 {
		right = mmcsVec3{1, 0, 0}
	} else {
		right = right.norm()
	}

	// Clamp block on stand shaft or boom.
	bs.base.addBox(clampPos, 0.036, 0.030, 0.036)
	bs.foam.addCylinder(clampPos.add(right.scale(0.018)), clampPos.add(right.scale(0.044)), 0.008, 0.008, 10, true)

	// Target center of circular pop filter disc in front of the mic capsule.
	screenCenter := micPos.add(fwd.scale(0.115))
	screenR := 0.072

	// Curved gooseneck from clampPos sweeping around to bottom of filter ring.
	ringBottom := screenCenter.add(mmcsVec3{0, -screenR, 0})
	mid1 := clampPos.add(right.scale(0.085)).add(fwd.scale(0.04)).add(mmcsVec3{0, (ringBottom.y - clampPos.y) * 0.45, 0})
	mid2 := screenCenter.add(right.scale(0.065)).add(mmcsVec3{0, -screenR * 1.15, 0})
	goosePts := mmcsSampleCatmull([]mmcsVec3{clampPos, mid1, mid2, ringBottom}, 18)
	bs.tube.addTubePath(goosePts, 0.0055, 10, true)

	// Circular frame ring (matte rubberized plastic) and taut acoustic mesh disc.
	bs.foam.addTorus(screenCenter, fwd, screenR, 0.006, 28, 10)
	bs.shield.addCylinder(
		screenCenter.sub(fwd.scale(0.002)),
		screenCenter.add(fwd.scale(0.002)),
		screenR-0.003, screenR-0.003, 28, true,
	)
}

// mmcsBuildVintage builds a 1950s chrome jazz/Elvis Shure-55 ribbed microphone on a round-base straight stand.
func mmcsBuildVintage(bs *mmcsBuilders, opts mmcsOptions, rng *rand.Rand) {
	mmcsBuildRoundBase(bs, 0.148, 0.046)
	mmcsBuildVerticalShaft(bs, 0.078, 0.94, 1.47, 0.013, 0.0095)

	// Swivel yoke mount at top of shaft.
	yokeY := 1.47
	bs.tube.addCylinder(mmcsVec3{0, yokeY, 0}, mmcsVec3{0, yokeY + 0.036, 0}, 0.014, 0.016, 16, true)
	bs.base.addCylinder(mmcsVec3{-0.022, yokeY + 0.038, 0}, mmcsVec3{0.022, yokeY + 0.038, 0}, 0.011, 0.011, 14, true)
	bs.foam.addCylinder(mmcsVec3{0.022, yokeY + 0.038, 0}, mmcsVec3{0.034, yokeY + 0.038, 0}, 0.009, 0.009, 12, true)

	// Iconic Shure-55 ribbed chrome dynamic head centered around y = 1.565.
	micC := mmcsVec3{0, 1.568, 0}
	// Dark inner acoustic cloth core.
	bs.foam.addEllipsoid(micC, 0.027, 0.044, 0.032, 12, 18)
	// Stacked horizontal chrome ribbed louvers.
	const numRibs = 9
	for i := range numRibs {
		t := float64(i)/float64(numRibs-1)*2.0 - 1.0 // -1..1
		ry := micC.y + t*0.040
		profile := math.Sqrt(math.Max(0.18, 1.0-t*t*0.86))
		bs.grille.addEllipsoid(mmcsVec3{0, ry, 0}, 0.034*profile, 0.0036, 0.040*profile, 6, 18)
	}
	// Center vertical chrome spine and side ribs framing the louvers.
	bs.tube.addBox(mmcsVec3{0, micC.y, 0.037}, 0.011, 0.088, 0.008)
	bs.tube.addBox(mmcsVec3{0, micC.y, -0.037}, 0.011, 0.088, 0.008)
	bs.tube.addEllipsoid(mmcsVec3{0, micC.y + 0.046, 0}, 0.024, 0.014, 0.028, 8, 16)
	// Lower die-cast neck & vintage slide switch.
	bs.tube.addCylinder(mmcsVec3{0, yokeY + 0.038, 0}, mmcsVec3{0, micC.y - 0.038, 0}, 0.017, 0.024, 16, true)
	bs.base.addBox(mmcsVec3{0, micC.y - 0.028, 0.026}, 0.012, 0.018, 0.008)

	if opts.PopFilter {
		mmcsBuildPopFilter(bs, mmcsVec3{0, 1.36, 0}, micC, mmcsVec3{0, 0, 1})
	}
	if opts.Cable {
		xlrEnd := mmcsVec3{0, yokeY + 0.012, -0.018}
		dropAnchor := mmcsVec3{0.028, 0.68, -0.026}
		mmcsBuildCoiledFloorCable(bs, xlrEnd, dropAnchor, mmcsVec3{0.18, 0, -0.14}, 0.115, rng)
	}
}

// mmcsBuildBoom builds a concert stage folding tripod boom mic stand with counterweighted arm and SM58 vocal mic.
func mmcsBuildBoom(bs *mmcsBuilders, opts mmcsOptions, rng *rand.Rand) {
	yaw := (rng.Float64() - 0.5) * 0.25
	mmcsBuildTripodBase(bs, 0.34, 0.145, 0.0095, yaw)
	mmcsBuildVerticalShaft(bs, 0.14, 0.82, 1.28, 0.0115, 0.009)

	// Boom swivel clutch at top of vertical shaft.
	pivot := mmcsVec3{0, 1.28, 0}
	bs.base.addCylinder(pivot.add(mmcsVec3{-0.024, 0, 0}), pivot.add(mmcsVec3{0.024, 0, 0}), 0.018, 0.018, 14, true)
	bs.foam.addCylinder(pivot.add(mmcsVec3{0.024, 0, 0}), pivot.add(mmcsVec3{0.072, 0, 0}), 0.008, 0.010, 12, true)

	// Angled boom arm tilted ~23 degrees upward toward +Z.
	boomAngle := (23.0 + (rng.Float64()-0.5)*3.0) * math.Pi / 180.0
	boomDir := mmcsVec3{0, math.Sin(boomAngle), math.Cos(boomAngle)}.norm()
	boomRear := pivot.sub(boomDir.scale(0.28))
	boomTip := pivot.add(boomDir.scale(0.56))
	bs.tube.addCylinder(boomRear, boomTip, 0.0075, 0.0075, 14, true)

	// Cylindrical rear counterweight.
	bs.base.addCylinder(boomRear.sub(boomDir.scale(0.065)), boomRear.add(boomDir.scale(0.025)), 0.022, 0.022, 16, true)

	// Spring-loaded vocal mic clip & SM58 dynamic ball-grille microphone.
	micDir := mmcsVec3{0, 0.34, 0.94}.norm()
	micClipPos := boomTip.add(mmcsVec3{0, 0.032, 0})
	bs.tube.addCylinder(boomTip, micClipPos, 0.009, 0.009, 12, true)
	bs.foam.addCylinder(micClipPos.sub(micDir.scale(0.022)), micClipPos.add(micDir.scale(0.024)), 0.016, 0.017, 14, true)

	// SM58 tapered handle.
	micTail := micClipPos.sub(micDir.scale(0.088))
	micNeck := micClipPos.add(micDir.scale(0.068))
	bs.base.addCylinder(micTail, micNeck, 0.0115, 0.0165, 16, true)
	// Chrome waist ring.
	bs.tube.addCylinder(micNeck.sub(micDir.scale(0.008)), micNeck.add(micDir.scale(0.006)), 0.0172, 0.0178, 16, true)
	// Spherical wire-mesh ball grille with equatorial band and dark foam core.
	grilleCenter := micNeck.add(micDir.scale(0.026))
	bs.foam.addEllipsoid(grilleCenter, 0.022, 0.022, 0.022, 10, 14)
	bs.grille.addEllipsoid(grilleCenter, 0.0255, 0.0255, 0.0255, 12, 18)
	bs.tube.addTorus(grilleCenter, micDir, 0.0256, 0.0022, 20, 8)

	if opts.PopFilter {
		clampPos := pivot.add(boomDir.scale(0.36))
		mmcsBuildPopFilter(bs, clampPos, grilleCenter, micDir)
	}
	if opts.Cable {
		dropAnchor := mmcsVec3{0.024, 0.72, 0.04}
		mmcsBuildCoiledFloorCable(bs, micTail, dropAnchor, mmcsVec3{-0.18, 0, -0.15}, 0.125, rng)
	}
}

// mmcsBuildStudio builds a recording-studio large-diaphragm condenser mic in an elastic spider shock-mount
// on a heavy tripod stand with a curved acoustic reflection shield.
func mmcsBuildStudio(bs *mmcsBuilders, opts mmcsOptions, rng *rand.Rand) {
	yaw := (rng.Float64() - 0.5) * 0.2
	mmcsBuildTripodBase(bs, 0.36, 0.16, 0.0115, yaw)
	mmcsBuildVerticalShaft(bs, 0.15, 0.88, 1.38, 0.014, 0.011)

	// Top mounting bar supporting the curved reflection shield behind the mic and the shock-mount in front.
	barY := 1.38
	bs.base.addBox(mmcsVec3{0, barY, 0}, 0.042, 0.026, 0.19)
	// Shield rear mounting post.
	bs.tube.addCylinder(mmcsVec3{0, barY, -0.09}, mmcsVec3{0, barY + 0.14, -0.09}, 0.0085, 0.0085, 12, true)
	// Shock-mount stem.
	micMount := mmcsVec3{0, barY + 0.08, 0.055}
	bs.tube.addCylinder(mmcsVec3{0, barY, 0.055}, micMount, 0.0095, 0.0095, 14, true)

	// Curved semi-cylindrical acoustic reflection shield wrapping behind the mic (-Z side).
	shieldCenterZ := 0.055
	shieldYBot := barY + 0.01
	shieldYTop := barY + 0.31
	// Outer perforated metal backing shell.
	bs.tube.addCurvedPanel(0, shieldYBot, shieldYTop, shieldCenterZ, 0.178, 0.186, math.Pi*0.58, math.Pi*1.42, 18)
	// Inner acoustic foam layer.
	bs.shield.addCurvedPanel(0, shieldYBot+0.008, shieldYTop-0.008, shieldCenterZ, 0.150, 0.178, math.Pi*0.60, math.Pi*1.40, 18)
	// Vertical acoustic foam ribs along the inner arc for visual depth.
	const numWedges = 9
	for i := range numWedges {
		t := float64(i) / float64(numWedges-1)
		ang := math.Pi*0.64 + t*(math.Pi*0.72)
		sx, sz := math.Sin(ang), math.Cos(ang)
		wx := 0.144 * sx
		wz := shieldCenterZ + 0.144*sz
		bs.shield.addCylinder(mmcsVec3{wx, shieldYBot + 0.012, wz}, mmcsVec3{wx, shieldYTop - 0.012, wz}, 0.010, 0.010, 8, true)
	}

	// Elastic spider shock-mount rings and suspension cords.
	shockYBot := micMount.y + 0.020
	shockYTop := micMount.y + 0.095
	bs.base.addTorus(mmcsVec3{0, shockYBot, shieldCenterZ}, mmcsVec3{0, 1, 0}, 0.054, 0.0045, 24, 8)
	bs.base.addTorus(mmcsVec3{0, shockYTop, shieldCenterZ}, mmcsVec3{0, 1, 0}, 0.054, 0.0045, 24, 8)
	// Inner cradle sleeve around condenser body.
	bs.base.addTorus(mmcsVec3{0, shockYBot + 0.016, shieldCenterZ}, mmcsVec3{0, 1, 0}, 0.028, 0.004, 20, 8)
	bs.base.addTorus(mmcsVec3{0, shockYTop - 0.016, shieldCenterZ}, mmcsVec3{0, 1, 0}, 0.028, 0.004, 20, 8)
	// 4 vertical struts connecting the outer rings and crisscrossing elastic suspension bands.
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		cs, sn := math.Cos(ang), math.Sin(ang)
		pBot := mmcsVec3{0.054 * cs, shockYBot, shieldCenterZ + 0.054*sn}
		pTop := mmcsVec3{0.054 * cs, shockYTop, shieldCenterZ + 0.054*sn}
		bs.tube.addCylinder(pBot, pTop, 0.003, 0.003, 8, true)
		// Elastic shock-mount bands.
		inBot := mmcsVec3{0.028 * cs, shockYBot + 0.016, shieldCenterZ + 0.028*sn}
		inTop := mmcsVec3{0.028 * cs, shockYTop - 0.016, shieldCenterZ + 0.028*sn}
		bs.foam.addCylinder(pBot, inTop, 0.0022, 0.0022, 6, true)
		bs.foam.addCylinder(pTop, inBot, 0.0022, 0.0022, 6, true)
	}

	// Large-diaphragm studio condenser microphone centered in shock-mount.
	micBot := mmcsVec3{0, shockYBot - 0.015, shieldCenterZ}
	micShoulder := mmcsVec3{0, shockYTop + 0.032, shieldCenterZ}
	bs.base.addCylinder(micBot, micShoulder, 0.024, 0.025, 20, true)
	bs.tube.addCylinder(micShoulder, micShoulder.add(mmcsVec3{0, 0.008, 0}), 0.026, 0.026, 20, true)
	// Headbasket grille and internal gold diaphragm capsule.
	basketTop := micShoulder.add(mmcsVec3{0, 0.072, 0})
	bs.grille.addCylinder(micShoulder.add(mmcsVec3{0, 0.008, 0}), basketTop, 0.0245, 0.0225, 20, true)
	bs.grille.addEllipsoid(basketTop, 0.0225, 0.012, 0.0225, 8, 18)
	// Side frame rails of the condenser headbasket.
	bs.tube.addCylinder(micShoulder.add(mmcsVec3{-0.025, 0.008, 0}), basketTop.add(mmcsVec3{-0.023, 0, 0}), 0.0032, 0.0032, 8, true)
	bs.tube.addCylinder(micShoulder.add(mmcsVec3{0.025, 0.008, 0}), basketTop.add(mmcsVec3{0.023, 0, 0}), 0.0032, 0.0032, 8, true)

	capsuleCenter := micShoulder.add(mmcsVec3{0, 0.042, 0})
	if opts.PopFilter {
		mmcsBuildPopFilter(bs, mmcsVec3{0, 1.28, 0}, capsuleCenter, mmcsVec3{0, 0, 1})
	}
	if opts.Cable {
		dropAnchor := mmcsVec3{-0.028, 0.72, 0.02}
		mmcsBuildCoiledFloorCable(bs, micBot, dropAnchor, mmcsVec3{0.20, 0, 0.14}, 0.125, rng)
	}
}

// mmcsBuildBroadcast builds a desk-clamped articulated spring scissor boom arm holding a black SM7B broadcast mic.
func mmcsBuildBroadcast(bs *mmcsBuilders, opts mmcsOptions, rng *rand.Rand) {
	// Heavy desk C-clamp resting on y=0.
	bs.base.addBox(mmcsVec3{0, 0.010, 0}, 0.068, 0.020, 0.082)      // lower jaw
	bs.base.addBox(mmcsVec3{0, 0.048, -0.032}, 0.068, 0.076, 0.018) // spine
	bs.base.addBox(mmcsVec3{0, 0.082, 0}, 0.068, 0.018, 0.082)      // upper jaw
	// Clamping screw & T-handle.
	bs.tube.addCylinder(mmcsVec3{0, 0.020, 0.010}, mmcsVec3{0, 0.072, 0.010}, 0.006, 0.006, 10, true)
	bs.foam.addCylinder(mmcsVec3{-0.028, 0.010, 0.046}, mmcsVec3{0.028, 0.010, 0.046}, 0.0055, 0.0055, 10, true)
	// Pivot socket collar on top of C-clamp.
	pivotBase := mmcsVec3{0, 0.118, -0.010}
	bs.base.addCylinder(mmcsVec3{0, 0.091, -0.010}, pivotBase, 0.018, 0.016, 16, true)

	// Lower scissor parallelogram arm angled back-and-up.
	elbow := mmcsVec3{0, 0.43, -0.22}
	bs.tube.addCylinder(pivotBase.add(mmcsVec3{-0.014, 0, 0.012}), elbow.add(mmcsVec3{-0.014, 0, 0.012}), 0.0055, 0.0055, 10, true)
	bs.tube.addCylinder(pivotBase.add(mmcsVec3{0.014, 0, 0.012}), elbow.add(mmcsVec3{0.014, 0, 0.012}), 0.0055, 0.0055, 10, true)
	bs.tube.addCylinder(pivotBase.add(mmcsVec3{-0.014, 0, -0.012}), elbow.add(mmcsVec3{-0.014, 0, -0.012}), 0.0055, 0.0055, 10, true)
	bs.tube.addCylinder(pivotBase.add(mmcsVec3{0.014, 0, -0.012}), elbow.add(mmcsVec3{0.014, 0, -0.012}), 0.0055, 0.0055, 10, true)
	// External tension springs flanking lower arm.
	bs.grille.addCylinder(pivotBase.add(mmcsVec3{-0.023, 0.03, 0}), elbow.add(mmcsVec3{-0.023, -0.04, 0}), 0.0065, 0.0065, 10, true)
	bs.grille.addCylinder(pivotBase.add(mmcsVec3{0.023, 0.03, 0}), elbow.add(mmcsVec3{0.023, -0.04, 0}), 0.0065, 0.0065, 10, true)

	// Elbow hinge joint with ergonomic tension knob.
	bs.base.addBox(elbow, 0.040, 0.042, 0.040)
	bs.foam.addCylinder(elbow.add(mmcsVec3{0.020, 0, 0}), elbow.add(mmcsVec3{0.046, 0, 0}), 0.013, 0.011, 12, true)

	// Upper scissor parallelogram arm extending forward-and-up to wrist joint.
	wrist := mmcsVec3{0, 0.65, 0.18}
	bs.tube.addCylinder(elbow.add(mmcsVec3{-0.012, 0.012, 0}), wrist.add(mmcsVec3{-0.012, 0.012, 0}), 0.005, 0.005, 10, true)
	bs.tube.addCylinder(elbow.add(mmcsVec3{0.012, 0.012, 0}), wrist.add(mmcsVec3{0.012, 0.012, 0}), 0.005, 0.005, 10, true)
	bs.tube.addCylinder(elbow.add(mmcsVec3{-0.012, -0.012, 0}), wrist.add(mmcsVec3{-0.012, -0.012, 0}), 0.005, 0.005, 10, true)
	bs.tube.addCylinder(elbow.add(mmcsVec3{0.012, -0.012, 0}), wrist.add(mmcsVec3{0.012, -0.012, 0}), 0.005, 0.005, 10, true)
	// Upper tension spring.
	bs.grille.addCylinder(elbow.add(mmcsVec3{0, 0.022, 0.04}), wrist.add(mmcsVec3{0, 0.022, -0.04}), 0.0058, 0.0058, 10, true)

	// Wrist mount & U-shaped swivel yoke holding an SM7B broadcast dynamic mic.
	bs.base.addBox(wrist, 0.032, 0.032, 0.032)
	micCenter := wrist.add(mmcsVec3{0, -0.088, 0.018})
	// Yoke arms descending from wrist to sides of SM7B.
	bs.tube.addCylinder(wrist.add(mmcsVec3{-0.038, -0.010, 0}), micCenter.add(mmcsVec3{-0.038, 0, -0.018}), 0.0045, 0.0045, 10, true)
	bs.tube.addCylinder(wrist.add(mmcsVec3{0.038, -0.010, 0}), micCenter.add(mmcsVec3{0.038, 0, -0.018}), 0.0045, 0.0045, 10, true)
	bs.tube.addCylinder(wrist.add(mmcsVec3{-0.038, -0.010, 0}), wrist.add(mmcsVec3{0.038, -0.010, 0}), 0.0045, 0.0045, 10, true)
	bs.foam.addCylinder(micCenter.add(mmcsVec3{-0.048, 0, -0.018}), micCenter.add(mmcsVec3{-0.032, 0, -0.018}), 0.009, 0.009, 10, true)
	bs.foam.addCylinder(micCenter.add(mmcsVec3{0.032, 0, -0.018}), micCenter.add(mmcsVec3{0.048, 0, -0.018}), 0.009, 0.009, 10, true)

	// SM7B cylindrical matte-black housing + chrome grille ring + thick rounded foam windscreen.
	micDir := mmcsVec3{0, -0.16, 0.987}.norm()
	bodyBack := micCenter.sub(micDir.scale(0.088))
	bodyFront := micCenter.add(micDir.scale(0.030))
	bs.base.addCylinder(bodyBack, bodyFront, 0.028, 0.028, 20, true)
	bs.grille.addCylinder(bodyFront, bodyFront.add(micDir.scale(0.016)), 0.0275, 0.0275, 20, true)
	// Thick foam windscreen over front of SM7B.
	windFront := bodyFront.add(micDir.scale(0.078))
	bs.foam.addCylinder(bodyFront.add(micDir.scale(0.008)), windFront, 0.034, 0.033, 20, true)
	bs.foam.addEllipsoid(windFront, 0.033, 0.033, 0.026, 10, 18)

	if opts.PopFilter {
		mmcsBuildPopFilter(bs, wrist.add(mmcsVec3{0, -0.02, -0.05}), windFront, micDir)
	}
	if opts.Cable {
		// Route XLR cable along the scissor arm down to a neat coil beside the desk clamp.
		armCable := mmcsSampleCatmull([]mmcsVec3{
			bodyBack,
			wrist.add(mmcsVec3{0, -0.02, -0.02}),
			elbow.add(mmcsVec3{0, -0.025, 0.02}),
			pivotBase.add(mmcsVec3{0.025, 0.01, -0.01}),
			mmcsVec3{0.09, 0.015, -0.04},
		}, 28)
		bs.cable.addTubePath(armCable, 0.0040, 8, true)
		mmcsBuildCoiledFloorCable(bs, mmcsVec3{0.09, 0.015, -0.04}, mmcsVec3{0.10, 0.02, -0.06}, mmcsVec3{0.17, 0, -0.10}, 0.085, rng)
	}
}

// mmcsBuildOverhead builds a tall studio drum/orchestra overhead boom stand with a twin pencil condenser stereo bar.
func mmcsBuildOverhead(bs *mmcsBuilders, opts mmcsOptions, rng *rand.Rand) {
	yaw := (rng.Float64() - 0.5) * 0.2
	mmcsBuildTripodBase(bs, 0.44, 0.19, 0.012, yaw)
	// Tall 2-stage telescoping vertical mast.
	mmcsBuildVerticalShaft(bs, 0.18, 1.08, 1.88, 0.0145, 0.0115)

	// Heavy overhead boom clutch at top of mast.
	pivot := mmcsVec3{0, 1.88, 0}
	bs.base.addCylinder(pivot.add(mmcsVec3{-0.028, 0, 0}), pivot.add(mmcsVec3{0.028, 0, 0}), 0.022, 0.022, 16, true)
	bs.foam.addCylinder(pivot.add(mmcsVec3{0.028, 0, 0}), pivot.add(mmcsVec3{0.086, 0, 0}), 0.010, 0.012, 12, true)

	// Long angled overhead boom arm (~1.05m total) with heavy rear counterweight.
	boomAngle := 19.0 * math.Pi / 180.0
	boomDir := mmcsVec3{0, math.Sin(boomAngle), math.Cos(boomAngle)}.norm()
	boomRear := pivot.sub(boomDir.scale(0.36))
	boomTip := pivot.add(boomDir.scale(0.72))
	bs.tube.addCylinder(boomRear, boomTip, 0.009, 0.0085, 14, true)
	bs.base.addCylinder(boomRear.sub(boomDir.scale(0.085)), boomRear.add(boomDir.scale(0.035)), 0.028, 0.028, 18, true)

	// Horizontal stereo T-bar at boom tip holding twin pencil condenser microphones.
	barCenter := boomTip.add(mmcsVec3{0, -0.028, 0})
	bs.tube.addCylinder(boomTip, barCenter, 0.009, 0.009, 12, true)
	bs.tube.addCylinder(barCenter.add(mmcsVec3{-0.135, 0, 0}), barCenter.add(mmcsVec3{0.135, 0, 0}), 0.007, 0.007, 14, true)
	bs.base.addBox(barCenter, 0.028, 0.024, 0.024)

	var leftTail, rightTail mmcsVec3
	for idx, side := range []float64{-1.0, 1.0} {
		mount := barCenter.add(mmcsVec3{side * 0.105, -0.018, 0})
		bs.foam.addCylinder(mount.add(mmcsVec3{0, 0.018, 0}), mount, 0.009, 0.009, 10, true)
		// ORTF stereo outward-and-downward splay.
		micDir := mmcsVec3{side * 0.36, -0.45, 0.815}.norm()
		tail := mount.sub(micDir.scale(0.068))
		tip := mount.add(micDir.scale(0.088))
		bs.tube.addCylinder(tail, tip.sub(micDir.scale(0.026)), 0.010, 0.010, 14, true)
		bs.grille.addCylinder(tip.sub(micDir.scale(0.026)), tip, 0.0102, 0.0098, 14, true)
		// Mini foam windscreen cap on pencil tip.
		bs.foam.addEllipsoid(tip.add(micDir.scale(0.008)), 0.0115, 0.0115, 0.0115, 8, 12)
		if idx == 0 {
			leftTail = tail
		} else {
			rightTail = tail
		}
	}

	if opts.PopFilter {
		mmcsBuildPopFilter(bs, pivot.add(boomDir.scale(0.52)), barCenter.add(mmcsVec3{0, -0.04, 0.06}), mmcsVec3{0, -0.35, 0.936})
	}
	if opts.Cable {
		// Twin short leads merging near boom tip, then running down to floor coil.
		mergePt := boomTip.add(mmcsVec3{0, -0.018, -0.04})
		bs.cable.addTubePath([]mmcsVec3{leftTail, leftTail.add(mmcsVec3{0, -0.03, -0.03}), mergePt}, 0.0036, 8, true)
		bs.cable.addTubePath([]mmcsVec3{rightTail, rightTail.add(mmcsVec3{0, -0.03, -0.03}), mergePt}, 0.0036, 8, true)
		dropAnchor := mmcsVec3{0.03, 1.05, 0.02}
		mmcsBuildCoiledFloorCable(bs, mergePt, dropAnchor, mmcsVec3{-0.22, 0, -0.18}, 0.145, rng)
	}
}

// mmcsBuildBoxing builds a ceiling-suspended retractable chrome boxing-announcer ring microphone with hanging spiral cord.
func mmcsBuildBoxing(bs *mmcsBuilders, opts mmcsOptions, rng *rand.Rand) {
	// Grounded so the bottom tassel/cap of the hanging microphone sits cleanly at y=0,
	// with the retractable ceiling reel canopy at y=1.46m.
	topY := 1.46

	// Ceiling canopy plate & retractable reel housing.
	bs.base.addCylinder(mmcsVec3{0, topY - 0.016, 0}, mmcsVec3{0, topY, 0}, 0.095, 0.095, 24, true)
	bs.tube.addCylinder(mmcsVec3{0, topY - 0.048, 0}, mmcsVec3{0, topY - 0.016, 0}, 0.064, 0.072, 20, true)
	bs.base.addCylinder(mmcsVec3{0, topY - 0.115, 0}, mmcsVec3{0, topY - 0.048, 0}, 0.052, 0.056, 20, true)
	bs.foam.addCylinder(mmcsVec3{0, topY - 0.135, 0}, mmcsVec3{0, topY - 0.115, 0}, 0.018, 0.024, 14, true)

	// Center steel drop suspension cable down to the hanging microphone eyelet.
	eyeletY := 0.255
	bs.tube.addCylinder(mmcsVec3{0, eyeletY, 0}, mmcsVec3{0, topY - 0.135, 0}, 0.0028, 0.0028, 8, true)

	// Suspension eyelet ring and top cap of the vintage chrome ring microphone.
	bs.tube.addTorus(mmcsVec3{0, eyeletY, 0}, mmcsVec3{0, 0, 1}, 0.013, 0.0032, 16, 8)
	bs.tube.addCylinder(mmcsVec3{0, 0.210, 0}, mmcsVec3{0, 0.242, 0}, 0.030, 0.018, 20, true)

	// Iconic vintage ribbed chrome boxing-announcer cylindrical microphone body.
	micMidY := 0.125
	bs.foam.addCylinder(mmcsVec3{0, 0.052, 0}, mmcsVec3{0, 0.205, 0}, 0.029, 0.029, 18, true)
	// Stacked chrome louver rings.
	const rings = 10
	for i := range rings {
		y := 0.058 + float64(i)*0.0152
		bs.grille.addTorus(mmcsVec3{0, y, 0}, mmcsVec3{0, 1, 0}, 0.032, 0.0036, 24, 8)
	}
	// Four vertical chrome side bars framing the cylindrical grille.
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		x, z := 0.034*math.Cos(ang), 0.034*math.Sin(ang)
		bs.tube.addCylinder(mmcsVec3{x, 0.044, z}, mmcsVec3{x, 0.212, z}, 0.0038, 0.0038, 8, true)
	}
	// Lower chrome cap and rubberized grip finial resting at y=0.
	bs.tube.addCylinder(mmcsVec3{0, 0.020, 0}, mmcsVec3{0, 0.048, 0}, 0.020, 0.031, 20, true)
	bs.base.addCylinder(mmcsVec3{0, 0.008, 0}, mmcsVec3{0, 0.020, 0}, 0.014, 0.020, 16, true)
	bs.foam.addEllipsoid(mmcsVec3{0, 0.006, 0}, 0.012, 0.006, 0.012, 6, 12)

	if opts.PopFilter {
		mmcsBuildPopFilter(bs, mmcsVec3{0, 0.34, 0}, mmcsVec3{0, micMidY, 0}, mmcsVec3{0, 0, 1})
	}
	if opts.Cable {
		// Hanging helical spiral cord wrapping around the drop cable from reel to mic top.
		phase := rng.Float64() * 2.0 * math.Pi
		const steps = 96
		const turns = 12.0
		spiralPts := make([]mmcsVec3, 0, steps)
		yLo := 0.238
		yHi := topY - 0.135
		for i := range steps {
			t := float64(i) / float64(steps-1)
			ang := phase + t*turns*2.0*math.Pi
			r := 0.020 * math.Sin(math.Pi*math.Min(1.0, math.Max(0.05, t*1.08-0.04)))
			if r < 0.008 {
				r = 0.008
			}
			y := yLo + (yHi-yLo)*t
			spiralPts = append(spiralPts, mmcsVec3{r * math.Cos(ang), y, r * math.Sin(ang)})
		}
		bs.cable.addTubePath(spiralPts, 0.0038, 8, true)
	}
}

type mmcsPalette struct {
	tubeColor   [3]float64
	tubeRough   float32
	tubeMetal   float32
	grilleColor [3]float64
	grilleRough float32
	grilleMetal float32
}

func mmcsFinishPalette(finish string, rng *rand.Rand) mmcsPalette {
	jitter := (rng.Float64() - 0.5) * 0.02
	clamp := func(v float64) float64 {
		if v < 0.02 {
			return 0.02
		}
		if v > 0.98 {
			return 0.98
		}
		return v
	}
	tint := func(r, g, b float64) [3]float64 {
		return [3]float64{clamp(r + jitter), clamp(g + jitter*0.8), clamp(b + jitter*0.6)}
	}

	switch finish {
	case mmcsFinishBlack:
		return mmcsPalette{
			tubeColor:   tint(0.11, 0.115, 0.125),
			tubeRough:   0.42,
			tubeMetal:   0.38,
			grilleColor: tint(0.28, 0.29, 0.31),
			grilleRough: 0.30,
			grilleMetal: 0.80,
		}
	case mmcsFinishGold:
		return mmcsPalette{
			tubeColor:   tint(0.88, 0.72, 0.28),
			tubeRough:   0.18,
			tubeMetal:   0.92,
			grilleColor: tint(0.92, 0.78, 0.34),
			grilleRough: 0.16,
			grilleMetal: 0.94,
		}
	case mmcsFinishBrass:
		return mmcsPalette{
			tubeColor:   tint(0.74, 0.58, 0.24),
			tubeRough:   0.28,
			tubeMetal:   0.88,
			grilleColor: tint(0.78, 0.63, 0.30),
			grilleRough: 0.30,
			grilleMetal: 0.86,
		}
	case mmcsFinishRetro:
		return mmcsPalette{
			tubeColor:   tint(0.36, 0.62, 0.58),
			tubeRough:   0.30,
			tubeMetal:   0.28,
			grilleColor: tint(0.84, 0.82, 0.76),
			grilleRough: 0.22,
			grilleMetal: 0.88,
		}
	default: // mmcsFinishChrome
		return mmcsPalette{
			tubeColor:   tint(0.84, 0.86, 0.89),
			tubeRough:   0.14,
			tubeMetal:   0.94,
			grilleColor: tint(0.78, 0.80, 0.84),
			grilleRough: 0.20,
			grilleMetal: 0.90,
		}
	}
}

func mmcsSRGBToLinear(c [3]float64) math3d.Vec4 {
	conv := func(v float64) float32 {
		if v <= 0.04045 {
			return float32(v / 12.92)
		}
		return float32(math.Pow((v+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{X: conv(c[0]), Y: conv(c[1]), Z: conv(c[2]), W: 1.0}
}

func mmcsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mmcsBuild(opts mmcsOptions) (*scenemodel.Built, mmcsReport, error) {
	rng := rand.New(rand.NewSource(opts.Seed))
	var bs mmcsBuilders

	switch opts.Preset {
	case mmcsPresetBoom:
		mmcsBuildBoom(&bs, opts, rng)
	case mmcsPresetStudio:
		mmcsBuildStudio(&bs, opts, rng)
	case mmcsPresetBroadcast:
		mmcsBuildBroadcast(&bs, opts, rng)
	case mmcsPresetOverhead:
		mmcsBuildOverhead(&bs, opts, rng)
	case mmcsPresetBoxing:
		mmcsBuildBoxing(&bs, opts, rng)
	default:
		mmcsBuildVintage(&bs, opts, rng)
	}

	// Ground cleanly at y = 0 and apply uniform scale.
	minY := math.Inf(1)
	for _, buf := range bs.allBufs() {
		for _, p := range buf.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mmcsReport{}, fmt.Errorf("gen mesh micstand: generated empty mesh")
	}

	offset := mmcsVec3{0, -minY * opts.Scale, 0}
	for _, buf := range bs.allBufs() {
		buf.scaleAndTranslate(opts.Scale, offset)
	}

	pal := mmcsFinishPalette(opts.Finish, rng)
	tubeMat := scenemodel.Material{
		Name:      "micstand_tube_metal",
		BaseColor: mmcsSRGBToLinear(pal.tubeColor),
		Roughness: pal.tubeRough,
		Metallic:  pal.tubeMetal,
	}
	baseMat := scenemodel.Material{
		Name:      "micstand_cast_base",
		BaseColor: mmcsSRGBToLinear([3]float64{0.12, 0.125, 0.135}),
		Roughness: 0.62,
		Metallic:  0.42,
	}
	grilleMat := scenemodel.Material{
		Name:      "micstand_grille_metal",
		BaseColor: mmcsSRGBToLinear(pal.grilleColor),
		Roughness: pal.grilleRough,
		Metallic:  pal.grilleMetal,
	}
	foamMat := scenemodel.Material{
		Name:      "micstand_foam_rubber",
		BaseColor: mmcsSRGBToLinear([3]float64{0.075, 0.075, 0.08}),
		Roughness: 0.88,
		Metallic:  0.0,
	}
	cableMat := scenemodel.Material{
		Name:      "micstand_xlr_cable",
		BaseColor: mmcsSRGBToLinear([3]float64{0.06, 0.065, 0.075}),
		Roughness: 0.56,
		Metallic:  0.04,
	}
	shieldMat := scenemodel.Material{
		Name:      "micstand_acoustic_shield",
		BaseColor: mmcsSRGBToLinear([3]float64{0.18, 0.19, 0.21}),
		Roughness: 0.92,
		Metallic:  0.0,
	}

	type mmcsPartSpec struct {
		buf *mmcsMeshBuf
		mat scenemodel.Material
	}
	candidates := []mmcsPartSpec{
		{&bs.tube, tubeMat},
		{&bs.base, baseMat},
		{&bs.grille, grilleMat},
		{&bs.foam, foamMat},
		{&bs.cable, cableMat},
		{&bs.shield, shieldMat},
	}

	var parts []scenemodel.Part
	var matNames []string
	var bMin, bMax [3]float64
	hasBounds := false
	totalVerts := 0
	totalTris := 0

	for _, c := range candidates {
		if len(c.buf.positions) == 0 || len(c.buf.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		m := c.buf.mesh()
		parts = append(parts, scenemodel.Part{
			Mesh:       m,
			MeshID:     id,
			MaterialID: id,
			Material:   c.mat,
		})
		matNames = append(matNames, c.mat.Name)
		totalVerts += len(m.Positions)
		totalTris += len(m.Indices) / 3
		for _, v := range m.Positions {
			pt := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			if !hasBounds {
				bMin, bMax = pt, pt
				hasBounds = true
				continue
			}
			for axis := range 3 {
				if pt[axis] < bMin[axis] {
					bMin[axis] = pt[axis]
				}
				if pt[axis] > bMax[axis] {
					bMax[axis] = pt[axis]
				}
			}
		}
	}
	for axis := range 3 {
		bMin[axis] = mmcsCleanZero(bMin[axis])
		bMax[axis] = mmcsCleanZero(bMax[axis])
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode(opts.Preset)
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{opts.Preset: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: opts.Preset,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mmcsReport{
		Preset:    opts.Preset,
		Scale:     mmcsCleanZero(opts.Scale),
		PopFilter: opts.PopFilter,
		Cable:     opts.Cable,
		Finish:    opts.Finish,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Materials: matNames,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

func mmcsWriteGLB(outPath string, opts mmcsOptions) (mmcsReport, error) {
	built, rep, err := mmcsBuild(opts)
	if err != nil {
		return mmcsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmcsReport{}, fmt.Errorf("gen mesh micstand: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmcsReport{}, fmt.Errorf("gen mesh micstand: mkdir: %w", err)
	}
	if err := mmcsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmcsReport{}, fmt.Errorf("gen mesh micstand: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mmcsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmicstand-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
