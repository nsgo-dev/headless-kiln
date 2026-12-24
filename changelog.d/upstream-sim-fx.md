### Added

- `kiln texcookie -scene` and `kiln texies -scene` attach a cube cookie to a point light as its projector (by @houko)
- `kiln fur -format nsgo` carries `-comb` onto NSGo Game's strand fur (by @houko)
- `kiln rigidbody -contact-events` reports bodies landing on passive mesh colliders (by @houko)

### Changed

- `kiln emitter -engine nsgo` keeps a ring emitter's band and the burst in NSGo Game files (by @houko)
- `kiln rigidbody -contact-events` reports the solver's own contact impulse (by @houko)
- `kiln vectorfield`'s NSGo Game emitter pulls particles onto the field with a tight attractor that takes up its velocity at `-tightness` per second, in place of drag (by @houko)
- One-shot cue particles keep their emission rate through the cue's `emit` window, as the cue's `duration` (by @houko)
- `kiln smokesim -engine nsgo` carries `-pressure-iters` and writes `replace` sources, its report giving their calibrated `densities` in place of `rates` (by @houko)
