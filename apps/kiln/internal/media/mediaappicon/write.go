package mediaappicon

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"go.yaml.in/yaml/v3"
)

// File names inside the output directory.
const (
	FilePNG        = "icon.png"
	FileICNS       = "AppIcon.icns"
	FileMacOS      = "macos.png"
	FileWatchOS    = "watchos.png"
	FileWindows    = "windows.png"
	FileLinux      = "linux.png"
	FileTVOS       = "AppIconTV.brandassets"
	FileForeground = "android/foreground.png"
	FileBackground = "android/background.png"
	FileMonochrome = "android/monochrome.png"
	FileLegacy     = "android/legacy.png"
)

// File is one written image: its nsgo.yaml icon key, its slash path under the output directory and its size.
type File struct {
	Key    string `json:"key"`
	Path   string `json:"path"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Write writes the set into dir and returns its files in a fixed order.
func (s *Set) Write(dir string) ([]File, error) {
	var files []File
	png := func(key, rel string, img *image.RGBA) error {
		files = append(files, File{Key: key, Path: rel, Width: img.Rect.Dx(), Height: img.Rect.Dy()})
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		return mediaexr.WritePNG(p, img)
	}
	for _, f := range []struct {
		key, rel string
		img      *image.RGBA
	}{
		{"png", FilePNG, s.PNG},
		{"", FileMacOS, s.MacOS},
		{"watchos", FileWatchOS, s.WatchOS},
		{"windows", FileWindows, s.Windows},
		{"linux", FileLinux, s.Linux},
		{"android.png", FileLegacy, s.Legacy},
		{"android.foreground", FileForeground, s.Foreground},
		{"android.background", FileBackground, s.Background},
		{"android.monochrome", FileMonochrome, s.Monochrome},
	} {
		if err := png(f.key, f.rel, f.img); err != nil {
			return nil, err
		}
	}

	icns, err := ICNS(s.MacOS)
	if err != nil {
		return nil, err
	}
	if err := mediaexr.WriteFileAtomic(filepath.Join(dir, FileICNS), func(w io.Writer) error {
		_, err := w.Write(icns)
		return err
	}); err != nil {
		return nil, err
	}
	files = append(files, File{Key: "apple", Path: FileICNS, Width: MasterSize, Height: MasterSize})

	tv := filepath.Join(dir, FileTVOS)
	// A rerun must not leave images a previous layout wrote.
	if err := os.RemoveAll(tv); err != nil {
		return nil, err
	}
	for _, t := range s.TV {
		if err := png("", FileTVOS+"/"+t.Path, t.Img); err != nil {
			return nil, err
		}
	}
	for rel, body := range tvContents() {
		p := filepath.Join(tv, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			return nil, err
		}
	}
	files = append(files, File{Key: "tvos", Path: FileTVOS, Width: 1280, Height: 768})
	return files, nil
}

// icnsTypes are the PNG entries of an .icns by pixel size, as NSGo writes them.
var icnsTypes = []struct {
	kind string
	size int
}{
	{"icp4", 16}, {"icp5", 32}, {"ic11", 32}, {"ic12", 64}, {"ic07", 128},
	{"ic08", 256}, {"ic13", 256}, {"ic09", 512}, {"ic14", 512}, {"ic10", 1024},
}

// ICNS encodes a square image as an .icns of PNG entries from 16 to 1024 pixels.
func ICNS(img *image.RGBA) ([]byte, error) {
	pngs := map[int][]byte{}
	var body bytes.Buffer
	for _, t := range icnsTypes {
		if pngs[t.size] == nil {
			scaled := img
			if img.Rect.Dx() != t.size {
				scaled = image.NewRGBA(image.Rect(0, 0, t.size, t.size))
				mediatexdelight.ResampleRGBA(scaled, scaled.Rect, img, img.Rect)
			}
			var buf bytes.Buffer
			if err := mediaexr.EncodePNG(&buf, scaled); err != nil {
				return nil, err
			}
			pngs[t.size] = buf.Bytes()
		}
		body.WriteString(t.kind)
		_ = binary.Write(&body, binary.BigEndian, uint32(8+len(pngs[t.size])))
		body.Write(pngs[t.size])
	}
	var out bytes.Buffer
	out.WriteString("icns")
	_ = binary.Write(&out, binary.BigEndian, uint32(8+body.Len()))
	out.Write(body.Bytes())
	return out.Bytes(), nil
}

const catalogInfo = `"info":{"author":"kiln","version":1}`

// tvContents are the Contents.json files of the brand assets, by slash path, laid out as Xcode and NSGo's writeTVBrandAssets do.
func tvContents() map[string]string {
	files := map[string]string{}
	var assets []string
	for _, t := range tvImages {
		if t.stack {
			for _, layer := range []string{"Front", "Back"} {
				var images []string
				for _, scale := range t.scales {
					images = append(images, fmt.Sprintf(`{"filename":"%s@%dx.png","idiom":%q,"scale":"%dx"}`, strings.ToLower(layer), scale, t.idiom, scale))
				}
				d := t.dir + ".imagestack/" + layer + ".imagestacklayer"
				files[d+"/Content.imageset/Contents.json"] = `{"images":[` + strings.Join(images, ",") + `],` + catalogInfo + `}`
				files[d+"/Contents.json"] = `{` + catalogInfo + `}`
			}
			files[t.dir+".imagestack/Contents.json"] = `{"layers":[{"filename":"Front.imagestacklayer"},{"filename":"Back.imagestacklayer"}],` + catalogInfo + `}`
			assets = append(assets, fmt.Sprintf(`{"filename":"%s.imagestack","idiom":%q,"role":%q,"size":"%dx%d"}`, t.dir, t.idiom, t.role, t.w, t.h))
			continue
		}
		var images []string
		for _, scale := range t.scales {
			images = append(images, fmt.Sprintf(`{"filename":"shelf@%dx.png","idiom":%q,"scale":"%dx"}`, scale, t.idiom, scale))
		}
		files[t.dir+".imageset/Contents.json"] = `{"images":[` + strings.Join(images, ",") + `],` + catalogInfo + `}`
		assets = append(assets, fmt.Sprintf(`{"filename":"%s.imageset","idiom":%q,"role":%q,"size":"%dx%d"}`, t.dir, t.idiom, t.role, t.w, t.h))
	}
	files["Contents.json"] = `{"assets":[` + strings.Join(assets, ",") + `],` + catalogInfo + `}`
	return files
}

// snippetIcons mirrors NSGo's project.Icons and AndroidIcon, in their order.
type snippetIcons struct {
	Apple   string         `yaml:"apple"`
	PNG     string         `yaml:"png"`
	Windows string         `yaml:"windows"`
	Linux   string         `yaml:"linux"`
	TVOS    string         `yaml:"tvos"`
	WatchOS string         `yaml:"watchos"`
	Android snippetAndroid `yaml:"android"`
}

type snippetAndroid struct {
	PNG        string `yaml:"png"`
	Foreground string `yaml:"foreground"`
	Background string `yaml:"background"`
	Monochrome string `yaml:"monochrome"`
}

// Snippet is the nsgo.yaml icon section naming files, each at prefix joined to its path; prefix is the output directory relative to nsgo.yaml.
func Snippet(files []File, prefix string) ([]byte, error) {
	at := map[string]string{}
	for _, f := range files {
		if f.Key != "" {
			at[f.Key] = path.Join(filepath.ToSlash(prefix), f.Path)
		}
	}
	doc := struct {
		Icon snippetIcons `yaml:"icon"`
	}{snippetIcons{
		Apple: at["apple"], PNG: at["png"], Windows: at["windows"], Linux: at["linux"], TVOS: at["tvos"], WatchOS: at["watchos"],
		Android: snippetAndroid{PNG: at["android.png"], Foreground: at["android.foreground"], Background: at["android.background"], Monochrome: at["android.monochrome"]},
	}}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
