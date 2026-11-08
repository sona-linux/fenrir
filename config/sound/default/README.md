# Normalized Fenrir sounds

These 28 WAVs are derived from Python Fenrir's `config/sound/default` at commit
`c018f5fd294068febe0efb7961b06f87b834c4e8`:
https://git.stormux.org/storm/fenrir

Python Fenrir identifies its license as LGPL v3. Original sound content is
retained. `Announce.wav` is renamed to `notification.wav` for notification
alerts. This copy changes gain, limits peaks, and encodes 24-bit PCM. Normalized for Fenrir in 2026.

The target is -21.67 LUFS, about 8.89 dB below the original pack's median.
This includes a further 10% reduction in perceived loudness (-1.52 dB) after
the initial normalization target, following a listening trial at maximum volume.
`normalization.json` records the source checksums, per-file gain and measured
before/after loudness. After listening, `EmptyLine.wav` was lowered another
approximately 10% in perceived loudness (-1.52 dB), to -23.15 LUFS. This
adjustment is also retained by the normalization tool. Generated progress tones
are not part of this pack.

Do not use these already-normalized files as the source for another
normalization pass.
