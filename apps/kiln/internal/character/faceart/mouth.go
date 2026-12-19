package faceart

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
)

// mouthKit is the drawn mouth: an inside that opens from its line, the line along its upper edge, and a dark cavity behind the template's lips.
type mouthKit struct {
	cx, y0, hw float64 // the line's middle and half width, in the world
	thick      float64 // the line's drawn width
	inside     int
	line       int
	cavity     int
	insideSrc  []V2 // each inside vertex's (c, t): across from -1 to 1, down from the upper edge at 0 to the lower at 1
	lineSrc    []V2 // each line vertex's (c, v): across, and from -1 above the edge to 1 below
}

// The mouth's mesh resolution.
const (
	mouthCols = 28
	mouthRows = 8
	lineCols  = 36
	// lineV is the mouth line cell's half height in its source units, against its half width of about 1: the line is far longer than it is thick.
	lineV = 0.15
)

func (k *Kit) addMouth() {
	f, fr := k.Face, k.Frame
	seam := k.Head.Spec.Mouth.Seam
	a, b := seam[0], seam[len(seam)-1]
	mk := &k.mouth
	mk.cx = (a[0] + b[0]) / 2
	mk.hw = (b[0] - a[0]) / 2
	mk.y0 = basebody.Polyline(seam)(0.5)[1]
	mk.thick = max(2.2*f.Mouth.Thick, 2.4) * fr.Scale()
	at := func(c, y, lift float64, ms MouthShape) (V3, V3) {
		x := mk.cx + c*mk.hw*ms.widthOr()
		p, n := k.skinAt(x, y)
		return add3(p, scale3(n, lift)), n
	}
	rest := k.restMouth()
	{
		p := Part{Name: "mouth_inside", Layer: LayerMouth, cell: len(k.Cells)}
		k.Cells = append(k.Cells, Cell{Name: p.Name, Kind: cellMouthInside, Win: [4]float64{-1, 0, 1, 1}, K: 256})
		base := p.grid(mouthCols, mouthRows, func(i, j int) (V3, V3, V2) {
			c, t := -1+2*float64(i)/mouthCols, float64(j)/mouthRows
			yu, yl := mk.edges(c, rest)
			pos, n := at(c, lerp(yu, yl, t), mouthLift, rest)
			mk.insideSrc = append(mk.insideSrc, V2{c, t})
			return pos, n, V2{c, t}
		})
		p.bind(base, BoneHead)
		p.faceFrontSrc()
		mk.inside = len(k.Parts)
		k.Parts = append(k.Parts, p)
	}
	{
		p := Part{Name: "mouth_line", Layer: LayerLines, cell: len(k.Cells)}
		k.Cells = append(k.Cells, Cell{Name: p.Name, Kind: cellMouthLine, Win: [4]float64{-1.06, -lineV, 1.06, lineV}, K: 256})
		base := p.grid(lineCols, 2, func(i, j int) (V3, V3, V2) {
			c, v := -1.06+2.12*float64(i)/lineCols, -1+float64(j)
			yu, _ := mk.edges(c, rest)
			pos, n := at(c, yu-v*mk.thick/2, lineLift, rest)
			mk.lineSrc = append(mk.lineSrc, V2{c, v})
			return pos, n, V2{c, v * lineV}
		})
		p.bind(base, BoneHead)
		p.faceFront()
		mk.line = len(k.Parts)
		k.Parts = append(k.Parts, p)
	}
	{
		// The cavity: a dark curved sheet behind the lips, wider than any opening, that the template's lips part over.
		p := Part{Name: "mouth_cavity", Layer: LayerCavity, cell: len(k.Cells)}
		k.Cells = append(k.Cells, Cell{Name: p.Name, Kind: cellCavity, Win: [4]float64{0, 0, 1, 1}, K: 16})
		const cols, rows = 12, 8
		base := p.grid(cols, rows, func(i, j int) (V3, V3, V2) {
			x := mk.cx + mk.hw*1.25*(-1+2*float64(i)/cols)
			y := mk.y0 + mk.hw*(0.5-1.6*float64(j)/rows)
			s, _ := k.skinAt(x, y)
			return V3{x, y, s[2] - cavityDepth}, V3{0, 0, 1}, V2{float64(i) / cols, float64(j) / rows}
		})
		p.bind(base, BoneHead)
		p.faceFront()
		mk.cavity = len(k.Parts)
		k.Parts = append(k.Parts, p)
	}
}

// restMouth is the mouth at rest: closed, with the concept's lift at its corners.
func (k *Kit) restMouth() MouthShape { return MouthShape{Width: 1, Lift: k.RestLift} }

