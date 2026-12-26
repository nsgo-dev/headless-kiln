package cliassetgraph

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
)

func init() {
	listed := make(map[*cliassemble2.Command]bool, len(Commands))
	for _, c := range Commands {
		listed[c] = true
	}
	for _, c := range clirestored.RestoredCommands {
		if !listed[c] {
			Commands = append(Commands, c)
		}
	}
	for _, c := range Commands {
		c.OutDirShort()
	}
}
