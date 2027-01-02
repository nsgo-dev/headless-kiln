package typeface

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/image/font/sfnt"
)

// Found is a font of this machine.
type Found struct {
	// Ref is what loads it: its path, and its number in a collection when it is not the first.
	Ref string `json:"font"`
	// Name is what the font calls itself, with its weight.
	Name string `json:"name"`
}

// Dirs are where this machine keeps its fonts. Nothing that is built depends on them: they are only looked through to tell which font to name.
var Dirs = machineDirs

func machineDirs() []string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		dirs := []string{"/System/Library/Fonts", "/Library/Fonts", filepath.Join(home, "Library/Fonts")}
		more, _ := filepath.Glob("/System/Library/AssetsV2/com_apple_MobileAsset_Font*")
		return append(dirs, more...)
	case "windows":
		return []string{filepath.Join(os.Getenv("WINDIR"), "Fonts"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "Windows", "Fonts")}
	}
	return []string{"/usr/share/fonts", "/usr/local/share/fonts", filepath.Join(home, ".local/share/fonts"), filepath.Join(home, ".fonts")}
}

// What to name first for a text that needs a large font: for a sign that is printed or cut the sans and serif families in common use, for one by hand those drawn after the brush.
var (
	printed = []string{"hiragino sans", "hiragino kaku", "pingfang", "noto sans cjk", "source han sans", "noto sans sc", "noto sans jp", "noto sans kr", "microsoft yahei", "yu gothic", "malgun", "apple sd gothic", "heiti", "wenquanyi", "songti", "noto serif cjk", "source han serif", "hiragino mincho", "simhei", "simsun", "arial unicode"}
	written = []string{"xingkai", "行楷", "kaiti", "楷", "wenkai", "klee", "hanzipen", "wawati", "libian", "baoli", "weibei", "gungseo", "nanum pen", "nanum brush"}
)

// Find returns the fonts of this machine that draw every letter of text, those best for a sign first: hand for one that a brush writes.
func Find(text string, hand bool) []Found {
	var need []rune
	for _, r := range text {
		if !unicode.IsSpace(r) && !slices.Contains(need, r) {
			need = append(need, r)
		}
	}
	if len(need) == 0 {
		return nil
	}
	var out []Found
	for _, dir := range Dirs() {
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && IsFile(path) && !strings.HasPrefix(d.Name(), ".") && !strings.HasPrefix(d.Name(), "LastResort") {
				out = append(out, draws(path, need)...)
			}
			return nil
		})
	}
	first, then := printed, written
	if hand {
		first, then = written, printed
	}
	rank := func(f Found) int {
		name := strings.ToLower(f.Name)
		for i, w := range append(slices.Clone(first), then...) {
			if strings.Contains(name, w) {
				return i
			}
		}
		return len(first) + len(then)
	}
	slices.SortStableFunc(out, func(a, b Found) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		return strings.Compare(a.Ref, b.Ref)
	})
	return out
}

// draws returns the fonts of a file that draw every letter of need.
func draws(path string, need []rune) []Found {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	c, err := sfnt.ParseCollectionReaderAt(file)
	if err != nil {
		return nil
	}
	var out []Found
	for i := range c.NumFonts() {
		f, err := c.Font(i)
		if err != nil {
			continue
		}
		face := Face{f: f}
		if slices.ContainsFunc(need, func(r rune) bool { return !face.Has(r) }) {
			continue
		}
		// Some fonts know a letter but keep its shape in a form of their own, or as a picture.
		if g, err := face.Glyph(need[0], 1); err != nil || len(g.Loops) == 0 {
			continue
		}
		ref := path
		if i > 0 {
			ref += "#" + strconv.Itoa(i)
		}
		name, _ := f.Name(&face.buf, sfnt.NameIDFull)
		if strings.HasPrefix(name, ".") {
			continue
		}
		out = append(out, Found{ref, name})
	}
	return out
}

// Hint ends the error for letters that are missing with a font of this machine that draws all of text, "" when there is none.
func Hint(text string, hand bool) string {
	if found := Find(text, hand); len(found) > 0 {
		return "; " + strconv.Quote(found[0].Ref) + " on this machine draws it"
	}
	return ""
}
