// Package cli implements the kiln command line: a table of subcommands, each with its own flag set, writing to the streams of an app so tests can capture them.
package cliassetgraph

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clireview"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// commands are kiln's subcommands in the order kiln help lists them, help itself last. A command joins the table only once it is implemented.
var Commands = []*cliassemble2.Command{clirestored.InitCommand, scoreCommand, cliassemble3.RenderCommand, cliassemble3.FramesCommand, clidraw.StoryboardCommand, clireview.ViewsCommand, clireview.ReviewCommand, cliassemble3.TurntableCommand, clirestored.ShowcaseCommand, cliuv.CamtrackCommand, clidraw.SpriteCommand, clidraw.AnimimpostorCommand, cliassemble2.IconCommand, clirestored.AbilityiconsCommand, clidraw.AppiconCommand, clidraw.StoreartCommand, clidraw.StoreshotsCommand, cliuv.SkyCommand, cliassemble3.MoodCommand, clirestored.IblCommand, cliassemble3.ProbesCommand, cliassemble3.MaterialCommand, climatops.MatopsCommand, cliuv.PartsCommand, cliuv.AtlasCommand, cliassemble3.TextureCommand, clitexpack.TexpackCommand, clidraw.BatchCommand, pipelineCommand, planCommand, bakeCommand, cliassemble3.BakemapsCommand, cageCommand, clitexpack.VatCommand, clitexpack.ProjectCommand, cliassemble2.AssetsCommand, cligen.Command, cliassemble3.TripoCommand, characterCommand, cliassemble2.ImportCommand, clirestored.OsmCommand, cliassemble3.ConvertCommand, cliassemble3.MeshCommand, clitintmask.RemeshCommand, cliassemble3.SdfbakeCommand, clipose.OptimizeCommand, cliuv.LodgenCommand, cliuv.PartitionCommand, cliassemble2.CollisionCommand, clipose.NavmeshCommand, clipose.NavcollideCommand, clipose.PlayboundsCommand, clipose.VcamsCommand, clipose.DecalsCommand, clirestored.FootprintCommand, clirestored.RtsmapCommand, clitexpack.VehiclerigCommand, clitintmask.StackCommand, clipose.PivotCommand, cliuv.TransferCommand, cliuv.GarmentCommand, clitexpack.VcolorCommand, clidraw.ChipCommand, cliassemble3.SculptCommand, cliassemble3.ShapeCommand, clipose.MorphCommand, cliassemble2.CadCommand, cliassemble2.AssembleCommand, climatops.KitbashCommand, cliassemble3.ScatterCommand, clitintmask.SettleCommand, clidraw.CurveCommand, clirestored.SkinmeshCommand, clitexpack.TerrainCommand, clitexpack.SplatCommand, clitintmask.RoadCommand, clitintmask.RoadnetCommand, clipose.PathexportCommand, climatops.InteriormapCommand, clirestored.WorldCommand, clitexpack.WfcCommand, cliassemble2.DecalCommand, cliassemble3.VectorfieldCommand, clirestored.PcacheCommand, clirestored.ParticlebakeCommand, clitintmask.StrokesCommand, cardfitCommand, clidraw.DrawCommand, cliassemble3.ExportCommand, clitintmask.RetargetCommand, cliassemble2.ClipCommand, clidraw.ClothSeparateCommand, clirestored.ClothsimCommand, clitintmask.RigCommand, clipose.PoseCommand, climatops.GripCommand, clitexpack.VrmCommand, clirestored.UgcCommand, clitexpack.ViewmodelCommand, cliuv.UvCommand, cliuv.TrimCommand, clitintmask.ScopesCommand, clitexpack.ReferenceCommand, cliassemble2.CompareCommand, cliassemble2.FitCommand, climatops.LineupCommand, cliassemble3.InspectCommand, cliassemble3.CheckCommand, clirestored.GltfcheckCommand, cliassemble3.FlashcheckCommand, assetgraphCommand, clirestored.LinkCommand, cliuv.BudgetfitCommand, cliassemble3.PreviewCommand, cliassemble3.McpCommand, cliassemble3.SchemaCommand, cliassemble3.SpecCommand, cliassemble2.BillboardCommand, cliuv.SocketCommand, cliuv.InteractCommand, cliuv.InstancerCommand, climatops.FoliageCommand, clirestored.HitboxCommand, clipose.MinimapCommand, clipose.HeatmapCommand, clirestored.FantasymapCommand, cliassemble2.DestructCommand, clidraw.DamageCommand, clidraw.CrowdCommand, climatops.LightbakeCommand, clipose.PortalCommand, cliassemble3.OccluderCommand, clidraw.ClothmaskCommand, cliuv.LocalizeCommand, clirestored.EmitterCommand, cliassemble3.RetargetmapCommand, clipose.MeshdiffCommand, cliassemble2.LightingCommand, clirestored.FurCommand, clirestored.ModularCommand, clirestored.SkinbindCommand, clitexpack.TerraintileCommand, cliassemble3.AnimgraphCommand, clidraw.DecalstampCommand, clipose.PatrolCommand, clitexpack.SpawnsCommand, cliuv.LodpackCommand, cliassemble2.CameraCommand, clirestored.TexauditCommand, clitintmask.TexsettingsCommand, clirestored.SurfacetypeCommand, cliuv.PhyspropCommand, acousticsCommand, clipose.SoundscapeCommand, cliassemble3.LipCommand, clipose.NavlinkCommand, clirestored.MirrorCommand, arrayCommand, clitintmask.TexatlasCommand, climatops.FontatlasCommand, clitintmask.TexarrayCommand, bevelCommand, clitintmask.SubdivCommand, clitintmask.MultiresCommand, animbakeCommand, cliassemble2.BooleanCommand, climatops.MatlibCommand, clitintmask.RigikCommand, cliassemble2.GlboptCommand, climatops.LowpolyCommand, clitexpack.VoxelizeCommand, cliuv.UdimCommand, climatops.EcosystemCommand, clirestored.ShrinkwrapCommand, clitintmask.WrapCommand, clitexpack.WireCommand, clipose.PathplaceCommand, clidraw.DaylightCommand, clitintmask.RootmotionCommand, clidraw.SpringCommand, cliuv.PerfCommand, cliassemble3.RigcheckCommand, cliuv.TexelCommand, clipose.MeshcleanCommand, clitexpack.SolidifyCommand, cliuv.SmoothCommand, clidraw.DisplaceCommand, clipose.PlanarCommand, clipose.DissolveCommand, clipose.MergeCommand, clipose.MatswapCommand, clidraw.SplitCommand, climatops.LightmapuvCommand, clitexpack.WnormalsCommand, cliassemble3.CastCommand, clitexpack.WaveCommand, cliassemble3.TriplanarCommand, animmergeCommand, clirestored.ExtrudeCommand, climatops.EdgesplitCommand, climatops.EdgemarkCommand, cliassemble2.BendCommand, animmirrorCommand, clitexpack.UvfixCommand, clirestored.SwatchCommand, clipose.MorphanimCommand, clirestored.TexblurCommand, clirestored.TexdiffCommand, clirestored.TextransformCommand, clirestored.TexcomicCommand, clirestored.AnimpropCommand, clirestored.TexweatherCommand, animconcatCommand, animtrimCommand, animscaleCommand, clirestored.TexaoCommand, animrenameCommand, clirestored.TexroughnessCommand, clirestored.TexmetallicCommand, animreverseCommand, clipose.MeshflipCommand, clipose.MeshformulaCommand, clipose.MeshnodesCommand, clirestored.TexcurvatureCommand, animoffsetCommand, clirestored.TexsdfCommand, clirestored.TexchromaCommand, clirestored.TexembossCommand, animposeCommand, clirestored.TexdelightCommand, clipose.MeshboundsCommand, animfilterCommand, clirestored.TexvignetteCommand, clirestored.AnimstatCommand, clirestored.TexcropCommand, animcopyCommand, animsmoothCommand, clirestored.TexhalftoneCommand, clirestored.TexbloomCommand, animsnapCommand, clipose.MeshjitterCommand, clirestored.TexglitchCommand, clirestored.TexpixelateCommand, clipose.MeshinflateCommand, clirestored.SnowCommand, clirestored.TexedgeCommand, clirestored.AnimstaggerCommand, clirestored.TexmosaicCommand, clirestored.TexthresholdCommand, clirestored.TexlevelsCommand, clirestored.TexcurvesCommand, animshiftCommand, clipose.MeshflattenCommand, clirestored.AnimclampCommand, clipose.MeshextrudeCommand, clipose.MeshskirtCommand, clipose.MeshdirtskirtCommand, clirestored.TexnormalblendCommand, clipose.MeshdecimateCommand, clirestored.Texheight2normalCommand, clirestored.TexheightbakeCommand, clirestored.TexsliceCommand, clirestored.Texnormal2heightCommand, clipose.MeshbridgeCommand, clirestored.TexsynthCommand, clirestored.TexmipCommand, clipose.MeshtangentCommand, clirestored.TexunpackCommand, clirestored.TexemissiveCommand, clipose.MeshuvcheckCommand, clirestored.TexrotateCommand, clirestored.TexcolorgradeCommand, clipose.MeshoutlineCommand, clipose.MeshgroundCommand, clirestored.TexnormalfixCommand, clirestored.TexpremulCommand, clipose.MeshquantizeCommand, clipose.MeshshadowCommand, clirestored.TexpaletteswapCommand, clirestored.TexcubemapCommand, cliuv.TexiesCommand, clipose.MeshstripCommand, clirestored.Tex9sliceCommand, clirestored.TexstatsCommand, clirestored.TexheightblendCommand, clirestored.WarpwinCommand, clirestored.TexmedianCommand, clirestored.TexcrtCommand, clirestored.TexborderCommand, clipose.MeshskinfixCommand, clipose.MeshletsCommand, clirestored.Texspec2metalCommand, clirestored.AnimquatfixCommand, clirestored.TexsrgbCommand, clipose.MeshlodcheckCommand, clirestored.TexgradientmapCommand, clirestored.Texmetal2specCommand, clidraw.TexmotionvecCommand, clirestored.TexgrayscaleCommand, clirestored.TexpixelscaleCommand, clipose.MeshboundsfixCommand, clirestored.TexspritetintCommand, clipose.MeshexplodeCommand, clirestored.TexcolorizeCommand, clirestored.TexwarpCommand, clipose.MeshdoubleCommand, clirestored.Texnormal2aoCommand, clirestored.TexcolorblindCommand, clirestored.AnimresampleCommand, clirestored.TexchannelmixCommand, clirestored.TexminimapCommand, climatops.LoopcutCommand, climatops.LatticeCommand, clirestored.UnsubdivCommand, clitintmask.QuadifyCommand, climatops.FcurveCommand, climatops.DriverCommand, clirestored.OceanCommand, cliuv.SoftbodyCommand, cliassemble3.RigidbodyCommand, clitexpack.VweightCommand, bboneCommand, cliuv.BoidsCommand, clitintmask.QuadremeshCommand, climatops.DynpaintCommand, clitintmask.SurfacedeformCommand, clirestored.IkchainCommand, audiobakeCommand, clirestored.AudiopackCommand, clirestored.SfxCommand, clirestored.EnginesoundCommand, clirestored.BabbleCommand, clirestored.MusicCommand, clirestored.BulletsCommand, clirestored.MatchsetCommand, clirestored.MergesetCommand, clirestored.PalettecheckCommand, clirestored.RumbleCommand, buildmodCommand, climatops.LaplacianCommand, clipose.MeshdeformCommand, clipose.MeshsculptCommand, cliassemble2.BvhCommand, clidraw.CorrectiveCommand, clidraw.SplineikCommand, clipose.NormaleditCommand, clirestored.HookCommand, clipose.MeshcacheCommand, cliassemble3.RagdollCommand, cliassemble3.LiquidsimCommand, climatops.MatanimCommand, clitexpack.VbakeCommand, clidraw.DqsCommand, animbreakdownCommand, climatops.GridfillCommand, clitexpack.WarpCommand, cliassemble3.SmokesimCommand, clipose.MeshanalysisCommand, beautifyCommand, clitintmask.RealizeCommand, animpropagateCommand, climatops.MaskextractCommand, climatops.EnginenamesCommand, clipose.NamelintCommand, climatops.MaskCommand, climatops.DismemberCommand, clirestored.HidemaskCommand, climatops.KnifeCommand, clirestored.TexlayerCommand, climatops.HelperboneCommand, clirestored.SimbonesCommand, cliuv.HlodCommand, cliassemble3.TilesetCommand, clidraw.ClothproxyCommand, clitintmask.TintmaskCommand, cliassemble3.ParallaxCommand, cliuv.GsplatCommand, cliassemble3.FramedataCommand, clirestored.MovelistCommand, clirestored.LoottableCommand, clirestored.RacelineCommand, cliuv.SmearCommand, clitintmask.TexspritelightCommand, clidraw.SpritesliceCommand, clidraw.SpritestackCommand, clidraw.SpritephysicsCommand, clirestored.SpriteshatterCommand, clirestored.SpriteframesCommand, clidraw.Rig2dCommand, clidraw.SpriteshapeCommand, clidraw.AsepriteCommand, clirestored.RotspriteCommand, clirestored.ColorcycleCommand, clirestored.PixellintCommand, clirestored.JumpcheckCommand, clirestored.SpawnwavesCommand, clirestored.CuesCommand, clirestored.CropsetCommand, clirestored.UikitCommand, clirestored.UiscreensCommand, clirestored.PromptsCommand, clirestored.TouchkitCommand, clidraw.CursorCommand, clidraw.CardfaceCommand, clidraw.CardtableCommand, clipose.PortraitCommand, cliassemble3.TilemapCommand, clirestored.Tilemap3dCommand, clirestored.SkillCommand, versionCommand}

