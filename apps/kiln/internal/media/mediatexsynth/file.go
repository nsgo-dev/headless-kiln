package mediatexsynth

import (
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// BaseMap is the name of the map given with -in.
const BaseMap = "base"

// StochasticManifestFile is the name of the JSON file describing the stochastic tiling data.
const StochasticManifestFile = "stochastic.json"

// NamedFile is a map's name and file.
type NamedFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// QuiltFileReport is QuiltFiles' result.
type QuiltFileReport struct {
	QuiltReport
	Input      string      `json:"input"`
	Output     string      `json:"output"`
	Companions []NamedFile `json:"companions,omitempty"`
	Preview    string      `json:"preview,omitempty"`
}

// CompanionPath is where QuiltFiles writes the companion named name of the tile written to out.
func CompanionPath(out, name string) string {
	ext := filepath.Ext(out)
	return strings.TrimSuffix(out, ext) + "_" + name + ext
}

// QuiltFiles quilts the sample at in into the PNG out, each companion into CompanionPath(out, name), and, when preview is set, the tile repeated 2x2 into preview.
func QuiltFiles(in, out string, companions []NamedFile, o QuiltOptions, preview string) (QuiltFileReport, error) {
	if err := checkPNG(out); err != nil {
		return QuiltFileReport{}, err
	}
	sample, err := decodeFile(in)
	if err != nil {
		return QuiltFileReport{}, err
	}
	var comps []image.Image
	for _, c := range companions {
		img, err := decodeFile(c.Path)
		if err != nil {
			return QuiltFileReport{}, err
		}
		comps = append(comps, img)
	}
	res, err := Quilt(sample, comps, o)
	if err != nil {
		return QuiltFileReport{}, err
	}
	rep := QuiltFileReport{QuiltReport: res.Report, Input: in, Output: out}
	if err := writePNG(out, res.Image); err != nil {
		return rep, err
	}
	for i, c := range companions {
		path := CompanionPath(out, c.Name)
		if err := writePNG(path, res.Companions[i]); err != nil {
			return rep, err
		}
		rep.Companions = append(rep.Companions, NamedFile{Name: c.Name, Path: path})
	}
	if preview != "" {
		if err := checkPNG(preview); err != nil {
			return rep, err
		}
		if err := writePNG(preview, Repeat(res.Image, 2)); err != nil {
			return rep, err
		}
		rep.Preview = preview
	}
	return rep, nil
}

// Repeat tiles img n x n times.
func Repeat(img image.Image, n int) image.Image {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx()*n, b.Dy()*n))
	for y := range n {
		for x := range n {
			draw.Draw(out, image.Rect(x*b.Dx(), y*b.Dy(), (x+1)*b.Dx(), (y+1)*b.Dy()), img, b.Min, draw.Src)
		}
	}
	return out
}

// StochasticMapInfo describes one map's files in stochastic.json. Its value at a point is Origin + Axes[0]*LUT.r(G.r) + Axes[1]*LUT.g(G.g) + Axes[2]*LUT.b(G.b).
type StochasticMapInfo struct {
	Name         string        `json:"name"`
	Source       string        `json:"source"`
	Gauss        string        `json:"gauss"`
	LUT          string        `json:"lut"`
	Width        int           `json:"width"`
	Height       int           `json:"height"`
	SRGB         bool          `json:"srgb"`
	Decorrelated bool          `json:"decorrelated"`
	Origin       [3]float64    `json:"origin"`
	Axes         [3][3]float64 `json:"axes"`
	// TMean and TStd are the measured mean and standard deviation of each of T's channels, which Gaussianization puts at gaussMean and gaussStd.
	TMean [3]float64 `json:"tMean"`
	TStd  [3]float64 `json:"tStd"`
}

// StochasticManifest is stochastic.json.
type StochasticManifest struct {
	Version   int                 `json:"version"`
	GaussMean float64             `json:"gaussMean"`
	GaussStd  float64             `json:"gaussStd"`
	GridScale float64             `json:"gridScale"`
	LUTWidth  int                 `json:"lutWidth"`
	Bits      int                 `json:"bits"`
	Layout    string              `json:"layout"`
	Decode    string              `json:"decode"`
	Maps      []StochasticMapInfo `json:"maps"`
	Shaders   []string            `json:"shaders,omitempty"`
}

// StochasticFileReport is StochasticFiles' result.
type StochasticFileReport struct {
	StochasticManifest
	OutDir   string `json:"outDir"`
	Manifest string `json:"manifest"`
	Preview  string `json:"preview,omitempty"`
}

const (
	stochasticLayout = "Each map has T (<name>_gauss.png, the source's size) and a LUT (<name>_lut.png, lutWidth x 1). T's channel k holds the rank of each pixel's value along axis k mapped onto a Gaussian of mean gaussMean and deviation gaussStd. The LUT's channel k at texel i holds channel k's value at Gaussian quantile (i + 0.5) / lutWidth. Alpha is 1 in both; both are linear data."
	stochasticDecode = "grid = triangle grid of uv * gridScale with three vertex weights w and per-vertex offsets o = pcg2d(vertex) / 2^32; G = (sum_i w_i * (T(uv + o_i) - gaussMean)) / length(w) + gaussMean; value = origin + axes[0] * LUT_r(G.r) + axes[1] * LUT_g(G.g) + axes[2] * LUT_b(G.b), the LUT sampled linearly at G clamped to [0.5, lutWidth - 0.5] / lutWidth; decode sRGB maps afterwards."
)

