### Fixed

- `.blend` import gives the faces of a Boolean's cutter the object's slot that holds their material, before their own slot's index, in the Index Based material mode, matching Blender (#3352 by @houko)
- `.blend` import draws a material slot linked to the object that holds no material without one, instead of with the mesh's, matching Blender (#3352 by @houko)
- `.blend` import keeps the UV maps and colours of the faces the Boolean modifier's Float solver cuts, matching Blender (#3352 by @houko)