// Run runs kiln with args, the arguments after the program name, and returns the exit code: ExitOK on success or help, ExitFailed when a command fails, ExitUsage when it is called wrongly.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return InternalRun(args, &cliassemble2.App{Stdin: stdin, Stdout: stdout, Stderr: stderr})
}

func InternalRun(args []string, a *cliassemble2.App) int {
	if len(args) == 0 {
		printUsage(a.Stderr)
		return clicore.ExitUsage
	}
	// A shell that does not split a variable, as zsh, hands over "clip quadruped" as one word.
	if words := strings.Fields(args[0]); len(words) > 1 && Lookup(words[0]) != nil {
		args = append(words, args[1:]...)
	}
	if args[0] == clikit.GenCommand && len(args) > 1 {
		if words := strings.Fields(args[1]); len(words) == 2 && cligen.IsFamily(words[0]) {
			args = slices.Concat(args[:1], words, args[2:])
		}
	}
	name, rest := args[0], args[1:]
	switch name {
	case "help", "-h", "-help", "--help":
		return clikit.Exec(HelpCommand.Kit(a), rest, *a.KitIO())
	case "-version", "--version":
		return clikit.Exec(versionCommand.Kit(a), rest, *a.KitIO())
	}
	if name == clikit.GenCommand && len(rest) > 0 {
		if cligen.IsFamily(rest[0]) {
			return cligen.Run(a, rest)
		}
		// Before gen's own flags are read, since those after a generator's kind are the generator's.
		if err := cligen.UnknownOperation(rest[0]); err != nil {
			return clikit.FailUnknown(args, err, *a.KitIO())
		}
	}
	c := Lookup(name)
	if c == nil {
		return clikit.FailUnknown(args, unknownCommand(name, rest), *a.KitIO())
	}
	return clikit.Exec(c.Kit(a), rest, *a.KitIO())
}

