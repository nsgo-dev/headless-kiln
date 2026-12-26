// Package cli implements the kiln command line: a table of subcommands, each with its own flag set, writing to the streams of an app so tests can capture them.
package cliassetgraph

import (
	"fmt"
	"io"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// commands are kiln's subcommands in the order kiln help lists them, help itself last. A command joins the table only once it is implemented.
var Commands = []*cliassemble2.Command{clirestored.InitCommand, scoreCommand, cliassemble3.RenderCommand, cliassemble3.FramesCommand, clidraw.StoryboardCommand, clitexpack.ViewsCommand, cliassemble3.TurntableCommand, clirestored.ShowcaseCommand, cliuv.CamtrackCommand, clidraw.SpriteCommand, clidraw.AnimimpostorCommand, cliassemble2.IconCommand, clirestored.AbilityiconsCommand, clidraw.AppiconCommand, clidraw.StoreartCommand, clidraw.StoreshotsCommand, cliuv.SkyCommand, cliassemble3.MoodCommand, clirestored.IblCommand, cliassemble3.ProbesCommand, cliassemble3.MaterialCommand, climatops.MatopsCommand, cliuv.PartsCommand, cliuv.AtlasCommand, cliassemble3.TextureCommand, clitexpack.TexpackCommand, clidraw.BatchCommand, pipelineCommand, planCommand, bakeCommand, cliassemble3.BakemapsCommand, cageCommand, clitexpack.VatCommand, clitexpack.ProjectCommand, cliassemble2.AssetsCommand, cligen.Command, cliassemble3.TripoCommand, characterCommand, cliassemble2.ImportCommand, clirestored.OsmCommand, cliassemble3.ConvertCommand, cliassemble3.MeshCommand, clitintmask.RemeshCommand, cliassemble3.SdfbakeCommand, clipose.OptimizeCommand, cliuv.LodgenCommand, cliuv.PartitionCommand, cliassemble2.CollisionCommand, clipose.NavmeshCommand, clipose.NavcollideCommand, clipose.PlayboundsCommand, clipose.VcamsCommand, clipose.DecalsCommand, clirestored.FootprintCommand, clirestored.RtsmapCommand, clitexpack.VehiclerigCommand, clitintmask.StackCommand, clipose.PivotCommand, cliuv.TransferCommand, cliuv.GarmentCommand, clitexpack.VcolorCommand, clidraw.ChipCommand, cliassemble3.SculptCommand, cliassemble3.ShapeCommand, clipose.MorphCommand, cliassemble2.CadCommand, cliassemble2.AssembleCommand, climatops.KitbashCommand, cliassemble3.ScatterCommand, clitintmask.SettleCommand, clidraw.CurveCommand, clirestored.SkinmeshCommand, clitexpack.TerrainCommand, clitexpack.SplatCommand, clitintmask.RoadCommand, clitintmask.RoadnetCommand, clipose.PathexportCommand, clirestored.TreeCommand, clirestored.RockCommand, climatops.InteriormapCommand, clirestored.WorldCommand, clitexpack.WfcCommand, cliassemble2.DecalCommand, cliassemble3.VectorfieldCommand, clirestored.PcacheCommand, clirestored.ParticlebakeCommand, climatops.FlipbookCommand, clitintmask.StrokesCommand, cardfitCommand, clipose.NoiseCommand, clidraw.DrawCommand, cliassemble3.ExportCommand, clitintmask.RetargetCommand, cliassemble2.ClipCommand, clidraw.ClothSeparateCommand, clirestored.ClothsimCommand, clitintmask.RigCommand, clipose.PoseCommand, climatops.GripCommand, clitexpack.VrmCommand, clirestored.UgcCommand, clitexpack.ViewmodelCommand, cliuv.UvCommand, cliuv.TrimCommand, clitintmask.ScopesCommand, clitexpack.ReferenceCommand, cliassemble2.CompareCommand, cliassemble2.FitCommand, climatops.LineupCommand, cliassemble3.InspectCommand, cliassemble3.CheckCommand, clirestored.GltfcheckCommand, cliassemble3.FlashcheckCommand, assetgraphCommand, clirestored.LinkCommand, cliuv.BudgetfitCommand, cliassemble3.PreviewCommand, cliassemble3.McpCommand, cliassemble3.SchemaCommand, cliassemble3.SpecCommand, cliassemble2.BillboardCommand, clirestored.FenceCommand, clitintmask.SeamCommand, cliuv.SocketCommand, cliuv.InteractCommand, cliuv.InstancerCommand, climatops.FoliageCommand, clirestored.HitboxCommand, clipose.MinimapCommand, clipose.HeatmapCommand, clirestored.FantasymapCommand, clirestored.StairsCommand, cliassemble2.DestructCommand, clidraw.DamageCommand, clidraw.CrowdCommand, climatops.LightbakeCommand, clipose.PortalCommand, cliassemble3.OccluderCommand, clidraw.ClothmaskCommand, clirestored.SignCommand, cliuv.LocalizeCommand, clirestored.EmitterCommand, cliassemble3.RetargetmapCommand, clipose.MeshdiffCommand, cliassemble2.LightingCommand, clirestored.FurCommand, clirestored.ModularCommand, clirestored.SkinbindCommand, clitexpack.TerraintileCommand, clitintmask.ProxyCommand, cliassemble3.AnimgraphCommand, clidraw.DecalstampCommand, climatops.LensCommand, clipose.PatrolCommand, clitexpack.SpawnsCommand, clirestored.TurretCommand, cliuv.LodpackCommand, cliassemble2.CameraCommand, clirestored.TexauditCommand, clitintmask.TexsettingsCommand, clirestored.SurfacetypeCommand, cliuv.PhyspropCommand, acousticsCommand, clipose.SoundscapeCommand, cliassemble3.LipCommand, clipose.NavlinkCommand, clirestored.MirrorCommand, clirestored.TrainCommand, arrayCommand, clitintmask.TexatlasCommand, climatops.FontatlasCommand, clitintmask.TexarrayCommand, bevelCommand, clitintmask.SubdivCommand, clitintmask.MultiresCommand, animbakeCommand, cliassemble2.BooleanCommand, climatops.MatlibCommand, clitintmask.RigikCommand, cliassemble2.GlboptCommand, climatops.LowpolyCommand, clitexpack.VoxelizeCommand, cliuv.UdimCommand, climatops.EcosystemCommand, clirestored.ShrinkwrapCommand, clitintmask.WrapCommand, clitexpack.WireCommand, clitexpack.TexfilterCommand, clipose.PathplaceCommand, clidraw.DaylightCommand, clitintmask.RootmotionCommand, clirestored.MechCommand, clidraw.SpringCommand, cliuv.PerfCommand, cliassemble3.RigcheckCommand, cliuv.TexelCommand, clipose.MeshcleanCommand, clitexpack.SolidifyCommand, cliuv.SmoothCommand, clidraw.DisplaceCommand, clipose.PlanarCommand, clipose.DissolveCommand, clipose.MergeCommand, clipose.MatswapCommand, clidraw.SplitCommand, animclipCommand, climatops.LightmapuvCommand, clitexpack.WnormalsCommand, cliassemble3.CastCommand, clitexpack.WaveCommand, cliassemble3.TriplanarCommand, animmergeCommand, clirestored.ExtrudeCommand, climatops.EdgesplitCommand, climatops.EdgemarkCommand, cliassemble2.BendCommand, animmirrorCommand, blendshapeCommand, clitexpack.UvfixCommand, clirestored.SwatchCommand, clipose.MorphanimCommand, clirestored.TexblurCommand, clirestored.TexdiffCommand, clirestored.TextransformCommand, clirestored.IslandsCommand, clirestored.TexcomicCommand, clirestored.AnimpropCommand, clirestored.TexweatherCommand, clirestored.NormdetailCommand, animconcatCommand, animtrimCommand, animscaleCommand, clirestored.TexaoCommand, animrenameCommand, clirestored.TexroughnessCommand, clirestored.TexmetallicCommand, animreverseCommand, clipose.MeshflipCommand, clirestored.TexcurvatureCommand, animoffsetCommand, clirestored.TexsdfCommand, clirestored.TexchromaCommand, clirestored.TexembossCommand, animposeCommand, clirestored.TexdelightCommand, clipose.MeshboundsCommand, animfilterCommand, clirestored.TexvignetteCommand, clirestored.AnimstatCommand, clirestored.TexcropCommand, animcopyCommand, clipose.MeshalignCommand, animsmoothCommand, clirestored.TexhalftoneCommand, clirestored.TexbloomCommand, animsnapCommand, clipose.MeshjitterCommand, clirestored.TexglitchCommand, clirestored.TexpixelateCommand, clipose.MeshinflateCommand, clirestored.SnowCommand, clirestored.TexedgeCommand, clirestored.AnimstaggerCommand, clirestored.TexmosaicCommand, clirestored.TexswirlCommand, clirestored.TexthresholdCommand, clirestored.TexlevelsCommand, clirestored.TexcurvesCommand, animshiftCommand, clipose.MeshflattenCommand, clirestored.AnimclampCommand, clipose.MeshextrudeCommand, clipose.MeshskirtCommand, clipose.MeshdirtskirtCommand, clirestored.TexnormalblendCommand, clirestored.TexormpackCommand, clipose.MeshdecimateCommand, clirestored.Texheight2normalCommand, clirestored.TexheightbakeCommand, clirestored.TexsliceCommand, clirestored.Texnormal2heightCommand, clipose.MeshinfoCommand, clipose.MeshbridgeCommand, clirestored.TexsynthCommand, clirestored.TexmipCommand, clipose.MeshtangentCommand, clipose.MeshnormalCommand, clirestored.TexunpackCommand, clirestored.TexemissiveCommand, clipose.MeshuvcheckCommand, clipose.MeshtransformCommand, clirestored.TextrimCommand, clirestored.TexflipCommand, clirestored.TexshadowCommand, clirestored.TexdetailCommand, clirestored.TexrotateCommand, clirestored.TexcolorgradeCommand, clipose.MeshoutlineCommand, clipose.MeshgroundCommand, clirestored.TexnormalfixCommand, clirestored.TexpremulCommand, clipose.MeshquantizeCommand, clipose.MeshshadowCommand, clirestored.TexhaldCommand, clirestored.TexpaletteswapCommand, clirestored.TexcubemapCommand, cliuv.TexiesCommand, clipose.MeshstripCommand, clirestored.Tex9sliceCommand, clirestored.TexcontactsheetCommand, clirestored.TexstatsCommand, clirestored.TexheightblendCommand, clirestored.WarpwinCommand, clirestored.TexmedianCommand, clirestored.Texoutline2dCommand, clirestored.TexcrtCommand, clirestored.TexborderCommand, clipose.MeshskinfixCommand, clipose.MeshletsCommand, clipose.MeshinstCommand, clirestored.Texspec2metalCommand, clirestored.AnimquatfixCommand, clirestored.TexsrgbCommand, clipose.MeshlodcheckCommand, clirestored.TexgradientmapCommand, clirestored.Texmetal2specCommand, clidraw.TexmotionvecCommand, clirestored.TexgrayscaleCommand, clirestored.TexpixelscaleCommand, clipose.MeshboundsfixCommand, clirestored.TexspritetintCommand, clipose.MeshexplodeCommand, clirestored.TexcolorizeCommand, clipose.MeshsubmeshCommand, clirestored.TexwarpCommand, clipose.MeshuvtileCommand, clipose.MeshdoubleCommand, clirestored.Texnormal2aoCommand, clirestored.TexcolorblindCommand, clirestored.AnimresampleCommand, clirestored.TexchannelmixCommand, clirestored.TexminimapCommand, climatops.LoopcutCommand, climatops.LatticeCommand, clirestored.UnsubdivCommand, clitintmask.QuadifyCommand, climatops.FcurveCommand, climatops.DriverCommand, clidraw.DirtyvcCommand, clirestored.OceanCommand, cliuv.SoftbodyCommand, cliassemble3.RigidbodyCommand, clitexpack.VweightCommand, bboneCommand, cliuv.BoidsCommand, clitintmask.QuadremeshCommand, climatops.DynpaintCommand, clitintmask.SurfacedeformCommand, clirestored.IkchainCommand, clitexpack.SoundbakeCommand, audiobakeCommand, clirestored.AudiopackCommand, clirestored.SfxCommand, clirestored.EnginesoundCommand, clirestored.BabbleCommand, clirestored.MusicCommand, clirestored.BulletsCommand, clirestored.MatchsetCommand, clirestored.MergesetCommand, clirestored.PalettecheckCommand, clirestored.RumbleCommand, buildmodCommand, climatops.LaplacianCommand, clipose.MeshdeformCommand, clipose.MeshsculptCommand, cliassemble2.BvhCommand, clidraw.CorrectiveCommand, clidraw.SplineikCommand, clipose.NormaleditCommand, clirestored.HookCommand, clipose.MeshcacheCommand, cliassemble3.RagdollCommand, cliassemble3.LiquidsimCommand, climatops.MatanimCommand, clitexpack.VbakeCommand, clidraw.DqsCommand, animbreakdownCommand, climatops.GridfillCommand, clitexpack.WarpCommand, cliassemble3.SmokesimCommand, clipose.MeshanalysisCommand, beautifyCommand, clitintmask.RealizeCommand, animpropagateCommand, climatops.MaskextractCommand, climatops.EnginenamesCommand, clipose.NamelintCommand, climatops.MaskCommand, climatops.DismemberCommand, clirestored.HidemaskCommand, climatops.KnifeCommand, clirestored.TexlayerCommand, climatops.HelperboneCommand, clirestored.SimbonesCommand, cliuv.HlodCommand, cliassemble3.TilesetCommand, clidraw.ClothproxyCommand, clitintmask.TintmaskCommand, cliassemble3.ParallaxCommand, cliuv.GsplatCommand, cliassemble3.FramedataCommand, clirestored.MovelistCommand, clirestored.LoottableCommand, clirestored.RacelineCommand, cliuv.SmearCommand, clitintmask.TexspritelightCommand, clidraw.SpritesliceCommand, clidraw.SpritestackCommand, clidraw.SpritephysicsCommand, clirestored.SpriteshatterCommand, clirestored.SpriteframesCommand, clidraw.Rig2dCommand, clidraw.SpriteshapeCommand, clidraw.AsepriteCommand, clidraw.PsdCommand, clirestored.RotspriteCommand, clirestored.ColorcycleCommand, clirestored.PixellintCommand, clirestored.JumpcheckCommand, clirestored.SpawnwavesCommand, clirestored.CuesCommand, clirestored.CropsetCommand, clirestored.UikitCommand, clirestored.UiscreensCommand, clirestored.PromptsCommand, clirestored.TouchkitCommand, clidraw.CursorCommand, clidraw.CardfaceCommand, clidraw.CardtableCommand, clipose.PortraitCommand, cliassemble3.TilemapCommand, clirestored.Tilemap3dCommand, clirestored.SkillCommand}

// Run runs kiln with args, the arguments after the program name, and returns the exit code: ExitOK on success or help, ExitFailed when a command fails, ExitUsage when it is called wrongly.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return InternalRun(args, &cliassemble2.App{Stdin: stdin, Stdout: stdout, Stderr: stderr})
}

func InternalRun(args []string, a *cliassemble2.App) int {
	if len(args) == 0 {
		printUsage(a.Stderr)
		return clicore.ExitUsage
	}
	name, rest := args[0], args[1:]
	switch name {
	case "help", "-h", "-help", "--help":
		return clikit.Exec(HelpCommand.Kit(a), rest, *a.KitIO())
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
		return clikit.FailUnknown(args, unknownCommand(name), *a.KitIO())
	}
	return clikit.Exec(c.Kit(a), rest, *a.KitIO())
}

// unknownCommand returns the error of name, which is no command: what to run instead of a removed one, the generator whose kind it is, the names it is a small typo of, or else the commands and generators kiln help -search finds for it.
func unknownCommand(name string) error {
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
	commands := make([]string, len(Commands))
	for i, c := range Commands {
		commands[i] = c.Name
	}
	names := cligen.Near(name, "", commands)
	if len(names) == 0 {
		topics, topicNames := helpTopics()
		for _, m := range clicore.SearchHelp(topics, name, 3) {
			names = append(names, topicNames[m.Topic])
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
