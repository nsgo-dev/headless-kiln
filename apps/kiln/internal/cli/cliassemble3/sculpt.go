package cliassemble3

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
)

var SculptCommand = &cliassemble2.Command{
	Name:    "sculpt",
	Args:    "<file.sculpt.yaml>",
	Summary: "Generate a watertight organic 3D mesh, optionally skinned to bones, from a declarative SDF / metaball smooth-blend YAML file and export to .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae or USD",
	Define:  cliassemble2.DefineSculpt,
}
