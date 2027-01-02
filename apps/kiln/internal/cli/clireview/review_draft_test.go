package clireview

import (
	"encoding/binary"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/review"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestBlurredCloseUps measures the texels of a close-up on a square metre that a whole map of draftMaps texels covers.
func TestBlurredCloseUps(t *testing.T) {
	part := scenemodel.Part{Mesh: render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}},
		UVs:       []math3d.Vec2{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode("square"), Parts: []scenemodel.Part{part}}}}
	// 270 pixels over 0.05 m are 5.3 times the 1024 texels of a metre, and over 1.4 m fewer than them.
	near, far := []review.Spot{{Place: 1, At: math3d.Vec3{X: 0.9, Y: 0.1}, Radius: 0.025}}, []review.Spot{{Place: 1, At: math3d.Vec3{X: 0.5, Y: 0.5}, Radius: 0.7}}
	set := func(side int) {
		b.Drawables[0].Parts[0].Material.BaseColorTexture = &scenemodel.Texture{Image: image.NewRGBA(image.Rect(0, 0, side, side))}
	}
	if blurred(b, near, 270) {
		t.Error("a model without maps is blurred")
	}
	set(draftMaps)
	if !blurred(b, near, 270) {
		t.Error("a close-up of 5 pixels a texel is not blurred")
	}
	if blurred(b, far, 270) {
		t.Error("a view of 0.2 pixels a texel is blurred")
	}
	if set(2 * draftMaps); blurred(b, near, 270) {
		t.Error("larger maps are replaced by themselves")
	}
}

// TestBodyHash checks that the motion of a model is named by its mesh, skin and clips: other images of another size, which move what lies behind them in the file, and other materials keep the name, and a vertex that moved does not.
func TestBodyHash(t *testing.T) {
	glb := func(image, mesh, rough string) []byte {
		pad := func(s string, with byte) string {
			for len(s)%4 != 0 {
				s += string(with)
			}
			return s
		}
		bin := pad(image, 0)
		at := len(bin)
		bin = pad(bin+mesh, 0)
		doc := pad(fmt.Sprintf(`{"asset":{"version":"2.0"},"meshes":[{"primitives":[{"attributes":{"POSITION":0},"material":0}]}],"materials":[{"pbrMetallicRoughness":{"roughnessFactor":%s}}],"images":[{"bufferView":0,"mimeType":"image/png"}],"bufferViews":[{"buffer":0,"byteLength":%d},{"buffer":0,"byteOffset":%d,"byteLength":%d}],"accessors":[{"bufferView":1,"componentType":5126,"count":1,"type":"VEC3"}],"buffers":[{"byteLength":%d}]}`, rough, len(image), at, len(mesh), len(bin)), ' ')
		le := binary.LittleEndian
		out := le.AppendUint32([]byte("glTF"), 2)
		out = le.AppendUint32(out, uint32(28+len(doc)+len(bin)))
		out = append(le.AppendUint32(out, uint32(len(doc))), "JSON"+doc...)
		return append(le.AppendUint32(out, uint32(len(bin))), "BIN\x00"+bin...)
	}
	was := bodyHash(glb("a small image", "0123456789ab", "0.5"))
	if got := bodyHash(glb("an image of another, larger size", "0123456789ab", "0.9")); got != was {
		t.Error("other maps and another roughness name other motion")
	}
	if got := bodyHash(glb("a small image", "0123456789ac", "0.5")); got == was {
		t.Error("another mesh has the name of the first")
	}
}

// TestReviewSaysWhatADraftLacks checks that the review of a draft says in a line which fine detail its maps do not show, and no other one does.
func TestReviewSaysWhatADraftLacks(t *testing.T) {
	doc := &ReviewResult{Draft: true}
	doc.Diagnostics = []diag.Diagnostic{{Severity: diag.Info, Code: diag.CodeSculptDraftDetail, Message: "the draft's maps are too coarse for the weave of tunic, which the full build shows"}}
	const want = "not a fault: the draft's maps are too coarse for the weave of tunic, which the full build shows"
	if lines := reviewText(doc, &review.Report{}, nil, false); !slices.Contains(lines, want) {
		t.Errorf("the review does not say %q:\n%s", want, strings.Join(lines, "\n"))
	}
	doc.Draft = false
	if lines := reviewText(doc, &review.Report{}, nil, false); slices.Contains(lines, want) {
		t.Error("the review of a full build speaks of a draft")
	}
}

// TestReviewSaysWhatWasLowered checks that the review of a build whose shells were sampled more coarsely than asked says so once, before its verdict and the questions.
func TestReviewSaysWhatWasLowered(t *testing.T) {
	lowered := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeSculptResolutionLowered, Message: "75 of the group's shells were sampled at resolution 137, not 256"}
	doc := &ReviewResult{}
	doc.Diagnostics = []diag.Diagnostic{{Severity: diag.Warning, Code: diag.CodeAssetTopology, Message: "another"}, lowered}
	lines := reviewText(doc, &review.Report{}, nil, true)
	said, verdict := slices.Index(lines, lowered.String()), slices.Index(lines, "no measurable fault")
	if said < 0 || said > verdict || slices.Contains(lines[said+1:], lowered.String()) {
		t.Errorf("line %d, and the verdict on line %d:\n%s", said, verdict, strings.Join(lines, "\n"))
	}
}

func TestReviewAtPlaceWithACamera(t *testing.T) {
	var l reviewAts
	for _, s := range []string{"orbit=70,15 on=0.1,0.2,-0.3,0.05", "orbit=70,15 look=0.1,0.2,-0.3,0.05", "orbit=70,15 on=lid,left"} {
		if err := l.Set(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	for _, a := range l[:2] {
		if a.at == nil || a.at.Z != -0.3 || a.radius != 0.05 || a.name != "" {
			t.Errorf("-at %q shows %q at %v, %g round it", a.said, a.name, a.at, a.radius)
		}
	}
	if a := l[2]; a.name != "lid,left" || a.at != nil {
		t.Errorf("-at %q shows %q at %v", a.said, a.name, a.at)
	}
}
