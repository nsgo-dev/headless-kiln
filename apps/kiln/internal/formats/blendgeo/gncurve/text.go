package gncurve

import (
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gngeom"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendtext"
)

// String to Curves lays text out as text objects do, through package blendtext, and places an instance of each character's outline curves at its pen position.

// The Pivot Point menu's items, as it numbers them.
const (
	pivotMidpoint = iota
	pivotTopLeft
	pivotTopCenter
	pivotTopRight
	pivotBottomLeft
	pivotBottomCenter
	pivotBottomRight
)

// glyphResolution is the Bezier resolution of the curves String to Curves makes.
const glyphResolution = 12

// stringToCurves gives an instance per character of String laid out in Font, each placing the character's outline as Bezier curves, with the line and word it is in and its pivot point as fields on the instances, and the text a truncating box leaves out.
func stringToCurves(x *gn.Exec) error {
	str, err := x.Single("String", gn.TString)
	if err != nil {
		return err
	}
	nums := map[string]float64{}
	for _, k := range []string{"Size", "Character Spacing", "Word Spacing", "Line Spacing", "Text Box Width", "Text Box Height"} {
		v, err := x.Single(k, gn.TFloat)
		if err != nil {
			return err
		}
		nums[k] = float64(v.F[0])
	}
	menus := map[string]int32{}
	for _, k := range []string{"Align X", "Align Y", "Pivot Point", "Overflow"} {
		v, err := x.Single(k, gn.TMenu)
		if err != nil {
			return err
		}
		menus[k] = v.I[0]
	}
	fv, err := x.In("Font")
	if err != nil {
		return err
	}
	if x.Env.Scene == nil {
		return errors.New("it lays text out only in a scene, which holds its font")
	}
	owner := ""
	if x.Env.Object != nil {
		owner = x.Env.Object.Name
	}
	// Without a font Blender uses its built-in one, which kiln replaces as a text object's.
	var font *blendtext.Font
	if fv.ID.Valid() {
		font = x.Env.Scene.Font(fv.ID, owner)
	} else {
		font = x.Env.Scene.BuiltinFont(owner)
	}
	if font == nil {
		return errors.New("its font could not be read")
	}
	overflow := blendtext.Overflow(menus["Overflow"])
	runes := []rune(str.S[0])
	t := &blendtext.Text{
		Fonts: [4]*blendtext.Font{font}, Size: nums["Size"],
		CharSpacing: nums["Character Spacing"], WordSpacing: nums["Word Spacing"], LineSpacing: nums["Line Spacing"],
		Align: blendtext.Align(menus["Align X"]), AlignY: blendtext.AlignY(menus["Align Y"]), Overflow: overflow,
		Box: blendtext.Box{W: nums["Text Box Width"], H: nums["Text Box Height"]}, BoxHeightTruncates: true, Resolution: glyphResolution,
	}
	for _, r := range runes {
		t.Chars = append(t.Chars, blendtext.Char{Rune: r})
	}
	res := t.Layout()
	// A character's word counts the spaces and line breaks up to it.
	words := make([]int32, len(runes))
	var w int32
	for i, r := range runes {
		if r == ' ' || r == '\n' {
			w++
		}
		words[i] = w
	}
	var refs []*gn.Reference
	byRune := map[rune]int32{}
	empty := int32(-1)
	n := len(res.Glyphs)
	idx := make([]int32, n)
	xf := make([]gn.Mat4, n)
	lines, wordOf := gn.NewArray(gn.TInt, n), gn.NewArray(gn.TInt, n)
	pivots := gn.NewArray(gn.TVector, n)
	last := -1
	for k, gl := range res.Glyphs {
		last = max(last, gl.Index)
		r := runes[gl.Index]
		switch ref, ok := byRune[r]; {
		case ok:
			idx[k] = ref
		case len(gl.Splines) == 0:
			// Characters without an outline share one empty reference.
			if empty < 0 {
				empty = int32(len(refs))
				refs = append(refs, &gn.Reference{Geometry: &gn.Geometry{}})
			}
			idx[k], byRune[r] = empty, empty
		default:
			idx[k], byRune[r] = int32(len(refs)), int32(len(refs))
			refs = append(refs, &gn.Reference{Geometry: &gn.Geometry{Curves: glyphCurves(gl.Splines), Name: string(r)}})
		}
		m := gn.Identity
		m[12], m[13] = float32(gl.X), float32(gl.Y)
		xf[k] = m
		lines.I[k], wordOf.I[k] = int32(gl.Line), words[gl.Index]
		pivots.SetVec(k, pivot(gl.Splines, int(menus["Pivot Point"])))
	}
	var remainder string
	if res.Truncated > 0 {
		remainder = string(runes[last+1:])
	}
	names := map[string]string{"Line": gn.NewAnonymous("Line"), "Word": gn.NewAnonymous("Word"), "Pivot Point": gn.NewAnonymous("Pivot Point")}
	var g *gn.Geometry
	if n > 0 {
		in := gngeom.NewInstances(refs, idx, xf)
		in.Set(&gn.Attribute{Name: names["Line"], Domain: gn.Instance, DataType: gn.DInt, Data: lines})
		in.Set(&gn.Attribute{Name: names["Word"], Domain: gn.Instance, DataType: gn.DInt, Data: wordOf})
		in.Set(&gn.Attribute{Name: names["Pivot Point"], Domain: gn.Instance, DataType: gn.DFloat3, Data: pivots})
		g = &gn.Geometry{Instances: in}
	} else {
		g = &gn.Geometry{}
	}
	x.Set("Curve Instances", gn.GeometryValue(g))
	x.SetField("Remainder", gn.Single(gn.StringValue(remainder)))
	x.SetField("Line", gn.FromInput(gn.TInt, gn.NamedInput{Name: names["Line"], Type: gn.TInt}))
	x.SetField("Word", gn.FromInput(gn.TInt, gn.NamedInput{Name: names["Word"], Type: gn.TInt}))
	x.SetField("Pivot Point", gn.FromInput(gn.TVector, gn.NamedInput{Name: names["Pivot Point"], Type: gn.TVector}))
	return nil
}

