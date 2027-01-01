package clikit

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// foreignFlag is what kiln calls a flag that other tools and agents give another name: the flags it may be, of which a command answers with those it defines, and what to say about the value when it is written another way.
type foreignFlag struct {
	flags []string
	note  string
}

// foreignFlags maps those names to kiln's, where no spelling leads from one to the other.
var foreignFlags = map[string]foreignFlag{}

func init() {
	for names, f := range map[string]foreignFlag{
		"cam-look-at cam-target camera-target lookat look target": {flags: []string{"look-at"}},
		"output outfile output-file dest destination out-file":    {flags: []string{"o", "out-dir"}},
		"outdir output-dir":                     {flags: []string{"out-dir", "o"}},
		"out-dir":                               {flags: []string{"o"}, note: "the one file this command writes, not a folder"},
		"samples":                               {flags: []string{"spp", "msaa"}},
		"engine":                                {flags: []string{"renderer"}, note: "raster or pathtrace"},
		"backend gpu":                           {flags: []string{"device"}},
		"angle azimuth yaw rotation rotate rot": {flags: []string{"orbit"}, note: "azimuth,elevation in degrees, such as -orbit 30,15"},
		"pitch":                                 {flags: []string{"elevation", "orbit"}},
		"angles directions rotations":           {flags: []string{"dirs", "views"}},
		"camera-pos camera-position eye":        {flags: []string{"cam-pos"}, note: "x,y,z in metres"},
		"zoom distance dist":                    {flags: []string{"fit", "orbit", "margin"}},
		"lens focal":                            {flags: []string{"focal-length"}},
		"time":                                  {flags: []string{"t", "frame"}},
		"duration seconds length":               {flags: []string{"frames", "range"}, note: "a count of frames, played at -fps"},
		"bg background background-color":        {flags: []string{"bg-color", "transparent"}},
		"alpha":                                 {flags: []string{"transparent"}},
		"hdr env environment envmap":            {flags: []string{"hdri"}},
		"light lighting lights":                 {flags: []string{"studio-preset", "studio"}},
		"antialias aa":                          {flags: []string{"msaa", "ss"}},
		"wire":                                  {flags: []string{"wireframe"}},
		"animation action":                      {flags: []string{"clip", "anim"}},
		"render image png screenshot thumbnail": {flags: []string{"preview"}, note: "a PNG file"},
		"res":                                   {flags: []string{"resolution", "size"}},
		"resolution":                            {flags: []string{"size"}, note: "pixels, such as -size 960x540"},
		"voxel-size voxels":                     {flags: []string{"resolution"}, note: "samples along the longest side"},
		"tris triangles faces max-tris polycount target-triangles": {flags: []string{"target-tris"}},
		"count":                                      {flags: []string{"target-tris", "frames"}},
		"ratio simplify reduce factor":               {flags: []string{"decimate", "ratio"}, note: "the share of triangles to keep, such as 0.5"},
		"smoothing smooth-iterations":                {flags: []string{"smooth"}},
		"normals normalmap bake-normal bake-normals": {flags: []string{"normal-map"}},
		"ao bake-ao":                                 {flags: []string{"ao-map"}},
		"texture-size tex-size map-size":             {flags: []string{"color-texture", "texsize", "size"}},
		"var define set":                             {flags: []string{"param"}, note: "name=value"},
		"ext file-format":                            {flags: []string{"format"}},
		"type kind":                                  {flags: []string{"format", "template", "preset", "style"}},
		"subdivision subdivisions subdiv subsurf":    {flags: []string{"subdivide", "levels"}},
		"threads jobs":                               {flags: []string{"workers"}},
	} {
		for name := range strings.FieldsSeq(names) {
			foreignFlags[name] = f
		}
	}
}

