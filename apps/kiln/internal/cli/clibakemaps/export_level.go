package clibakemaps

import (
	"flag"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clicore"
)

// levelFlags are the export flags -level takes.
type LevelFlags struct {
	Engines   string `json:"-" yaml:"-" xml:"-"`
	OutDir    string `json:"-" yaml:"-" xml:"-"`
	Threshold int
	// usdLayers is -usd-layers, which export defines for its .usda and .usdz outputs too.
	UsdLayers *string `json:"-" yaml:"-" xml:"-"`
	// UnityPackage and UnityRoot are -unitypackage and -unity-root.
	UnityPackage string `json:"-" yaml:"-" xml:"-"`
	UnityRoot    string `json:"-" yaml:"-" xml:"-"`
}

func (l *LevelFlags) Define(fs *flag.FlagSet) {
	fs.StringVar(&l.Engines, "level", "", "write the scene as an engine level in -out-dir instead of one file: each distinct prototype once as a .glb, with its import settings when it has animation clips or a skin, placed by comma-separated `engines`: unity (<name>.unity.json and the editor script <name>.unity.cs), unreal (<name>.unreal.json and <name>.unreal.py), godot (<name>.tscn), nsgo (<name>.scene.yaml) or usd (<name>.level.usda referencing a <prototype>.usda layer of each prototype, instanceable where it is placed more than once)")
	fs.StringVar(&l.OutDir, "out-dir", "", "-level: output `directory` (default out/<scene name>-level)")
	fs.IntVar(&l.Threshold, "instance-threshold", authormeshislands.DefaultLevelInstanceThreshold, "-level unreal: draw a prototype placed more than `N` times from one Hierarchical Instanced Static Mesh component")
	fs.StringVar(&l.UnityPackage, "unitypackage", "", "-level unity: also pack the prototypes, their import settings and the Unity level into this .unitypackage `file`, each asset with a .meta, for Assets > Import Package")
	fs.StringVar(&l.UnityRoot, "unity-root", "", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<scene name>)")
}

type ExportLevelResult struct {
	clicore.JSONResult
	Scene string `json:"scene"`
	Dir   string `json:"dir"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
	authormeshislands.LevelReport
}
