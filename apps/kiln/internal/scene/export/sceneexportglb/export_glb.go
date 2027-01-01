package sceneexportglb

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/toon/scenetoonmaterial"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// NeedsFullGLBExport reports whether b was loaded from a model file whose nodes need no axis or unit conversion, or contains glTF skins, non-baseColor PBR maps, unlit materials or KHR_materials_transmission (factor or map), which kiln mesh and sculpt write with EncodeGLBFull rather than flattened, so a model, or a skinned or mapped asset, keeps its hierarchy, skin and maps.
func NeedsFullGLBExport(b *scenemodel.Built) bool {
	if b == nil {
		return false
	}
	if _, w := modelWrapper(b); w != nil && w.Local == math3d.TransformIdentity() {
		return true
	}
	if len(b.Skins) > 0 {
		return true
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if d.Skin != nil {
			return true
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Skin != nil {
				return true
			}
			m := p.Material
			if m.NormalTexture != nil || m.MetallicRoughnessTexture != nil || m.RoughnessTexture != nil ||
				m.OcclusionTexture != nil || m.EmissiveTexture != nil || m.Unlit ||
				m.Transmission > 0 || m.TransmissionTexture != nil {
				return true
			}
		}
	}
	return false
}

// EncodeGLBFull serializes b with scenemodel.ExportGLB: rigid and skinned meshes with COLOR_0, glTF skins, PBR maps with their samplers and KHR_texture_transform, unlit, transmissive, clearcoat, sheen and thin or solid subsurface materials, the toon looks its parts draw with (EncodeGLBToon), a standalone roughness map composed into a metallic-roughness map, scene cameras, the cutscene camera node and the TRS animation clips anims. A material map that carries only KTX2 data is an error, since the exporter embeds PNG images only and would drop it.
func EncodeGLBFull(b *scenemodel.Built, anims []scenemodel.GLBAnimation) ([]byte, error) {
	out, _, err := ExportGLB(b, anims)
	return out, err
}

// ExportGLB is EncodeGLBFull that also returns what the exporter wrote and what it left out (ExportedSkips), so a caller can report the counts it wrote and every dropped attribute.
func ExportGLB(b *scenemodel.Built, anims []scenemodel.GLBAnimation) ([]byte, scenemodel.ExportReport, error) {
	return ExportGLBWith(b, scenemodel.ExportOptions{Animations: anims, Cameras: true})
}

// ExportGLBWith is ExportGLB with the exporter's options given by the caller, such as KeepSkeleton, NodeExtras or NodeVisibility; ExportGLB is ExportGLBWith with the clips anims and the scene's cameras. A scene made by loading a model file is written as that model, with its own nodes, cameras and lights and without the object and preview camera of the loader (newModelExport). opts.Report is replaced by the report it returns.
func ExportGLBWith(b *scenemodel.Built, opts scenemodel.ExportOptions) ([]byte, scenemodel.ExportReport, error) {
	var report scenemodel.ExportReport
	if b == nil {
		return nil, report, errors.New("scene: nil built scene")
	}
	var finish func([]byte, *scenemodel.ExportReport) ([]byte, error)
	if x := newModelExport(b, opts); x != nil {
		defer x.restore()
		b, opts, finish = x.built, x.opts, x.finish
	}
	opts.Report = &report
	soundFaces(b)
	// The exporter writes no material extras, so EncodeGLBToon writes the looks the parts draw with into what it wrote.
	out, err := scenetoonmaterial.EncodeGLBToon(b, nil, func() ([]byte, error) {
		var buf bytes.Buffer
		err := scenemodel.ExportGLB(b, &buf, opts)
		if err != nil || finish == nil {
			return buf.Bytes(), err
		}
		return finish(buf.Bytes(), &report)
	})
	report.Skipped = ExportedSkips(report.Skipped)
	if err != nil {
		return nil, report, err
	}
	for _, sk := range report.Skipped {
		if sk.Kind == "ktx2_texture" {
			return nil, report, fmt.Errorf("scene: material %q: %s carries only KTX2 data, which a GLB export cannot embed", sk.Target, sk.Detail)
		}
	}
	return out, report, nil
}

// soundFaces takes the polygons out of the meshes of b that an edit has moved triangles of without them, so the file names none that is not there, and names those the meshes of a scene made in memory, as a generator makes them, were written from.
func soundFaces(b *scenemodel.Built) {
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			switch {
			case len(p.Mesh.Faces) > 0:
				p.Mesh.Faces = meshfaces.Read(&p.Mesh).Counts()
			case len(b.Models) == 0:
				p.Mesh.Faces = meshfaces.Written(&p.Mesh)
			}
			for li := range p.LODs {
				if m := &p.LODs[li].Mesh; len(m.Faces) > 0 {
					m.Faces = meshfaces.Read(m).Counts()
				}
			}
		}
	}
}

// ExportedSkips is skipped, what scenemodel.ExportGLB reported leaving out while EncodeGLBToon's encode ran, as the written file has it: each target under the name its material is exported under, without the toon shading and outline EncodeGLBToon writes into the extras of a material it marked.
func ExportedSkips(skipped []scenemodel.ExportSkipped) []scenemodel.ExportSkipped {
	out := skipped[:0:0]
	for _, sk := range skipped {
		if sk.Kind == "material_property" && (sk.Detail == "shading: toon" || sk.Detail == "outline") && strings.Contains(sk.Target, scenefbx.ToonNameMark) {
			continue
		}
		sk.Target = scenefbx.ExportedMaterialName(sk.Target)
		out = append(out, sk)
	}
	return out
}
