package meshst

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/c/meshcr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mstsDefaultStyle    = "upright"
	mstsDefaultOpen     = 0.0
	mstsDefaultHoses    = 4
	mstsDefaultSegments = 24
	mstsDefaultPowered  = true
	mstsDefaultSeed     = int64(1)

	mstsMinHoses    = 0
	mstsMaxHoses    = 8
	mstsMinSegments = 8
	mstsMaxSegments = 64
)

var MeshstasisCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshstasis",
	Summary: "Generate procedural sci-fi stasis chamber, cryo-sleep bay, alien containment pod, cryosleep pod, sleeper coffin, and industrial bio-cryo tank GLBs, stasis vats (bio-pod, cloning, hazmat), cryotubes, cryopods, a hypersleep chamber, a medtank, a specimen vat and a drop-pod cryo berth",
	Define:  mstsDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"biopod", "biopod"}, {"cloning", "cloning"}, {"hazmat", "hazmat"}},
	Command: mstsvCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"sleeper-tube", "sleeper"}, {"specimen-tube", "specimen"}},
	Command: meshcr.CryotubeCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"stasis-tube", "stasis"}, {"hypersleep", "hypersleep"}, {"medtank", "medtank"}, {"specimen-vat", "specimen"}, {"capsule", "capsule"}},
	Command: mcrypCommand,
})

type mstsOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	Open       float64
	Hoses      int
	Segments   int
	Powered    bool
	HullColor  string
	GlassColor string
	GlowColor  string
	Seed       int64
}

type mstsReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Hoses       int        `json:"hoses"`
	Segments    int        `json:"segments"`
	Powered     bool       `json:"powered"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mstsResult struct {
	clikit.Result
	mstsReport
}

func mstsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		openAmt    float64
		hoses      int
		segments   int
		powered    bool
		hullColor  string
		glassColor string
		glowColor  string
		seed       int64
		asJSON     bool
		lit        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mstsDefaultStyle, "stasis chamber `style`: upright, horizontal, containment, or one of "+strings.Join(mcrycStyleNames, ", ")+" (a cryosleep pod, a deep-space sleeper coffin and an industrial bio-cryo tank); kiln gen mesh spacepod makes escape and drop pods")
	fs.Float64Var(&width, "width", 0, "overall `width` in meters (0 = style default; 0.50..4.50 with "+strings.Join(mcrycStyleNames, ", ")+")")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` in meters (0 = style default; 0.50..4.00 with "+strings.Join(mcrycStyleNames, ", ")+")")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 = style default; 0.60..4.50 with "+strings.Join(mcrycStyleNames, ", ")+")")
	fs.Float64Var(&openAmt, "open", mstsDefaultOpen, "hatch or canopy opening `factor` in [0, 1]")
	fs.IntVar(&hoses, "hoses", mstsDefaultHoses, "number of umbilical coolant `hoses` (0..8)")
	fs.IntVar(&segments, "segments", mstsDefaultSegments, "radial subdivision `segments` (8..64)")
	fs.BoolVar(&powered, "powered", mstsDefaultPowered, "illuminate emissive status lights, screens, and stasis field; "+strings.Join(mcrycStyleNames, ", ")+" take -lit")
	fs.StringVar(&hullColor, "hull-color", "", "optional brushed titanium hull `#RRGGBB` hex color override")
	fs.StringVar(&glassColor, "glass-color", "", "optional frosted cryo-glass `#RRGGBB` hex color override")
	fs.StringVar(&glowColor, "glow-color", "", "optional emissive stasis accent `#RRGGBB` hex color override")
	fs.BoolVar(&lit, "lit", mcrycDefaultLit, "enable glowing ice-blue stasis interior lights, frost rings, and vitals telemetry screen with "+strings.Join(mcrycStyleNames, ", ")+"; the other styles take -powered")
	fs.Int64Var(&seed, "seed", mstsDefaultSeed, "deterministic PRNG `seed` for hose sag and interior detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh stasis takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh stasis needs -o <output.glb>")
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			set[f.Name] = true
		})
		style = strings.ToLower(strings.TrimSpace(style))
		if mcrycStyles[style] != "" {
			return mcrycRun(a, set, mcrycArgs{style: style, width: width, depth: depth, height: height, open: openAmt, lit: lit, seed: seed, out: outPath, asJSON: asJSON})
		}
		switch style {
		case "upright", "horizontal", "containment":
		default:
			return clikit.Usagef("-style must be upright, horizontal, containment, or %s, got %q", strings.Join(mcrycStyleNames, ", "), style)
		}
		if set["lit"] {
			return clikit.Usagef("-lit applies only to -style %s; the other styles take -powered", strings.Join(mcrycStyleNames, ", "))
		}

		if !mstsIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mstsIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !mstsIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if !mstsIsFinite(openAmt) || openAmt < 0 || openAmt > 1 {
			return clikit.Usagef("-open must be in [0, 1], got %v", openAmt)
		}
		if hoses < mstsMinHoses || hoses > mstsMaxHoses {
			return clikit.Usagef("-hoses must be in [%d, %d], got %d", mstsMinHoses, mstsMaxHoses, hoses)
		}
		if segments < mstsMinSegments || segments > mstsMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mstsMinSegments, mstsMaxSegments, segments)
		}

		opts := mstsOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Open:       openAmt,
			Hoses:      hoses,
			Segments:   segments,
			Powered:    powered,
			HullColor:  strings.TrimSpace(hullColor),
			GlassColor: strings.TrimSpace(glassColor),
			GlowColor:  strings.TrimSpace(glowColor),
			Seed:       seed,
		}

		rep, err := mstsWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstsResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshstasis"},
			mstsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, open=%.2f, hoses=%d, powered=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Hoses, rep.Powered, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mstsSlot int

const (
	mstsSlotTitanium mstsSlot = iota
	mstsSlotDarkAlloy
	mstsSlotCryoGlass
	mstsSlotEmissiveCyan
	mstsSlotEmissiveAmber
	mstsSlotRubberHose
	mstsSlotInteriorPad
	mstsSlotCount
)

type mstsVec3 struct {
	x, y, z float64
}

