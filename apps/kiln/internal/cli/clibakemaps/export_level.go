package clibakemaps

import (
	"flag"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/worldpartition"
)

// levelFlags are the export flags -level takes.
type LevelFlags struct {
	Engines   string `json:"-" yaml:"-" xml:"-"`
	OutDir    string `json:"-" yaml:"-" xml:"-"`
	Threshold int
	// usdLayers is -usd-layers, which export defines for its .usda, .usdc and .usdz outputs too.
	UsdLayers *string `json:"-" yaml:"-" xml:"-"`
	// Unity is -unitypackage and -unity-root.
	Unity clikit.UnityPackage `json:"-" yaml:"-" xml:"-"`
	// DataLayers is -data-layers.
	DataLayers string `json:"-" yaml:"-" xml:"-"`
	// Partition is -partition and CellBudget -cell-budget.
	Partition  string `json:"-" yaml:"-" xml:"-"`
	CellBudget string `json:"-" yaml:"-" xml:"-"`
}

func (l *LevelFlags) Define(fs *flag.FlagSet) {
	fs.StringVar(&l.Engines, "level", "", "write the scene as an engine level in -out-dir instead of one file: each distinct prototype once as a .glb, with its import settings when it has animation clips or a skin, placed by comma-separated `engines`: unity (<name>.unity.json and the editor script <name>.unity.cs), unreal (<name>.unreal.json and <name>.unreal.py), godot (<name>.tscn), nsgo (<name>.scene.yaml) or usd (<name>.level.usda referencing a <prototype>.usda layer of each prototype, instanceable where it is placed more than once)")
	fs.StringVar(&l.OutDir, "out-dir", "", "-level: output `directory` (default out/<scene name>-level)")
	fs.IntVar(&l.Threshold, "instance-threshold", authormeshislands.DefaultLevelInstanceThreshold, "-level unreal: draw a prototype placed more than `N` times from one Hierarchical Instanced Static Mesh component")
	fs.StringVar(&l.DataLayers, "data-layers", "", "-level nsgo: comma-separated `rules` layer=matcher:value[:state] putting level objects, with their children, into NSGo Game data layers that a game unloads, loads or activates at run time: the matcher group:<group>, id:<object ID glob> or layer:<scene layer>, the state unloaded, loaded, active (the default) or editor (editor-only), as in night=group:night,destroyed=id:ruin_*:unloaded")
	fs.StringVar(&l.Partition, "partition", "", "-level nsgo: stream the level as NSGo Game World Partition cells: `spec` "+worldpartition.SpecUsage+" writes the scene's partition block on the XZ plane with a coarse far grid (four cells by default, 0 for none) for kiln hlod proxies and objects larger than a cell, pins each top-level object to a grid or alwaysLoaded (always= matches, directional lights, objects placed nowhere and objects larger than every cell), reports each cell's objects and estimated GPU memory, and draws <name>.partition.png around source= or the level's middle")
	fs.StringVar(&l.CellBudget, "cell-budget", "", "-partition: warn of a cell whose models need more than this estimated GPU `size`, such as 48MiB")
	l.Unity.Define(fs, "-level unity: also pack the prototypes, their import settings and the Unity level into this .unitypackage `file`, each asset with a .meta, for Assets > Import Package", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<scene name>)")
}

type ExportLevelResult struct {
	clicore.JSONResult
	Scene string `json:"scene"`
	Dir   string `json:"dir"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
	authormeshislands.LevelReport
	// Partition is how NSGo Game streams the level -partition wrote.
	Partition *worldpartition.Report `json:"partition,omitempty"`
}
