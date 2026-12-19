// Package meshtr holds kiln's mesh generator commands whose names start with meshtr. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshtr

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshtrackCommand,
	MeshtractorCommand,
	MeshtractorfarmCommand,
	MeshtrafficconeCommand,
	MeshtrafficlightCommand,
	MeshtrainCommand,
	MeshtrainbufferCommand,
	MeshtramcarCommand,
	MeshtrampolineCommand,
	MeshtransformCommand,
	MeshtrapdoorCommand,
	MeshtrashcanCommand,
	MeshtrawlerCommand,
	MeshtreadmillCommand,
	MeshtreasurechestCommand,
	MeshtreasurepileCommand,
	MeshtrebuchetCommand,
	MeshtreeCommand,
	MeshtrellisCommand,
	MeshtruckCommand,
	MeshtrumpetCommand,
}
