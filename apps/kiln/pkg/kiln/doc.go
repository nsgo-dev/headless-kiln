// Package kiln exposes Kiln's headless 3D scene/model loading, deterministic timeline animation, programmatic camera control, and reusable headless rendering as an importable Go library.
//
// Callers can load any Kiln-supported asset through LoadAsset (.glb, .gltf,
// .obj, .stl, *.scene.yaml, *.sculpt.yaml, *.cad.yaml, *.assembly.yaml), load
// NSGo Game scene files (*.scene.yaml) from disk or any fs.FS, load standalone
// 3D models with automatic framing, grounding and scale normalization, access
// the built *scenemodel.Built and *scene3d.Scene for external GPU rendering,
// bind optional timeline cutscenes (*.cutscene.yaml) for deterministic
// out-of-order seeking, drive cameras programmatically (orbit, turntable, free
// camera, look-at, focal length, standard viewpoints), and render frames to
// *image.RGBA without opening a window, touching os.Stdout/os.Stderr, or
// exiting the process.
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
// Poses are deterministic across repeated or out-of-order seeks. Sessions render on DeviceAuto by default: the hardware GPU when the program links an NSGo GPU backend and there is one, the CPU otherwise. Programs that are not NSGo apps link it with import _ "github.com/nsgo-dev/kiln-app/apps/kiln/pkg/kiln/gpu"; without it, sessions render on the CPU and record why in DeviceInfo.Fallback. Set SessionOptions.Device to DeviceCPU for pixels that are bit-exact for a given scene, pose, camera, size, and CPU architecture (GOARCH).
package kiln
