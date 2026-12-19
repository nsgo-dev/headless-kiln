package texl

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var TexlayerCommand = &clikit.Command{
	Name:    "texlayer",
	Summary: "Mix image-based PBR texture sets (Principled BSDF inputs as maps or constants) under masks from curvature, cavity, AO, height, noise or a file through a Color Ramp, as Blender Mix Shader stacks, into one glTF texture set and *.material.yaml",
	Args:    "<spec.yaml>",
	Define:  texlayerDefine,
}

type texlayerResult struct {
	clikit.Result
	mediasprite.TexLayerReport
	Material      string   `json:"material,omitempty"`
	Files         []string `json:"files,omitempty"`
	EmissiveScale float64  `json:"emissiveScale,omitempty"`
}

func texlayerDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir string
		size   int
		masks  bool
		asJSON bool
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for albedo.png, normal.png, orm.png, height.png, emissive.png (when a layer glows) and <name>.material.yaml (default out/<name>-layered)")
	fs.IntVar(&size, "size", 0, "square output `pixels` overriding the spec's size (16-4096)")
	fs.BoolVar(&masks, "masks", false, "also write each layer's final mix factor as mask-<nn>-<layer>.png")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texlayer takes one spec file, got %d arguments", len(args))
		}
		doc := texlayerResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "texlayer"}}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.Result)
		}
		specPath := args[0]
		data, err := os.ReadFile(specPath)
		if err != nil {
			return fail(err)
		}
		spec, err := ParseTexLayerSpec(data)
		if err != nil {
			return fail(fmt.Errorf("%s: %w", specPath, err))
		}
		if size != 0 {
			spec.Size = size
		}
		name := spec.Name
		if name == "" {
			name = strings.TrimSuffix(strings.TrimSuffix(filepath.Base(specPath), ".yaml"), ".texlayer")
			spec.Name = name
		}
		res, err := mediasprite.TexLayerBake(spec, filepath.Dir(specPath))
		if err != nil {
			return fail(fmt.Errorf("%s: %w", specPath, err))
		}
		if outDir == "" {
			outDir = filepath.Join("out", name+"-layered")
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fail(err)
		}
		type output struct {
			file string
			img  *image.NRGBA
		}
		outputs := []output{{"albedo.png", res.Albedo}, {"normal.png", res.Normal}, {"orm.png", res.ORM}, {"height.png", res.Height}}
		if res.Emissive != nil {
			outputs = append(outputs, output{"emissive.png", res.Emissive})
		}
		if masks {
			for i, m := range res.Masks {
				outputs = append(outputs, output{mediasprite.TexLayerMaskName(i, spec.Layers[i].Name), m})
			}
		}
		for _, o := range outputs {
			p := filepath.Join(outDir, o.file)
			if err := mediaexr.WritePNG(p, o.img); err != nil {
				return fail(err)
			}
			doc.Files = append(doc.Files, p)
		}
		matPath := filepath.Join(outDir, name+".material.yaml")
		matData, err := texlayerMaterial(spec, res)
		if err != nil {
			return fail(err)
		}
		if err := os.WriteFile(matPath, matData, 0o644); err != nil {
			return fail(err)
		}
		doc.Material = matPath
		doc.Files = append(doc.Files, matPath)
		doc.TexLayerReport = res.Report
		doc.EmissiveScale = res.EmissiveScale
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "baked %d layers over %q at %dx%d -> %s\n", len(res.Report.Layers), name, res.Report.Size, res.Report.Size, matPath)
			for _, l := range res.Report.Layers {
				fmt.Fprintf(w, "  %s (%s): %.1f%% coverage\n", l.Name, l.From, l.Coverage*100)
			}
		})
	}
}

// ParseTexLayerSpec decodes a texlayer spec strictly.
func ParseTexLayerSpec(data []byte) (*mediasprite.TexLayerSpec, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var s mediasprite.TexLayerSpec
	if err := dec.Decode(&s); err != nil {
		return nil, err
	}
	return &s, nil
}

// texlayerMaterial is the NSGo Game material naming the baked maps beside it, validated by NSGo Game's own parser.
func texlayerMaterial(spec *mediasprite.TexLayerSpec, res *mediasprite.TexLayerResult) ([]byte, error) {
	one := float32(1)
	repeat := true
	m := resource.Material{
		Header:      resource.Header{Type: resource.KindMaterial, Version: resource.CurrentVersion},
		Name:        spec.Name,
		BaseColor:   "#ffffff",
		Texture:     "albedo.png",
		NormalMap:   &resource.TextureMap{Texture: "normal.png"},
		ORMMap:      "orm.png",
		Roughness:   &one,
		Metallic:    1,
		DoubleSided: spec.DoubleSided,
		Repeat:      &repeat,
	}
	switch spec.AlphaMode {
	case "", "opaque":
		if spec.AlphaMode == "opaque" {
			m.Alpha.Mode = "opaque"
		}
	default:
		m.Alpha.Mode = spec.AlphaMode
	}
	if spec.AlphaCutoff != nil {
		c := float32(*spec.AlphaCutoff)
		m.Alpha.Cutoff = &c
	}
	if res.Emissive != nil {
		m.Emissive = "#ffffff"
		m.EmissiveMap = &resource.TextureMap{Texture: "emissive.png"}
		if res.EmissiveScale > 1 {
			s := float32(res.EmissiveScale)
			m.EmissiveMap.Strength = &s
		}
	}
	data, err := yaml.Marshal(&m)
	if err != nil {
		return nil, err
	}
	if _, err := resource.ParseAs[*resource.Material](data); err != nil {
		return nil, fmt.Errorf("written material does not load: %w", err)
	}
	return data, nil
}
