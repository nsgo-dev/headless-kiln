### Fixed

- `.blend` import no longer garbles a mesh whose Boolean moves without changing its vertex count: it gets matching morph targets, or a mesh per frame where its surface changes, and shows the frames of a rigged or shape-keyed mesh one at a time in Blender's shape (#3401 by @houko)
