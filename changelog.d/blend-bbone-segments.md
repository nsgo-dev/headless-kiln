### Added

- `.blend` import deforms meshes by B-Bones: each deforming B-Bone gets a joint per segment end, posed and keyed in clips along its curve (segments, handles of every type with their scale, ease and end roll, curve in and out, ease, roll, scale in and out and Scale Easing, at rest and as animated or constrained), and its vertex weights are shared between the segment ends either side, matching Blender's Straight vertex mapping; a Curved mapping, a roll read from a sheared handle bone and the influences past glTF's four are reported (#3088 by @houko)
