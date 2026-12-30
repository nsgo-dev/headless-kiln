package clikit

import (
	"flag"
	"path/filepath"
	"slices"
	"strings"
)

// OutKind is what the -o of a texture generator names.
type OutKind int

const (
	// OutImage is one image, a .png unless Command.OutExts lists other extensions.
	OutImage OutKind = iota
	// OutMaps is a set of maps, whose paths MapPath gives.
	OutMaps
	// OutFolder is a folder of files other than a set of maps.
	OutFolder
	// OutByStyle is an image or a set of maps, by the values of other flags: the generator calls CheckTextureOut itself.
	OutByStyle
)

// PBRMapsUsage describes the -o of a generator that writes the five maps most sets have.
var PBRMapsUsage = MapsUsage("albedo", "normal", "roughness", "ao", "height") + " (required)"

// PBRMapsAlsoUsage is PBRMapsUsage without its quoted placeholder, for the -o of a generator that writes one image or, with some styles, these maps: a usage quotes one placeholder, there the image's.
var PBRMapsAlsoUsage = strings.ReplaceAll(PBRMapsUsage, "`", "")

// MapsUsage describes the -o of a generator that writes these maps, the albedo first; the generator adds (required) at the end.
func MapsUsage(maps ...string) string {
	last := len(maps) - 1
	return "output `folder` for " + strings.Join(maps[:last], ".png, ") + ".png and " + maps[last] + ".png, or a .png path for the albedo, x.png, with x_" + maps[1] + ".png and the others beside it"
}

// MapPath is where a set of maps written to out, the value of -o, has the map called name, such as normal: name.png in the folder out, or, when out is the .png path of the albedo, beside it with name in place of a trailing _albedo or after the albedo's own name.
func MapPath(out, name string) string {
	if name == "albedo" && strings.EqualFold(filepath.Ext(out), ".png") {
		return filepath.Clean(out)
	}
	return MapFile(out, name+".png")
}

// MapFile is where a set of maps written to out has a file that is no map, such as atlas.json, by the rule of MapPath.
func MapFile(out, file string) string {
	ext := filepath.Ext(out)
	if !strings.EqualFold(ext, ".png") {
		return filepath.Join(out, file)
	}
	stem := filepath.Clean(out[:len(out)-len(ext)])
	const albedo = "_albedo"
	if n := len(stem) - len(albedo); n > 0 && strings.EqualFold(stem[n:], albedo) {
		stem = stem[:n]
	}
	return stem + "_" + file
}

// MapDir is the folder the maps MapPath names are in.
func MapDir(out string) string { return filepath.Dir(MapPath(out, "albedo")) }

// CheckFolderOut is a usage error when out, the -o of a texture generator that writes a folder, has the extension of an image.
func CheckFolderOut(out string) error { return checkFolderOut(out, false) }

// CheckTextureOut is a usage error when out, a texture generator's -o, has an image extension other than .png, or, unless the generator writes a set of maps, has no .png at the end. An empty out is left to the generator, which knows whether it needs one.
func CheckTextureOut(out string, maps bool) error {
	if maps {
		return checkFolderOut(out, true)
	}
	return checkImageOut("o", out, []string{".png"})
}

// checkTextureOuts checks the -o of the texture generator c, and its flags for more images, such as -out-height.
func checkTextureOuts(c *Command, fs *flag.FlagSet) error {
	var err error
	fs.Visit(func(f *flag.Flag) {
		if err != nil {
			return
		}
		name, _ := flag.UnquoteUsage(f)
		out := f.Value.String()
		switch {
		case f.Name == "o" && c.Out == OutImage:
			exts := c.OutExts
			if len(exts) == 0 {
				exts = []string{".png"}
			}
			err = checkImageOut(f.Name, out, exts)
		case f.Name == "o" && c.Out != OutByStyle:
			err = checkFolderOut(out, c.Out == OutMaps)
		case strings.HasPrefix(f.Name, "out-") && name == "file":
			err = checkImageOut(f.Name, out, []string{".png"})
		}
	})
	return err
}

func checkImageOut(name, out string, exts []string) error {
	out = strings.TrimSpace(out)
	if out == "" || slices.Contains(exts, strings.ToLower(filepath.Ext(out))) {
		return nil
	}
	return Usagef("-%s %q must end with %s", name, out, strings.Join(exts, " or "))
}

func checkFolderOut(out string, maps bool) error {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(out)))
	switch {
	case maps && ext == ".png":
		return nil
	case maps && slices.Contains(imageExts, ext):
		return Usagef("-o %q must be a folder for the maps or end with .png, which names the albedo", out)
	case slices.Contains(imageExts, ext):
		return Usagef("-o %q must be a folder, such as -o %s", out, strings.TrimSuffix(out, filepath.Ext(out)))
	}
	return nil
}

// imageExts are the extensions no output folder has.
var imageExts = []string{".png", ".jpg", ".jpeg", ".webp", ".tga", ".bmp", ".gif", ".tif", ".tiff", ".exr", ".hdr", ".dds", ".ktx2"}