// verbCommands are the commands that together do what a verb kiln has no command for asks, as the MCP server's build tool runs one of the three by the file's name.
var verbCommands = map[string][]string{
	"build":      {"cad", "sculpt", "assemble"},
	"compile":    {"cad", "sculpt", "assemble"},
	"make":       {"cad", "sculpt", "assemble"},
	"info":       {"inspect"},
	"stats":      {"inspect"},
	"report":     {"inspect", "check"},
	"describe":   {"inspect"},
	"validate":   {"check"},
	"verify":     {"check"},
	"lint":       {"check"},
	"view":       {"render", "views"},
	"show":       {"render", "views"},
	"preview":    {"render", "views"},
	"screenshot": {"render", "views"},
	"simplify":   {"mesh"},
	"decimate":   {"mesh"},
	"reduce":     {"mesh"},
	"unwrap-uv":  {"uv"},
	"animate":    {"clip"},
	"union":      {"boolean"},
	"subtract":   {"boolean"},
	"difference": {"boolean"},
	"intersect":  {"boolean"},
	"docs":       {"help", "spec"},
	"format":     {"spec"},
}

// verbFor returns the commands to run instead of name with args: those of verbCommands, or of the three that build a file the one that takes the file args name.
func verbFor(name string, args []string) []string {
	names := verbCommands[name]
	if len(names) == 3 {
		for _, arg := range args {
			if c := clikit.BuildCommand(arg); c != "" {
				return []string{c}
			}
		}
	}
	return names
}

