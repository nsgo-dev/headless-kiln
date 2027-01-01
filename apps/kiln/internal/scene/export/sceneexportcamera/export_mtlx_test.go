package sceneexportcamera

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mtlxScene is the cube drawn five times with an opaque textured PBR paint, a clear-coated anisotropic lacquer with coat maps and a specular lobe, a sheen velvet, a transmissive glass with a volume and an alpha-masked leaf material.
func mtlxScene() (*scenemodel.Built, map[uint32]string) {
	paint := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.1, W: 1}, Metallic: 0.3, Roughness: 0.6,
		BaseColorTexture: solidTexture("base"), MetallicRoughnessTexture: solidTexture("mr"),
		NormalTexture: solidTexture("normal"), NormalScale: 0.8,
		EmissiveTexture: solidTexture("glow"), Emissive: math3d.Vec3{X: 2, Y: 1, Z: 0.5},
		UVTransform: render3d.UVTransform{Scale: [2]float32{2, 2}, Offset: [2]float32{0.25, 0}},
	}
	lacquer := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.1, Y: 0.2, Z: 0.7, W: 1}, Roughness: 0.4,
		Clearcoat: 0.8, ClearcoatRoughness: 0.1, Anisotropy: render3d.AnisotropyFeature{Strength: 0.5, Rotation: 0.25},
		ClearcoatTexture: solidTexture("coat"), ClearcoatNormalTexture: solidTexture("coatnormal"), ClearcoatNormalScale: 0.5,
		Specular:             scenemodel.MaterialSpecular{Enabled: true, Factor: 0.7, Color: math3d.Vec3{X: 1, Y: 0.5, Z: 0.25}},
		SpecularColorTexture: solidTexture("speccolor"),
	}
	velvet := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.5, Y: 0.1, Z: 0.2, W: 1}, Roughness: 0.9,
		Sheen: render3d.SheenFeature{Color: [3]float32{0.9, 0.3, 0.5}, Roughness: 0.6}, SheenColorTexture: solidTexture("sheen"),
	}
	glass := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.05, IOR: 1.45,
		Transmission: 1, TransmissionTexture: solidTexture("trans"),
		Volume: scenemodel.MaterialVolume{ThicknessFactor: 0.1, AttenuationDistance: 0.5, AttenuationColor: math3d.Vec3{X: 0.9, Y: 0.6, Z: 0.3}},
	}
	leaves := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.7, BaseColorTexture: solidTexture("leaf"),
		AlphaMode: render3d.AlphaMask, AlphaCutoff: 0.4, DoubleSided: true,
	}
	b := usdCubeScene(paint)
	d := b.Drawables[0]
	for i, m := range []scenemodel.Material{lacquer, velvet, glass, leaves} {
		d.Parts = append(d.Parts, scenemodel.Part{Mesh: usdCubeMesh(), MeshID: uint32(i + 2), Material: m, MaterialID: uint32(i + 2)})
	}
	return b, map[uint32]string{1: "paint", 2: "lacquer", 3: "velvet", 4: "glass", 5: "leaves"}
}

