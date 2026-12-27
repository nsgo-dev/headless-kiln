package cligen

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"

// TopLevel is the family kiln gen -search lists the commands of Makers under; it is none of Families, since kiln gen does not run them.
const TopLevel = "command"

// makerNames are the commands of kiln's table that make an asset yet are not in the catalog, which kiln gen -search ranks with it: sound, UI and 2D art, places, roads and skies, and the parts and materials a file or preset describes.
var makerNames = []string{
	"babble", "enginesound", "music", "sfx",
	"abilityicons", "cardface", "cropset", "cursor", "matchset", "mergeset", "prompts", "touchkit", "uikit", "uiscreens",
	"fantasymap", "modular", "road", "sky", "terrain", "tilemap", "world",
	"cad", "curve", "emitter", "texture",
}

// Makers are the commands of makerNames as kiln gen -search ranks them, each of the family TopLevel with its name as kind. Package cliassetgraph, which holds the table, sets them with SetMakers.
var Makers []Generator

// SetMakers fills Makers with the commands of makerNames as lookup finds them.
func SetMakers(lookup func(name string) *cliassemble2.Command) {
	Makers = nil
	for _, name := range makerNames {
		c := lookup(name)
		if c == nil {
			panic("cligen: makerNames has " + name + ", which is no command")
		}
		Makers = append(Makers, Generator{Family: TopLevel, Kind: name, Command: c})
	}
}