// pivot returns the point of the outline splines' bounds mode picks, the origin for no outline.
func pivot(splines []blendcurve.Spline, mode int) gn.Vec3 {
	if len(splines) == 0 {
		return gn.Vec3{}
	}
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, s := range splines {
		for _, p := range s.Points {
			for a := range 2 {
				lo[a], hi[a] = min(lo[a], p.Pos[a]), max(hi[a], p.Pos[a])
			}
		}
	}
	px, py := (lo[0]+hi[0])/2, (lo[1]+hi[1])/2
	switch mode {
	case pivotTopLeft, pivotBottomLeft:
		px = lo[0]
	case pivotTopRight, pivotBottomRight:
		px = hi[0]
	}
	switch mode {
	case pivotTopLeft, pivotTopCenter, pivotTopRight:
		py = hi[1]
	case pivotBottomLeft, pivotBottomCenter, pivotBottomRight:
		py = lo[1]
	}
	return gn.Vec3{X: float32(px), Y: float32(py)}
}

// glyphCurves returns a character's outline splines as the closed Bezier curves String to Curves makes of them, with the built-in attributes Blender writes on them: a vector handle where the outline runs straight, free beside it and between two curved segments meeting at a corner, and aligned where they meet smoothly.
func glyphCurves(splines []blendcurve.Spline) *gn.Curves {
	np := 0
	for _, s := range splines {
		np += len(s.Points)
	}
	nc := len(splines)
	pos, left, right := gn.NewArray(gn.TVector, np), gn.NewArray(gn.TVector, np), gn.NewArray(gn.TVector, np)
	tl, tr := gn.NewArray(gn.TInt, np), gn.NewArray(gn.TInt, np)
	radius, tilt := gn.NewArray(gn.TFloat, np), gn.NewArray(gn.TFloat, np)
	types, cyclic, res, normal := gn.NewArray(gn.TInt, nc), gn.NewArray(gn.TBool, nc), gn.NewArray(gn.TInt, nc), gn.NewArray(gn.TInt, nc)
	c := &gn.Curves{CurveOffsets: []int32{0}}
	i := 0
	vec := func(v blendcurve.Vec3) gn.Vec3 { return gn.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])} }
	for k, s := range splines {
		for _, p := range s.Points {
			pos.SetVec(i, vec(p.Pos))
			left.SetVec(i, vec(p.Left))
			right.SetVec(i, vec(p.Right))
			smooth := !p.LeftVector && !p.RightVector && collinear(p)
			tl.I[i], tr.I[i] = handleSide(p.LeftVector, smooth), handleSide(p.RightVector, smooth)
			radius.F[i] = 1
			i++
		}
		c.CurveOffsets = append(c.CurveOffsets, int32(i))
		types.I[k], cyclic.B[k], res.I[k], normal.I[k] = bezier, true, glyphResolution, normalZUp
	}
	set := func(name string, d gn.Domain, dt gn.DataType, a *gn.Array) {
		c.Set(&gn.Attribute{Name: name, Domain: d, DataType: dt, Data: a})
	}
	set("position", gn.Point, gn.DFloat3, pos)
	set("curve_type", gn.Curve, gn.DInt8, types)
	set("cyclic", gn.Curve, gn.DBool, cyclic)
	set("radius", gn.Point, gn.DFloat, radius)
	set("tilt", gn.Point, gn.DFloat, tilt)
	set("resolution", gn.Curve, gn.DInt, res)
	set("handle_left", gn.Point, gn.DFloat3, left)
	set("handle_right", gn.Point, gn.DFloat3, right)
	set("handle_type_left", gn.Point, gn.DInt8, tl)
	set("handle_type_right", gn.Point, gn.DInt8, tr)
	set("normal_mode", gn.Curve, gn.DInt8, normal)
	return c
}

// handleSide is the type of a handle that is a vector handle or not, on a point where the outline runs smoothly or not.
func handleSide(vector, smooth bool) int32 {
	switch {
	case vector:
		return handleVector
	case smooth:
		return handleAlign
	}
	return handleFree
}

// collinear reports whether a point's handles lie on one line through it, pointing opposite ways, as the outline's smooth points have them: Blender's glyphs show at most 0.006 of the handles' lengths across, and 0.87 at a corner.
func collinear(p blendcurve.Point) bool {
	ux, uy := p.Pos[0]-p.Left[0], p.Pos[1]-p.Left[1]
	vx, vy := p.Right[0]-p.Pos[0], p.Right[1]-p.Pos[1]
	n := math.Hypot(ux, uy) * math.Hypot(vx, vy)
	return n > 0 && ux*vx+uy*vy > 0 && math.Abs(ux*vy-uy*vx) <= 0.05*n
}