func (m MouthShape) widthOr() float64 {
	if m.Width == 0 {
		return 1
	}
	return m.Width
}

// edges is the drawn mouth's upper and lower edge heights at c across it in shape ms.
func (mk *mouthKit) edges(c float64, ms MouthShape) (float64, float64) {
	c = min(max(c, -1), 1)
	bow := 1 - c*c
	lift := mk.y0 + ms.Lift*mk.hw*c*c
	return lift + ms.Up*mk.hw*bow, lift - ms.Down*mk.hw*math.Pow(bow, 0.7)
}

// mouthShape is st's mouth, the rest one for the zero value.
func (k *Kit) mouthShape(st State) MouthShape {
	if st.Mouth == (MouthShape{}) {
		return k.restMouth()
	}
	return st.Mouth
}

// cavityDepth is how far behind the skin the mouth's cavity lies, deeper than the skin round the corners sinks as the lips part.
const cavityDepth = 0.008

// lipsOpen is how much of the drawn opening's height the template's lips part, short of it so the art always covers the hole.
const lipsOpen = 0.85

// lips is the template's lips for mouth shape ms: parted inside the drawn opening, so the art always covers the hole; nil when the mouth is closed.
func (mk *mouthKit) lips(ms MouthShape) func(u float64) (V2, V2) {
	if ms.Up == 0 && ms.Down == 0 {
		return nil
	}
	return func(u float64) (V2, V2) {
		c := 2*u - 1
		x := mk.cx + c*mk.hw*ms.widthOr()
		yu, yl := mk.edges(c, ms)
		mid, _ := mk.edges(c, MouthShape{Width: ms.Width, Lift: ms.Lift})
		return V2{x, mid + lipsOpen*(yu-mid)}, V2{x, mid + lipsOpen*(yl-mid)}
	}
}

// browKit is one brow: a strip along its line.
type browKit struct {
	part int
	s    []float64 // each vertex's place along the brow from its inner end
	e    int
}

func (k *Kit) addBrow(b int) {
	f, fr := k.Face, k.Frame
	br := &f.Brows[b]
	if len(br.Line) < 2 {
		k.brows[b].part = -1
		return
	}
	maxT := 0.0
	for _, t := range br.Thick {
		maxT = max(maxT, t)
	}
	half := maxT/2 + 2.5
	line := basebodyLine(br.Line)
	bk := &k.brows[b]
	bk.e = b
	p := Part{Name: browName(b), Layer: LayerLines}
	const cols = 32
	base := p.grid(cols, 2, func(i, j int) (V3, V3, V2) {
		s := float64(i) / cols
		// A little past each end, so the stroke's tapered tips are whole.
		ext := -0.05 + 1.1*s
		pt, nrm := line(ext)
		q := Pt{pt.X + nrm.X*half*float64(j-1), pt.Y + nrm.Y*half*float64(j-1)}
		wp := fr.World(q)
		pos, n := k.skinAt(wp[0], wp[1])
		bk.s = append(bk.s, min(max(ext, 0), 1))
		return add3(pos, scale3(n, browLift)), n, V2{q.X, q.Y}
	})
	p.bind(base, BoneHead)
	p.cell = len(k.Cells)
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, s := range p.src {
		x0, y0, x1, y1 = min(x0, s[0]), min(y0, s[1]), max(x1, s[0]), max(y1, s[1])
	}
	k.Cells = append(k.Cells, Cell{Name: p.Name, Kind: cellBrow, Eye: b, Win: [4]float64{x0, y0, x1, y1}, K: browTexels})
	p.faceFront()
	bk.part = len(k.Parts)
	k.Parts = append(k.Parts, p)
}

func browName(b int) string {
	if b == 0 {
		return "browRight"
	}
	return "browLeft"
}

// basebodyLine is ps as a curve by length, extended straight past its ends, with its unit normal; t from 0 at ps[0] to 1 at its end.
func basebodyLine(ps []Pt) func(t float64) (Pt, Pt) {
	cum := []float64{0}
	for i := 1; i < len(ps); i++ {
		cum = append(cum, cum[i-1]+math.Hypot(ps[i].X-ps[i-1].X, ps[i].Y-ps[i-1].Y))
	}
	total := cum[len(cum)-1]
	return func(t float64) (Pt, Pt) {
		d := t * total
		i := 0
		for i < len(cum)-2 && cum[i+1] < d {
			i++
		}
		a, b := ps[i], ps[i+1]
		seg := cum[i+1] - cum[i]
		u := 0.0
		if seg > 0 {
			u = (d - cum[i]) / seg
		}
		dx, dy := b.X-a.X, b.Y-a.Y
		l := math.Hypot(dx, dy)
		if l == 0 {
			l = 1
		}
		// The normal points up the image, away from the eye below.
		n := Pt{dy / l, -dx / l}
		if n.Y > 0 {
			n = Pt{-n.X, -n.Y}
		}
		return Pt{a.X + dx*u, a.Y + dy*u}, n
	}
}

