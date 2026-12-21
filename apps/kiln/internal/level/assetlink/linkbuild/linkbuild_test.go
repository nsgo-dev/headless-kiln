package linkbuild

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetlink"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetlink/assetlinktest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// built is the part of an output's glTF JSON the tests read.
type built struct {
	Asset struct {
		Generator string                     `json:"generator"`
		Extras    map[string]json.RawMessage `json:"extras"`
	} `json:"asset"`
	Materials []struct {
		Name string `json:"name"`
		PBR  struct {
			BaseColor []float64 `json:"baseColorFactor"`
			Roughness float64   `json:"roughnessFactor"`
		} `json:"pbrMetallicRoughness"`
	} `json:"materials"`
	Meshes []struct {
		Name       string    `json:"name"`
		Weights    []float64 `json:"weights"`
		Primitives []struct {
			Material int `json:"material"`
		} `json:"primitives"`
	} `json:"meshes"`
	Nodes []struct {
		Name        string    `json:"name"`
		Children    []int     `json:"children"`
		Translation []float64 `json:"translation"`
		Rotation    []float64 `json:"rotation"`
		Scale       []float64 `json:"scale"`
	} `json:"nodes"`
	Scenes []struct {
		Nodes []int `json:"nodes"`
	} `json:"scenes"`
}

