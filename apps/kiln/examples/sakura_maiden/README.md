# Sakura Maiden

A 1:1 anime character modeled declaratively with Kiln using a hybrid organic-sculpt + polyhedral CAD assembly and anime cel-shading overlay. The character combines a dedicated high-density painted anime head (`sakura_head.sculpt.yaml`), multi-layered curling S-wave sakura hair (`sakura_hair.sculpt.yaml`), slender body and draped furisode/swallowtail garments (`sakura_body.sculpt.yaml`), and crisp CAD jewelry, blossoms, and tassels (`cad/*.cad.yaml`).

## Run it

From `apps/kiln`:

```sh
# Build the combined GLB with dedicated 2048px head/hair atlases and 4096px body/garment atlas
go run ./cmd/kiln assemble examples/sakura_maiden/sakura_maiden.assembly.yaml -o examples/sakura_maiden/build/sakura_maiden.glb

# Validate scene, geometry, bounds and connected islands
go run ./cmd/kiln check examples/sakura_maiden/sakura_maiden.scene.yaml
go run ./cmd/kiln inspect examples/sakura_maiden/build/sakura_maiden.glb

# Compare orthographic silhouettes against the aligned front, side and back reference sheets
go run ./cmd/kiln compare examples/sakura_maiden/build/sakura_maiden.glb examples/sakura_maiden/refs/sakura_maiden.reference.yaml -o examples/sakura_maiden/renders/compare.png

# Render 6-angle anime turnaround sheet and showcase cameras (use -device gpu on machines with Metal/D3D11/EGL)
go run ./cmd/kiln views -shading anime -size 420x560 -studio examples/sakura_maiden/build/sakura_maiden.glb -o examples/sakura_maiden/renders/views.png
go run ./cmd/kiln render -camera cam_hero -size 900x1200 -msaa 4 -shadow-res 1024 examples/sakura_maiden/sakura_maiden.scene.yaml -o examples/sakura_maiden/renders/hero_34.png
go run ./cmd/kiln render -camera cam_front -size 900x1200 -msaa 4 -shadow-res 1024 examples/sakura_maiden/sakura_maiden.scene.yaml -o examples/sakura_maiden/renders/hero_front.png
go run ./cmd/kiln render -camera cam_back -size 900x1200 -msaa 4 -shadow-res 1024 examples/sakura_maiden/sakura_maiden.scene.yaml -o examples/sakura_maiden/renders/hero_back.png
go run ./cmd/kiln render -camera cam_face -size 768x768 -msaa 4 -shadow-res 1024 examples/sakura_maiden/sakura_maiden.scene.yaml -o examples/sakura_maiden/renders/face_closeup.png
go run ./cmd/kiln render -camera cam_chest -size 768x768 -msaa 4 -shadow-res 1024 examples/sakura_maiden/sakura_maiden.scene.yaml -o examples/sakura_maiden/renders/chest_closeup.png
```

## How it is built

- `refs/sheet.png`, `refs/front.png`, `refs/side.png`, `refs/back.png`, and the detail callouts (`refs/face_front.png`, `refs/chest.png`, `refs/accessories.png`) are aligned to `1.68 m` crown-to-sole and linked by `refs/sakura_maiden.reference.yaml`.
- `sakura_head.sculpt.yaml` isolates the anime head and face so its `2048×2048` color atlas delivers ultra-high texel density on the painted magenta-violet gradient irises, specular highlights, winged upper lashes, arched brows, blush, and delicate mouth.
- `sakura_hair.sculpt.yaml` sculpts the airy parted bangs, top ahoge, feathered cheek wings, 16+ layered curling S-wave back locks, floating side tendrils, back-of-head gold-trimmed bow, and temple ribbons as separate crescent shells (`shells: member`).
- `sakura_body.sculpt.yaml` sculpts the slender anime anatomy, dedicated high-res hands (`group: hands`), halter bodice and gold-piped indigo corset, straight-flaring white kimono/furisode sleeves, body-hugging asymmetric front overskirt with floral motifs, 3-tier pointed swallowtail back skirt with lavender blossoms and gold scrollwork, gold-trimmed shoulder and waist bows, right-thigh garter with gold bead chain, and strappy platform stiletto sandals.
- `cad/*.cad.yaml` adds crisp hard-surface polyhedral jewelry and blossoms (`chest_brooch`, `hair_flower`, `ornament_flower`, `diamond_pendant`, `heel_hardware`) assembled via `sakura_maiden.assembly.yaml`.
- `sakura_maiden.scene.yaml` stages the model against a soft lavender backdrop with calibrated 3-point cel-shading lighting and `materials/anime_look.material.yaml` (`materialOverlay: true`, 2-band toon ramp and screen-space plum ink outlines).
