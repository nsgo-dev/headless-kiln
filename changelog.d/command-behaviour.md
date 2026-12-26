### Added

- `kiln sprite -clip` bakes a model's own clips, several in one atlas, as `kiln frames -clip` plays one, and a model baked at rest although it has clips gives a `sprite-clip-unplayed` warning (#3483 by @houko)
- `kiln boolean` takes a model whose parts touch or overlap, such as Kiln's own crates, chests, doors, barrels and modular walls, apart into closed shells and computes them one by one, with a `boolean-surface-dropped` warning for flat surfaces it leaves out (#3483 by @houko)

### Changed

- Every output file is checked before any work: a name with another extension than the command writes, a folder, or a JSON or YAML output that would replace its input is a usage error (#3483 by @houko)
- A clip the model does not have, a missing `-clip` where the model has several, and an invalid `-style`, `-shape` or `-channels` exit 2 in every command, as other wrong calls do (#3483 by @houko)
- `texcolorize`, `texlevels`, `texcolorgrade`, `texchannelmix`, `texchannel`, `texrotate`, `meshtransform`, `lattice`, `animscale`, `animoffset` and `animshift` refuse a call that asks for no change, `texcolorize` and `extrude` a flag that only another mode reads, and `chip` warns with `chip-none` when it chipped nothing (#3483 by @houko)
- `kiln storeshots` without `-targets` leaves out a store that does not take the number of shots with a warning instead of failing, and checks counts, captions and orientation before it renders (#3483 by @houko)

### Fixed

- A corrupt or missing model gives the loader's reason and fix in text and JSON in every command, where about thirty said only that nothing could be built (#3483 by @houko)
- `kiln occluder -o` fails with the reason when no occluder fits instead of succeeding without the file (#3483 by @houko)
- `render`, `views` and `showcase` name a model's own clips and the commands that show them when `-t` or `-anim` asks for one (#3483 by @houko)
- Errors of `mood`, `camera`, `lighting`, `daylight`, `sky`, `ibl`, `probes`, `render` and `collision` name the flag that holds the wrong choice (#3483 by @houko)
- Diagnostics of `rig`, `material` and other commands name the model given, not a scene file Kiln writes for itself (#3483 by @houko)
