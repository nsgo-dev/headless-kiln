### Fixed

- `kiln meshscale`, `kiln pivot` and `kiln fitscale` keep a .glb's skins and clips playing through uniform scales, turns and origin moves instead of breaking the rig or dropping every clip, refuse non-uniform scales and grid snapping on rigs with a pointer to `kiln pose rescale`, and warn when an output format cannot carry the rig.
