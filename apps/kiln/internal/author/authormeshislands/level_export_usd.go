package authormeshislands

import (
	"fmt"
	"slices"
	"strings"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportcamera"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportusd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// LevelUSDPlacements is the part of a USD level LevelOptions.USDLayers can split off besides scene.USDLayerParts: the placements under the level's root prim.
const LevelUSDPlacements = "placements"

// LevelUSDLayers lists the parts LevelOptions.USDLayers takes.
var LevelUSDLayers = append(slices.Clone(sceneexportusd.USDLayerParts), LevelUSDPlacements)

// usd writes the level as a USD stage, <name>.level.usda, whose placements pull each prototype's own layer, <prototype>.usda, in by reference, instanceable where the prototype is placed more than once. layers names the parts written to sublayers: the geometry and materials of each prototype's layer, and the level's placements.
func (lv *level) usd(layers []string) ([]DestructExportFile, []string, error) {
	for _, l := range layers {
		if !slices.Contains(LevelUSDLayers, l) {
			return nil, nil, fmt.Errorf("level export: USD layer %q must be one of %s", l, strings.Join(LevelUSDLayers, ", "))
		}
	}
	protoLayers := slices.DeleteFunc(slices.Clone(layers), func(l string) bool { return l == LevelUSDPlacements })
	var files []DestructExportFile
	refs := make([]string, len(lv.protos))
	for i, p := range lv.protos {
		b, err := loadLevelPrototype(p)
		if err != nil {
			return nil, nil, err
		}
		data, extra, _, err := sceneexportcamera.EncodeUSDA(b, sceneexportsolid.SolidOptions{Name: p.Name, Sidecar: p.Name, USDLayers: protoLayers})
		if err != nil {
			return nil, nil, fmt.Errorf("level export: %s.usda: %w", p.Name, err)
		}
		refs[i] = p.Name + ".usda"
		files = append(files, DestructExportFile{Name: refs[i], Data: data})
		for _, f := range extra {
			files = append(files, DestructExportFile{Name: f.Name, Data: f.Data})
		}
	}

	var notes []string
	root := usdPrimName(lv.name)
	var body strings.Builder
	var node func(i, depth int, name string)
	line := func(depth int, format string, args ...any) {
		body.WriteString(strings.Repeat("    ", depth))
		fmt.Fprintf(&body, format, args...)
		body.WriteByte('\n')
	}
	// reference writes the metadata pulling prototype proto in.
	reference := func(depth, proto int) {
		if len(lv.protos[proto].Nodes) > 1 {
			line(depth, "instanceable = true")
		}
		line(depth, "prepend references = @./%s@", refs[proto])
	}
	children := func(depth int, kids []int, taken map[string]bool) {
		for _, c := range kids {
			node(c, depth, usdUniquePrimName(usdPrimName(lv.nodes[c].name), taken))
		}
	}
	node = func(i, depth int, name string) {
		n := lv.nodes[i]
		if n.light != nil {
			notes = append(notes, fmt.Sprintf("%s: the USD level does not carry lights", n.name))
		}
		if n.collider != nil {
			notes = append(notes, fmt.Sprintf("%s: the USD level does not carry colliders", n.name))
		}
		body.WriteByte('\n')
		// A placement with nothing below it is the instance itself; one with children holds the instance beside them, since an instance's descendants come from its prototype alone.
		leaf := n.proto >= 0 && len(n.children) == 0
		line(depth, "def Xform %q (", name)
		if leaf {
			reference(depth+1, n.proto)
		} else {
			line(depth+1, `kind = "group"`)
		}
		line(depth, ")")
		line(depth, "{")
		if !isIdentity16(n.local) {
			rows := make([]string, 4)
			for r := range 4 {
				rows[r] = "(" + fnum(n.local[r*4]) + ", " + fnum(n.local[r*4+1]) + ", " + fnum(n.local[r*4+2]) + ", " + fnum(n.local[r*4+3]) + ")"
			}
			line(depth+1, "matrix4d xformOp:transform = ( %s )", strings.Join(rows, ", "))
			line(depth+1, `uniform token[] xformOpOrder = ["xformOp:transform"]`)
		}
		taken := map[string]bool{}
		if n.proto >= 0 && !leaf {
			body.WriteByte('\n')
			line(depth+1, "def Xform %q (", usdUniquePrimName("Geom", taken))
			reference(depth+2, n.proto)
			line(depth+1, ")")
			line(depth+1, "{")
			line(depth+1, "}")
		}
		children(depth+1, n.children, taken)
		line(depth, "}")
	}
	children(1, lv.roots, map[string]bool{})
	placements := body.String()

	header := func(subLayers []string) string {
		var h strings.Builder
		h.WriteString("#usda 1.0\n(\n")
		fmt.Fprintf(&h, "    defaultPrim = %q\n", root)
		h.WriteString("    doc = \"Exported by kiln\"\n")
		h.WriteString("    metersPerUnit = 1\n")
		h.WriteString("    upAxis = \"Y\"\n")
		if len(subLayers) > 0 {
			h.WriteString("    subLayers = [\n")
			for k, l := range subLayers {
				sep := ","
				if k == len(subLayers)-1 {
					sep = ""
				}
				fmt.Fprintf(&h, "        @./%s@%s\n", l, sep)
			}
			h.WriteString("    ]\n")
		}
		h.WriteString(")\n")
		return h.String()
	}
	name := lv.name + ".level.usda"
	open := fmt.Sprintf("\ndef Xform %q (\n    kind = \"assembly\"\n)\n{\n", root)
	if slices.Contains(layers, LevelUSDPlacements) {
		sub := lv.name + ".level." + LevelUSDPlacements + ".usda"
		files = append(files,
			DestructExportFile{Name: name, Data: []byte(header([]string{sub}) + open + "}\n")},
			DestructExportFile{Name: sub, Data: []byte(header(nil) + fmt.Sprintf("\nover %q\n{\n", root) + placements + "}\n")},
		)
	} else {
		files = append(files, DestructExportFile{Name: name, Data: []byte(header(nil) + open + placements + "}\n")})
	}
	notes = append(notes, lv.effectNotes("USD")...)
	return files, notes, nil
}

// loadLevelPrototype loads prototype p's .glb as the scene its USD layer is written from.
func loadLevelPrototype(p scenespline.Prototype) (*scenemodel.Built, error) {
	file := p.Name + ".glb"
	sc, ds, err := sceneclothedit1.LoadBytes(p.Name+".scene.yaml", scenecore8.WrapModelYAML(p.Name, p.Name, file), scenecore2.LoadOptions{FS: fstest.MapFS{file: {Data: p.GLB}}, SkipAutoLightmaps: true})
	if err == nil && diag.HasErrors(ds) {
		for _, d := range ds {
			if d.Severity == diag.Error {
				err = fmt.Errorf("%s", d.Message)
				break
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("level export: reading %s back: %w", file, err)
	}
	return sc.Built, nil
}

// usdPrimName is name as a USD prim name: letters, digits and '_', not starting with a digit.
func usdPrimName(name string) string {
	b := []byte(name)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			b[i] = '_'
		}
	}
	if len(b) == 0 {
		return "node"
	}
	if b[0] >= '0' && b[0] <= '9' {
		return "_" + string(b)
	}
	return string(b)
}

// usdUniquePrimName is base, or base with a _2, _3 suffix when a sibling took it, and records it.
func usdUniquePrimName(base string, taken map[string]bool) string {
	name := base
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s_%d", base, i)
	}
	taken[name] = true
	return name
}
