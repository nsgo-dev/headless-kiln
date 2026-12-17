### Fixed

- Edit `kiln matanim` output and other GLBs with `KHR_animation_pointer` channels with the `kiln anim*` commands, which carry the material, light and camera keys along, retimed by `animtrim`, `animcrop`, `animclip`, `animsplit`, `animspeed`, `animspeedscale`, `animreverse`, `animconcat`, `animloop`, `animphase`, `animoffset`, `animpose` and `animextract -zero-start`, and dropped with a warning by `animstagger` (#2218 by @houko).
