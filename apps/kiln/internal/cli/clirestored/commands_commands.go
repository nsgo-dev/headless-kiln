package clirestored

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdco"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdcr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdcu"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmde"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdg"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdi"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdj"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdl"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdsf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdsi"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdsk"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdsn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdsp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdst"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdsu"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdw"
)

var (
	AbilityiconsCommand = cliassemble2.FromKit(cmda.AbilityiconsCommand)
	AudiopackCommand    = cliassemble2.FromKit(cmda.AudiopackCommand)
	SfxCommand          = cliassemble2.FromKit(cmdsf.SfxCommand)
	BabbleCommand       = cliassemble2.FromKit(cmdb.BabbleCommand)
	BulletsCommand      = cliassemble2.FromKit(cmdb.BulletsCommand)
	ColorcycleCommand   = cliassemble2.FromKit(cmdco.ColorcycleCommand)
	CropsetCommand      = cliassemble2.FromKit(cmdcr.CropsetCommand)
	CuesCommand         = cliassemble2.FromKit(cmdcu.CuesCommand)
	EmitterCommand      = cliassemble2.FromKit(cmde.EmitterCommand)
	EnginesoundCommand  = cliassemble2.FromKit(cmde.EnginesoundCommand)
	ExtrudeCommand      = cliassemble2.FromKit(cmde.ExtrudeCommand)
	FantasymapCommand   = cliassemble2.FromKit(cmdf.FantasymapCommand)
	FenceCommand        = cliassemble2.FromKit(cmdf.FenceCommand)
	FootprintCommand    = cliassemble2.FromKit(cmdf.FootprintCommand)
	FurCommand          = cliassemble2.FromKit(cmdf.FurCommand)
	glbtexCommand       = cliassemble2.FromKit(cmdg.GlbtexCommand)
	GltfcheckCommand    = cliassemble2.FromKit(cmdg.GltfcheckCommand)
	IslandsCommand      = cliassemble2.FromKit(cmdi.IslandsCommand)
	JumpcheckCommand    = cliassemble2.FromKit(cmdj.JumpcheckCommand)
	LinkCommand         = cliassemble2.FromKit(cmdl.LinkCommand)
	LoottableCommand    = cliassemble2.FromKit(cmdl.LoottableCommand)
	manifoldCommand     = cliassemble2.FromKit(cmdm.ManifoldCommand)
	masksplitCommand    = cliassemble2.FromKit(cmdm.MasksplitCommand)
	matauditCommand     = cliassemble2.FromKit(cmdm.MatauditCommand)
	MatchsetCommand     = cliassemble2.FromKit(cmdm.MatchsetCommand)
	MechCommand         = cliassemble2.FromKit(cmdm.MechCommand)
	MergesetCommand     = cliassemble2.FromKit(cmdm.MergesetCommand)
	ModularCommand      = cliassemble2.FromKit(cmdm.ModularCommand)
	MovelistCommand     = cliassemble2.FromKit(cmdm.MovelistCommand)
	MusicCommand        = cliassemble2.FromKit(cmdm.MusicCommand)
	NormdetailCommand   = cliassemble2.FromKit(cmdn.NormdetailCommand)
	OceanCommand        = cliassemble2.FromKit(cmdo.OceanCommand)
	OsmCommand          = cliassemble2.FromKit(cmdo.OsmCommand)
	PalettecheckCommand = cliassemble2.FromKit(cmdp.PalettecheckCommand)
	ParticlebakeCommand = cliassemble2.FromKit(cmdp.ParticlebakeCommand)
	PcacheCommand       = cliassemble2.FromKit(cmdp.PcacheCommand)
	PixellintCommand    = cliassemble2.FromKit(cmdp.PixellintCommand)
	PromptsCommand      = cliassemble2.FromKit(cmdp.PromptsCommand)
	RacelineCommand     = cliassemble2.FromKit(cmdr.RacelineCommand)
	RockCommand         = cliassemble2.FromKit(cmdr.RockCommand)
	RotspriteCommand    = cliassemble2.FromKit(cmdr.RotspriteCommand)
	RtsmapCommand       = cliassemble2.FromKit(cmdr.RtsmapCommand)
	RumbleCommand       = cliassemble2.FromKit(cmdr.RumbleCommand)
	SignCommand         = cliassemble2.FromKit(cmdsi.SignCommand)
	SkinmeshCommand     = cliassemble2.FromKit(cmdsk.SkinmeshCommand)
	snapCommand         = cliassemble2.FromKit(cmdsn.SnapCommand)
	SnowCommand         = cliassemble2.FromKit(cmdsn.SnowCommand)
	StairsCommand       = cliassemble2.FromKit(cmdst.StairsCommand)
	SurfacetypeCommand  = cliassemble2.FromKit(cmdsu.SurfacetypeCommand)
	Tilemap3dCommand    = cliassemble2.FromKit(cmdt.Tilemap3dCommand)
	TouchkitCommand     = cliassemble2.FromKit(cmdt.TouchkitCommand)
	TrainCommand        = cliassemble2.FromKit(cmdt.TrainCommand)
	TreeCommand         = cliassemble2.FromKit(cmdt.TreeCommand)
	TurretCommand       = cliassemble2.FromKit(cmdt.TurretCommand)
	WarpwinCommand      = cliassemble2.FromKit(cmdw.WarpwinCommand)
	weldCommand         = cliassemble2.FromKit(cmdw.WeldCommand)
	WorldCommand        = cliassemble2.FromKit(cmdw.WorldCommand)
)

// SpriteshatterCommand, SpriteframesCommand and SpawnwavesCommand sit outside the table so their longer names do not realign every row.
var (
	SpriteshatterCommand = cliassemble2.FromKit(cmdsp.SpriteshatterCommand)
	SpriteframesCommand  = cliassemble2.FromKit(cmdsp.SpriteframesCommand)
	SpawnwavesCommand    = cliassemble2.FromKit(cmdsp.SpawnwavesCommand)
)
