package clibakemaps

// exportAlembicFlags are the export flags an .abc output takes besides -o and -json.
var ExportAlembicFlags = []string{"anim", "fps", "clip", "only", "model-clips"}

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
	AsJSON    bool
}
