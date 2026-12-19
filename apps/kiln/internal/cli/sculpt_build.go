package cli

import (
	"context"
	"errors"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneassembly"
)

// sculptOptions are kiln sculpt's build settings, shared with the library (author.BuildSculpt) so both build a sculpt the same way.
type sculptOptions = authorbuild.SculptOptions

// sculptBuild is a sculpt file built as kiln sculpt writes it.
type sculptBuild = authorbuild.SculptBuild

// defaultSculptOptions are kiln sculpt's flag defaults.
func defaultSculptOptions() sculptOptions { return authorbuild.DefaultSculptOptions() }

// assemblySculptOptions are the kiln sculpt settings a sculpt part builds with.
func assemblySculptOptions(part sceneassembly.AssemblyPart) sculptOptions {
	return authorbuild.AssemblySculptOptions(part)
}

// buildSculpt builds the sculpt file inPath, whose contents are raw, with o, recording what kiln sculpt reports in doc. It returns nil without an error when doc holds an error diagnostic.
func buildSculpt(inPath string, raw []byte, o sculptOptions, doc *sculptResult) (*sculptBuild, error) {
	if o.Name == "" {
		o.Name = sanitizeFilePart(sculptStem(inPath))
	}
	rep := authorbuild.SculptReport{Diagnostics: doc.Diagnostics}
	b, err := authorbuild.BuildSculpt(context.Background(), inPath, raw, o, &rep)
	doc.setReport(&rep)
	if ue, ok := errors.AsType[*authorcore.UsageError](err); ok {
		return nil, usagef("%s", ue.Msg)
	}
	return b, err
}

// setReport records in doc what the build reported.
func (doc *sculptResult) setReport(r *authorbuild.SculptReport) {
	doc.Diagnostics = r.Diagnostics
	doc.Params, doc.Seed, doc.Pose = r.Params, r.Seed, r.Pose
	doc.Snaps, doc.Frames = r.Snaps, r.Frames
	doc.Shells, doc.MainSurface = r.Shells, r.MainSurface
	doc.FeatureVertices, doc.Resolution, doc.Voxel = r.FeatureVertices, r.Resolution, r.Voxel
	doc.Materials, doc.Paints, doc.VertexColors = r.Materials, r.Paints, r.VertexColors
	doc.ColorTexture, doc.NormalMap, doc.AOMap, doc.ORMMap = r.ColorTexture, r.NormalMap, r.AOMap, r.ORMMap
	doc.Bones, doc.MaxInfluences = r.Bones, r.MaxInfluences
	doc.Shapes, doc.Owners = r.Shapes, r.Owners
	doc.SampledTriangles, doc.Triangles, doc.Vertices, doc.UVCharts = r.SampledTriangles, r.Triangles, r.Vertices, r.UVCharts
}
