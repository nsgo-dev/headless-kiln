### Changed

- `kiln import` writes a `.blend` file's resolution, frame range and frame rate as the scene's `render` settings and its rigid body world's gravity as `physics3d`, scaled with the model (#3182 by @houko)
- `kiln import` keeps a `.blend` file's light linking as `nodeMasks` on the single model object instead of splitting the model into one object per light-link set (#3182 by @houko)
- `kiln import` gives mesh-shaped rigid bodies a triangle-mesh collider whether they are active or passive, instead of a convex decomposition for active ones (#3182 by @houko)
- `kiln import` carries light radius, area light spread and sphere probe shape and clip distances, holds speakers at their maximum distance's volume beyond it, and writes light colours at full precision (#3182 by @houko)
- `kiln physprop -engine nsgo` anchors a joint with one body to the world or to a static body without a helper body, and writes centre of mass, inertia, static friction and friction and restitution combine modes (#3182 by @houko)
- `kiln surfacetype -engine nsgo` writes static friction and friction and restitution combine modes to NSGo Game physics materials (#3182 by @houko)
