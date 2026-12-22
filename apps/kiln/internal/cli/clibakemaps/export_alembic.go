package clibakemaps

// exportAlembicFlags are the export flags an .abc output takes besides -o and -json.
var ExportAlembicFlags = []string{"anim", "fps", "clip", "only", "model-clips", "space"}

// exportAlembicOptions are the export flags an .abc output reads.
type ExportAlembicOptions struct {
	Set       map[string]bool `json:"-" yaml:"-" xml:"-"`
	ScenePath string
	Out       string
	Anims     []exportAnimSpec `json:"-" yaml:"-" xml:"-"`
	Only      []string
	Fps       int
	Clip      string `json:"-" yaml:"-" xml:"-"`
	ClipMode  string
	// Space is object, each mesh in its node's space under an Xform carrying the node's world matrix, or world, every mesh in world space under an identity Xform.
	Space  string
	AsJSON bool
}
