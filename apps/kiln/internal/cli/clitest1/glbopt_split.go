package clitest1

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// maxVertsTestGrid is a cols x rows quad grid of shared vertices in the XZ plane with normals and UVs.
func MaxVertsTestGrid(cols, rows int) render3d.Mesh {
	var m render3d.Mesh
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(c) * 0.01, Z: float32(r) * 0.01})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(c) / float32(cols), Y: float32(r) / float32(rows)})
		}
	}
	w := uint32(cols + 1)
	for r := range uint32(rows) {
		for c := range uint32(cols) {
			i := r*w + c
			m.Indices = append(m.Indices, i, i+w, i+1, i+1, i+w, i+w+1)
		}
	}
	return m
}

func RunGLBOpt(t *testing.T, args ...string) climesh.GlboptResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"glbopt"}, append(args, "-json")...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln glbopt %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc climesh.GlboptResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return doc
}
