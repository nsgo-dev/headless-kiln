package clirestored

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
)

// restoredCommands were dropped from commands when concurrent generator merges resolved conflicts on its single line. init appends the ones commands still lacks, so they are listed after skill and a later re-listing in commands does not register them twice.
var RestoredCommands = []*cliassemble2.Command{
	animaddCommand,
	animauditCommand,
	animblendCommand,
	animloopCommand,
	animspeedCommand,
	animsplitCommand,
	animstripCommand,
	animtrajCommand,
	bisectCommand,
	capCommand,
	clitexpack.DilateCommand,
	fitscaleCommand,
	glbtexCommand,
	hullCommand,
	insetCommand,
	manifoldCommand,
	masksplitCommand,
	matauditCommand,
	clitexpack.OrmCommand,
	snapCommand,
	texbevelCommand,
	clitexpack.TexblendCommand,
	texboundsCommand,
	texchannelCommand,
	texgammaCommand,
	texgradeCommand,
	texhistCommand,
	texlutCommand,
	texmaskCommand,
	texoutlineCommand,
	texquantizeCommand,
	texseamlessCommand,
	texsheetCommand,
	texstampCommand,
	unwrapCommand,
	weldCommand,
}