// usdDigest hashes a layer and its files in order.
func usdDigest(layer []byte, files []sceneexportmesh.MeshFile) string {
	h := sha256.New()
	h.Write(layer)
	for _, f := range files {
		h.Write([]byte(f.Name))
		h.Write(f.Data)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// mtlxPreviewDigest is usdDigest of mtlxScene's USDA as Kiln wrote it before -usd-material existed, but for the color of its glass, which a preview surface takes from the volume.
const mtlxPreviewDigest = "1a50e4abd1bee7b870befe96abb94a1ba197d3fb30f280710a16e904f86a3983"

// TestEncodeUSDAPreviewUnchanged holds the UsdPreviewSurface output byte-identical to the layer written before MaterialX export, with the mode unset and set to preview.
func TestEncodeUSDAPreviewUnchanged(t *testing.T) {
	b, names := mtlxScene()
	for _, opts := range []sceneexportsolid.SolidOptions{{Name: "props", Sidecar: "props", MaterialNames: names}, {Name: "props", Sidecar: "props", MaterialNames: names, USDMaterial: sceneexportmtlx.USDMaterialPreview, MtlxShader: sceneexportmtlx.MtlxStandardSurface}} {
		layer, files, _, err := EncodeUSDA(b, opts)
		if err != nil {
			t.Fatal(err)
		}
		if got := usdDigest(layer, files); got != mtlxPreviewDigest {
			t.Fatalf("preview digest %s, want %s\n%s", got, mtlxPreviewDigest, layer)
		}
	}
}

var (
	usdDefLine  = regexp.MustCompile(`^def (?:\w+ )?"(\w+)"`)
	usdAttrLine = regexp.MustCompile(`^(?:uniform )?([\w\[\]]+) ([\w:]+)(\.connect|\.timeSamples)?(?: = (.*))?$`)
	usdTarget   = regexp.MustCompile(`<([^>]+)>`)
)

// usdPrim is a prim of a parsed layer: its type and attribute declarations, by name, with their type and value.
type usdPrim struct {
	attrs map[string][2]string
	order []string
}

// usdPrims parses the prims and attributes of a layer Kiln writes, one statement per line.
func usdPrims(t *testing.T, layer string) map[string]*usdPrim {
	t.Helper()
	prims := map[string]*usdPrim{"": {attrs: map[string][2]string{}}}
	var stack []string // prim paths, "" for a value block
	pending, path := "", ""
	for _, raw := range strings.Split(layer, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case line == "{":
			stack = append(stack, path)
			path = pending
			prims[path] = &usdPrim{attrs: map[string][2]string{}}
		case line == "}":
			path, stack = stack[len(stack)-1], stack[:len(stack)-1]
		case usdDefLine.MatchString(line):
			pending = path + "/" + usdDefLine.FindStringSubmatch(line)[1]
		case strings.HasSuffix(line, "{"):
			stack = append(stack, path)
		default:
			if m := usdAttrLine.FindStringSubmatch(line); m != nil && len(stack) > 0 {
				p := prims[path]
				if _, ok := p.attrs[m[2]]; !ok {
					p.order = append(p.order, m[2])
				}
				p.attrs[m[2]] = [2]string{m[1], strings.TrimSuffix(m[4], " (")}
				if m[3] == ".connect" {
					p.attrs[m[2]] = [2]string{m[1], "connect " + m[4]}
				}
			}
		}
	}
	if len(stack) != 0 {
		t.Fatalf("layer leaves %d blocks open", len(stack))
	}
	return prims
}

// checkUSDMaterialX checks every connection of the layer reaches an attribute the layer declares, of its type for MaterialX networks, every MaterialX shader names a known definition with inputs of its declared types, and returns the prims.
func checkUSDMaterialX(t *testing.T, layer string) map[string]*usdPrim {
	t.Helper()
	prims := usdPrims(t, layer)
	for path, p := range prims {
		for name, a := range p.attrs {
			if v, ok := strings.CutPrefix(a[1], "connect "); ok {
				target := usdTarget.FindStringSubmatch(v)[1]
				prim, attr, _ := strings.Cut(target, ".")
				if tp, ok := prims[prim]; !ok || tp.attrs[attr] == [2]string{} {
					t.Fatalf("%s.%s connects to %s, which the layer does not declare", path, name, target)
				}
				// UsdPreviewSurface reads its textures' float3 outputs as colours, so only MaterialX connections must match in type.
				if tp := prims[prim].attrs[attr]; tp[0] != a[0] && strings.Contains(target, "/Mtlx") {
					t.Fatalf("%s.%s (%s) connects to %s of type %s", path, name, a[0], target, tp[0])
				}
			}
		}
		id := strings.Trim(p.attrs["info:id"][1], `"`)
		if !strings.HasPrefix(id, "ND_") {
			continue
		}
		def, ok := sceneexportmtlx.MtlxDefs[id]
		if !ok {
			t.Fatalf("%s names unknown definition %s", path, id)
		}
		for name, a := range p.attrs {
			if in, ok := strings.CutPrefix(name, "inputs:"); ok {
				if typ := sceneexportmtlx.MtlxPortType(id, in); typ == "" || sceneexportmtlx.MtlxUSDType(typ) != a[0] {
					t.Fatalf("%s: %s %s is not an input of %s (%s)", path, a[0], name, id, typ)
				}
			}
		}
		if out := p.attrs["outputs:out"]; out[0] != sceneexportmtlx.MtlxUSDType(def.Out) {
			t.Fatalf("%s: output %v, want %s", path, out, sceneexportmtlx.MtlxUSDType(def.Out))
		}
	}
	return prims
}

// stripMtlx removes the MaterialX prims and outputs from a layer.
func stripMtlx(layer string) string {
	lines := strings.Split(layer, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "token outputs:mtlx:surface") {
			continue
		}
		if line == `def Shader "MtlxSurface"` || line == `def NodeGraph "MtlxGraph"` {
			out = out[:len(out)-1] // the blank line before the prim
			depth := 0
			for i++; i < len(lines); i++ {
				switch strings.TrimSpace(lines[i]) {
				case "{":
					depth++
				case "}":
					depth--
				}
				if depth == 0 {
					break
				}
			}
			continue
		}
		out = append(out, lines[i])
	}
	return strings.Join(out, "\n")
}

