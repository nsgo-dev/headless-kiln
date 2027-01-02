package furcoat

import (
	"image"
	"math"
	"testing"
)

// TestLyingFurIsWhole combs a coat flat: each strand's tip steps further sideways from shell to shell than the strand is thick, so its slices are drawn longer, along the way it lies on every piece of the unfolded fur, or the coat would break up into the teeth of a comb.
func TestLyingFurIsWhole(t *testing.T) {
	o := Options{Length: 0.05, Clump: 0.5, Seed: 1, Comb: [3]float64{0, 0, -1.5}}
	b := pet(t)
	st := grow(t, b, o)
	part := &b.Drawables[0].Parts[2]
	pos, uv := part.Mesh.Positions, part.Mesh.UVs
	n := len(pos) / st.Shells
	tile := patternCells * o.cell()
	along, across, longest := 0.0, 0.0, 0.0
	for t := 0; t < len(part.Mesh.Indices)/st.Shells; t += 3 {
		v := part.Mesh.Indices[t : t+3]
		p0, e1, e2 := array(pos[v[0]]), sub(array(pos[v[1]]), array(pos[v[0]])), sub(array(pos[v[2]]), array(pos[v[0]]))
		u1, v1 := float64(uv[v[1]].X-uv[v[0]].X), float64(uv[v[1]].Y-uv[v[0]].Y)
		u2, v2 := float64(uv[v[2]].X-uv[v[0]].X), float64(uv[v[2]].Y-uv[v[0]].Y)
		d := u1*v2 - u2*v1
		if math.Abs(d) < 1e-12 {
			continue
		}
		toU, toV := scale(sub(scale(e1, v2), scale(e2, v1)), 1/d), scale(sub(scale(e2, u1), scale(e1, u2)), 1/d)
		// The last step of a strand, from the last but one shell to the last.
		last := sub(array(pos[(st.Shells-1)*n+int(v[0])]), array(pos[(st.Shells-2)*n+int(v[0])]))
		out := unit(p0)
		last = sub(last, scale(out, dot(last, out)))
		area := norm(cross(e1, e2))
		along += area * dot(last, toV) / dot(toV, toV) * tile / o.cell()
		across += area * math.Abs(dot(last, toU)/dot(toU, toU)) * tile / o.cell()
		longest += area * norm(last) / o.cell()
	}
	if along < 0.65*longest || across > 0.35*longest {
		t.Errorf("of steps of %.3f the strands go %.3f along the pattern and %.3f across it", longest, along, across)
	}
	wide, long := runs(newPattern(o, 0))
	if r := long / wide; r < 0.8 || r > 1.25 {
		t.Errorf("slices of standing strands are %.1f texels wide and %.1f long", wide, long)
	}
	wide, long = runs(newPattern(o, 3))
	if long < wide+1.5*patternTexels {
		t.Errorf("slices of strands that step 3 cells from shell to shell are %.1f texels wide and %.1f long", wide, long)
	}
}

// runs are the mean lengths, in texels, of what of the strands passes a shell at 0.7 of the fur, across and along the pattern.
func runs(p *strands) (wide, long float64) {
	mean := func(at func(a, b int) int) float64 {
		sum, n := 0, 0
		for a := range patternSize {
			for b := range patternSize {
				if p.high[at(a, b)] < 0.7 {
					continue
				}
				sum++
				if p.high[at(a, wrap(b+1, patternSize))] < 0.7 {
					n++
				}
			}
		}
		return float64(sum) / float64(max(n, 1))
	}
	return mean(func(a, b int) int { return a*patternSize + b }), mean(func(a, b int) int { return b*patternSize + a })
}

// TestMarkingsAreNotBlocks looks at a marking of short standing fur: the colour changes little from one texel to the next, where strands that each kept the colour of their root would end it in the squares of their cells.
func TestMarkingsAreNotBlocks(t *testing.T) {
	g := &cells{size: [2]int{4, 4}, col: make([][3]float64, 16), lin: make([][3]float64, 16)}
	for i := range g.col {
		if i%4 > 1 {
			g.col[i] = [3]float64{1, 1, 1}
		}
	}
	last := 0.0
	for x := 0.0; x <= 4; x += 1.0 / patternTexels {
		col, _ := g.at(x, 2)
		if col[0] < last-1e-9 || col[0]-last > 1.5/patternTexels {
			t.Errorf("the colour goes from %.3f to %.3f within a texel at %.3f", last, col[0], x)
		}
		last = col[0]
	}
	if last != 1 {
		t.Errorf("the marking ends at %.3f", last)
	}
}

// TestFurEndsAtTheSkin grows fur on half a ball: beyond the border to the bare half no strand passes any shell, though the shells' triangles reach across it, so the coat ends along the border and not along the edges of its triangles.
func TestFurEndsAtTheSkin(t *testing.T) {
	b := pet(t)
	d := b.Drawables[0]
	ball := d.Parts[0].Mesh.Positions
	st, err := Grow(b, d, func(pi, v int) Cover {
		if pi != 0 {
			return Cover{}
		}
		share := min(max(0.5+10*float64(ball[v].Y), 0), 1)
		return Cover{Share: share, Bare: 1 - share}
	}, Options{Length: 0.05, Clump: 0.5, Triangles: 40000})
	if err != nil {
		t.Fatal(err)
	}
	p := &d.Parts[2]
	if st.MapWidth == 0 || Shells(p) != st.Shells {
		t.Fatalf("a coat of %d shells that ends at bare skin: %+v", Shells(p), st)
	}
	tex := p.Material.BaseColorTexture.Image.(*image.NRGBA)
	border, inside := 0, 0
	for v := range len(p.Mesh.Positions) / st.Shells {
		y := p.Mesh.Positions[v].Y
		alpha := float64(tex.NRGBAAt(int(p.Mesh.UVs[v].X*float32(st.MapWidth)), int(p.Mesh.UVs[v].Y*float32(st.MapHeight))).A) / 255
		switch {
		case y < -0.01:
			border++
			if alpha > patternCutoff+0.005 {
				t.Errorf("%.3f m below the middle of the border strands still reach %.3f", -y, alpha)
			}
		case y > 0.15:
			inside++
			if alpha < patternCutoff+0.9*(1-patternCutoff)*undercoat {
				t.Errorf("the coat has a hole %.3f m above its border: %.3f", y, alpha)
			}
		}
	}
	if border == 0 || inside == 0 {
		t.Errorf("%d corners at the border, %d inside", border, inside)
	}
}
