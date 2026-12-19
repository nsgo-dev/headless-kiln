package cmdw

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

func TestWaterbodyCLIAllTypesAndFlowmap(t *testing.T) {
	dir := t.TempDir()

	cases := []struct {
		name      string
		args      []string
		wantType  string
		wantParts int
		checkFlow bool
	}{
		{
			name: "river with bed and flowmap",
			args: []string{
				"waterbody",
				"-type", "river",
				"-points", "0,2,0;8,1.2,3;16,0.4,-2;24,0,0",
				"-width", "5",
				"-bank-width", "1.5",
				"-depth", "1.8",
				"-subdiv", "24",
				"-with-bed",
				"-seed", "7",
				"-o", filepath.Join(dir, "river.glb"),
				"-flowmap", filepath.Join(dir, "river_flow.png"),
				"-json",
			},
			wantType:  "river",
			wantParts: 2,
			checkFlow: true,
		},
		{
			name: "waterfall with pool and bed",
			args: []string{
				"waterbody",
				"-type", "waterfall",
				"-height", "9",
				"-width", "4.5",
				"-drop-curve", "0.4",
				"-pool-radius", "4",
				"-depth", "1.6",
				"-subdiv", "24",
				"-with-bed",
				"-seed", "13",
				"-o", filepath.Join(dir, "falls.glb"),
				"-flowmap", filepath.Join(dir, "falls_flow.png"),
				"-json",
			},
			wantType:  "waterfall",
			wantParts: 3,
			checkFlow: true,
		},
		{
			name: "pond organic",
			args: []string{
				"waterbody",
				"-type", "pond",
				"-radius", "7",
				"-depth", "1.5",
				"-roughness", "0.4",
				"-subdiv", "24",
				"-seed", "21",
				"-o", filepath.Join(dir, "pond.glb"),
				"-json",
			},
			wantType:  "pond",
			wantParts: 1,
			checkFlow: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("kiln waterbody exited %d; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc waterbodyResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "waterbody" {
				t.Fatalf("unexpected envelope: ok=%v cmd=%q", doc.OK, doc.Command)
			}
			if doc.Stats.Type != tc.wantType || doc.Stats.Parts != tc.wantParts {
				t.Fatalf("unexpected stats: type=%q parts=%d (want %q, %d)", doc.Stats.Type, doc.Stats.Parts, tc.wantType, tc.wantParts)
			}
			if !doc.Stats.HasTangents || doc.Stats.HasVertexColors || doc.Stats.MaskAttribute != scenewaterbody.WaterMaskAttribute || !doc.Stats.HasFlowUV1 {
				t.Fatalf("missing vertex shader data flags: %+v", doc.Stats)
			}
			if doc.Bytes <= 0 {
				t.Fatalf("expected non-empty GLB bytes")
			}

			glbData, err := os.ReadFile(doc.File)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			if len(glbData) < 12 || string(glbData[:4]) != "glTF" {
				t.Fatalf("output is not a valid GLB")
			}
			if !bytes.Contains(glbData, []byte(`"`+scenewaterbody.WaterMaskAttribute+`"`)) || bytes.Contains(glbData, []byte(`"COLOR_0"`)) {
				t.Fatalf("%s must carry %s and no COLOR_0", doc.File, scenewaterbody.WaterMaskAttribute)
			}

			if tc.checkFlow {
				f, err := os.Open(doc.FlowmapOut)
				if err != nil {
					t.Fatalf("open flowmap: %v", err)
				}
				img, err := png.Decode(f)
				f.Close()
				if err != nil {
					t.Fatalf("decode flowmap: %v", err)
				}
				if img.Bounds().Dx() != doc.Stats.FlowmapSize || img.Bounds().Dy() != doc.Stats.FlowmapSize {
					t.Fatalf("flowmap bounds = %v, want %dx%d", img.Bounds(), doc.Stats.FlowmapSize, doc.Stats.FlowmapSize)
				}
			}
		})
	}
}

func TestWaterbodyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "w.glb")

	cases := []struct {
		name string
		args []string
		want int
		sub  string
	}{
		{"no outputs", []string{"waterbody"}, ExitUsage, "at least one output"},
		{"positional arg", []string{"waterbody", "extra", "-o", glbPath}, ExitUsage, "positional"},
		{"bad glb ext", []string{"waterbody", "-o", filepath.Join(dir, "w.obj")}, ExitUsage, ".glb"},
		{"bad flowmap ext", []string{"waterbody", "-flowmap", filepath.Join(dir, "f.jpg")}, ExitUsage, ".png"},
		{"bad points", []string{"waterbody", "-points", "0,0,0", "-o", glbPath}, ExitUsage, "at least 2"},
		{"bad type", []string{"waterbody", "-type", "geyser", "-o", glbPath}, ExitFailed, "unknown waterbody type"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.want {
				t.Fatalf("got exit %d, want %d; stderr=%s", code, tc.want, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.sub) {
				t.Fatalf("stderr %q does not contain %q", stderr.String(), tc.sub)
			}
		})
	}
}
