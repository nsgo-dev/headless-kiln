package review

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestWords(t *testing.T) {
	for name, want := range map[string][]string{
		"LeftEye.001": {"left", "eye"}, "coat_hair": {"coat", "hair"}, "fur": {"fur"}, "": nil, "x9y": {"x", "y"}, "ABS": {"abs"},
	} {
		if got := words(name); !slices.Equal(got, want) {
			t.Errorf("words(%q) = %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]bool{"eyes": true, "big_iris": true, "eyelet": false, "RightEye": true, "keyed": false} {
		if called(eyeWords, name) != want {
			t.Errorf("called(%q) = %t", name, !want)
		}
	}
}

// TestQuestions checks that a review asks about what the model has: a face where there are eyes, what is behind glass, what hair is like, and how worn metal is, each at a place that shows it, and nothing of the kind about a plain wall.
func TestQuestions(t *testing.T) {
	part := func(name string, at, size math3d.Vec3, m scenemodel.Material) scenemodel.Part {
		m.Name = name
		return scenemodel.Part{Mesh: block(at, size), Material: m}
	}
	body := part("skin", math3d.Vec3{Y: 1}, math3d.Vec3{X: 1, Y: 2, Z: 1}, wood)
	eye := func(x float32) scenemodel.Part {
		return part("iris", math3d.Vec3{X: x, Y: 1.6, Z: 0.52}, math3d.Vec3{X: 0.15, Y: 0.15, Z: 0.1}, white)
	}
	glass := white
	glass.Transmission = 1
	ask := func(named []Named, parts ...scenemodel.Part) map[string]Question {
		rep, err := Look(model(t, parts...), Options{Path: "m.glb", Named: named})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]Question{}
		for i, q := range rep.Questions {
			if out[q.Tile] = q; q.Text == "" || q.Spot == nil || q.Spot.Radius <= 0 {
				t.Errorf("%s: %+v", q.Tile, q)
			}
			if shown := slices.ContainsFunc(rep.Spots, func(s Spot) bool { return s.Tile == q.Tile }); shown != q.Pictured || i < askTiles && !shown {
				t.Errorf("%s: question %d is shown: %t, pictured: %t", q.Tile, i, shown, q.Pictured)
			}
		}
		if len(rep.Shown) == 0 {
			t.Error("the large picture shows nothing of the model")
		}
		return out
	}

	got := ask(nil, body, eye(-0.25), eye(0.25))
	q, ok := got["FACE"]
	if !ok || q.Spot.From.Z < 0.9 || q.Spot.At.Y < 1.5 || q.Spot.Radius > 0.65 {
		t.Errorf("two eyes ask %+v", got)
	}
	frog := part("FrogEye", math3d.Vec3{X: 0.4, Y: 0.05, Z: 0.55}, math3d.Vec3{X: 0.05, Y: 0.05, Z: 0.05}, white)
	if got := ask(nil, frog, body, eye(-0.25), eye(0.25)); got["FACE"].Spot == nil || got["FACE"].Spot.At != q.Spot.At {
		t.Errorf("with a small animal at its feet, two eyes ask %+v", got["FACE"])
	}
	hips := Named{Names: []string{"Hips"}, Box: math3d.AABB{Min: math3d.Vec3{X: -0.3, Y: 0.8, Z: -0.3}, Max: math3d.Vec3{X: 0.3, Y: 1, Z: 0.3}}}
	head := Named{Names: []string{"Head"}, Box: math3d.AABB{Min: math3d.Vec3{X: -0.3, Y: 1.5, Z: -0.3}, Max: math3d.Vec3{X: 0.3, Y: 2, Z: 0.5}}}
	if got := ask([]Named{hips, head, {Names: []string{"LeftFoot"}, Box: math3d.AABB{Min: math3d.Vec3{X: 0.1, Z: 0.1}, Max: math3d.Vec3{X: 0.5, Y: 0.2, Z: 0.5}}}}, body); got["FEET"].Spot == nil || got["FEET"].Spot.At.Y > 0.2 || got["FACE"].Spot == nil || got["FACE"].Spot.At.Y < 1.5 {
		t.Errorf("a skeleton asks %+v", got)
	}
	if got := ask(nil, body, part("pane", math3d.Vec3{Y: 1, Z: 0.55}, math3d.Vec3{X: 0.6, Y: 0.6, Z: 0.05}, glass)); got["GLASS"].Spot == nil {
		t.Errorf("glass asks %+v", got)
	}
	if got := ask(nil, part("dome", math3d.Vec3{Y: 1}, math3d.Vec3{X: 1, Y: 2, Z: 1}, glass), part("post", math3d.Vec3{Y: 3}, math3d.Vec3{X: 0.1, Y: 2, Z: 0.1}, wood)); got["BARE"].Spot != nil {
		t.Errorf("bare glass asks %+v", got)
	}
	if got := ask(nil, body, part("coat_hair", math3d.Vec3{Y: 1, Z: 0.6}, math3d.Vec3{X: 1, Y: 1.5, Z: 0.1}, wood)); got["FUR"].Spot == nil {
		t.Errorf("hair asks %+v", got)
	}
	if got := ask(nil, part("bronze", math3d.Vec3{Y: 1}, math3d.Vec3{X: 1, Y: 2, Z: 1}, steel)); got["METAL"].Spot == nil {
		t.Errorf("metal asks %+v", got)
	}
	got = ask(nil, body)
	if q, ok := got["BARE"]; len(got) != 1 || !ok || q.Weight < 1 {
		t.Errorf("a bare block asks %+v", got)
	}
}

// TestCreature checks that what has parts named like those of a body is not taken for a creature, and what has the body is, by the names in files of both kinds.
func TestCreature(t *testing.T) {
	for _, c := range []struct {
		names string
		want  bool
	}{
		{"top apron leg leg leg leg foot drawer", false},
		{"base foot neck arm head shade switch", false},
		{"body tripod leg head arm knob", false},
		{"body face hand hand feet bell hammer", false},
		{"handle head claw eye face cheek", false},
		{"body eye eye jaw thread", false},
		{"body iris lens ring shutter", false},
		{"body nose tail wing wing gear", false},
		{"body neck head bridge tuners", false},
		{"jar belly lip lid leaf", false},
		{"bolt thumb nut head", false},
		{"helm visor plume", false},
		{"helm head chest greave foot finger", true},
		{"body pupil pupil", true},
		{"trunk head eye eye tail", true},
		{"Hips Spine Head LeftUpLeg LeftFoot", true},
		{"body head arm hand leg", true},
		{"torso beak wing", true},
		{"hide paw thigh", true},
	} {
		b := model(t)
		b.Drawables = nil
		for i, n := range strings.Fields(c.names) {
			d := model(t, scenemodel.Part{Mesh: block(math3d.Vec3{X: float32(i)}, math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}), Material: wood}).Drawables[0]
			d.Object, d.Parts[0].Material.Name = n, n
			b.Drawables = append(b.Drawables, d)
		}
		rep, err := Look(b, Options{Path: "m.glb"})
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.ContainsFunc(rep.Questions, func(q Question) bool { return q.Tile == "FACE" || q.Tile == "FEET" }); got && !c.want {
			t.Errorf("%s: asks %+v", c.names, rep.Questions)
		}
		s := &surface{diag: 100}
		if got := s.creature(Options{Named: namedOnly(c.names)}); got != c.want {
			t.Errorf("%s: a creature is %t", c.names, got)
		}
	}
}

