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
		if _, model := MeshFormat(out); !model && !slices.Contains(imageExts, ext) && !slices.Contains(dataExts, ext) || takesFile(usage, ext) {
			return
		}
		if info, serr := os.Stat(out); serr == nil && info.IsDir() {
			return
		}
		err = Usagef("-%s %q must be a folder", f.Name, out)
	})
	return err
}

// dataExts are the extensions, besides those of models and images, that no output folder has.
var dataExts = []string{".gltf", ".blend", ".json", ".yaml", ".yml", ".zip", ".wav", ".ogg", ".mp3", ".mp4", ".webm", ".svg", ".html", ".md", ".txt"}

// takesFile reports whether usage offers one file with the extension ext, as in "output .glb file", "PNG file" or "a .png path". The .glb files a folder is for are no such offer.
func takesFile(usage, ext string) bool {
	return regexp.MustCompile("(" + regexp.QuoteMeta(ext) + "|\\b" + strings.ToUpper(ext[1:]) + ") (file|path)\\b").MatchString(usage)
}