// foreignFlagHint suggests the flags of fs that other tools call old, or says how kiln does what old asks for without a flag. It is nil for a name kiln knows nothing about.
func foreignFlagHint(fs *flag.FlagSet, old string) *RenamedFlagError {
	f := foreignFlags[old]
	var have []string
	for _, name := range f.flags {
		if fs.Lookup(name) != nil {
			have = append(have, "-"+name)
		}
	}
	if len(have) > 0 {
		e := &RenamedFlagError{Old: old, New: have[0][1:], Hint: "did you mean " + strings.Join(have[:min(len(have), 2)], " or ") + "?"}
		if f.note != "" {
			e.Hint = "did you mean " + have[0] + " (" + f.note + ")?"
		}
		return e
	}
	if m := fs.Lookup("mode"); m != nil && namesWord(m.Usage, old) {
		// Another tool's -unpack is a mode of this one.
		return &RenamedFlagError{Old: old, New: "mode", Hint: "-" + old + " is -mode " + old}
	}
	switch old {
	case "v", "verbose", "debug":
		return &RenamedFlagError{Old: old, Hint: "-full prints every finding"}
	case "q", "quiet", "silent":
		return &RenamedFlagError{Old: old, Hint: "kiln prints only results and findings, so leave -" + old + " out"}
	case "i", "input", "in", "file":
		return &RenamedFlagError{Old: old, Hint: "the input file is an argument without a flag"}
	}
	o := fs.Lookup("o")
	if o == nil {
		return nil
	}
	switch old {
	case "format", "ext", "type", "file-format":
		// Where -o takes one kind of file its ending chooses nothing, and -type asks for something else.
		if old == "type" && !severalFormats(o.Usage) {
			return nil
		}
		return &RenamedFlagError{Old: old, New: "o", Hint: "the ending of -o chooses the format, such as -o model.fbx"}
	case "f", "force", "y", "yes", "overwrite":
		return &RenamedFlagError{Old: old, Hint: "kiln overwrites -o without asking, so leave -" + old + " out"}
	case "scale":
		return &RenamedFlagError{Old: old, Hint: "kiln pivot resizes a model: kiln pivot in.glb -scale 2 -o out.glb"}
	}
	return nil
}

// namesWord reports whether word stands in usage as a word of its own.
func namesWord(usage, word string) bool {
	return slices.Contains(strings.FieldsFunc(usage, func(r rune) bool { return r != '-' && r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) }), word)
}

// severalFormats reports whether the usage of -o names more than one model format.
func severalFormats(usage string) bool {
	n := 0
	for _, ext := range modelExts {
		if strings.Contains(usage, ext) {
			n++
		}
	}
	return n > 1
}

// authoringCommands maps the ending of an authoring file to the command that builds it.
var authoringCommands = []struct{ suffix, command string }{
	{".sculpt.yaml", "sculpt"}, {".cad.yaml", "cad"}, {".assembly.yaml", "assemble"}, {".texture.yaml", "texture"},
}

// BuildCommand returns the kiln command that builds the authoring file path, such as sculpt for a *.sculpt.yaml, or "" when it is none.
func BuildCommand(path string) string {
	for _, a := range authoringCommands {
		if strings.HasSuffix(strings.ToLower(path), a.suffix) {
			return a.command
		}
	}
	return ""
}

// modelExts are the endings of the model files commands write.
var modelExts = []string{".glb", ".gltf", ".obj", ".stl", ".fbx", ".ply", ".3mf", ".step", ".dae", ".usda", ".usdc", ".usdz", ".abc", ".blend"}

