package clitest3

import (
	"bytes"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
)

func RunCLIForTest(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// glbUVSpan returns the widest U and V span of any part's UVs in a model file.
func GlbUVSpan(t *testing.T, path string) (du, dv float32) {
	t.Helper()
	sc, _, _, err := clibakemaps.LoadBakeInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			uvs := p.Mesh.UVs
			if len(uvs) == 0 {
				t.Fatalf("%s: a part has no UVs", path)
			}
			minU, maxU, minV, maxV := uvs[0].X, uvs[0].X, uvs[0].Y, uvs[0].Y
			for _, uv := range uvs {
				minU, maxU, minV, maxV = min(minU, uv.X), max(maxU, uv.X), min(minV, uv.Y), max(maxV, uv.Y)
			}
			du, dv = max(du, maxU-minU), max(dv, maxV-minV)
		}
	}
	return du, dv
}
