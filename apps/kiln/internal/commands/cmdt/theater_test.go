package cmdt

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetoyshop"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestTheaterCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	for _, preset := range scenetoyshop.TheaterTypes() {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"theater",
				"-type", preset,
				"-finish", "art-deco-gold",
				"-seed", "11",
				"-o", outPath,
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("kiln theater -type %s failed (exit %d): %s", preset, code, stderr.String())
			}

			var doc thtrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("decode json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "theater" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Type != preset || doc.Style != "art-deco-gold" {
				t.Fatalf("unexpected type/style: got %s/%s", doc.Type, doc.Style)
			}
			if doc.Triangles == 0 || doc.Vertices == 0 || doc.Bytes == 0 {
				t.Fatalf("empty output stats: %+v", doc)
			}
			if !doc.HasUVs || !doc.HasTangents || !doc.HasEmissive {
				t.Fatalf("%s: expected hasUVs, hasTangents, and hasEmissive to be true", preset)
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: expected Bounds.Min[1] == 0, got %.6f", preset, doc.Bounds.Min[1])
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			if len(raw) != doc.Bytes || !bytes.Equal(raw[:4], []byte("glTF")) {
				t.Fatalf("invalid GLB file written for %s", preset)
			}
		})
	}
}

func TestTheaterCLISceneExport(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "auditorium.glb")
	scenePath := filepath.Join(dir, "auditorium.scene.yaml")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"theater",
		"-type", "grand-auditorium",
		"-finish", "indie-noir",
		"-scene", scenePath,
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln theater -scene failed (exit %d): %s", code, stderr.String())
	}

	var doc thtrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if doc.SceneFile != scenePath {
		t.Fatalf("SceneFile = %q, want %q", doc.SceneFile, scenePath)
	}

	raw, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatalf("read %s: %v", scenePath, err)
	}
	sceneDoc, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatalf("parse scene.yaml: %v", err)
	}
	if err := sceneformat.Validate(sceneDoc); err != nil {
		t.Fatalf("validate scene.yaml: %v", err)
	}
}

func TestTheaterCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "a.glb")
	out2 := filepath.Join(dir, "b.glb")

	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"theater", "-type", "ticket-marquee", "-finish", "concert-neon", "-seed", "99", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("kiln theater failed: %s", stderr.String())
		}
		if !strings.Contains(stdout.String(), "generated ticket-marquee theater asset") {
			t.Fatalf("unexpected human output: %s", stdout.String())
		}
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("kiln theater outputs are not byte-for-byte deterministic")
	}
}

func TestTheaterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"theater", "-type", "proscenium-stage"}},
		{"bad ext", []string{"theater", "-type", "proscenium-stage", "-o", filepath.Join(dir, "out.obj")}},
		{"positional arg", []string{"theater", "extra", "-o", outPath}},
		{"bad type", []string{"theater", "-type", "green-room", "-o", outPath}},
		{"bad style", []string{"theater", "-finish", "baroque-pink", "-o", outPath}},
		{"non-positive width", []string{"theater", "-width", "-1", "-o", outPath}},
		{"non-positive depth", []string{"theater", "-depth", "0", "-o", outPath}},
		{"non-positive height", []string{"theater", "-height", "-2", "-o", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Errorf("%s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