// StochasticFiles Gaussianizes the base map at in and each companion into outDir, writes stochastic.json, the shaders of each target into outDir/shaders and, when preview is set, the base map's stochastic tiling over 2x2 repetitions. srgb marks the base map as sRGB-encoded colour; companions are linear data.
func StochasticFiles(in, outDir string, companions []NamedFile, o StochasticOptions, srgb bool, targets []string, preview string) (StochasticFileReport, error) {
	if o.LUTWidth == 0 {
		o.LUTWidth = StochasticDefaultLUT
	}
	if o.Bits == 0 {
		o.Bits = 16
	}
	if preview != "" {
		if err := checkPNG(preview); err != nil {
			return StochasticFileReport{}, err
		}
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return StochasticFileReport{}, fmt.Errorf("media: mkdir %s: %w", outDir, err)
	}
	all := append([]NamedFile{{Name: BaseMap, Path: in}}, companions...)
	man := StochasticManifest{Version: 1, GaussMean: GaussMean, GaussStd: round6(GaussStd), GridScale: GridScale, LUTWidth: o.LUTWidth, Bits: o.Bits, Layout: stochasticLayout, Decode: stochasticDecode}
	var smaps []ShaderMap
	var base *StochasticMap
	for i, f := range all {
		img, err := decodeFile(f.Path)
		if err != nil {
			return StochasticFileReport{}, err
		}
		m, err := Gaussianize(img, o)
		if err != nil {
			return StochasticFileReport{}, fmt.Errorf("%s: %w", f.Path, err)
		}
		if i == 0 {
			base = m
		}
		info := StochasticMapInfo{
			Name: f.Name, Source: f.Path, Gauss: f.Name + "_gauss.png", LUT: f.Name + "_lut.png",
			Width: m.w, Height: m.h, SRGB: i == 0 && srgb, Decorrelated: m.Decorrelated,
			Origin: round6x3(m.Origin), Axes: [3][3]float64{round6x3(m.Axes[0]), round6x3(m.Axes[1]), round6x3(m.Axes[2])},
		}
		info.TMean, info.TStd = m.TMoments()
		for _, w := range []struct {
			name string
			img  image.Image
		}{{info.Gauss, m.Gauss}, {info.LUT, m.LUT}} {
			if err := writePNG(filepath.Join(outDir, w.name), w.img); err != nil {
				return StochasticFileReport{}, err
			}
		}
		man.Maps = append(man.Maps, info)
		smaps = append(smaps, ShaderMap{Name: info.Name, Gauss: info.Gauss, LUT: info.LUT, Origin: info.Origin, Axes: info.Axes, LUTWidth: m.LUTWidth, SRGB: info.SRGB})
	}
	for _, t := range targets {
		files, err := Generate(t, smaps)
		if err != nil {
			return StochasticFileReport{}, err
		}
		for _, f := range files {
			rel := filepath.ToSlash(filepath.Join("shaders", f.Name))
			path := filepath.Join(outDir, rel)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return StochasticFileReport{}, err
			}
			if err := mediaexr.WriteFile(path, f.Data); err != nil {
				return StochasticFileReport{}, err
			}
			man.Shaders = append(man.Shaders, rel)
		}
	}
	data, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return StochasticFileReport{}, err
	}
	manPath := filepath.Join(outDir, StochasticManifestFile)
	if err := mediaexr.WriteFile(manPath, append(data, '\n')); err != nil {
		return StochasticFileReport{}, err
	}
	rep := StochasticFileReport{StochasticManifest: man, OutDir: outDir, Manifest: manPath}
	if preview != "" {
		if err := writePNG(preview, base.Preview(2)); err != nil {
			return rep, err
		}
		rep.Preview = preview
	}
	return rep, nil
}

// TMoments returns the mean and standard deviation of each of T's channels.
func (m *StochasticMap) TMoments() (mean, std [3]float64) {
	n := float64(m.w * m.h)
	for k := range 3 {
		var s, s2 float64
		for i := k; i < len(m.t); i += 3 {
			s += m.t[i]
			s2 += m.t[i] * m.t[i]
		}
		mu := s / n
		mean[k] = round6(mu)
		std[k] = round6(math.Sqrt(max(s2/n-mu*mu, 0)))
	}
	return mean, std
}

func round6x3(v [3]float64) [3]float64 { return [3]float64{round6(v[0]), round6(v[1]), round6(v[2])} }

func checkPNG(path string) error {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".png" {
		return diag.Usagef("media: unsupported output extension %q for %s (want .png)", ext, path)
	}
	return nil
}

func writePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("media: mkdir %s: %w", filepath.Dir(path), err)
	}
	return mediaexr.WritePNG(path, img)
}
