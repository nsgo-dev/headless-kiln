package clikit

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// outUsage starts the usage of a flag, other than -o, that names one more file to write, such as -preview.
var outUsage = regexp.MustCompile(`^(?:with [^,]*, )?(?:also |optional )?(?:write|output) `)

// outExtOf finds what a usage calls the files its flag writes: an extension such as .glb, but not one ending a file's name as in <name>.json, or a format in capitals.
var outExtOf = regexp.MustCompile(`(?:^|[^\w>])((?:\.(?:3mf|[a-z][a-z0-9]*))+)\b|\b(PNG|JPEG|GLB|JSON|YAML|SVG|GIF|CSV)\b`)

// outRest starts the part of a usage that is not about the file itself but about its default, the files beside it or what else the flag does.
var outRest = regexp.MustCompile(`\(default|;| beside|, with |: `)

// extAliases are the other spellings of an extension, which an output may end with too.
var extAliases = map[string]string{".jpeg": ".jpg", ".yml": ".yaml", ".stp": ".step"}

// checkFileOuts is a usage error when an output file is given a name it cannot have: one that does not end with an extension the command writes, so that no .glb holds JSON, the name of a folder, or an input the output would destroy. It looks at -o and at every flag whose usage says it writes a file, such as -preview, and at the extensions OutExtsOf finds for them. -o may name the input when both are a model or an image, as an edit in place does; a document of its own kind, such as a report on a scene, replaces an input only when the flag's usage says that it "may be" the input. An empty value is left to the command, which knows whether it needs one.
func checkFileOuts(c *Command, fs *flag.FlagSet, args []string) error {
	var err error
	fs.Visit(func(f *flag.Flag) {
		// The kind of a texture generator's -o goes by its Command.Out, which checkTextureOuts reads.
		if err == nil && WritesFile(f) && !(f.Name == "o" && strings.HasPrefix(c.Generator, "tex/")) {
			err = checkFileOut(c, fs, f, args)
		}
	})
	return err
}

func checkFileOut(c *Command, fs *flag.FlagSet, f *flag.Flag, args []string) error {
	out := strings.TrimSpace(f.Value.String())
	if out == "" || out == "-" && strings.Contains(f.Usage, "'-' writes") {
		return nil
	}
	exts := OutExtsOf(c, f)
	ext := strings.ToLower(filepath.Ext(out))
	if slices.Contains(exts, "") && !fileExt(out) {
		return nil // a folder, which the command takes in some modes and checks itself
	}
	if len(exts) > 0 && !slices.ContainsFunc(exts, func(e string) bool { return sameExt(e, ext) }) {
		// The empty extension stands for a folder.
		named := slices.DeleteFunc(slices.Clone(exts), func(e string) bool { return e == "" })
		msg := "-%s %q must end with %s"
		if format, ok := MeshFormat(out); ok && strings.HasPrefix(c.Generator, "mesh/") {
			msg += "; kiln mesh model.glb -o model." + format + " converts the .glb"
		} else if ok && c.Name == "convert" {
			msg += "; kiln export writes a model as ." + format
		}
		return Usagef(msg, f.Name, out, orList(named))
	}
	info, serr := os.Stat(out)
	if serr != nil {
		return nil
	}
	if info.IsDir() {
		return Usagef("-%s %q is a folder; give it the name of a file", f.Name, out)
	}
	if f.Name == "o" && !slices.Contains([]string{".json", ".yaml", ".yml"}, ext) || strings.Contains(f.Usage, "may be the") {
		return nil
	}
	for _, in := range inputFiles(fs, args) {
		if i, err := os.Stat(in); err == nil && os.SameFile(i, info) {
			return Usagef("-%s %q is the input, which it would replace; give it another name", f.Name, out)
		}
	}
	return nil
}

// WritesFile reports whether f names a file the command writes: -o, or a flag whose usage says so and names a file, but not a folder.
func WritesFile(f *flag.Flag) bool {
	name, usage := flag.UnquoteUsage(f)
	switch name {
	case "dir", "directory", "folder":
		return false
	case "file", "path":
	default:
		if f.Name != "o" && !strings.HasPrefix(name, ".") {
			return false
		}
	}
	return f.Name == "o" || outUsage.MatchString(usage)
}

// OutExtsOf lists the extensions the file f names may have: for -o the command's OutExts, when it has them, and otherwise those the flag's usage names before it turns to the default and the files beside the output, or after that when it names none before. It is nil when the usage names none.
func OutExtsOf(c *Command, f *flag.Flag) []string {
	if f.Name == "o" && len(c.OutExts) > 0 {
		return c.OutExts
	}
	name, usage := flag.UnquoteUsage(f)
	var exts []string
	add := func(ext string) {
		if ext != "" && !slices.Contains(exts, ext) {
			exts = append(exts, ext)
		}
	}
	if strings.HasPrefix(name, ".") {
		add(name)
	} else {
		add(filepath.Ext(name))
	}
	head := usage
	if i := outRest.FindStringIndex(usage); i != nil {
		head = usage[:i[0]]
	}
	// A usage that leaves the extensions to a list after the colon, or to the default alone, is read up to the files beside the output.
	rest, _, _ := strings.Cut(usage, " beside")
	for _, text := range []string{head, strings.ReplaceAll(rest, ">.", "> .")} {
		if len(exts) > 0 {
			break
		}
		for _, m := range outExtOf.FindAllStringSubmatch(text, -1) {
			add(m[1])
			switch m[2] {
			case "":
			case "JPEG":
				add(".jpg")
			default:
				add("." + strings.ToLower(m[2]))
			}
		}
	}
	return exts
}

// sameExt reports whether ext, the extension of a file name in lower case, is the last one of want, such as .yaml of .scene.yaml, in any spelling.
func sameExt(want, ext string) bool {
	want = filepath.Ext(want)
	return want != "" && (ext == want || extAliases[ext] == want)
}

// fileExt reports whether path ends with the extension of a model, an image or another file no folder is named after.
func fileExt(path string) bool {
	_, model := MeshFormat(path)
	ext := strings.ToLower(filepath.Ext(path))
	return model || slices.Contains(imageExts, ext) || slices.Contains(dataExts, ext)
}