func usdValue(t *testing.T, prims map[string]*usdPrim, path, attr string) string {
	t.Helper()
	p, ok := prims[path]
	if !ok {
		t.Fatalf("no prim %s", path)
	}
	a, ok := p.attrs[attr]
	if !ok {
		t.Fatalf("%s declares no %s (has %v)", path, attr, p.order)
	}
	return a[1]
}

func TestEncodeUSDAMaterialX(t *testing.T) {
	b, names := mtlxScene()
	base := sceneexportsolid.SolidOptions{Name: "props", Sidecar: "props", MaterialNames: names}
	preview, previewFiles, _, err := EncodeUSDA(b, base)
	if err != nil {
		t.Fatal(err)
	}
	for _, shader := range sceneexportmtlx.MtlxShaders {
		for _, mode := range []string{sceneexportmtlx.USDMaterialMaterialX, sceneexportmtlx.USDMaterialBoth} {
			opts := base
			opts.USDMaterial, opts.MtlxShader = mode, shader
			data, files, _, err := EncodeUSDA(b, opts)
			if err != nil {
				t.Fatal(err)
			}
			layer := string(data)
			prims := checkUSDMaterialX(t, layer)
			mat := func(name string) string { return "/props/Materials/" + name }
			for _, name := range []string{"paint", "lacquer", "velvet", "glass", "leaves"} {
				if got := usdValue(t, prims, mat(name), "outputs:mtlx:surface"); got != "connect <"+mat(name)+"/MtlxSurface.outputs:out>" {
					t.Fatalf("%s %s: mtlx surface %s", shader, name, got)
				}
				_, hasPreview := prims[mat(name)].attrs["outputs:surface"]
				if hasPreview != (mode == sceneexportmtlx.USDMaterialBoth) {
					t.Fatalf("%s %s %s: preview surface %v", mode, shader, name, hasPreview)
				}
				if got := usdValue(t, prims, mat(name)+"/MtlxSurface", "info:id"); got != `"`+sceneexportmtlx.MtlxShaderDef(shader)+`"` {
					t.Fatalf("%s: shader %s", name, got)
				}
			}
			if mode == sceneexportmtlx.USDMaterialBoth {
				if stripMtlx(layer) != string(preview) {
					t.Fatalf("%s: the preview networks of -usd-material both differ from preview alone", shader)
				}
				byName := map[string][]byte{}
				for _, f := range files {
					byName[f.Name] = f.Data
				}
				for _, f := range previewFiles {
					if !bytes.Equal(byName[f.Name], f.Data) {
						t.Fatalf("%s: the preview map %s is not written as it is alone", shader, f.Name)
					}
				}
			} else if strings.Contains(layer, "UsdPreviewSurface") {
				t.Fatalf("%s: -usd-material materialx writes a preview surface", shader)
			}
			if shader != sceneexportmtlx.MtlxOpenPBR {
				continue
			}
			surf := func(name, input string) string { return usdValue(t, prims, mat(name)+"/MtlxSurface", "inputs:"+input) }
			graph := func(name, node, attr string) string { return usdValue(t, prims, mat(name)+"/MtlxGraph/"+node, attr) }
			for _, c := range []struct{ got, want string }{
				{surf("paint", "base_color"), "connect <" + mat("paint") + "/MtlxGraph.outputs:base_color>"},
				{surf("paint", "geometry_normal"), "connect <" + mat("paint") + "/MtlxGraph.outputs:geometry_normal>"},
				{surf("paint", "emission_luminance"), "2"},
				{graph("paint", "base_image", "inputs:file"), "@props_paint_baseColor.png@"},
				{graph("paint", "normal_image", "inputs:file"), "@props_paint_normal.png@"},
				{graph("paint", "normal_map", "inputs:scale"), "0.8"},
				{graph("paint", "place2d", "inputs:scale"), "(0.5, 0.5)"},
				{graph("paint", "place2d", "inputs:offset"), "(-0.25, 1)"},
				{graph("paint", "metallic_roughness_b", "inputs:index"), "2"},
				{surf("lacquer", "coat_roughness"), "0.1"},
				{surf("lacquer", "coat_ior"), "1.5"},
				{surf("lacquer", "specular_roughness_anisotropy"), "0.5"},
				{surf("lacquer", "coat_weight"), "connect <" + mat("lacquer") + "/MtlxGraph.outputs:coat_weight>"},
				{graph("lacquer", "coat_image", "inputs:file"), "@props_lacquer_clearcoat.png@"},
				{graph("lacquer", "coat_normal_image", "inputs:file"), "@props_lacquer_clearcoatNormal.png@"},
				{graph("lacquer", "coat_normal_map", "inputs:scale"), "0.5"},
				{surf("lacquer", "specular_weight"), "0.7"},
				{graph("lacquer", "specular_color_image", "inputs:file"), "@props_lacquer_specularColor.png@"},
				{surf("velvet", "fuzz_weight"), "1"},
				{graph("velvet", "fuzz_color_mul", "inputs:in2"), "(0.9, 0.3, 0.5)"},
				{surf("velvet", "fuzz_roughness"), "0.6"},
				{surf("glass", "transmission_weight"), "connect <" + mat("glass") + "/MtlxGraph.outputs:transmission_weight>"},
				{surf("glass", "specular_ior"), "1.45"},
				{surf("glass", "transmission_color"), "(0.9, 0.6, 0.3)"},
				{surf("glass", "transmission_depth"), "0.5"},
				{graph("leaves", "opacity_mask", "inputs:value2"), "0.4"},
				{surf("leaves", "geometry_opacity"), "connect <" + mat("leaves") + "/MtlxGraph.outputs:geometry_opacity>"},
			} {
				if c.got != c.want {
					t.Fatalf("%s: got %s, want %s\n%s", mode, c.got, c.want, layer)
				}
			}
			for node, cs := range map[string]string{"base_image": "srgb_texture", "glow_image": "", "emissive_image": "srgb_texture", "normal_image": "lin_rec709", "metallic_roughness_image": "lin_rec709"} {
				if cs == "" {
					continue
				}
				head := `def Shader "` + node + `"`
				i := strings.Index(layer, head)
				if i < 0 || !strings.Contains(layer[i:i+strings.Index(layer[i:], "}")], `colorSpace = "`+cs+`"`) {
					t.Fatalf("%s: %s is not read as %s", mode, node, cs)
				}
			}
		}
	}
}

