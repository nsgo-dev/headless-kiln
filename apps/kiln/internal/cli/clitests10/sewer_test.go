package clitests10

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
)

func TestSewerCLIJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	glbA := filepath.Join(dir, "cistern_a.glb")
	glbB := filepath.Join(dir, "cistern_b.glb")
	scenePath := filepath.Join(dir, "cistern.scene.yaml")

	run := func(outPath, scOut string) clirestored.SewerResult {
		args := []string{
			"gen", "kit", "sewer",
			"-type", "sewer-cistern",
			"-finish", "brick",
			"-water", "slime",
			"-seed", "11",
			"-o", outPath,
			"-json",
		}
		if scOut != "" {
			args = append(args, "-scene", scOut)
		}
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("sewer exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc clirestored.SewerResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal JSON: %v\n%s", err, stdout.String())
		}
		return doc
	}

	resA := run(glbA, scenePath)
	resB := run(glbB, "")

	if !resA.OK || resA.Command != "gen" || resA.Generator != "kit/sewer" || resA.File != glbA || resA.SceneFile != scenePath || resA.Bytes <= 0 {
		t.Fatalf("unexpected sewerResult: %+v", resA)
	}
	if resA.Stats == nil || resA.Stats.Type != "sewer-cistern" || resA.Stats.Style != "brick" || resA.Stats.Water != "slime" || resA.Stats.Seed != 11 {
		t.Fatalf("unexpected stats: %+v", resA.Stats)
	}
	if !resA.Stats.HasUVs || !resA.Stats.HasTangents || resA.Stats.Triangles <= 0 {
		t.Fatalf("incomplete mesh stats: %+v", resA.Stats)
	}
	if resB.Stats == nil || resA.Stats.Triangles != resB.Stats.Triangles {
		t.Fatalf("non-deterministic stats: A=%+v B=%+v", resA.Stats, resB.Stats)
	}

	dataA, err := os.ReadFile(glbA)
	if err != nil {
		t.Fatalf("read glbA: %v", err)
	}
	dataB, err := os.ReadFile(glbB)
	if err != nil {
		t.Fatalf("read glbB: %v", err)
	}
	if len(dataA) < 12 || string(dataA[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(dataA))
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("sewer CLI GLB output is not deterministic")
	}

	// Verify companion .scene.yaml passes kiln check.
	var cOut, cErr bytes.Buffer
	code := cliassetgraph.Run([]string{"check", scenePath, "-json"}, strings.NewReader(""), &cOut, &cErr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln check on generated sewer scene failed (%d): stderr=%s stdout=%s", code, cErr.String(), cOut.String())
	}
}

func TestSewerCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenetemple.SewerStyles()
	waters := scenetemple.SewerWaterModes()
	for i, preset := range scenetemple.SewerTypes() {
		style := styles[i%len(styles)]
		water := waters[i%len(waters)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{
			"gen", "kit", "sewer", "-type", preset, "-finish", style, "-water", water, "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("sewer -type %s -finish %s -water %s exited %d: stderr=%s", preset, style, water, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), preset) {
			t.Errorf("stdout missing preset %q: %q", preset, stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", preset, err)
		}
	}
}

func TestSewerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "sewer.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing_o", []string{"gen", "kit", "sewer"}},
		{"positional", []string{"gen", "kit", "sewer", "-o", out, "extra"}},
		{"bad_ext", []string{"gen", "kit", "sewer", "-o", filepath.Join(dir, "sewer.obj")}},
		{"bad_type", []string{"gen", "kit", "sewer", "-type", "castle", "-o", out}},
		{"bad_style", []string{"gen", "kit", "sewer", "-finish", "wood", "-o", out}},
		{"bad_water", []string{"gen", "kit", "sewer", "-water", "acid", "-o", out}},
		{"neg_width", []string{"gen", "kit", "sewer", "-width", "-1", "-o", out}},
		{"neg_depth", []string{"gen", "kit", "sewer", "-depth", "-1", "-o", out}},
		{"neg_height", []string{"gen", "kit", "sewer", "-height", "-1", "-o", out}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s)", tc.name, code, clicore.ExitUsage, stderr.String())
			}
		})
	}

	// Verify -json failure envelope.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"gen", "kit", "sewer", "-type", "invalid", "-o", out, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, clicore.ExitUsage)
	}
	var env clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "gen" || env.Generator != "kit/sewer" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
