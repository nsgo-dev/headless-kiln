package sceneexportusd

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
)

// EncodeMaterialX writes mats as one MaterialX 1.39 document in linear Rec. 709: per material a node graph NG_<name> of the images and arithmetic it samples, a surface shader SR_<name> of shader (MtlxOpenPBR when empty, or MtlxStandardSurface) and a surfacematerial <name>.
func EncodeMaterialX(mats []sceneexportmtlx.MtlxMaterial, shader string) ([]byte, error) {
	md, ok := sceneexportmtlx.MtlxModels[sceneexportmtlx.MtlxShader(shader)]
	if !ok {
		return nil, fmt.Errorf("scene: MaterialX shader %q must be one of %s", shader, strings.Join(sceneexportmtlx.MtlxShaders, ", "))
	}
	var buf bytes.Buffer
	buf.WriteString("<?xml version=\"1.0\"?>\n<materialx version=\"1.39\" colorspace=\"lin_rec709\">\n")
	used := map[string]bool{}
	for i := range mats {
		m := &mats[i]
		writeMtlxMaterial(&buf, used, UsdIdent(m.Name), "material_"+strconv.Itoa(i+1), sceneexportmtlx.BuildMtlx(m, md))
	}
	buf.WriteString("</materialx>\n")
	return buf.Bytes(), nil
}

// EncodeMtlxGraph writes network g, such as sceneexportmtlx.TextureGraphMtlx builds, as one MaterialX 1.39 document in linear Rec. 709 holding the material name: its node graph NG_<name>, surface shader SR_<name> and surfacematerial.
func EncodeMtlxGraph(name string, g sceneexportmtlx.MtlxGraph) []byte {
	var buf bytes.Buffer
	buf.WriteString("<?xml version=\"1.0\"?>\n<materialx version=\"1.39\" colorspace=\"lin_rec709\">\n")
	writeMtlxMaterial(&buf, map[string]bool{}, UsdIdent(name), "material_1", g)
	buf.WriteString("</materialx>\n")
	return buf.Bytes()
}

// writeMtlxMaterial writes network g as the node graph, surface shader and material of a material named name (fallback when name is empty), unique among the names in used.
func writeMtlxMaterial(buf *bytes.Buffer, used map[string]bool, name, fallback string, g sceneexportmtlx.MtlxGraph) {
	writeNode := func(indent string, n sceneexportmtlx.MtlxNode, conn func(in sceneexportmtlx.MtlxIn) string) {
		def := sceneexportmtlx.MtlxDefs[n.Def]
		fmt.Fprintf(buf, "%s<%s name=\"%s\" type=\"%s\" nodedef=\"%s\">\n", indent, def.Node, n.Name, def.Out, n.Def)
		for _, in := range n.Ins {
			typ := sceneexportmtlx.MtlxPortType(n.Def, in.Name)
			fmt.Fprintf(buf, "%s  <input name=\"%s\" type=\"%s\"", indent, in.Name, typ)
			if in.From != "" {
				buf.WriteString(conn(in))
			} else {
				fmt.Fprintf(buf, " value=\"%s\"", sceneexportmtlx.XmlAttr(sceneexportmtlx.MtlxValue(typ, in)))
			}
			if in.Colorspace != "" {
				fmt.Fprintf(buf, " colorspace=\"%s\"", in.Colorspace)
			}
			buf.WriteString(" />\n")
		}
		fmt.Fprintf(buf, "%s</%s>\n", indent, def.Node)
	}
	name = scenecore.UniqueName(used, name, fallback)
	ng, sr := scenecore.UniqueName(used, "NG_"+name, ""), scenecore.UniqueName(used, "SR_"+name, "")
	g.Shader.Name = sr
	if len(g.Nodes) > 0 {
		fmt.Fprintf(buf, "  <nodegraph name=\"%s\">\n", ng)
		for _, n := range g.Nodes {
			writeNode("    ", n, func(in sceneexportmtlx.MtlxIn) string { return fmt.Sprintf(" nodename=\"%s\"", in.From) })
		}
		for _, o := range g.Outs {
			fmt.Fprintf(buf, "    <output name=\"%s\" type=\"%s\" nodename=\"%s\" />\n", o.Name, sceneexportmtlx.MtlxDefs[g.NodeDef(o.From)].Out, o.From)
		}
		buf.WriteString("  </nodegraph>\n")
	}
	writeNode("  ", g.Shader, func(in sceneexportmtlx.MtlxIn) string {
		return fmt.Sprintf(" nodegraph=\"%s\" output=\"%s\"", ng, in.From)
	})
	writeNode("  ", sceneexportmtlx.MtlxNode{Name: name, Def: "ND_surfacematerial", Ins: []sceneexportmtlx.MtlxIn{sceneexportmtlx.MtlxLink("surfaceshader", sr)}}, func(in sceneexportmtlx.MtlxIn) string {
		return fmt.Sprintf(" nodename=\"%s\"", in.From)
	})
}
