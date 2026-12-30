package clikit

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// checkFolderOuts is a usage error when -o or -out-dir was given the name of a file although the command writes a folder there, which would become a folder called model.glb. The flag's usage says what it takes: a folder's placeholder is dir, directory or folder, and a flag that also takes a file names that file, such as "or output .glb file".
func checkFolderOuts(fs *flag.FlagSet) error {
	var err error
	fs.Visit(func(f *flag.Flag) {
		if err != nil || f.Name != "o" && f.Name != "out-dir" {
			return
		}
		name, usage := flag.UnquoteUsage(f)
		if !slices.Contains([]string{"dir", "directory", "folder"}, name) {
			return
		}
		out := strings.TrimSpace(f.Value.String())
		ext := strings.ToLower(filepath.Ext(out))
		if fileExt(out) && !takesFile(usage, ext) {
			err = CheckFolderFlag(f.Name, out)
		}
	})
	return err
}

// CheckFolderFlag is a usage error when out, the folder the flag name gives, is named like a file. A command whose output is a folder in one of its modes only calls it itself.
func CheckFolderFlag(name, out string) error {
	if !fileExt(out) {
		return nil
	}
	if info, err := os.Stat(out); err == nil && info.IsDir() {
		return nil
	}
	return Usagef("-%s %q must be a folder, such as -%s %s", name, out, name, strings.TrimSuffix(out, filepath.Ext(out)))
}

// dataExts are the extensions, besides those of models and images, that no output folder has.
var dataExts = []string{".gltf", ".blend", ".json", ".yaml", ".yml", ".zip", ".wav", ".ogg", ".mp3", ".mp4", ".webm", ".svg", ".html", ".md", ".txt"}

// takesFile reports whether usage offers one file with the extension ext, as in "output .glb file", "PNG file" or "a .png path". The .glb files a folder is for are no such offer.
func takesFile(usage, ext string) bool {
	return regexp.MustCompile("(" + regexp.QuoteMeta(ext) + "|\\b" + strings.ToUpper(ext[1:]) + ") (file|path)\\b").MatchString(usage)
}
