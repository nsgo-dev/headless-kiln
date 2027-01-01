package scenesurface

import (
	"image"
	"maps"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
)

func lit(name string, r, g, b float32) *scenemodel.Material {
	m := &scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: 0.02, Y: 0.03, Z: 0.2, W: 1}, Emissive: math3d.Vec3{X: r, Y: g, Z: b}}
	return m
}

func TestClassifyGlow(t *testing.T) {
	for _, c := range []struct {
		m    *scenemodel.Material
		want Surface
	}{
		{lit("ember", 1, 0.2, 0.02), Ember},
		{lit("hot_coals", 2, 0.4, 0), Ember},
		{lit("fire_glow", 1.5, 0.35, 0.02), Ember},
		{&scenemodel.Material{Name: "ember", BaseColor: math3d.Vec4{X: 0.75, Y: 0.08, Z: 0.01, W: 1}}, Ember},
		{lit("flame", 1, 0.5, 0.1), Plain},
		{lit("fire_flame", 1, 0.5, 0.1), Plain},
		// A blue coal is a gem or a screen's picture, and one without light is out.
		{lit("coal_lamp", 0.1, 0.3, 1), Plain},
		{lit("coal", 0, 0, 0), Paint},
		{&scenemodel.Material{Name: "bread_a", BaseColor: math3d.Vec4{X: 0.5, Y: 0.25, Z: 0.07, W: 1}}, Bread},
		{&scenemodel.Material{Name: "bread_board", BaseColor: math3d.Vec4{X: 0.5, Y: 0.25, Z: 0.07, W: 1}}, Wood},
		{lit("dusk_sky", 0, 0, 0), Paint},
		{lit("dusk_sky", 1, 0.4, 0.2), Sky},
		{lit("sky_blue_glow", 0.2, 0.5, 1), Plain},
	} {
		if got := Classify(c.m); got != c.want {
			t.Errorf("%s: %s, want %s", c.m.Name, got, c.want)
		}
	}
}

// TestDressSky holds that a pane fades from its light at the foot to its colour at the top.
func TestDressSky(t *testing.T) {
	b := model([]string{"dusk_sky"}, box(1, 1, 0.01))
	p := &b.Drawables[0].Parts[0]
	p.Material = *lit("dusk_sky", 2, 0.8, 0.2)
	dress(t, b, Options{Strength: 1})
	if p.Material.EmissiveTexture == nil || p.Material.Emissive != (math3d.Vec3{X: 2, Y: 2, Z: 2}) {
		t.Fatalf("the pane has no map or the light %v, want 2", p.Material.Emissive)
	}
	img := p.Material.EmissiveTexture.Image.(*image.NRGBA)
	top, foot := img.NRGBAAt(1, 0), img.NRGBAAt(1, skyTexels-1)
	if foot.R < 250 || foot.B > 120 || top.B < 110 || top.R > 60 {
		t.Errorf("the sky is %v above and %v below, want night blue over orange", top, foot)
	}
	for i, q := range p.Mesh.Positions {
		if want := 0.5 - q.Y; p.Mesh.UVs[i].Y < want-1e-4 || p.Mesh.UVs[i].Y > want+1e-4 {
			t.Fatalf("height %g shows row %g of the map, want %g", q.Y, p.Mesh.UVs[i].Y, want)
		}
	}
}

// bed is a square of coals, n a side and the last one far from them, each of the material that name gives it. Their corners meet, give or take the last bit.
func bed(n int, name func(i, j int) string) *scenemodel.Built {
	var meshes []render3d.Mesh
	var names []string
	for k := range n*n + 1 {
		i, j := k/n, k%n
		m := moved(chamfered(0.06, 0.05, 0.01), 0.1*float32(i))
		for v := range m.Positions {
			m.Positions[v].Z += 0.1 * float32(j)
		}
		if k == n*n {
			m = moved(m, 3)
		}
		meshes, names = append(meshes, m), append(names, name(i, j))
	}
	b := model(names, meshes...)
	for i := range names {
		m := &b.Drawables[0].Parts[i].Material
		m.BaseColor = math3d.Vec4{X: 0.02, Y: 0.02, Z: 0.02, W: 1}
		if names[i] != "coal" {
			m.BaseColor, m.Emissive = math3d.Vec4{X: 0.75, Y: 0.08, Z: 0.01, W: 1}, math3d.Vec3{X: 1, Y: 0.16}
		}
	}
	return b
}

// shown is the mean of the red of a part's map over its faces that look up, or down.
func shown(t *testing.T, p *scenemodel.Part, tex *scenemodel.Texture, up bool) float64 {
	t.Helper()
	s, err := texsample.New(tex)
	if err != nil {
		t.Fatal(err)
	}
	sum, n := 0.0, 0.0
	at := indices(&p.Mesh)
	for i := 0; i+2 < len(at); i += 3 {
		a, b, c := p.Mesh.Positions[at[i]], p.Mesh.Positions[at[i+1]], p.Mesh.Positions[at[i+2]]
		if y := b.Sub(a).Cross(c.Sub(a)).Norm().Y; up && y < 0.9 || !up && y > -0.9 {
			continue
		}
		for j := range 20 {
			for k := range 20 - j {
				u, v := (float32(j)+0.3)/20, (float32(k)+0.3)/20
				q := p.Mesh.UVs[at[i]].Scale(1 - u - v).Add(p.Mesh.UVs[at[i+1]].Scale(u)).Add(p.Mesh.UVs[at[i+2]].Scale(v))
				sum, n = sum+s.Sample(float64(q.X), float64(q.Y), true)[0], n+1
			}
		}
	}
	if n == 0 {
		t.Fatal("no face looks that way")
	}
	return sum / n
}