// decode checks glb loads as glTF and returns its JSON.
func decode(t *testing.T, glb []byte) built {
	t.Helper()
	if _, err := gltf.Load(glb, nil); err != nil {
		t.Fatalf("the output does not load: %v", err)
	}
	js, _, err := mediatexpack.SplitGLB("", glb)
	if err != nil {
		t.Fatal(err)
	}
	var b built
	if err := json.Unmarshal(js, &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func mustParse(t *testing.T, src string) *assetlink.File {
	t.Helper()
	f, err := assetlink.Parse("crate.link.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func material(t *testing.T, b built, name string) (base []float64, rough float64) {
	t.Helper()
	for _, m := range b.Materials {
		if m.Name == name {
			return m.PBR.BaseColor, m.PBR.Roughness
		}
	}
	t.Fatalf("no material %s", name)
	return nil, 0
}

const fullLink = `version: 1
source: crate.glb
variant: rusty
materials:
  - {slot: Paint, color: '#3366cc'}
  - {slot: Rust, roughness: 0.25}
morphs: {lid_open: 0.4}
transform: {pos: [1, 2, 3], rot: [0, 1.5707963, 0], scale: [2, 2, 2]}
`

// TestApplyOverrides holds every override: the variant switches the crate to Rust, the material overrides change only their slots, the morph weight lands on the mesh with the target and one node holds the scene's roots with the transform.
func TestApplyOverrides(t *testing.T) {
	src := assetlinktest.Source(t, 0.3)
	f := mustParse(t, fullLink)
	out, ap, err := Apply(src, f, "crate_blue", NewStamp(f, src))
	if err != nil {
		t.Fatal(err)
	}
	b := decode(t, out)
	if got := b.Meshes[0].Primitives[0].Material; got != 2 {
		t.Errorf("the crate draws material %d, want the rusty variant's 2", got)
	}
	if base, _ := material(t, b, "Paint"); math.Abs(base[2]-0.6038) > 1e-3 || base[0] > 0.1 {
		t.Errorf("Paint base colour %v, want #3366cc in linear", base)
	}
	if _, rough := material(t, b, "Rust"); rough != 0.25 {
		t.Errorf("Rust roughness %v, want 0.25", rough)
	}
	if base, rough := material(t, b, "Metal"); rough != 0.3 || base[0] != 0.6 {
		t.Errorf("Metal changed to %v, %v", base, rough)
	}
	if w := b.Meshes[0].Weights; len(w) != 1 || w[0] != 0.4 {
		t.Errorf("crate weights %v, want [0.4]", w)
	}
	if b.Meshes[1].Weights != nil {
		t.Errorf("bolt, without morph targets, got weights %v", b.Meshes[1].Weights)
	}
	if len(b.Nodes) != 3 || len(b.Scenes[0].Nodes) != 1 || b.Scenes[0].Nodes[0] != 2 {
		t.Fatalf("scene roots %v over %d nodes, want the one transform node 2", b.Scenes[0].Nodes, len(b.Nodes))
	}
	root := b.Nodes[2]
	if root.Name != "crate_blue" || len(root.Children) != 2 || root.Translation[1] != 2 || root.Scale[0] != 2 {
		t.Errorf("transform node %+v", root)
	}
	if math.Abs(root.Rotation[1]-math.Sqrt2/2) > 1e-6 || math.Abs(root.Rotation[3]-math.Sqrt2/2) > 1e-6 {
		t.Errorf("rotation %v, want a quarter turn about Y", root.Rotation)
	}
	if string(b.Asset.Extras["author"]) != `"test"` || b.Asset.Generator != "assetlinktest" {
		t.Errorf("the source's asset fields were not kept: %+v", b.Asset)
	}
	if s, ok := ReadStamp(out); !ok || s != NewStamp(f, src) {
		t.Errorf("stamp %+v, %v", s, ok)
	}
	want := Applied{Variant: "rusty", Materials: []string{"Paint", "Rust"}, Morphs: []MorphUse{{Name: "lid_open", Weight: 0.4, Meshes: 1}}, Transformed: true}
	if gj, _ := json.Marshal(ap); string(gj) != mustJSON(t, want) {
		t.Errorf("applied %s, want %s", gj, mustJSON(t, want))
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestApplyDeterministic holds that the same source and overrides give the same bytes.
func TestApplyDeterministic(t *testing.T) {
	src := assetlinktest.Source(t, 0.3)
	f := mustParse(t, fullLink)
	a, _, err := Apply(src, f, "crate", NewStamp(f, src))
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		b, _, err := Apply(bytes.Clone(src), mustParse(t, fullLink), "crate", NewStamp(f, src))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Fatal("two builds of one link differ")
		}
	}
}

// TestSourceChangeReachesEveryInstance holds the issue's guarantee: after the source changes, every link built from it carries the change and still its own overrides.
func TestSourceChangeReachesEveryInstance(t *testing.T) {
	links := map[string]*assetlink.File{
		"blue":  mustParse(t, "version: 1\nsource: crate.glb\nmaterials: [{slot: Paint, color: '#0000ff'}]\n"),
		"rusty": mustParse(t, "version: 1\nsource: crate.glb\nvariant: rusty\ntransform: {pos: [4, 0, 0]}\n"),
	}
	before, after := assetlinktest.Source(t, 0.3), assetlinktest.Source(t, 0.8)
	for name, f := range links {
		old, _, err := Apply(before, f, name, NewStamp(f, before))
		if err != nil {
			t.Fatal(err)
		}
		if r := Outdated(old, NewStamp(f, after)); r != ReasonSourceChanged {
			t.Errorf("%s: after the source changed, Outdated = %q, want %q", name, r, ReasonSourceChanged)
		}
		out, _, err := Apply(after, f, name, NewStamp(f, after))
		if err != nil {
			t.Fatal(err)
		}
		b := decode(t, out)
		if _, rough := material(t, b, "Metal"); rough != 0.8 {
			t.Errorf("%s: Metal roughness %v, want the source's new 0.8", name, rough)
		}
		switch name {
		case "blue":
			if base, _ := material(t, b, "Paint"); base[2] != 1 || base[0] != 0 {
				t.Errorf("blue lost its Paint override: %v", base)
			}
		case "rusty":
			if b.Meshes[0].Primitives[0].Material != 2 || b.Nodes[len(b.Nodes)-1].Translation[0] != 4 {
				t.Errorf("rusty lost its variant or transform")
			}
		}
	}
}

func TestOutdated(t *testing.T) {
	src := assetlinktest.Source(t, 0.3)
	f := mustParse(t, "version: 1\nsource: crate.glb\nmorphs: {lid_open: 1}\n")
	want := NewStamp(f, src)
	out, _, err := Apply(src, f, "crate", want)
	if err != nil {
		t.Fatal(err)
	}
	reformatted := mustParse(t, "# the same overrides\nversion: 1\nsource: crate.glb\nmorphs:\n  lid_open: 1.0\n")
	edited := mustParse(t, "version: 1\nsource: crate.glb\nmorphs: {lid_open: 0.5}\n")
	old := want
	old.Schema = "kiln-link-v0"
	stale, _, err := Apply(src, f, "crate", old)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		out  []byte
		want Stamp
		r    string
	}{
		{"up to date", out, want, ""},
		{"reformatted link", out, NewStamp(reformatted, src), ""},
		{"missing output", nil, want, ReasonOutputMissing},
		{"unstamped output", src, want, ReasonUnstamped},
		{"not a glb", []byte("hello"), want, ReasonUnstamped},
		{"older kiln", stale, want, ReasonKilnChanged},
		{"edited link", out, NewStamp(edited, src), ReasonLinkChanged},
		{"changed source", out, NewStamp(f, assetlinktest.Source(t, 0.9)), ReasonSourceChanged},
	}
	for _, c := range cases {
		if got := Outdated(c.out, c.want); got != c.r {
			t.Errorf("%s: Outdated = %q, want %q", c.name, got, c.r)
		}
	}
}

func TestApplyOverrideErrors(t *testing.T) {
	src := assetlinktest.Source(t, 0.3)
	cases := []struct {
		link, field, fix string
	}{
		{"variant: shiny", "variant", "name one of the source's variants"},
		{"materials: [{slot: Glass, color: '#ffffff'}]", "materials[0].slot", "pick among the source's slots: Paint, Metal, Rust"},
		{"materials: [{slot: Paint, tint: '#ffffff'}, {slot: '7', color: '#ffffff'}]", "materials[1].slot", "pick among"},
		{"morphs: {lid_open: 1, wink: 1}", "morphs.wink", "name one of the source's morph targets: lid_open"},
	}
	for _, c := range cases {
		f := mustParse(t, "version: 1\nsource: crate.glb\n"+c.link+"\n")
		_, _, err := Apply(src, f, "crate", NewStamp(f, src))
		var oe *OverrideError
		if !errors.As(err, &oe) {
			t.Errorf("%s: error %v, want an OverrideError", c.link, err)
			continue
		}
		if oe.Field != c.field || !strings.HasPrefix(oe.Fix, c.fix) {
			t.Errorf("%s: field %q fix %q, want %q and %q", c.link, oe.Field, oe.Fix, c.field, c.fix)
		}
	}
	f := mustParse(t, "version: 1\nsource: crate.glb\n")
	if _, _, err := Apply([]byte("not a model"), f, "crate", NewStamp(f, nil)); err == nil || !strings.Contains(err.Error(), "binary glTF") {
		t.Errorf("a source that is not a GLB: %v", err)
	}
}

// TestFormatTakesMatswapValues keeps the presets and alpha modes the link format accepts equal to those kiln matswap applies.
func TestFormatTakesMatswapValues(t *testing.T) {
	if !slices.Equal(assetlink.Presets, authorbuild.MatSwapPresetNames()) {
		t.Errorf("assetlink.Presets %v, kiln matswap's %v", assetlink.Presets, authorbuild.MatSwapPresetNames())
	}
	for _, m := range assetlink.AlphaModes {
		if got, err := authorbuild.ParseMatSwapAlphaMode(m); err != nil || got != strings.ToUpper(m) {
			t.Errorf("alpha mode %s: kiln matswap reads %q, %v", m, got, err)
		}
	}
}

// Apply's output for fullLink, pinned with the Schema it was built under. Apply leans on authorbuild's variant and material swap, which kiln matswap shares, so a change there can change what a link builds without touching this package; this test catches that and asks for a Schema bump, without which outputs built by an older kiln stay up to date.
const (
	goldenSchema = "kiln-link-v1"
	goldenOutput = "eb9b981838a32dabe3d52093598bad965a4f1ced266c371ee6101b1c468d9238"
)

// TestApplyOutputPinsSchema holds that Apply's output for the same inputs changes only together with Schema. It hashes the output's JSON with every number rounded to 1e-4, as the pose goldens compare, so it holds across GOARCH, together with its binary chunk.
func TestApplyOutputPinsSchema(t *testing.T) {
	src := assetlinktest.Source(t, 0.3)
	f := mustParse(t, fullLink)
	out, _, err := Apply(src, f, "crate", NewStamp(f, src))
	if err != nil {
		t.Fatal(err)
	}
	js, bin, err := mediatexpack.SplitGLB("", out)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(js))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	canon, err := json.Marshal(roundNumbers(t, doc))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(append(append(canon, 0), bin...))
	got := hex.EncodeToString(sum[:])
	switch {
	case Schema != goldenSchema:
		t.Fatalf("Schema is %s: set goldenSchema to it and goldenOutput to %s", Schema, got)
	case got != goldenOutput:
		t.Fatalf("Apply's output changed (hash %s, want %s) while Schema stayed %s: bump Schema so links built by an older kiln rebuild, then set goldenSchema and goldenOutput to match", got, goldenOutput, Schema)
	}
}

// roundNumbers returns v, decoded with UseNumber, with every number rounded to 1e-4.
func roundNumbers(t *testing.T, v any) any {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			v[k] = roundNumbers(t, x)
		}
	case []any:
		for i, x := range v {
			v[i] = roundNumbers(t, x)
		}
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			t.Fatal(err)
		}
		r := math.Round(f*1e4) / 1e4
		if r == 0 {
			r = 0 // no negative zero
		}
		return strconv.FormatFloat(r, 'f', 4, 64)
	}
	return v
}
