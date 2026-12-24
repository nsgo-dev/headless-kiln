package clitests10

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/smokensgo"
)

// TestSmokesimEngineNSGo writes a fire's NSGo Game scene with a fitted fog, loads it with sceneformat's own parser, builds it on scenemodel and steps its smoke domain, and checks the flipbook is the one baked without -engine.
func TestSmokesimEngineNSGo(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "fire.png")
	doc := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(out, "-type", "both", "-engine", "nsgo", "-fog-fit", "-fog-frame", "2"))
	plain := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(filepath.Join(dir, "plain.png"), "-type", "both"))
	if doc.PixelSHA256 != plain.PixelSHA256 {
		t.Fatal("-engine nsgo changed the flipbook")
	}
	r := doc.NSGo
	if r == nil || r.Scene != filepath.Join(dir, "fire.scene.yaml") || r.Domain != smokensgo.DomainID || r.Grid != doc.Grid || r.Resolution != 16 || r.StepRate != 24 || len(r.Densities) != 1 || !(r.FireIntensity > 0) {
		t.Fatalf("nsgo report %+v", r)
	}
	if r.Fog == nil || r.Fog.Frame != "2" || r.Fog.Object != smokensgo.FogID || len(r.Fog.ShapeErrors) != 3 {
		t.Fatalf("fog report %+v", r.Fog)
	}
	data, err := os.ReadFile(r.Scene)
	if err != nil {
		t.Fatal(err)
	}
	scene, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: r.Scene})
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if err := sceneformat.Validate(scene); err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(scene, scene3d.NewScene().Root(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(built.SmokeDomains) != 1 || len(built.FogVolumes) != 1 || built.SmokeDomains[0].Sources[0] == nil || built.SmokeDomains[0].Doc.Fire == nil {
		t.Fatalf("built %d smoke domains and %d fog volumes", len(built.SmokeDomains), len(built.FogVolumes))
	}
	sd := built.SmokeDomains[0]
	sd.SeekTime(smokensgo.StepTime(3, 24))
	mass := 0.0
	for _, d := range sd.Sim().Density() {
		mass += float64(d)
	}
	if sd.StepCount() != 3 || !(mass > 0) {
		t.Fatalf("%d steps, mass %g", sd.StepCount(), mass)
	}
	again := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(out, "-type", "both", "-engine", "nsgo", "-fog-fit", "-fog-frame", "2"))
	if data2, err := os.ReadFile(again.NSGo.Scene); err != nil || !bytes.Equal(data, data2) {
		t.Fatalf("a second run wrote a different scene: %v", err)
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"smokesim", "-o", filepath.Join(dir, "text.png"), "-resolution", "16", "-frames", "3", "-cell-size", "16", "-engine", "nsgo"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if text := stdout.String(); !strings.Contains(text, "text.scene.yaml (smokeDomain \"smoke\"") || !strings.Contains(text, "source density [") || strings.Contains(text, "-pressure-iters") {
		t.Fatalf("text output:\n%s", text)
	}
}

func TestSmokesimEngineNSGoUsage(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-engine", "godot"}, "-engine takes nsgo"},
		{[]string{"-fog-fit"}, "-fog-fit needs -engine nsgo"},
		{[]string{"-engine", "nsgo", "-fog-frame", "last"}, "-fog-frame needs -fog-fit"},
		{[]string{"-engine", "nsgo", "-fog-fit", "-fog-frame", "5"}, "-fog-frame takes a frame from 0 to 4"},
	} {
		var stdout, stderr bytes.Buffer
		args := append([]string{"smokesim", "-o", filepath.Join(dir, "s.png"), "-resolution", "16", "-frames", "5"}, tc.args...)
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("%v: exit %d, stderr %q, want %q", tc.args, code, stderr.String(), tc.want)
		}
	}
}