// TestDressEmber holds that coals have crust and fire, the fire more below and the ash above, that it dies down towards the rim of the bed, where black coal takes part in it, and that no two are alike. Each coal burns as it likes, so only means over many say anything.
func TestDressEmber(t *testing.T) {
	const n = 9
	// How many coals lie between this one and the rim.
	deep := func(i, j int) int { return min(i, j, n-1-i, n-1-j) }
	b := bed(n, func(i, j int) string {
		if i == n || deep(i, j) < 2 || i%2 == 1 && j%2 == 1 {
			return "coal"
		}
		return "ember"
	})
	res := dressAt(t, b, Options{Strength: 1, Size: 512})
	got := map[string]Surface{}
	for _, s := range res.Slots {
		got[s.Material] = s.Surface
	}
	if want := (map[string]Surface{"ember": Ember, "coal": Paint, "coal_in_fire": Ember}); !maps.Equal(got, want) {
		t.Errorf("surfaces %v, want %v", got, want)
	}
	parts := b.Drawables[0].Parts
	if parts[n*n].Material.EmissiveTexture != nil {
		t.Error("the coal far from the fire burns")
	}
	glow := parts[n*n/2].Material.EmissiveTexture
	var above, below, grey, count [n/2 + 1]float64
	black, blacks := 0.0, 0.0
	seen := map[float64]bool{}
	for k := range n * n {
		p, d := &parts[k], deep(k/n, k%n)
		if d == 0 {
			if p.Material.EmissiveTexture != nil {
				t.Fatalf("coal %d, which touches no ember, burns", k)
			}
			continue
		}
		if m := &p.Material; m.EmissiveTexture == nil || m.EmissiveTexture != glow || m.NormalTexture == nil || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
			t.Fatalf("coal %d has no maps of the fire", k)
		}
		low, top := shown(t, p, glow, false), shown(t, p, p.Material.BaseColorTexture, true)
		if d > 1 && p.Material.Name == "coal_in_fire" {
			black, blacks = black+low, blacks+1
		}
		if seen[top] {
			t.Errorf("coal %d is like another", k)
		}
		seen[top] = true
		// The middle is one coal, which says nothing by itself.
		d = min(d, 3)
		above[d] += shown(t, p, glow, true)
		below[d] += low
		grey[d] += top
		count[d]++
	}
	for d := 1; d <= 3; d++ {
		above[d], below[d], grey[d] = above[d]/count[d], below[d]/count[d], grey[d]/count[d]
	}
	black /= blacks
	t.Logf("from the rim inwards: above %.4f, below %.4f, grey %.4f; %g black coals %.4f", above[1:4], below[1:4], grey[1:4], blacks, black)
	if below[3] < 0.15 || above[3] > 0.5*below[3] {
		t.Errorf("the coals in the middle glow %.3g above and %.3g below", above[3], below[3])
	}
	if below[2] > 0.85*below[3] || below[1] > 0.65*below[2] {
		t.Errorf("the coals glow %.3g below from the rim inwards, want ever more", below[1:4])
	}
	if black < 0.25*below[3] {
		t.Errorf("the black coals among the embers glow %.3g, all there %.3g", black, below[3])
	}
	if grey[2] < 0.04 {
		t.Errorf("the tops are %.3g, want ash on them", grey[2])
	}
}

// TestColdCoalStays holds that a heap of coal without a fire is no ember, and that a flame is none.
func TestColdCoalStays(t *testing.T) {
	b := bed(2, func(int, int) string { return "coal" })
	dressAt(t, b, Options{Strength: 1, Size: 512})
	if b.Drawables[0].Parts[0].Material.EmissiveTexture != nil {
		t.Error("cold coal glows")
	}
	b = model([]string{"fire"}, chamfered(0.1, 0.4, 0.02))
	b.Drawables[0].Parts[0].Material = *lit("fire", 1, 0.4, 0.05)
	dressAt(t, b, Options{Strength: 1, Size: 512})
	if b.Drawables[0].Parts[0].Material.EmissiveTexture != nil {
		t.Error("a standing flame got a crust")
	}
}

// TestDressBread holds that a loaf is darker above than below.
func TestDressBread(t *testing.T) {
	b := model([]string{"bread"}, chamfered(0.2, 0.1, 0.02))
	m := &b.Drawables[0].Parts[0].Material
	m.BaseColor = math3d.Vec4{X: 0.5, Y: 0.25, Z: 0.07, W: 1}
	dressAt(t, b, Options{Strength: 1, Size: 512})
	p := &b.Drawables[0].Parts[0]
	if m.BaseColorTexture == nil || m.EmissiveTexture != nil {
		t.Fatal("the loaf has no crust")
	}
	if above, below := shown(t, p, m.BaseColorTexture, true), shown(t, p, m.BaseColorTexture, false); above > 0.8*below {
		t.Errorf("the crust is %.3g above and %.3g below", above, below)
	}
}