func TestEncodeUSDAMaterialXDeterministic(t *testing.T) {
	b, names := mtlxScene()
	opts := sceneexportsolid.SolidOptions{Name: "props", Sidecar: "props", MaterialNames: names, USDMaterial: sceneexportmtlx.USDMaterialBoth}
	first, files, _, err := EncodeUSDA(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		again, files2, _, err := EncodeUSDA(b, opts)
		if err != nil || usdDigest(again, files2) != usdDigest(first, files) {
			t.Fatalf("export differs between runs (err %v)", err)
		}
	}
	pkg1, _, err1 := EncodeUSDZ(b, opts)
	pkg2, _, err2 := EncodeUSDZ(b, opts)
	if err1 != nil || err2 != nil || !bytes.Equal(pkg1, pkg2) {
		t.Fatalf("USDZ differs between runs (%v, %v)", err1, err2)
	}
}

func TestEncodeUSDARejectsUnknownMaterialModes(t *testing.T) {
	b, _ := mtlxScene()
	for _, opts := range []sceneexportsolid.SolidOptions{{USDMaterial: "mdl"}, {USDMaterial: sceneexportmtlx.USDMaterialBoth, MtlxShader: "autodesk"}} {
		if _, _, _, err := EncodeUSDA(b, opts); err == nil {
			t.Fatalf("%+v: no error", opts)
		}
	}
}

// TestUSDCheckerAcceptsMaterialX runs OpenUSD's usdchecker, where it is installed, over a layer and package with both material networks.
func TestUSDCheckerAcceptsMaterialX(t *testing.T) {
	checker, err := exec.LookPath("usdchecker")
	if err != nil {
		t.Skip("usdchecker is not installed")
	}
	b, names := mtlxScene()
	opts := sceneexportsolid.SolidOptions{Name: "props", Sidecar: "props", MaterialNames: names, USDMaterial: sceneexportmtlx.USDMaterialBoth}
	dir := t.TempDir()
	layer, files, _, err := EncodeUSDA(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	pkg, _, err := EncodeUSDZ(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range append(files, sceneexportmesh.MeshFile{Name: "props.usda", Data: layer}, sceneexportmesh.MeshFile{Name: "props.usdz", Data: pkg}) {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"props.usda", "props.usdz"} {
		if out, err := exec.Command(checker, filepath.Join(dir, name)).CombinedOutput(); err != nil {
			// A usdchecker built without MaterialX has no ND_* shader definitions to resolve, which says nothing about the layer.
			if bytes.Contains(out, []byte("not found in sdrRegistry")) {
				t.Skipf("usdchecker %s has no MaterialX node definitions:\n%s", checker, out)
			}
			t.Fatalf("usdchecker %s: %v\n%s", name, err, out)
		}
	}
}
