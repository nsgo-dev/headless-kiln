package clicore

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// paramFlag is the repeatable -param name=value flag: values for a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file's top-level params, in the file's units.
type ParamFlag map[string]float64

func (p *ParamFlag) String() string {
	if p == nil || len(*p) == 0 {
		return ""
	}
	parts := make([]string, 0, len(*p))
	for _, k := range SortedKeys(*p) {
		parts = append(parts, k+"="+strconv.FormatFloat((*p)[k], 'f', -1, 64))
	}
	return strings.Join(parts, ",")
}

func (p *ParamFlag) Set(s string) error {
	name, val, ok := strings.Cut(s, "=")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return fmt.Errorf("want name=value, got %q", s)
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%s: want a finite number, got %q", name, val)
	}
	if *p == nil {
		*p = ParamFlag{}
	}
	if _, dup := (*p)[name]; dup {
		return fmt.Errorf("%s is set twice", name)
	}
	(*p)[name] = v
	return nil
}

// cadParamUsage is -param of the commands that pass it only to a *.cad.yaml file.
const CadParamUsage = "set a *.cad.yaml file's top-level param to `name=value`, in the file's units; repeatable"

const ParamUsage = "set a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file's top-level param to `name=value`, in the file's units; repeatable"

// seedFlag is -seed N: the seed of a *.sculpt.yaml or *.assembly.yaml file's rand, randint and jitter calls, replacing the file's seed.
type SeedFlag struct {
	V           int64 `json:"-" yaml:"-" xml:"-"`
	InternalSet bool
}

func (s *SeedFlag) String() string {
	if s == nil || !s.InternalSet {
		return ""
	}
	return strconv.FormatInt(s.V, 10)
}

func (s *SeedFlag) Set(v string) error {
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return fmt.Errorf("want an integer, got %q", v)
	}
	s.V, s.InternalSet = n, true
	return nil
}

// ptr is the seed for scene.Vars: nil when -seed is not set.
func (s SeedFlag) Ptr() *int64 {
	if !s.InternalSet {
		return nil
	}
	return &s.V
}

const SeedUsage = "replace a *.sculpt.yaml or *.assembly.yaml file's seed, which keys its rand, randint and jitter calls, with `N`"

// flagSet reports whether the flag name was given on fs's command line.
func FlagSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

// modelVars are the -param and -seed values a model file is built with.
type ModelVars struct {
	Params ParamFlag `json:"-" yaml:"-" xml:"-"`
	Seed   SeedFlag
	// noCache is -no-cache: build the model afresh instead of reusing the build cache.
	NoCache bool `json:"-" yaml:"-" xml:"-"`
	// variant is -variant: the KHR_materials_variants variant a .glb or .gltf is drawn with. It is not a build flag.
	Variant string `json:"-" yaml:"-" xml:"-"`
}

// args are the flags that pass v to a build command.
func (v ModelVars) Args() []string {
	var args []string
	for _, k := range SortedKeys(v.Params) {
		args = append(args, "-param", k+"="+strconv.FormatFloat(v.Params[k], 'f', -1, 64))
	}
	if v.Seed.InternalSet {
		args = append(args, "-seed", strconv.FormatInt(v.Seed.V, 10))
	}
	return args
}

// sceneVars are v for a sculpt or assembly file named on the command line.
func (v ModelVars) SceneVars() scenecore3.Vars {
	return scenecore3.Vars{Params: v.Params, Seed: v.Seed.Ptr()}
}

// defineParam registers -param on fs.
func DefineParam(fs *flag.FlagSet) *ParamFlag {
	var p ParamFlag
	fs.Var(&p, "param", ParamUsage)
	return &p
}

// cadOverrides are values for a *.cad.yaml file's params and where they were set: field of file in an assembly, or the -param flag when file is empty.
type CadOverrides struct {
	Values      map[string]float64 `json:"-" yaml:"-" xml:"-"`
	file, field string
	// raw is file's content, to locate field; nil leaves the diagnostic unlocated.
	raw []byte
	// BareEdges builds the file without what its edges entries do.
	BareEdges bool
}

// apply overrides doc's params for the CAD file at path and returns the diagnostics of names it does not declare.
func (o CadOverrides) Apply(doc *cadcore.Doc, path string) []diag.Diagnostic {
	doc.BareEdges = o.BareEdges
	if len(o.Values) == 0 {
		return nil
	}
	if o.file == "" {
		ds := cadcore.OverrideParams(doc, o.Values, path, "")
		for i := range ds {
			ds[i].Message = "-param: " + ds[i].Message
		}
		return ds
	}
	ds := cadcore.OverrideParams(doc, o.Values, o.file, o.field)
	if o.raw != nil {
		for i := range ds {
			ds[i].Line, ds[i].Column = loaderr.FindField(o.raw, ds[i].Field)
		}
	}
	return ds
}

// requireCADForParams returns a usage error when -param is set for path, which is not a *.cad.yaml file, for the commands that pass -param only to CAD files.
func RequireCADForParams(p ParamFlag, path string) error {
	if len(p) == 0 || IsCADFile(path) {
		return nil
	}
	if IsAssemblyFile(path) {
		return Usagef("-param sets the params of a *.cad.yaml file; set params: on the assembly's cad parts instead")
	}
	return Usagef("-param sets the params of a *.cad.yaml file, and %s is not one", path)
}

// partOverrides are the params of the i-th part of the assembly at asmPath, whose content is raw.
func PartOverrides(asmPath string, raw []byte, i int, part sceneassembly.AssemblyPart) CadOverrides {
	return CadOverrides{Values: part.Params, file: asmPath, field: fmt.Sprintf("parts[%d].params", i), raw: raw}
}
