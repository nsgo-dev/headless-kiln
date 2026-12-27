### Added

- `kiln help -search` and `kiln gen -search` name the words of a query that matched nothing, in a note and with `-json` as `unmatched`, and for Chinese the runs of characters no phrase covers (#3518 by @houko)

### Changed

- `kiln help -search` finds `gen mesh seawall` for 挡浪墙 and 护岸, `animtrim` for 裁掉动画前半秒, `gen tex flipbook` for 烟雾序列帧 and 烟雾动画图, and `convert` first for `OBJ 转 GLB` and `FBX转GLB` (#3518 by @houko)