// namedOnly are the words of names as things of a metre beside each other.
func namedOnly(names string) []Named {
	var out []Named
	for i, n := range strings.Fields(names) {
		out = append(out, Named{Names: []string{n}, Box: math3d.AABB{Min: math3d.Vec3{X: float32(2 * i)}, Max: math3d.Vec3{X: float32(2*i) + 1, Y: 1, Z: 1}}})
	}
	return out
}

// TestQuestionsBesidePlaces checks that the pictures asked for leave the questions a row of their own.
func TestQuestionsBesidePlaces(t *testing.T) {
	b := model(t, scenemodel.Part{Mesh: block(math3d.Vec3{Y: 1}, math3d.Vec3{X: 1, Y: 2, Z: 1}), Material: wood})
	places := make([]Place, 4)
	for i := range places {
		places[i].Box = math3d.AABB{Min: math3d.Vec3{X: -0.5, Y: float32(i) / 2, Z: 0.4}, Max: math3d.Vec3{X: 0.5, Y: float32(i+1) / 2, Z: 0.5}}
	}
	rep, err := Look(b, Options{Path: "m.glb", Places: places})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Spots) != 8 || rep.Spots[4].Tile == "" {
		t.Errorf("%d tiles, the fifth %+v", len(rep.Spots), rep.Spots[min(4, len(rep.Spots)-1)])
	}
}
