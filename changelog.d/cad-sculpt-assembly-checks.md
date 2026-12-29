### Changed

- `kiln check`, `kiln sculpt` and `kiln assemble` warn `sculpt-cut-unused` about a sculpt's `subtract` or `intersect` primitive or group that shapes no vertex of the mesh (#3560 by @houko)
- `kiln assemble` and `kiln check` warn `assembly-hide-unmatched` about a `hideMaterials` entry that matches no material of its model, and `kiln check`, `kiln inspect` and `kiln compare` leave the hidden materials out as `kiln assemble` does (#3560 by @houko)
- A CAD `inset`, `extrude` or `shell` `openFaces` whose selector matches no face warns `cad-no-effect`, and a selector naming a material the file does not declare is a `cad-ref` error (#3560 by @houko)
- A CAD op that sets `frame: local` after a `frame: world` op is an error instead of running in the world frame (#3560 by @houko)

### Fixed

- `kiln check` and `kiln inspect` build a sculpt's `shapes`, in an assembly too, and report the ones `kiln sculpt` refuses or finds without effect (#3560 by @houko)
- A CAD `shell` thicker than half the part is an error that names the thickest wall that builds, instead of an inside-out or oversized solid (#3560 by @houko)
- The `cad-no-effect` fix for a boolean tool that misses names the space the op runs in after a `frame: world` op (#3560 by @houko)
- `kiln meshclean` removes triangles without area without opening a closed surface, with `-ignore-seams` and `-all` too, and measures its distances in metres on models stored in other units, such as a millimetre `.stl` (#3560 by @houko)
- `kiln glbopt` and `kiln lodpack` strip triangles without area without opening a closed surface (#3560 by @houko)
- `kiln glbopt` measures `-pos-eps` in metres on models stored in other units (#3560 by @houko)
- The CAD `thread` primitive leaves no triangle without area where it is cut to length, and more threads under 0.5 mm pitch export closed (#3560 by @houko)
- The fix `kiln check` gives for the topology of a `*.cad.yaml`, `*.sculpt.yaml` or `*.assembly.yaml` says to build the model first (#3560 by @houko)
- The thin-wall warnings of `kiln check` and `kiln cad` no longer count the rim of a cone or the crest of a thread as a wall, and suggest a thicker shell only for a part with one (#3560 by @houko)
- An assembly's `hideMaterials` works on a `.gltf` with its buffers in a separate `.bin` (#3560 by @houko)
- `kiln check` calls the materials of CAD files, sculpts and assemblies by their names instead of `material_0` (#3560 by @houko)
- The width a clamped CAD `bevel` suggests applies without being clamped again (#3560 by @houko)
