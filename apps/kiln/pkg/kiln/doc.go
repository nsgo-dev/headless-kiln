// Package kiln exposes Kiln's headless 3D authoring, checking, building, deterministic timeline animation, programmatic camera control, and reusable headless rendering as an importable Go library.
//
// Callers can embed the full authoring loop without invoking the CLI:
//
//   - Specs and schemas: Formats, Spec, Specs, and Schema return the exact format references and JSON Schemas printed by `kiln spec` and `kiln schema`.
//   - Checking: Check and CheckFS validate scenes, cutscenes, sculpts, CAD models, assemblies, and standalone models without rendering, returning the same structured []Diagnostic findings (file, line, code, fix) as `kiln check` along with every dependency read or looked for.
//   - Building: Build and BuildFS compile any supported asset (.glb, .gltf, .obj, .stl, *.scene.yaml, *.sculpt.yaml, *.cad.yaml, *.assembly.yaml) from disk or a strictly confined fs.FS. Builds honor context.Context cancellation without leaving background goroutines running, support QualityDraft for fast coarse previews alongside QualityFull, report all read and looked-for dependencies (even on failure), and optionally reuse results from a bounded content-addressed disk cache in BuildOptions.CacheDir.
//   - Loading, animation, and rendering: LoadAsset, LoadScene, LoadModel, LoadCutscene, and NewSession build *scenemodel.Built and *scene3d.Scene for external GPU viewports, seek cutscenes deterministically, drive cameras programmatically, and render frames to *image.RGBA without opening a window, touching os.Stdout/os.Stderr, or exiting the process.
//
// # Pixel format & transparency
//
// Session.Render returns standard Go *image.RGBA images with alpha-premultiplied
// sRGB pixels (R, G, B <= A). When SessionOptions.Transparent is true, the
// background sky and clear color are left at (0, 0, 0, 0) while sky image-based
// lighting (IBL) still illuminates scene surfaces, so frames can be composited
// directly over 2D layers.
//
// # Determinism
//
// Poses are deterministic across repeated or out-of-order seeks. Sessions render on DeviceAuto by default: the hardware GPU when the program links an NSGo GPU backend and there is one, the CPU otherwise. Programs that are not NSGo apps link it with import _ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"; without it, sessions render on the CPU and record why in DeviceInfo.Fallback. Set SessionOptions.Device to DeviceCPU for pixels that are bit-exact for a given scene, pose, camera, size, and CPU architecture (GOARCH).
package kiln