// callHint returns the line to run instead when err, which command c gave for positional, comes from one of the mistakes made most: a file of another folder or ending, an authoring file given to a command that reads built models or another kind of file, or an output given without -o. It is "" for any other error.
func callHint(c *Command, flags *flag.FlagSet, positional []string, err error) string {
	msg := err.Error()
	if errors.Is(err, fs.ErrNotExist) {
		for _, arg := range positional {
			if near := nearFile(arg); near != "" {
				if build := BuildCommand(near); build != "" && build != "texture" && slices.Contains(modelExts, strings.ToLower(filepath.Ext(arg))) {
					return fmt.Sprintf("there is %s: build it with kiln %s %s -o %s", near, build, near, arg)
				}
				return "there is " + near
			}
		}
		return ""
	}
	for _, arg := range positional {
		build := BuildCommand(arg)
		if build == "" || build == c.Name || !strings.Contains(msg, filepath.Base(arg)) {
			continue
		}
		switch {
		case strings.Contains(msg, "is not a"):
			return "run kiln " + build + " " + arg
		case strings.Contains(msg, "must end with") && build != "texture":
			base := filepath.Base(arg)
			glb := base[:strings.IndexByte(base, '.')] + ".glb"
			return fmt.Sprintf("build it first with kiln %s %s -o %s, then run kiln %s %s", build, arg, glb, c.Name, glb)
		}
	}
	if o := flags.Lookup("o"); o != nil && o.Value.String() == o.DefValue && len(positional) == 2 && IsUsage(err) && strings.Contains(msg, "arguments") {
		in, out := positional[0], positional[1]
		if ext := strings.ToLower(filepath.Ext(out)); slices.Contains(modelExts, ext) || ext == ".png" {
			return fmt.Sprintf("the output goes after -o: kiln %s %s -o %s", c.Name, in, out)
		}
	}
	return ""
}

// nearFile returns the file that path, which is not there, may mean: the one of its name under out, where kiln writes by default, or a model or YAML file beside it that differs in the ending or a file by a small typo; "" when path exists or nothing is like it.
func nearFile(path string) string {
	if _, err := os.Stat(path); err == nil {
		return ""
	}
	base := filepath.Base(path)
	if out := filepath.Join("out", base); out != filepath.Clean(path) {
		if _, err := os.Stat(out); err == nil {
			return out
		}
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return ""
	}
	stem := func(name string) string { name, _, _ = strings.Cut(name, "."); return name }
	near, fewest := "", 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if stem(e.Name()) == stem(base) && (ext == strings.ToLower(filepath.Ext(base)) || ext == ".yaml" || slices.Contains(modelExts, ext)) {
			return filepath.Join(filepath.Dir(path), e.Name())
		}
		// A long ending, as of a.sculpt.yaml, must not make a file of another name a small typo.
		if edits, ok := formspec.Typo(base, e.Name()); ok && edits <= max(1, len(stem(base))/4) && (near == "" || edits < fewest) {
			near, fewest = filepath.Join(filepath.Dir(path), e.Name()), edits
		}
	}
	return near
}

// sharedWordFlags returns the flags of fs whose names share a word of three letters or more with old, or none when they are too many to help.
func sharedWordFlags(fs *flag.FlagSet, old string) []string {
	words := strings.Split(old, "-")
	var share []string
	fs.VisitAll(func(f *flag.Flag) {
		for w := range strings.SplitSeq(f.Name, "-") {
			if len(w) > 2 && slices.Contains(words, w) {
				share = append(share, "-"+f.Name)
				return
			}
		}
	})
	if len(share) > maxNearFlags {
		return nil
	}
	return share
}

// typoFlags returns the flags of fs that old is a small typo of.
func typoFlags(fs *flag.FlagSet, old string) []string {
	var near []string
	fs.VisitAll(func(f *flag.Flag) {
		if _, ok := formspec.Typo(old, f.Name); ok {
			near = append(near, "-"+f.Name)
		}
	})
	return near
}

// shortLists shortens each list of alternatives in line, such as model.glb|.gltf|.obj|.stl, to its first keep and "...", when it has more than most; with exts only lists of file endings.
func shortLists(line string, most, keep int, exts bool) string {
	words := strings.Split(line, " ")
	for i, w := range words {
		alts := strings.Split(w, "|")
		if len(alts) <= most || exts && !strings.HasPrefix(alts[len(alts)-2], ".") {
			continue
		}
		// What closes the last alternative, such as the > of <model.glb|.obj>, stays.
		words[i] = strings.Join(alts[:keep], "|") + "|..."
		if last := alts[len(alts)-1]; strings.ContainsAny(last, ">])") {
			words[i] += last[strings.IndexAny(last, ">])"):]
		}
	}
	return strings.Join(words, " ")
}