// Posed is where every vertex of every part lies in state st, in Parts' order.
func (k *Kit) Posed(st State) [][]V3 {
	out := make([][]V3, len(k.Parts))
	for i, p := range k.Parts {
		out[i] = p.Pos
	}
	ms := k.mouthShape(st)
	mk := &k.mouth
	// The skin: the template posed, its lids and lips placed and its jaw turned to follow the drawn mouth's lower edge part of the way.
	var pose basebody.Pose
	for e := range 2 {
		pose.Lids[e] = k.eyes[e].lids(st.Lids[e])
	}
	pose.Lips = mk.lips(ms)
	if ms.Down > 0 {
		d := math.Hypot(mk.y0-k.Head.JawPivot[1], k.Head.Spec.Origin[2]+0.1-k.Head.JawPivot[2])
		pose.Jaw = 0.45 * ms.Down * mk.hw / d
	}
	all := k.Head.Posed(pose)
	skin := make([]V3, len(k.skin.From))
	for v, from := range k.skin.From {
		skin[v] = all[from]
	}
	out[0] = skin
	for e := range 2 {
		ek := &k.eyes[e]
		lid := ek.lids(st.Lids[e])
		ir := k.Frame.World(k.Face.Eyes[e].Iris.C)
		// The eyeball's parts go under the skin outside the opening as the lids leave it, which a lid half closed over a sideways look would otherwise show above it.
		opening := ek.opening(lid)
		out[ek.iris] = ek.under(ek.eyeLook(ek.irisBall, st.Look[e], st.Iris, ir), opening, irisUnder, irisMargin)
		if lid.Upper != nil || lid.Lower != nil {
			out[ek.white] = ek.under(ek.whiteBall, opening, whiteUnder, whiteMargin)
		}
		// Closing, the eye sinks into its socket, so no part of it shows between the lid's facets once shut.
		if c := st.Lids[e].Close; c > 0 {
			out[ek.white] = ek.sink(out[ek.white], c)
			out[ek.iris] = ek.sink(out[ek.iris], c)
		}
		lp := &k.Parts[ek.lash]
		n := len(ek.lashAnchor)
		pos := k.strip(ek, lp.Pos[:n], ek.lashAnchor, lid, st.Lids[e].Close, true)
		if len(ek.lowAnchor) > 0 {
			pos = append(pos, k.strip(ek, lp.Pos[n:], ek.lowAnchor, lid, st.Lids[e].Close, false)...)
		}
		out[ek.lash] = pos
	}
	for b := range 2 {
		bk := &k.brows[b]
		if bk.part < 0 || st.Brows[b] == [2]float64{} {
			continue
		}
		hh := k.eyes[b].hh
		rest := k.Parts[bk.part].Pos
		pos := make([]V3, len(rest))
		for v, p := range rest {
			dy := lerp(st.Brows[b][0], st.Brows[b][1], bk.s[v]) * hh
			s0, _ := k.skinAt(p[0], p[1])
			s1, _ := k.skinAt(p[0], p[1]+dy)
			pos[v] = V3{p[0], p[1] + dy, p[2] + s1[2] - s0[2]}
		}
		out[bk.part] = pos
	}
	if ms != k.restMouth() {
		place := func(src []V2, rest []V3, line bool) []V3 {
			pos := make([]V3, len(rest))
			for v, s := range src {
				c := s[0]
				yu, yl := mk.edges(c, ms)
				y := lerp(yu, yl, s[1])
				lift := mouthLift
				if line {
					y = yu - s[1]*mk.thick/2
					lift = lineLift
				}
				x := mk.cx + c*mk.hw*ms.widthOr()
				p, n := k.skinAt(x, y)
				pos[v] = add3(p, scale3(n, lift))
				// Below the line the chin has turned with the jaw: follow the skin there forward or back.
				if pose.Jaw != 0 && y < mk.y0 {
					q := k.Head.JawTurn(p, pose.Jaw, 0, 0)
					w := k.Head.JawWeight(p, false, false)
					pos[v][2] += w * (q[2] - p[2])
				}
			}
			return pos
		}
		out[mk.inside] = place(mk.insideSrc, k.Parts[mk.inside].Pos, false)
		out[mk.line] = place(mk.lineSrc, k.Parts[mk.line].Pos, true)
	}
	return out
}
