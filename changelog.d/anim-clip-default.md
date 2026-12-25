### Changed

- Commands that use one animation clip no longer take the first when `-clip` is omitted: they use the model's only clip and, when it has several, exit listing the clips and asking for `-clip` (`animclip`, `animpose`, `animsplit`, `animtraj`, `pose bake`, `driver`, `ikchain`, `splineik`, `spring`, `rigik`, `corrective`, `dqs`, `simbones`, `softbody`, `dynpaint`, `meshdeform -bake-morphs`, `meshcache export`, `clothsim -body`, `rigidbody -source-clip`, and `export` to `.usda`, `.usdz` and `.abc`) (#3056 by @houko)
- `animloop`, `rootmotion` and `vat` process every clip when `-clip` is omitted, as `-all` or `-clips` would, instead of the first (#3056 by @houko)
