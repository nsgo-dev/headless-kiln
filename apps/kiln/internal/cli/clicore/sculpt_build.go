package clicore

import (
	"context"
	"errors"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
)

// sculptOptions are kiln sculpt's build settings, shared with the library (author.BuildSculpt) so both build a sculpt the same way.
type SculptOptions = authorbuild.SculptOptions

// sculptBuild is a sculpt file built as kiln sculpt writes it.
type SculptBuild = authorbuild.SculptBuild

// buildSculpt builds the sculpt file inPath, whose contents are raw, with o, recording what kiln sculpt reports in doc. It returns nil without an error when doc holds an error diagnostic.
func BuildSculpt(inPath string, raw []byte, o SculptOptions, doc *SculptResult) (*SculptBuild, error) {
	if o.Name == "" {
		o.Name = SanitizeFilePart(SculptStem(inPath))
	}
	rep := authorbuild.SculptReport{Diagnostics: doc.Diagnostics}
	b, err := authorbuild.BuildSculpt(context.Background(), inPath, raw, o, &rep)
	doc.setReport(&rep)
	if ue, ok := errors.AsType[*authorcore.UsageError](err); ok {
		return nil, Usagef("%s", ue.Msg)
	}
	return b, err
}

// setReport records in doc what the build reported.
func (doc *SculptResult) setReport(r *authorbuild.SculptReport) {
	doc.Diagnostics = r.Diagnostics
	doc.Params, doc.Seed, doc.Pose = r.Params, r.Seed, r.Pose
	doc.Snaps, doc.Frames = r.Snaps, r.Frames
	doc.Shells, doc.MainSurface = r.Shells, r.MainSurface
	doc.FeatureVertices, doc.Resolution, doc.Voxel = r.FeatureVertices, r.Resolution, r.Voxel
	doc.Materials, doc.Paints, doc.VertexColors = r.Materials, r.Paints, r.VertexColors
	doc.ColorTexture, doc.NormalMap, doc.AOMap, doc.ORMMap, doc.EmissiveMap, doc.BakedTexels = r.ColorTexture, r.NormalMap, r.AOMap, r.ORMMap, r.LightMap, r.BakedTexels
	doc.Bones, doc.MaxInfluences = r.Bones, r.MaxInfluences
	doc.Shapes, doc.Owners = r.Shapes, r.Owners
	doc.SampledTriangles, doc.Triangles, doc.Vertices, doc.UVCharts = r.SampledTriangles, r.Triangles, r.Vertices, r.UVCharts
	doc.Fur = r.Fur
	if r.Device.Device != "" {
		doc.DeviceDoc = DeviceDocOf(r.Device)
	}
}
