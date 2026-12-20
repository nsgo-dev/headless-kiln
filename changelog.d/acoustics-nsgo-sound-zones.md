### Added

- Add `kiln acoustics -engine nsgo`, which adds an NSGo Game `soundZone` per room to the level scene: the room's box grown over its doorways, a `reverbSend` to its room class's reverb bus that returns Sabine's diffuse field for the room, a `fade` that crosses a doorway at `-listener-speed`, an outdoors zone and a top-down `<level>.soundzones.png`, checked by `acoustics-zone-overlap`, `acoustics-send-bus-undefined` against a `-buses` file and `acoustics-rt60-range`. (#2604 by @houko)

### Changed

- `kiln audiopack -buses -acoustics` writes fully wet reverb send buses, `reverb` or one per room class (`reverb_small`, `reverb_medium`, `reverb_large`), for the `kiln acoustics -engine nsgo` zones to send to, in place of an insert reverb on the effects bus. (#2604 by @houko)
