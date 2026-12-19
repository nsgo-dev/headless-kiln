package cmdt

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

func TestTrimTexCLI(t *testing.T) {
	t.Run("json-scifi-default", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "scifi")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"trimtex", "-size", "128", "-out-dir", outDir, "-json"}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}

		var doc trimtexResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "trimtex" || doc.Theme != mediatrimsheet.TrimTexThemeSciFiPanel || doc.Size != 128 {
			t.Fatalf("unexpected doc: %+v", doc)
		}
		if len(doc.Bands) == 0 {
			t.Fatal("expected non-empty bands in JSON result")
		}
		for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.Metallic, doc.AO, doc.Height, doc.ORM, doc.Emissive, doc.Manifest} {
			if _, err := os.Stat(p); err != nil {
				t.Fatalf("expected output file %s: %v", p, err)
			}
		}
	})

	t.Run("theme-directx-plain", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "stone")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"trimtex", "-theme", "medieval-stone", "-size", "128", "-wear", "0.5", "-directx", "-seed", "9", "-out-dir", outDir}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		if stdout.Len() == 0 {
			t.Fatal("expected summary line on stdout")
		}
		raw, err := os.ReadFile(filepath.Join(outDir, "trimsheet.json"))
		if err != nil {
			t.Fatalf("read trimsheet.json: %v", err)
		}
		var m mediatrimsheet.TrimTexManifest
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("unmarshal manifest: %v", err)
		}
		if m.Theme != mediatrimsheet.TrimTexThemeMedievalStone || !m.DirectX || m.Seed != 9 {
			t.Fatalf("unexpected manifest: %+v", m)
		}
	})
}

func TestTrimTexCLIErrors(t *testing.T) {
	outDir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{name: "missing-out-dir", args: []string{"trimtex", "-size", "128"}},
		{name: "invalid-theme", args: []string{"trimtex", "-theme", "space-magic", "-size", "128", "-out-dir", outDir}},
		{name: "size-too-small", args: []string{"trimtex", "-size", "32", "-out-dir", outDir}},
		{name: "size-too-large", args: []string{"trimtex", "-size", "4096", "-out-dir", outDir}},
		{name: "wear-out-of-range", args: []string{"trimtex", "-wear", "1.5", "-size", "128", "-out-dir", outDir}},
		{name: "unexpected-positional", args: []string{"trimtex", "extra", "-size", "128", "-out-dir", outDir}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}

	// Verify -json failure envelope on invalid theme.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"trimtex", "-theme", "bogus", "-out-dir", outDir, "-json"}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage, got %d", code)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal json error envelope: %v\n%s", err, stdout.String())
	}
	if env.OK || env.Command != "trimtex" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
