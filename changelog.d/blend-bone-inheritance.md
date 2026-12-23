### Fixed

- `.blend` import poses bones by their Inherit Rotation, Inherit Scale (Full, Fix Shear, Average, None, None (Legacy) and Aligned) and Local Location settings at the posed frame, in clips, under constraints and in constraints' Local Space, hanging a joint from its armature where glTF cannot hold how it inherits its parent bone and reporting the shears it cannot hold, matching Blender (#3070 by @houko)
- `.blend` import reads which bones deform from their Deform setting, where it took a bone with Local Location off for one that does not deform (#3070 by @houko)
