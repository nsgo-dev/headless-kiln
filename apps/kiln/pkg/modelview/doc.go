// Package modelview provides an embeddable NSGo UI component and windowless
// still renderer for displaying 3D models and scenes loaded through Kiln.
//
// Any NSGo application can mount a 3D model like an image via View or Props,
// supplying any source format Kiln builds (.glb, .gltf, .obj, .stl,
// *.scene.yaml, *.sculpt.yaml, *.cad.yaml, or *.assembly.yaml) from disk or
// from an fs.FS.
//
// At rest a mounted model shows a pre-rendered transparent still image and
// holds no GPU surface. It attaches a live gpu.View only while spinning, being
// dragged, or driven live by a Controller, so screens displaying many models
// stay lightweight and smooth during scroll, zoom, and pan. Without a hardware
// GPU, still images render off the UI thread and spinning is disabled.
//
// Callers that need thumbnails or static exports without a window can call
// RenderStill or RenderSceneStill, which share the same framing, lighting, and
// shading pipeline as the interactive component.
//
// Boundary: pkg/modelview may import NSGo UI packages (core, gpu), whereas
// cmd/kiln, internal/cli, pkg/kiln, and pkg/previewipc must never import
// pkg/modelview so the CLI and headless Go library remain free of UI code.
package modelview
