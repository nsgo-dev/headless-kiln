package clitests15

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// TestModelSourcesAreNamed gives commands that read a scene or a built model the file a model is built from: each says what the file is and which command builds it, instead of calling the keys of a valid file unknown, and kiln sculpt refuses the files of the other builders as cad and assemble do.
func TestModelSourcesAreNamed(t *testing.T) {
	t.Chdir(t.TempDir())
	clitest1.WriteTestFile(t, "part.cad.yaml", "version: 1\nparts:\n  - {name: a, primitive: box, size: [1, 1, 1]}\n")
	clitest1.WriteTestFile(t, "ball.sculpt.yaml", "version: 1\nprimitives:\n  - {name: body, shape: sphere, pos: [0, 0, 0], radius: 0.1}\n")
	clitest1.WriteTestFile(t, "whole.assembly.yaml", "version: 1\nparts:\n  - {name: a, cad: part.cad.yaml}\n")
	const cad = `"part.cad.yaml" is a CAD file, not a scene or a model: build it first with kiln cad part.cad.yaml -o part.glb`
	calls := [][2]string{
		{"export ball.sculpt.yaml -o out.obj", "build it first with kiln sculpt ball.sculpt.yaml -o ball.glb"},
		{"export whole.assembly.yaml -o out.obj", "build it first with kiln assemble whole.assembly.yaml -o whole.glb"},
		{"sculpt part.cad.yaml -o out.glb", `"part.cad.yaml" is not a sculpt file: kiln sculpt reads *.sculpt.yaml`},
		{"sculpt whole.assembly.yaml -o out.glb", "is not a sculpt file"},
	}
	for _, c := range []string{
		"export part.cad.yaml -o out.obj", "meshclean part.cad.yaml -o out.glb", "lodgen part.cad.yaml -o out.glb", "uv part.cad.yaml -project box -o out.glb", "pivot part.cad.yaml -origin center -o out.glb",
		"merge part.cad.yaml -o out.glb", "bevel part.cad.yaml -o out.glb", "glbopt part.cad.yaml -o out.glb", "perf part.cad.yaml", "lodpack part.cad.yaml -o out", "mesh part.cad.yaml -weld 0.001 -o out.glb",
		"voxelize part.cad.yaml -o out.glb", "atlas part.cad.yaml -o out.glb", "optimize part.cad.yaml -o out.glb", "meshinflate part.cad.yaml -o out.glb",
		"snow part.cad.yaml -o out.scene.yaml", "fur part.cad.yaml -object a -o out.glb", "rtsmap part.cad.yaml -o out", "pcache part.cad.yaml -o out.pcache", "footprint part.cad.yaml -o out.yaml",
	} {
		calls = append(calls, [2]string{c, cad})
	}
	refused(t, calls)
}
