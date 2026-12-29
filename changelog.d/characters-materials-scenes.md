### Changed

- A depth picture or `-passes depth` of `kiln render`, `frames`, `views` and `batch` spreads its levels over the depths the view shows instead of the camera's planes, one range for all frames of a clip, and `depthRange` reports it; pass `-depth-range` for a fixed one (#3558 by @houko)
- `kiln mood`, `lighting` and `camera` write a scene's default output beside it instead of into `out/`, where it could not find its files (#3558 by @houko)
- The cape and backpack of `kiln gen mesh armor` extend toward +Z, out of `socket_back`, so they hang behind the wearer; one placed without the socket needs half a turn (#3558 by @houko)
- `kiln render`, `views`, `inspect` and the other commands that read a model take a `.vrm` as it is (#3558 by @houko)
- `kiln crowd` varies each colour of a vertex-coloured character by itself, shading kept, `-palette` gives each a swatch, and `-lock-materials` takes a `#rrggbb` it prints (#3558 by @houko)

### Fixed

- A scene written to another directory by `kiln mood`, `lighting`, `camera`, `daylight`, `vcams`, `decals`, `pathplace`, `navlink`, `terraintile`, `assemble` or `gen kit dungeon` names its files from there, or is refused when it cannot (#3558 by @houko)
- `kiln spawns -engine nsgo` works on an `.obj` or `.stl` level (#3558 by @houko)
- A brick, leather or skin exported to `.fbx`, `.obj` or `.dae` no longer turns into metal: the factors carry the mean of a metallic-roughness map the format does not hold (#3558 by @houko)
- An `.stl`, or an `.obj` without a material library, converts to a plain matte surface instead of full metal (#3558 by @houko)
- `kiln export` to `.glb` keeps material variants, and every other format names what it leaves out: variants, hidden nodes, clip events and metalness, with what `.stl`, `.ply`, `.3mf` and `.step` have no place for as an info line of `-json` (#3558 by @houko)
- `kiln vrm` names the clips a VRM avatar cannot hold (#3558 by @houko)
- `kiln viewmodel` keeps the vertex colours of the arms and the weapon (#3558 by @houko)
- `kiln gen mesh creature` and `cave` and `kiln gen kit camp` write the sockets they report as nodes of the `.glb`, and a creature its hitboxes into the extras (#3558 by @houko)
- Commands that keep `KHR_node_visibility` no longer warn that they drop it, and `kiln merge`, `swatch`, `array`, `split`, `remesh`, `voxelize`, `boolean`, `kitbash`, `partition` and `parts filter` name the hidden nodes they do drop (#3558 by @houko)
- `kiln pose` and `kiln softbody` keep the nodes `KHR_node_visibility` hides hidden (#3558 by @houko)
- `kiln atlas` warns when a texture that repeats would come out stretched, and names `-mode rebake` (#3558 by @houko)
- `kiln camtrack` on a model names the model in the cutscene, so `kiln frames` plays it on that model without a warning (#3558 by @houko)