func mstsAdd3(a, b mstsVec3) mstsVec3         { return mstsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mstsSub3(a, b mstsVec3) mstsVec3         { return mstsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mstsMul3(a mstsVec3, s float64) mstsVec3 { return mstsVec3{a.x * s, a.y * s, a.z * s} }
func mstsDot3(a, b mstsVec3) float64          { return a.x*b.x + a.y*b.y + a.z*b.z }
func mstsCross3(a, b mstsVec3) mstsVec3 {
	return mstsVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mstsLen3(a mstsVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mstsNorm3(a mstsVec3) mstsVec3 {
	l := mstsLen3(a)
	if l <= 1e-12 {
		return mstsVec3{0, 1, 0}
	}
	return mstsVec3{a.x / l, a.y / l, a.z / l}
}

func mstsRotateEuler(v mstsVec3, rx, ry, rz float64) mstsVec3 {
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mstsVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mstsVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mstsVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

func mstsRotateXAround(p, pivot mstsVec3, angle float64) mstsVec3 {
	if angle == 0 {
		return p
	}
	rel := mstsSub3(p, pivot)
	c, s := math.Cos(angle), math.Sin(angle)
	rot := mstsVec3{rel.x, rel.y*c - rel.z*s, rel.y*s + rel.z*c}
	return mstsAdd3(pivot, rot)
}

type mstsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mstsSubmesh) addVertex(p, n mstsVec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	nn := mstsNorm3(n)
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mstsSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mstsSubmesh) addFlatQuad(p0, p1, p2, p3 mstsVec3) {
	n := mstsNorm3(mstsCross3(mstsSub3(p1, p0), mstsSub3(p2, p0)))
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, 1, 0)
	i2 := s.addVertex(p2, n, 1, 1)
	i3 := s.addVertex(p3, n, 0, 1)
	s.addTri(i0, i1, i2)
	s.addTri(i0, i2, i3)
}

func mstsAddBox(sub *mstsSubmesh, center, size mstsVec3) {
	mstsAddOrientedBox(sub, center, mstsVec3{size.x * 0.5, size.y * 0.5, size.z * 0.5}, 0, 0, 0)
}

func mstsAddOrientedBox(sub *mstsSubmesh, center, half mstsVec3, rx, ry, rz float64) {
	corners := [8]mstsVec3{
		{-half.x, -half.y, -half.z},
		{half.x, -half.y, -half.z},
		{half.x, half.y, -half.z},
		{-half.x, half.y, -half.z},
		{-half.x, -half.y, half.z},
		{half.x, -half.y, half.z},
		{half.x, half.y, half.z},
		{-half.x, half.y, half.z},
	}
	for i := range corners {
		corners[i] = mstsAdd3(center, mstsRotateEuler(corners[i], rx, ry, rz))
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{3, 7, 6, 2}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		sub.addFlatQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]])
	}
}

func mstsAddCylinder(sub *mstsSubmesh, center mstsVec3, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	mstsAddCylinderRotated(sub, center, rBot, rTop, height, segs, 0, capBot, capTop)
}

