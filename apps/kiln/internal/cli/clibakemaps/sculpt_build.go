package clibakemaps

import (
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneassembly"
)

// defaultSculptOptions are kiln sculpt's flag defaults.
func DefaultSculptOptions() clicore.SculptOptions { return authorbuild.DefaultSculptOptions() }

// assemblySculptOptions are the kiln sculpt settings a sculpt part builds with.
func AssemblySculptOptions(part sceneassembly.AssemblyPart) clicore.SculptOptions {
	return authorbuild.AssemblySculptOptions(part)
}
