package texk

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

func TestTexKnitCLIJSONAndCompanionMaps(t *testing.T) {
	dir := t.TempDir()
	outPrimary := filepath.Join(dir, "knit_albedo.png")
	outHeight := filepath.Join(dir, "knit_height.png")
	outRough := filepath.Join(dir, "knit_rough.png")
	outMask := filepath.Join(dir, "knit_mask.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "knit",
		"-o", outPrimary,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-width", "64",
		"-height", "64",
		"-style", "nordic",
		"-mode", "albedo",
		"-rows", "16",
		"-cols", "16",
		"-fuzz", "0.4",
		"-color1", "#8b2635",
		"-color2", "#f4ecd8",
		"-seed", "7",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK, got %d (stderr=%s stdout=%s)", code, stderr.String(), stdout.String())
	}

	var doc struct {
		Version          int     `json:"version"`
		Command          string  `json:"command"`
		OK               bool    `json:"ok"`
		Output           string  `json:"output"`
		OutHeight        string  `json:"outHeight"`
		OutRoughness     string  `json:"outRoughness"`
		OutMask          string  `json:"outMask"`
		Width            int     `json:"width"`
		Height           int     `json:"height"`
		Style            string  `json:"style"`
		Mode             string  `json:"mode"`
		Rows             int     `json:"rows"`
		Cols             int     `json:"cols"`
		Fuzz             float64 `json:"fuzz"`
		Color1           string  `json:"color1"`
		Color2           string  `json:"color2"`
		Seed             int64   `json:"seed"`
		MeanLuminance    float64 `json:"meanLuminance"`
		MeanHeight       float64 `json:"meanHeight"`
		MeanRoughness    float64 `json:"meanRoughness"`
		YarnCoverage     float64 `json:"yarnCoverage"`
		SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v (raw=%s)", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Version != clikit.JSONVersion {
		t.Fatalf("unexpected envelope: %+v", doc)
	}
	if doc.Output != outPrimary || doc.OutHeight != outHeight || doc.OutRoughness != outRough || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.Width != 64 || doc.Height != 64 || doc.Style != "nordic" || doc.Mode != "albedo" || doc.Seed != 7 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Color1 != "#8b2635" || doc.Color2 != "#f4ecd8" {
		t.Fatalf("unexpected colors: %s %s", doc.Color1, doc.Color2)
	}

	for _, p := range []string{outPrimary, outHeight, outRough, outMask} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s: unexpected bounds %v", p, img.Bounds())
		}
	}
}

func TestTexKnitCLITextAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range mediatexmagic.ListTexKnitStyles() {
		out := filepath.Join(dir, style+".png")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "knit",
			"-o", out,
			"-width", "32",
			"-height", "32",
			"-style", style,
			"-mode", "height",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("style=%s: expected ExitOK, got %d (stderr=%s)", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style="+style) || !strings.Contains(stdout.String(), "mode=height") {
			t.Fatalf("style=%s: unexpected text output %q", style, stdout.String())
		}
	}
}

func TestTexKnitCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.png")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "tex", "knit"}},
		{"positional arg", []string{"gen", "tex", "knit", "-o", out, "extra"}},
		{"bad style", []string{"gen", "tex", "knit", "-o", out, "-style", "velvet"}},
		{"bad mode", []string{"gen", "tex", "knit", "-o", out, "-mode", "ao"}},
		{"width zero", []string{"gen", "tex", "knit", "-o", out, "-width", "0"}},
		{"height negative", []string{"gen", "tex", "knit", "-o", out, "-height", "-16"}},
		{"rows out of range", []string{"gen", "tex", "knit", "-o", out, "-rows", "1"}},
		{"cols out of range", []string{"gen", "tex", "knit", "-o", out, "-cols", "999"}},
		{"fuzz out of range", []string{"gen", "tex", "knit", "-o", out, "-fuzz", "1.5"}},
		{"bad color1", []string{"gen", "tex", "knit", "-o", out, "-color1", "xyz"}},
		{"bad color2", []string{"gen", "tex", "knit", "-o", out, "-color2", "#12"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(append(append([]string{}, tc.args...), "-json"), strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%s)", ExitUsage, code, stderr.String())
			}
			var env struct {
				OK      bool   `json:"ok"`
				Command string `json:"command"`
				Error   string `json:"error"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
				t.Fatalf("unmarshal error json: %v (raw=%s)", err, stdout.String())
			}
			if env.OK || env.Command != "gen" || env.Error == "" {
				t.Fatalf("unexpected error envelope: %+v", env)
			}
		})
	}
}
