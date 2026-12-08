# Upstream workarounds

Kiln tracks gaps in [NSGo](https://github.com/nsgo-dev/nsgo) and [NSGo Game](https://github.com/nsgo-dev/nsgo-game) here so workarounds can be removed once fixed upstream. Report new upstream bugs to those repositories and link the issue from every workaround.

| Upstream gap | Kiln workaround |
| --- | --- |
| `scenemodel.ImageRenderer` lacks 16-bit linear readback, transparent background passes, CPU FXAA and per-frame culling stats. | `render.Session` drives NSGo's software GPU and `scenemodel.Renderer` directly; see [rendering.md](rendering.md). |
| Light `shadow.softness` and `shadow.cascades` are ignored ([nsgo-dev/nsgo-game#3084](https://github.com/nsgo-dev/nsgo-game/issues/3084)). | The `unrendered-field` lint flags both fields. |
| `scenemodel.Build` names the failing object only in its error message prefix; model, material and CSG errors carry `sceneformat.FieldError` ([nsgo-dev/nsgo-game#3146](https://github.com/nsgo-dev/nsgo-game/issues/3146)). | `scene.Load` parses the pinned `scenemodel: layer %q object %q: ` prefix (guarded by a test), maps `FieldError` paths to lines, skips the object and retries so one run reports all failures. |
| `Built.CSGColliders` are baked in world space at build time and go stale when nodes move. | `scene.Inspect` recomputes world bounds at the current pose and never reads `CSGColliders`. |
| `scenemodel.EncodeGLB` / `ExportGLB` does not serialize glTF `skins` or non-`baseColor` PBR maps ([nsgo-dev/nsgo-game#3594](https://github.com/nsgo-dev/nsgo-game/issues/3594)). | `scene.EncodeGLBFull` writes skins, full PBR maps, transmission and multi-clip animations when `NeedsFullGLBExport` holds, preserving cameras, samplers, UV transforms and `COLOR_0`. |
| `cutscene.Scene3DTarget` registers only `Built.Objects`, so cutscenes cannot target glTF model nodes or skinned joints directly. | `scene.ResolveNode` resolves `<object>/<name>` and `<object>/#<index>` through `Built.Models`; `anim.Load` binds them via `Scene3DTarget.Node` and emits `anim-model-joint` (an error for multi-hop `spring` chains). |
| `Built.WorldBounds` ignores glTF skinning matrices, and `Built.Skins` holds only envelope skins. | `scene.Inspect`, `MeasureObjects` and `TargetBounds` transform skinned vertices via `Skin.JointMatrices` and collect skins from `Drawable.Skin`; shadow checks keep upstream bounds to match shadow-map fitting. |
| `pkg/gltf` decodes only `JOINTS_0`/`WEIGHTS_0` and `scenemodel` renormalizes those four weights, silently dropping extra influences. | Skin weight checks read further `JOINTS_n`/`WEIGHTS_n` sets directly, validate full sums and report dropped influences as `skin-influences-dropped`. |
| CPU skinning (`pkg/scenemodel/renderer_skin.go`) transforms positions, normals and UVs but not tangents for normal maps. | `kiln sculpt -normal-map` bakes boned sculpts at rest pose, and [docs/authoring.md](../../docs/authoring.md) notes the slight normal tilt under large joint bends. |