func mstsAddCylinderRotated(sub *mstsSubmesh, center mstsVec3, rBot, rTop, height float64, segs int, angleOff float64, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	y0 := center.y - height*0.5
	y1 := center.y + height*0.5
	slope := (rBot - rTop) / math.Max(height, 1e-6)

	ringBot := make([]uint32, segs+1)
	ringTop := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := angleOff + u*2*math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		n := mstsNorm3(mstsVec3{ca, slope, sa})
		pBot := mstsVec3{center.x + rBot*ca, y0, center.z + rBot*sa}
		pTop := mstsVec3{center.x + rTop*ca, y1, center.z + rTop*sa}
		ringBot[i] = sub.addVertex(pBot, n, u, 0)
		ringTop[i] = sub.addVertex(pTop, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(ringBot[i], ringTop[i], ringTop[i+1])
		sub.addTri(ringBot[i], ringTop[i+1], ringBot[i+1])
	}

	if capTop && rTop > 1e-6 {
		nUp := mstsVec3{0, 1, 0}
		cIdx := sub.addVertex(mstsVec3{center.x, y1, center.z}, nUp, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := angleOff + float64(i)/float64(segs)*2*math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			capRing[i] = sub.addVertex(mstsVec3{center.x + rTop*ca, y1, center.z + rTop*sa}, nUp, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if capBot && rBot > 1e-6 {
		nDn := mstsVec3{0, -1, 0}
		cIdx := sub.addVertex(mstsVec3{center.x, y0, center.z}, nDn, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			a := angleOff + float64(i)/float64(segs)*2*math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			capRing[i] = sub.addVertex(mstsVec3{center.x + rBot*ca, y0, center.z + rBot*sa}, nDn, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

// mstsAddCylinderArc builds a thick-walled cylindrical shell spanning angles [a0, a1].
func mstsAddCylinderArc(sub *mstsSubmesh, center mstsVec3, rIn, rOut, height float64, segs int, a0, a1 float64) {
	if segs < 2 {
		segs = 2
	}
	y0 := center.y - height*0.5
	y1 := center.y + height*0.5

	outBot := make([]uint32, segs+1)
	outTop := make([]uint32, segs+1)
	inBot := make([]uint32, segs+1)
	inTop := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		a := a0 + u*(a1-a0)
		ca, sa := math.Cos(a), math.Sin(a)
		nOut := mstsVec3{ca, 0, sa}
		nIn := mstsVec3{-ca, 0, -sa}
		outBot[i] = sub.addVertex(mstsVec3{center.x + rOut*ca, y0, center.z + rOut*sa}, nOut, u, 0)
		outTop[i] = sub.addVertex(mstsVec3{center.x + rOut*ca, y1, center.z + rOut*sa}, nOut, u, 1)
		inBot[i] = sub.addVertex(mstsVec3{center.x + rIn*ca, y0, center.z + rIn*sa}, nIn, u, 0)
		inTop[i] = sub.addVertex(mstsVec3{center.x + rIn*ca, y1, center.z + rIn*sa}, nIn, u, 1)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(outBot[i], outTop[i], outTop[i+1])
		sub.addTri(outBot[i], outTop[i+1], outBot[i+1])
		sub.addTri(inBot[i], inTop[i+1], inTop[i])
		sub.addTri(inBot[i], inBot[i+1], inTop[i+1])

		aCur := a0 + float64(i)/float64(segs)*(a1-a0)
		aNxt := a0 + float64(i+1)/float64(segs)*(a1-a0)
		c0, s0 := math.Cos(aCur), math.Sin(aCur)
		c1, s1 := math.Cos(aNxt), math.Sin(aNxt)
		// Top rim
		sub.addFlatQuad(
			mstsVec3{center.x + rOut*c0, y1, center.z + rOut*s0},
			mstsVec3{center.x + rIn*c0, y1, center.z + rIn*s0},
			mstsVec3{center.x + rIn*c1, y1, center.z + rIn*s1},
			mstsVec3{center.x + rOut*c1, y1, center.z + rOut*s1},
		)
		// Bottom rim
		sub.addFlatQuad(
			mstsVec3{center.x + rIn*c0, y0, center.z + rIn*s0},
			mstsVec3{center.x + rOut*c0, y0, center.z + rOut*s0},
			mstsVec3{center.x + rOut*c1, y0, center.z + rOut*s1},
			mstsVec3{center.x + rIn*c1, y0, center.z + rIn*s1},
		)
	}
	// End caps if arc is not a full circle.
	if math.Abs((a1-a0)-2*math.Pi) > 1e-4 {
		c0, s0 := math.Cos(a0), math.Sin(a0)
		sub.addFlatQuad(
			mstsVec3{center.x + rIn*c0, y0, center.z + rIn*s0},
			mstsVec3{center.x + rIn*c0, y1, center.z + rIn*s0},
			mstsVec3{center.x + rOut*c0, y1, center.z + rOut*s0},
			mstsVec3{center.x + rOut*c0, y0, center.z + rOut*s0},
		)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		sub.addFlatQuad(
			mstsVec3{center.x + rOut*c1, y0, center.z + rOut*s1},
			mstsVec3{center.x + rOut*c1, y1, center.z + rOut*s1},
			mstsVec3{center.x + rIn*c1, y1, center.z + rIn*s1},
			mstsVec3{center.x + rIn*c1, y0, center.z + rIn*s1},
		)
	}
}

func mstsAddTorus(sub *mstsSubmesh, center mstsVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		row := make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			p := mstsVec3{
				center.x + r*ct,
				center.y + minorR*sp,
				center.z + r*st,
			}
			n := mstsNorm3(mstsVec3{cp * ct, sp, cp * st})
			row[j] = sub.addVertex(p, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			sub.addTri(grid[i][j], grid[i][j+1], grid[i+1][j+1])
			sub.addTri(grid[i][j], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

func mstsAddSphere(sub *mstsSubmesh, center mstsVec3, radius float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	grid := make([][]uint32, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, lonSegs+1)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			n := mstsVec3{sp * ct, cp, sp * st}
			p := mstsAdd3(center, mstsMul3(n, radius))
			row[j] = sub.addVertex(p, n, u, v)
		}
		grid[i] = row
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			sub.addTri(grid[i][j], grid[i+1][j+1], grid[i+1][j])
			sub.addTri(grid[i][j], grid[i][j+1], grid[i+1][j+1])
		}
	}
}

func mstsCubicBezier(p0, p1, p2, p3 mstsVec3, t float64) mstsVec3 {
	u := 1 - t
	b0 := u * u * u
	b1 := 3 * u * u * t
	b2 := 3 * u * t * t
	b3 := t * t * t
	return mstsVec3{
		p0.x*b0 + p1.x*b1 + p2.x*b2 + p3.x*b3,
		p0.y*b0 + p1.y*b1 + p2.y*b2 + p3.y*b3,
		p0.z*b0 + p1.z*b1 + p2.z*b2 + p3.z*b3,
	}
}

func mstsAddTube(sub *mstsSubmesh, pts []mstsVec3, radius float64, radialSegs int) {
	if len(pts) < 2 {
		return
	}
	if radialSegs < 5 {
		radialSegs = 5
	}
	rings := make([][]uint32, len(pts))
	var prevNormal mstsVec3
	for i, p := range pts {
		var tangent mstsVec3
		if i == 0 {
			tangent = mstsNorm3(mstsSub3(pts[1], pts[0]))
		} else if i == len(pts)-1 {
			tangent = mstsNorm3(mstsSub3(pts[i], pts[i-1]))
		} else {
			tangent = mstsNorm3(mstsSub3(pts[i+1], pts[i-1]))
		}
		var normal mstsVec3
		if i == 0 {
			up := mstsVec3{0, 1, 0}
			if math.Abs(mstsDot3(tangent, up)) > 0.92 {
				up = mstsVec3{1, 0, 0}
			}
			normal = mstsNorm3(mstsCross3(tangent, up))
		} else {
			// Parallel transport previous normal to avoid twist flips.
			proj := mstsSub3(prevNormal, mstsMul3(tangent, mstsDot3(prevNormal, tangent)))
			if mstsLen3(proj) < 1e-6 {
				up := mstsVec3{0, 1, 0}
				if math.Abs(mstsDot3(tangent, up)) > 0.92 {
					up = mstsVec3{1, 0, 0}
				}
				normal = mstsNorm3(mstsCross3(tangent, up))
			} else {
				normal = mstsNorm3(proj)
			}
		}
		prevNormal = normal
		binormal := mstsNorm3(mstsCross3(tangent, normal))

		vCoord := float64(i) / float64(len(pts)-1)
		ring := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			uCoord := float64(j) / float64(radialSegs)
			a := uCoord * 2 * math.Pi
			ca, sa := math.Cos(a), math.Sin(a)
			n := mstsNorm3(mstsAdd3(mstsMul3(normal, ca), mstsMul3(binormal, sa)))
			pos := mstsAdd3(p, mstsMul3(n, radius))
			ring[j] = sub.addVertex(pos, n, uCoord, vCoord)
		}
		rings[i] = ring
	}
	for i := 0; i < len(pts)-1; i++ {
		for j := 0; j < radialSegs; j++ {
			sub.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
			sub.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
		}
	}
}

func mstsAddHoseCurve(hoseSub, collarSub *mstsSubmesh, p0, p1, p2, p3 mstsVec3, radius float64, steps, radialSegs int) {
	if steps < 6 {
		steps = 6
	}
	pts := make([]mstsVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		pts[i] = mstsCubicBezier(p0, p1, p2, p3, t)
	}
	mstsAddTube(hoseSub, pts, radius, radialSegs)
	// Coupling ferrules at both ends.
	if collarSub != nil {
		mstsAddTube(collarSub, pts[:2], radius*1.38, radialSegs)
		mstsAddTube(collarSub, pts[len(pts)-2:], radius*1.38, radialSegs)
	}
}

func mstsStyleDefaults(style string) (w, d, h float64) {
	switch style {
	case "horizontal":
		return 2.40, 1.20, 1.25
	case "containment":
		return 2.20, 2.20, 3.00
	default:
		return 1.40, 1.40, 2.60
	}
}

// mstsBuildUpright constructs a vertical glass-cylinder stasis pod with
// upper/lower collar rings, umbilical coolant hoses, side biometric console,
// floor pedestal, and overhead status beacon.
func mstsBuildUpright(subs *[mstsSlotCount]mstsSubmesh, opts mstsOptions, rng *mstsRNG) {
	segs := opts.Segments
	ti := &subs[mstsSlotTitanium]
	dk := &subs[mstsSlotDarkAlloy]
	gl := &subs[mstsSlotCryoGlass]
	cy := &subs[mstsSlotEmissiveCyan]
	am := &subs[mstsSlotEmissiveAmber]
	rb := &subs[mstsSlotRubberHose]
	pd := &subs[mstsSlotInteriorPad]

	// 1. Floor pedestal (y = 0.0 .. 0.28).
	mstsAddCylinderRotated(dk, mstsVec3{0, 0.05, 0}, 0.68, 0.65, 0.10, 8, math.Pi/8, true, true)
	mstsAddCylinderRotated(ti, mstsVec3{0, 0.16, 0}, 0.62, 0.56, 0.14, segs, 0, true, true)
	mstsAddCylinder(dk, mstsVec3{0, 0.25, 0}, 0.55, 0.52, 0.06, segs, true, true)

	// 4 bolted floor anchor lugs around base.
	for i := 0; i < 4; i++ {
		a := math.Pi/4 + float64(i)*math.Pi/2
		ca, sa := math.Cos(a), math.Sin(a)
		mstsAddOrientedBox(dk, mstsVec3{0.62 * ca, 0.06, 0.62 * sa}, mstsVec3{0.10, 0.06, 0.08}, 0, -a, 0)
		mstsAddCylinder(ti, mstsVec3{0.66 * ca, 0.13, 0.66 * sa}, 0.025, 0.025, 0.03, 8, true, true)
	}

	// Glowing perimeter floor ring.
	mstsAddTorus(cy, mstsVec3{0, 0.11, 0}, 0.60, 0.014, segs, 8)

	// 2. Lower pressure collar ring (y = 0.28 .. 0.46) + interior footplate.
	mstsAddCylinder(ti, mstsVec3{0, 0.35, 0}, 0.53, 0.50, 0.14, segs, true, true)
	mstsAddTorus(rb, mstsVec3{0, 0.43, 0}, 0.455, 0.024, segs, 10)
	mstsAddCylinder(pd, mstsVec3{0, 0.44, 0}, 0.41, 0.41, 0.04, segs, true, true)
	// 6 radial pressure clamps on lower collar.
	for i := 0; i < 6; i++ {
		a := float64(i) * math.Pi / 3
		ca, sa := math.Cos(a), math.Sin(a)
		mstsAddOrientedBox(dk, mstsVec3{0.51 * ca, 0.36, 0.51 * sa}, mstsVec3{0.055, 0.07, 0.045}, 0, -a, 0)
	}

	// 3. Vertical frosted cryo-glass cylinder (y = 0.46 .. 2.06).
	// Rear fixed shell spans [25 deg .. 155 deg] around -Z/+X/-X; front curved door spans [-115 deg .. -65 deg] (centered on +Z).
	// Angles use cos=X, sin=Z so +Z is +pi/2.
	// Rear shell: from -pi*0.18 to +pi*0.18? Let's place front at +Z (angle = +pi/2).
	// Front door spans [pi/2 - 0.85, pi/2 + 0.85]; rear shell spans [pi/2 + 0.85, pi/2 + 2*pi - 0.85].
	doorHalf := 0.85
	rearStart := math.Pi/2 + doorHalf
	rearEnd := math.Pi/2 + 2*math.Pi - doorHalf
	mstsAddCylinderArc(gl, mstsVec3{0, 1.26, 0}, 0.415, 0.445, 1.60, segs, rearStart, rearEnd)

	// Sliding curved front door rotates around Y when opts.Open > 0.
	doorShift := opts.Open * 1.15
	doorA0 := math.Pi/2 - doorHalf + doorShift
	doorA1 := math.Pi/2 + doorHalf + doorShift
	doorR := 0.448
	if opts.Open > 0.001 {
		doorR = 0.462
	}
	mstsAddCylinderArc(gl, mstsVec3{0, 1.26, 0}, doorR-0.025, doorR, 1.56, max(segs/2, 8), doorA0, doorA1)
	// Vertical metallic door frame stiles.
	for _, ea := range []float64{doorA0, doorA1} {
		mstsAddOrientedBox(dk, mstsVec3{doorR * math.Cos(ea), 1.26, doorR * math.Sin(ea)}, mstsVec3{0.026, 0.79, 0.022}, 0, -ea, 0)
	}
	// Door pull handle on front-left edge.
	ha := doorA0 + 0.14
	mstsAddOrientedBox(ti, mstsVec3{(doorR + 0.04) * math.Cos(ha), 1.26, (doorR + 0.04) * math.Sin(ha)}, mstsVec3{0.022, 0.16, 0.014}, 0, -ha, 0)

	// 3 rear vertical structural ribs supporting upper collar.
	for _, a := range []float64{-math.Pi * 0.5, -math.Pi * 0.15, -math.Pi * 0.85} {
		ca, sa := math.Cos(a), math.Sin(a)
		mstsAddOrientedBox(ti, mstsVec3{0.48 * ca, 1.26, 0.48 * sa}, mstsVec3{0.036, 0.82, 0.045}, 0, -a, 0)
		mstsAddOrientedBox(dk, mstsVec3{0.51 * ca, 1.26, 0.51 * sa}, mstsVec3{0.018, 0.74, 0.022}, 0, -a, 0)
	}

	// 4. Interior dorsal spine rail, headrest pad, and cryo-field rings.
	mstsAddBox(dk, mstsVec3{0, 1.26, -0.32}, mstsVec3{0.14, 1.50, 0.06})
	mstsAddBox(pd, mstsVec3{0, 1.72, -0.25}, mstsVec3{0.24, 0.22, 0.09})
	mstsAddBox(pd, mstsVec3{0, 1.24, -0.26}, mstsVec3{0.28, 0.54, 0.07})
	mstsAddBox(rb, mstsVec3{0, 1.84, -0.26}, mstsVec3{0.26, 0.05, 0.08})
	// Glowing cryo-field rings & subtle suspended bubbles inside cylinder.
	mstsAddTorus(cy, mstsVec3{0, 0.56, 0}, 0.36, 0.012, segs, 8)
	mstsAddTorus(cy, mstsVec3{0, 1.96, 0}, 0.36, 0.012, segs, 8)
	for i := 0; i < 6; i++ {
		ba := rng.float64() * 2 * math.Pi
		br := 0.10 + rng.float64()*0.20
		by := 0.65 + rng.float64()*1.20
		mstsAddSphere(cy, mstsVec3{br * math.Cos(ba), by, br * math.Sin(ba)}, 0.018+rng.float64()*0.012, 6, 8)
	}

	// 5. Upper collar ring, heat-sink fins & overhead status beacon (y = 2.06 .. 2.60).
	mstsAddTorus(rb, mstsVec3{0, 2.07, 0}, 0.455, 0.024, segs, 10)
	mstsAddCylinder(ti, mstsVec3{0, 2.18, 0}, 0.51, 0.54, 0.18, segs, true, true)
	mstsAddCylinder(dk, mstsVec3{0, 2.31, 0}, 0.50, 0.42, 0.10, segs, true, true)
	// Ceiling projector lens.
	mstsAddCylinder(cy, mstsVec3{0, 2.04, 0}, 0.22, 0.18, 0.04, segs, true, true)
	// 8 radial heat-sink fins on upper crown.
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi / 4
		ca, sa := math.Cos(a), math.Sin(a)
		mstsAddOrientedBox(dk, mstsVec3{0.46 * ca, 2.28, 0.46 * sa}, mstsVec3{0.09, 0.06, 0.018}, 0, -a, 0)
	}
	// Overhead status beacon dome & protective cage.
	mstsAddCylinder(dk, mstsVec3{0, 2.40, 0}, 0.16, 0.14, 0.08, 12, true, true)
	mstsAddCylinder(am, mstsVec3{0, 2.49, 0}, 0.10, 0.09, 0.12, 14, true, true)
	mstsAddSphere(am, mstsVec3{0, 2.55, 0}, 0.088, 8, 12)
	mstsAddTorus(dk, mstsVec3{0, 2.52, 0}, 0.125, 0.012, 16, 6)

	// 6. Umbilical coolant hoses curving from upper rear manifold to floor intake ports.
	for i := 0; i < opts.Hoses; i++ {
		frac := 0.5
		if opts.Hoses > 1 {
			frac = float64(i) / float64(opts.Hoses-1)
		}
		a := -math.Pi*0.82 + frac*math.Pi*0.64
		ca, sa := math.Cos(a), math.Sin(a)
		sag := 0.14 + 0.08*rng.float64()
		p0 := mstsVec3{0.50 * ca, 2.20, 0.50 * sa}
		p1 := mstsVec3{(0.68 + sag) * ca, 1.85, (0.68 + sag) * sa}
		p2 := mstsVec3{(0.66 + sag) * ca, 0.72, (0.66 + sag) * sa}
		p3 := mstsVec3{0.58 * ca, 0.16, 0.58 * sa}
		mstsAddHoseCurve(rb, dk, p0, p1, p2, p3, 0.032, 12, 8)
	}

	// 7. Side biometric console mounted on right (+X) articulated arm.
	mstsAddOrientedBox(dk, mstsVec3{0.54, 1.05, 0.22}, mstsVec3{0.12, 0.04, 0.04}, 0, -0.35, 0)
	mstsAddOrientedBox(dk, mstsVec3{0.62, 1.18, 0.30}, mstsVec3{0.035, 0.16, 0.035}, 0, -0.35, 0)
	// Angled console housing.
	consoleCenter := mstsVec3{0.64, 1.32, 0.34}
	mstsAddOrientedBox(ti, consoleCenter, mstsVec3{0.14, 0.11, 0.04}, -0.45, -0.45, 0)
	// Biometric display screen.
	screenOffset := mstsRotateEuler(mstsVec3{0, 0.01, 0.042}, -0.45, -0.45, 0)
	mstsAddOrientedBox(cy, mstsAdd3(consoleCenter, screenOffset), mstsVec3{0.11, 0.065, 0.006}, -0.45, -0.45, 0)
	// Amber status LED strip below display.
	ledOffset := mstsRotateEuler(mstsVec3{0, -0.07, 0.042}, -0.45, -0.45, 0)
	mstsAddOrientedBox(am, mstsAdd3(consoleCenter, ledOffset), mstsVec3{0.09, 0.012, 0.008}, -0.45, -0.45, 0)
}

// mstsBuildHorizontal constructs a starship cryo-sleep bay horizontal bed with
// hinged armored canopy, ergonomic pillow cradle, side manifold rails, and diagnostic screen.
func mstsBuildHorizontal(subs *[mstsSlotCount]mstsSubmesh, opts mstsOptions, rng *mstsRNG) {
	segs := opts.Segments
	ti := &subs[mstsSlotTitanium]
	dk := &subs[mstsSlotDarkAlloy]
	gl := &subs[mstsSlotCryoGlass]
	cy := &subs[mstsSlotEmissiveCyan]
	am := &subs[mstsSlotEmissiveAmber]
	rb := &subs[mstsSlotRubberHose]
	pd := &subs[mstsSlotInteriorPad]

	// 1. Armored deck plinth & 4 angled shock-absorber feet (y = 0 .. 0.24).
	mstsAddBox(dk, mstsVec3{0, 0.10, 0}, mstsVec3{2.16, 0.14, 0.96})
	mstsAddBox(ti, mstsVec3{0, 0.20, 0}, mstsVec3{2.04, 0.08, 0.88})
	for _, sx := range []float64{-0.96, 0.96} {
		for _, sz := range []float64{-0.48, 0.48} {
			mstsAddBox(dk, mstsVec3{sx, 0.04, sz}, mstsVec3{0.22, 0.08, 0.16})
			mstsAddOrientedBox(ti, mstsVec3{sx * 0.96, 0.14, sz * 0.94}, mstsVec3{0.06, 0.09, 0.05}, 0, 0, sx*0.18)
		}
	}

	// 2. Coffin-style cryo bed lower tub (y = 0.24 .. 0.68).
	mstsAddBox(ti, mstsVec3{0, 0.42, 0}, mstsVec3{2.18, 0.36, 0.98})
	// Tapered head (-X) and foot (+X) armored nose caps.
	mstsAddOrientedBox(ti, mstsVec3{-1.12, 0.42, 0}, mstsVec3{0.08, 0.17, 0.42}, 0, 0, 0.14)
	mstsAddOrientedBox(ti, mstsVec3{1.12, 0.42, 0}, mstsVec3{0.08, 0.17, 0.40}, 0, 0, -0.14)
	// Perimeter dark-alloy bumper & rubber canopy seal rim.
	mstsAddBox(dk, mstsVec3{0, 0.62, 0}, mstsVec3{2.22, 0.06, 1.02})
	mstsAddBox(rb, mstsVec3{0, 0.66, 0}, mstsVec3{2.14, 0.03, 0.94})
	// Side vent louver slats along both flanks.
	for _, sz := range []float64{-0.50, 0.50} {
		for i := -3; i <= 3; i++ {
			mstsAddBox(dk, mstsVec3{float64(i) * 0.22, 0.42, sz}, mstsVec3{0.14, 0.16, 0.025})
		}
	}

	// 3. Interior pillow cradle & ergonomic sleep liner (y = 0.64 .. 0.78).
	mstsAddBox(pd, mstsVec3{0.05, 0.69, 0}, mstsVec3{1.86, 0.06, 0.76})
	// Raised ergonomic pillow cradle at head end (-X).
	mstsAddOrientedBox(pd, mstsVec3{-0.76, 0.74, 0}, mstsVec3{0.20, 0.05, 0.26}, 0, 0, -0.22)
	mstsAddBox(rb, mstsVec3{-0.88, 0.75, -0.18}, mstsVec3{0.10, 0.06, 0.08})
	mstsAddBox(rb, mstsVec3{-0.88, 0.75, 0.18}, mstsVec3{0.10, 0.06, 0.08})
	// Recessed neural-link & vitals glow strips inside cradle.
	mstsAddBox(cy, mstsVec3{-0.96, 0.73, 0}, mstsVec3{0.03, 0.04, 0.34})
	mstsAddBox(cy, mstsVec3{0.05, 0.68, -0.41}, mstsVec3{1.70, 0.02, 0.02})
	mstsAddBox(cy, mstsVec3{0.05, 0.68, 0.41}, mstsVec3{1.70, 0.02, 0.02})

	// 4. Hinged armored canopy (pivots around rear edge z = -0.49, y = 0.68).
	pivot := mstsVec3{0, 0.68, -0.49}
	openAngle := -opts.Open * (65.0 * math.Pi / 180.0)
	// 3 heavy mechanical hinge knuckles along rear edge.
	for _, hx := range []float64{-0.72, 0.0, 0.72} {
		mstsAddBox(dk, mstsVec3{hx, 0.68, -0.51}, mstsVec3{0.14, 0.08, 0.08})
	}
	// Build canopy into temporary submeshes, then rotate around hinge pivot and merge.
	var cTi, cDk, cGl, cCy mstsSubmesh
	// Armored canopy frame rails (front, rear, head, foot).
	mstsAddBox(&cTi, mstsVec3{0, 0.74, 0.45}, mstsVec3{2.10, 0.10, 0.08})
	mstsAddBox(&cTi, mstsVec3{0, 0.74, -0.45}, mstsVec3{2.10, 0.10, 0.08})
	mstsAddBox(&cTi, mstsVec3{-1.02, 0.84, 0}, mstsVec3{0.18, 0.28, 0.92})
	mstsAddBox(&cTi, mstsVec3{1.02, 0.84, 0}, mstsVec3{0.18, 0.28, 0.92})
	// Top arched armored spine beam & cross-ribs.
	mstsAddBox(&cTi, mstsVec3{0, 1.04, -0.26}, mstsVec3{2.00, 0.08, 0.34})
	for _, rx := range []float64{-0.55, 0.0, 0.55} {
		mstsAddOrientedBox(&cDk, mstsVec3{rx, 0.92, 0.18}, mstsVec3{0.04, 0.04, 0.36}, 0.55, 0, 0)
	}
	// Front latch handle.
	mstsAddBox(&cDk, mstsVec3{0, 0.74, 0.51}, mstsVec3{0.34, 0.05, 0.05})
	// Frosted cryo-glass viewport panes (top + sloped front).
	mstsAddBox(&cGl, mstsVec3{0, 1.03, 0.06}, mstsVec3{1.84, 0.03, 0.34})
	mstsAddOrientedBox(&cGl, mstsVec3{0, 0.90, 0.33}, mstsVec3{0.92, 0.018, 0.17}, 0.62, 0, 0)
	// Canopy status strips.
	mstsAddBox(&cCy, mstsVec3{0, 1.08, -0.26}, mstsVec3{1.50, 0.016, 0.04})

	mstsMergeRotatedAroundX(ti, &cTi, pivot, openAngle)
	mstsMergeRotatedAroundX(dk, &cDk, pivot, openAngle)
	mstsMergeRotatedAroundX(gl, &cGl, pivot, openAngle)
	mstsMergeRotatedAroundX(cy, &cCy, pivot, openAngle)

	// 5. Side manifold rails & umbilical coolant hoses.
	for _, sz := range []float64{-0.55, 0.55} {
		railPts := []mstsVec3{{-0.95, 0.34, sz}, {0.95, 0.34, sz}}
		mstsAddTube(dk, railPts, 0.028, max(segs/3, 6))
		for _, bx := range []float64{-0.75, 0.0, 0.75} {
			mstsAddBox(ti, mstsVec3{bx, 0.34, sz * 0.94}, mstsVec3{0.06, 0.07, 0.08})
		}
	}
	for i := 0; i < opts.Hoses; i++ {
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		idx := i / 2
		zOff := side * (0.14 + float64(idx)*0.11)
		sag := 0.05 + 0.05*rng.float64()
		p0 := mstsVec3{-1.08, 0.56 - float64(idx)*0.05, zOff}
		p1 := mstsVec3{-1.24 - sag, 0.44, zOff * 1.15}
		p2 := mstsVec3{-1.18 - sag, 0.20, side * 0.55}
		p3 := mstsVec3{-0.92, 0.34, side * 0.55}
		mstsAddHoseCurve(rb, dk, p0, p1, p2, p3, 0.024, 10, 8)
	}

	// 6. Headboard diagnostic telemetry screen (-X end, up to y = 1.25).
	mstsAddBox(dk, mstsVec3{-1.16, 0.86, 0}, mstsVec3{0.10, 0.54, 0.58})
	mstsAddOrientedBox(ti, mstsVec3{-1.18, 1.12, 0}, mstsVec3{0.08, 0.13, 0.28}, 0, 0, 0.25)
	mstsAddOrientedBox(cy, mstsVec3{-1.11, 1.13, 0}, mstsVec3{0.01, 0.09, 0.22}, 0, 0, 0.25)
	mstsAddBox(am, mstsVec3{-1.18, 1.23, 0}, mstsVec3{0.05, 0.04, 0.18})
}

// mstsBuildContainment constructs a heavy octagonal bio-stasis containment vat with
// ribbed armor buttresses, overhead crane lock ring, plasma field emitters, and warning chevrons.
func mstsBuildContainment(subs *[mstsSlotCount]mstsSubmesh, opts mstsOptions, rng *mstsRNG) {
	segs := opts.Segments
	ti := &subs[mstsSlotTitanium]
	dk := &subs[mstsSlotDarkAlloy]
	gl := &subs[mstsSlotCryoGlass]
	cy := &subs[mstsSlotEmissiveCyan]
	am := &subs[mstsSlotEmissiveAmber]
	rb := &subs[mstsSlotRubberHose]
	pd := &subs[mstsSlotInteriorPad]

	// 1. Heavy octagonal foundation (y = 0.0 .. 0.44).
	mstsAddCylinderRotated(dk, mstsVec3{0, 0.10, 0}, 1.08, 1.04, 0.20, 8, math.Pi/8, true, true)
	mstsAddCylinderRotated(ti, mstsVec3{0, 0.28, 0}, 1.00, 0.90, 0.18, 8, math.Pi/8, true, true)
	mstsAddCylinderRotated(dk, mstsVec3{0, 0.40, 0}, 0.86, 0.84, 0.08, 8, math.Pi/8, true, true)
	mstsAddCylinderRotated(pd, mstsVec3{0, 0.45, 0}, 0.70, 0.70, 0.04, 8, math.Pi/8, true, true)

	// Alternating warning chevron plates around the 8 base faces.
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi / 4
		ca, sa := math.Cos(a), math.Sin(a)
		for k := -1; k <= 1; k++ {
			tOff := float64(k) * 0.16
			px := 1.01*ca - tOff*sa
			pz := 1.01*sa + tOff*ca
			target := am
			if (i+k)%2 == 0 {
				target = dk
			}
			mstsAddOrientedBox(target, mstsVec3{px, 0.11, pz}, mstsVec3{0.025, 0.065, 0.055}, 0.35, -a, 0)
		}
	}

	// 2. Heavy octagonal frosted glass containment vat (y = 0.44 .. 2.28).
	mstsAddCylinderArc(gl, mstsVec3{0, 1.36, 0}, 0.68, 0.74, 1.84, 8, math.Pi/8, math.Pi/8+2*math.Pi)
	// Rubber gasket seals top & bottom.
	mstsAddTorus(rb, mstsVec3{0, 0.46, 0}, 0.74, 0.032, 16, 8)
	mstsAddTorus(rb, mstsVec3{0, 2.26, 0}, 0.74, 0.032, 16, 8)

	// Sliding front inspection hatch (+Z face) moves upward with opts.Open.
	hatchY := 1.15 + opts.Open*0.62
	mstsAddBox(ti, mstsVec3{0, hatchY, 0.76}, mstsVec3{0.44, 0.46, 0.06})
	mstsAddBox(dk, mstsVec3{0, hatchY, 0.79}, mstsVec3{0.34, 0.34, 0.03})
	mstsAddBox(am, mstsVec3{0, hatchY + 0.18, 0.80}, mstsVec3{0.28, 0.03, 0.02})
	// Vertical hatch guide rails.
	for _, sx := range []float64{-0.25, 0.25} {
		mstsAddBox(dk, mstsVec3{sx, 1.36, 0.75}, mstsVec3{0.04, 1.76, 0.06})
	}

	// 3. 4 heavy ribbed armor buttresses at 45/135/225/315 degrees.
	for i := 0; i < 4; i++ {
		a := math.Pi/4 + float64(i)*math.Pi/2
		ca, sa := math.Cos(a), math.Sin(a)
		// Main vertical spine column.
		mstsAddOrientedBox(ti, mstsVec3{0.84 * ca, 1.36, 0.84 * sa}, mstsVec3{0.12, 0.94, 0.10}, 0, -a, 0)
		// Lower sloped buttress foot.
		mstsAddOrientedBox(dk, mstsVec3{0.96 * ca, 0.62, 0.96 * sa}, mstsVec3{0.14, 0.32, 0.08}, 0, -a, 0.24)
		// 4 horizontal reinforcement gusset ribs along each buttress.
		for _, gy := range []float64{0.76, 1.16, 1.56, 1.96} {
			mstsAddOrientedBox(dk, mstsVec3{0.92 * ca, gy, 0.92 * sa}, mstsVec3{0.08, 0.035, 0.12}, 0, -a, 0)
		}
		// Plasma field emitter pylon aimed inward at mid-height.
		mstsAddOrientedBox(dk, mstsVec3{0.76 * ca, 1.36, 0.76 * sa}, mstsVec3{0.10, 0.14, 0.09}, 0, -a, 0)
		mstsAddSphere(cy, mstsVec3{0.66 * ca, 1.36, 0.66 * sa}, 0.075, 8, 10)
	}

	// 4. Interior plasma stasis field column, rings & suspended specimen core.
	mstsAddCylinder(cy, mstsVec3{0, 1.36, 0}, 0.14, 0.14, 1.74, max(segs/2, 10), true, true)
	for _, ry := range []float64{0.68, 1.36, 2.04} {
		mstsAddTorus(cy, mstsVec3{0, ry, 0}, 0.46, 0.022, segs, 8)
	}
	for i := 0; i < 8; i++ {
		ba := rng.float64() * 2 * math.Pi
		br := 0.22 + rng.float64()*0.26
		by := 0.62 + rng.float64()*1.46
		mstsAddSphere(cy, mstsVec3{br * math.Cos(ba), by, br * math.Sin(ba)}, 0.026+rng.float64()*0.018, 6, 8)
	}

	// 5. Heavy upper collar & overhead crane lock ring (y = 2.28 .. 3.00).
	mstsAddCylinderRotated(dk, mstsVec3{0, 2.38, 0}, 0.88, 0.92, 0.20, 8, math.Pi/8, true, true)
	mstsAddCylinderRotated(ti, mstsVec3{0, 2.58, 0}, 0.90, 0.74, 0.22, 8, math.Pi/8, true, true)
	// Reinforced crane lock ring torus + 4 lifting clevis shackles.
	mstsAddTorus(dk, mstsVec3{0, 2.82, 0}, 0.56, 0.065, segs, 10)
	for i := 0; i < 4; i++ {
		a := float64(i) * math.Pi / 2
		ca, sa := math.Cos(a), math.Sin(a)
		mstsAddOrientedBox(ti, mstsVec3{0.56 * ca, 2.86, 0.56 * sa}, mstsVec3{0.08, 0.13, 0.06}, 0, -a, 0)
	}
	// Central pressure relief stack & dual amber hazard beacons.
	mstsAddCylinder(dk, mstsVec3{0, 2.80, 0}, 0.22, 0.18, 0.28, 12, true, true)
	for _, sx := range []float64{-0.76, 0.76} {
		mstsAddCylinder(dk, mstsVec3{sx, 2.70, 0}, 0.08, 0.07, 0.08, 10, true, true)
		mstsAddSphere(am, mstsVec3{sx, 2.79, 0}, 0.072, 8, 10)
	}

	// 6. Heavy coolant conduits curving between upper manifold and base sump.
	for i := 0; i < opts.Hoses; i++ {
		a := float64(i) * 2 * math.Pi / float64(max(opts.Hoses, 1))
		// Avoid blocking front inspection hatch directly at +Z (pi/2).
		if math.Abs(math.Sin(a)-1.0) < 0.08 {
			a += 0.35
		}
		ca, sa := math.Cos(a), math.Sin(a)
		bow := 0.16 + 0.08*rng.float64()
		p0 := mstsVec3{0.84 * ca, 2.40, 0.84 * sa}
		p1 := mstsVec3{(1.02 + bow) * ca, 1.96, (1.02 + bow) * sa}
		p2 := mstsVec3{(1.04 + bow) * ca, 0.86, (1.04 + bow) * sa}
		p3 := mstsVec3{0.92 * ca, 0.28, 0.92 * sa}
		mstsAddHoseCurve(rb, dk, p0, p1, p2, p3, 0.042, 12, 8)
	}
}

func mstsMergeRotatedAroundX(dst, src *mstsSubmesh, pivot mstsVec3, angle float64) {
	if len(src.positions) == 0 {
		return
	}
	base := uint32(len(dst.positions))
	for i, p := range src.positions {
		rp := mstsRotateXAround(mstsVec3{float64(p.X), float64(p.Y), float64(p.Z)}, pivot, angle)
		n := src.normals[i]
		rn := mstsRotateEuler(mstsVec3{float64(n.X), float64(n.Y), float64(n.Z)}, angle, 0, 0)
		uv := src.uvs[i]
		dst.addVertex(rp, rn, float64(uv.X), float64(uv.Y))
	}
	for _, idx := range src.indices {
		dst.indices = append(dst.indices, base+idx)
	}
}

func mstsBuild(opts mstsOptions) (*scenemodel.Built, mstsReport, error) {
	mats, err := mstsBuildMaterials(opts)
	if err != nil {
		return nil, mstsReport{}, err
	}

	defW, defD, defH := mstsStyleDefaults(opts.Style)
	targetW := opts.Width
	if targetW <= 0 {
		targetW = defW
	}
	targetD := opts.Depth
	if targetD <= 0 {
		targetD = defD
	}
	targetH := opts.Height
	if targetH <= 0 {
		targetH = defH
	}

	rng := mstsNewRNG(opts.Seed)
	var subs [mstsSlotCount]mstsSubmesh

	switch opts.Style {
	case "upright":
		mstsBuildUpright(&subs, opts, rng)
	case "horizontal":
		mstsBuildHorizontal(&subs, opts, rng)
	case "containment":
		mstsBuildContainment(&subs, opts, rng)
	default:
		return nil, mstsReport{}, fmt.Errorf("gen mesh stasis: unsupported style %q", opts.Style)
	}

	// Compute raw bounds to scale cleanly to targetW/targetD/targetH and ground minY = 0.
	rawMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	rawMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for si := range subs {
		for _, v := range subs[si].positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < rawMin[0] {
				rawMin[0] = x
			}
			if y < rawMin[1] {
				rawMin[1] = y
			}
			if z < rawMin[2] {
				rawMin[2] = z
			}
			if x > rawMax[0] {
				rawMax[0] = x
			}
			if y > rawMax[1] {
				rawMax[1] = y
			}
			if z > rawMax[2] {
				rawMax[2] = z
			}
		}
	}

	sx := 1.0
	sy := 1.0
	sz := 1.0
	if opts.Width > 0 && rawMax[0]-rawMin[0] > 1e-6 {
		sx = targetW / (rawMax[0] - rawMin[0])
	}
	if opts.Height > 0 && rawMax[1]-rawMin[1] > 1e-6 {
		sy = targetH / (rawMax[1] - rawMin[1])
	}
	if opts.Depth > 0 && rawMax[2]-rawMin[2] > 1e-6 {
		sz = targetD / (rawMax[2] - rawMin[2])
	}
	cx := 0.5 * (rawMin[0] + rawMax[0])
	cz := 0.5 * (rawMin[2] + rawMax[2])
	minY := rawMin[1]

	parts := make([]scenemodel.Part, 0, mstsSlotCount)
	matNames := make([]string, 0, mstsSlotCount)
	for si := mstsSlot(0); si < mstsSlotCount; si++ {
		sub := &subs[si]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			if sx != 1 || sy != 1 || sz != 1 {
				n := sub.normals[i]
				nn := mstsNorm3(mstsVec3{
					float64(n.X) / sx,
					float64(n.Y) / sy,
					float64(n.Z) / sz,
				})
				sub.normals[i] = math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)}
			}
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.WithArea(sub.positions, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mats[si],
		})
		matNames = append(matNames, mats[si].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("stasis_" + opts.Style)
	if err := root.AddChild(node); err != nil {
		return nil, mstsReport{}, fmt.Errorf("gen mesh stasis: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"stasis": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "stasis",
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
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mstsReport{
		Style:       opts.Style,
		Width:       mstsCleanZero(bMax[0] - bMin[0]),
		Depth:       mstsCleanZero(bMax[2] - bMin[2]),
		Height:      mstsCleanZero(bMax[1] - bMin[1]),
		Open:        opts.Open,
		Hoses:       opts.Hoses,
		Segments:    opts.Segments,
		Powered:     opts.Powered,
		HasEmissive: opts.Powered,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mstsCleanVec3(bMin),
		BoundsMax:   mstsCleanVec3(bMax),
	}
	return built, rep, nil
}

func mstsWriteGLB(outPath string, opts mstsOptions) (mstsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mstsReport{}, errors.New("gen mesh stasis: output path is required")
	}
	built, rep, err := mstsBuild(opts)
	if err != nil {
		return mstsReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mstsReport{}, fmt.Errorf("gen mesh stasis: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mstsReport{}, fmt.Errorf("gen mesh stasis: mkdir: %w", err)
	}
	if err := mstsWriteFileAtomic(outPath, glbBytes); err != nil {
		return mstsReport{}, fmt.Errorf("gen mesh stasis: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mstsBuildMaterials(opts mstsOptions) ([mstsSlotCount]scenemodel.Material, error) {
	hullHex := "#b4bec8"
	glassHex := "#8ed8ec"
	glowHex := "#2ee6ff"
	amberHex := "#ffaa22"

	switch opts.Style {
	case "horizontal":
		hullHex = "#9faab6"
		glassHex = "#96d4e6"
	case "containment":
		hullHex = "#7b858e"
		glassHex = "#7ecfc2"
		glowHex = "#24f0b8"
	}

	if opts.HullColor != "" {
		hullHex = opts.HullColor
	}
	if opts.GlassColor != "" {
		glassHex = opts.GlassColor
	}
	if opts.GlowColor != "" {
		glowHex = opts.GlowColor
	}

	hullLin, err := mstsParseHexLinear(hullHex)
	if err != nil {
		return [mstsSlotCount]scenemodel.Material{}, diag.Usagef("-hull-color: %v", err)
	}
	glassLin, err := mstsParseHexLinear(glassHex)
	if err != nil {
		return [mstsSlotCount]scenemodel.Material{}, diag.Usagef("-glass-color: %v", err)
	}
	glowLin, err := mstsParseHexLinear(glowHex)
	if err != nil {
		return [mstsSlotCount]scenemodel.Material{}, diag.Usagef("-glow-color: %v", err)
	}
	amberLin, _ := mstsParseHexLinear(amberHex)
	darkLin, _ := mstsParseHexLinear("#333a44")
	rubberLin, _ := mstsParseHexLinear("#1e2228")
	padLin, _ := mstsParseHexLinear("#cfd8e0")

	var cyanEmissive, amberEmissive math3d.Vec3
	cyanBase := math3d.Vec4{X: float32(glowLin[0] * 0.25), Y: float32(glowLin[1] * 0.25), Z: float32(glowLin[2] * 0.25), W: 1}
	amberBase := math3d.Vec4{X: float32(amberLin[0] * 0.35), Y: float32(amberLin[1] * 0.35), Z: float32(amberLin[2] * 0.35), W: 1}
	if opts.Powered {
		cyanBase = math3d.Vec4{X: float32(glowLin[0]), Y: float32(glowLin[1]), Z: float32(glowLin[2]), W: 1}
		amberBase = math3d.Vec4{X: float32(amberLin[0]), Y: float32(amberLin[1]), Z: float32(amberLin[2]), W: 1}
		cyanEmissive = math3d.Vec3{X: float32(glowLin[0] * 1.8), Y: float32(glowLin[1] * 1.8), Z: float32(glowLin[2] * 1.8)}
		amberEmissive = math3d.Vec3{X: float32(amberLin[0] * 1.6), Y: float32(amberLin[1] * 1.6), Z: float32(amberLin[2] * 1.6)}
	}

	return [mstsSlotCount]scenemodel.Material{
		mstsSlotTitanium: {
			Name:      "stasis_titanium",
			BaseColor: math3d.Vec4{X: float32(hullLin[0]), Y: float32(hullLin[1]), Z: float32(hullLin[2]), W: 1},
			Metallic:  0.84,
			Roughness: 0.32,
		},
		mstsSlotDarkAlloy: {
			Name:      "stasis_dark_alloy",
			BaseColor: math3d.Vec4{X: float32(darkLin[0]), Y: float32(darkLin[1]), Z: float32(darkLin[2]), W: 1},
			Metallic:  0.72,
			Roughness: 0.44,
		},
		mstsSlotCryoGlass: {
			Name:         "stasis_cryo_glass",
			BaseColor:    math3d.Vec4{X: float32(glassLin[0]), Y: float32(glassLin[1]), Z: float32(glassLin[2]), W: 0.42},
			Metallic:     0.05,
			Roughness:    0.14,
			Transmission: 0.65,
			IOR:          1.48,
			AlphaMode:    render3d.AlphaBlend,
			DoubleSided:  true,
		},
		mstsSlotEmissiveCyan: {
			Name:      "stasis_emissive_cyan",
			BaseColor: cyanBase,
			Emissive:  cyanEmissive,
			Metallic:  0.0,
			Roughness: 0.20,
		},
		mstsSlotEmissiveAmber: {
			Name:      "stasis_emissive_amber",
			BaseColor: amberBase,
			Emissive:  amberEmissive,
			Metallic:  0.0,
			Roughness: 0.25,
		},
		mstsSlotRubberHose: {
			Name:      "stasis_rubber_hose",
			BaseColor: math3d.Vec4{X: float32(rubberLin[0]), Y: float32(rubberLin[1]), Z: float32(rubberLin[2]), W: 1},
			Metallic:  0.05,
			Roughness: 0.84,
		},
		mstsSlotInteriorPad: {
			Name:      "stasis_interior_pad",
			BaseColor: math3d.Vec4{X: float32(padLin[0]), Y: float32(padLin[1]), Z: float32(padLin[2]), W: 1},
			Metallic:  0.08,
			Roughness: 0.52,
		},
	}, nil
}

type mstsRNG struct {
	state uint64
}

func mstsNewRNG(seed int64) *mstsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mstsRNG{state: s}
}

func (r *mstsRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mstsRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mstsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mstsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mstsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mstsCleanZero(v[0]), mstsCleanZero(v[1]), mstsCleanZero(v[2])}
}

func mstsParseHexLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	r, err := strconv.ParseUint(s[0:2], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	g, err := strconv.ParseUint(s[2:4], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	b, err := strconv.ParseUint(s[4:6], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	return [3]float64{
		mstsSRGBToLinear(float64(r) / 255.0),
		mstsSRGBToLinear(float64(g) / 255.0),
		mstsSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mstsSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mstsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshstasis-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