// unknownCommand returns the error of name, which is no command: what to run instead of a removed one, the generator whose kind it is, the names it is a small typo of, or else the commands and generators that kiln help -search finds for it by their name or by the everyday phrases for them. A word found only in the middle of a summary says too little to suggest the command.
func unknownCommand(name string, args []string) error {
	if m, ok := clicore.MergedInto(name); ok {
		return cligen.UnknownName(m.Into, nil, "%s", RemovedMessage(name))
	}
	if g, ok := cligen.Moved(name); ok {
		return cligen.UnknownName(g.Name(), nil, "%s", RemovedMessage(name))
	}
	msg := fmt.Sprintf("unknown command %q", name)
	if names := cligen.OfKind(name); len(names) > 0 {
		return cligen.RunInstead(msg, names)
	}
	if slices.Equal(verbCommands[name], []string{"mesh"}) {
		in := "in.glb"
		for _, arg := range args {
			if strings.HasSuffix(strings.ToLower(arg), ".glb") {
				in = arg
				break
			}
		}
		return cligen.UnknownName("mesh", nil, "%s; for fewer triangles run kiln mesh %s -target-tris 15000 -o small.glb, which keeps UVs, materials, skin and clips", msg, in)
	}
	if names := verbFor(name, args); len(names) > 0 {
		return cligen.RunInstead(msg, names)
	}
	commands := make([]string, len(Commands))
	for i, c := range Commands {
		commands[i] = c.Name
	}
	names := cligen.Near(name, "", commands)
	if len(names) == 0 {
		index := helpIndex()
		for _, m := range index.Search(name, len(index.Topics)) {
			if len(names) < 3 && index.Called(m.Topic, name) {
				names = append(names, index.Topics[m.Topic].Name)
			}
		}
	}
	if len(names) > 0 {
		return cligen.UnknownName("", names, "%s; did you mean %s?", msg, cligen.Runs(names, ", "))
	}
	return cligen.UnknownName("", nil, "%s; find one with kiln help -search \"<task>\"", msg)
}

// RemovedMessage says what to run instead of the removed command name: the command it was merged into, or the kiln gen generator it became. It returns "" when name was never removed.
func RemovedMessage(name string) string {
	if msg := clicore.MergedMessage(name); msg != "" {
		return msg
	}
	return cligen.MovedMessage(name)
}

// lookup returns the command called name, or nil.
func Lookup(name string) *cliassemble2.Command {
	for _, c := range Commands {
		if c.Name == name {
			return c
		}
	}
	return nil
}
