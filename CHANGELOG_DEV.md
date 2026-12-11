# CHANGELOG_DEV.md — Development history

Append-only. Never delete or rewrite earlier entries. Newest entries at the top.

Entry format: date/time (UTC), agent, task ID, summary, files, tests executed, results, known
limitations, remaining work, commit hash.

---

## 2026-12-11 13:35 UTC — REL-005 — OpenDMR source vendored for reproducible builds

**Finding**: `tools/ambeserver/build.sh` cloned OpenDMR from `MW0MWZ/OpenDMR` at pin
`d28164b39ba4d91ad5948ff22707937f8944f70f` and then patched `/opt/opendmr` in place. The upstream
repository is now 404, so a clean production build could not fetch the vocoder, and the only working
copy of the codec (plus the ONPC fixes) lived outside the repository on this host.

**Change**: the complete OpenDMR source at that pin is now under `third_party/opendmr/` (OpenDMR,
mbelib-neo, OP25 MBEEncoder; GPL-2.0), with `opendmr.cpp` carrying the IPSC-007 decoder/FEC/bit-order
fixes. The duplicate `tools/ambeserver/opendmr.cpp` was removed. `build.sh` copies the vendored tree
to a temporary build directory, runs `make` there, links the daemon against the resulting
`libopendmr.a`, installs the daemon and the licence/credits/README under
`/usr/local/share/doc/ambeserver`, and restarts the service. It no longer clones, fetches, or touches
`/opt/opendmr`. `NOTICE` and `third_party/opendmr/README.onpc.md` record the provenance, the pin, the
local changes and the GPL-2.0 terms.

**Evidence**
- `sh tools/ambeserver/build.sh` completed from the vendored tree with no network and no
  `/opt/opendmr`; the installed binary is byte-identical to the previous host-built one: sha256
  `26ee835732af76f393903c336ee8eb9e11a4390bcfff4080fe6ab4caf80e4ad7`.
- `python3 tools/ambeserver/ambe-server-test.py 2460 /tmp/live-radio.ambe` → **PASS**;
  `ambeserver.service` active.
- `ldd /usr/local/sbin/ambeserver` has no `libopendmr` dependency; the codec is linked statically
  from the vendored archive.
- `git diff --check` clean.

**Files**: `third_party/opendmr/` (new), `tools/ambeserver/build.sh`,
`tools/ambeserver/ambeserver.service`, `tools/ambeserver/ambe-server.c`,
`tools/ambeserver/edit-dmrhub-config.py`, `NOTICE`, `PROJECT_STATUS.md`,
`IMPLEMENTATION_PLAN.md`.

**Status**: `VERIFIED`. No protocol behaviour changed; the daemon binary and conformance result are
unchanged.

---

## 2026-12-11 13:25 UTC — IPSC-007 — Browser↔radio audio VERIFIED by the operator

The operator confirmed on the live system: browser→radio and radio→browser audio are both
intelligible after the two encoder fixes (frame FEC in `4f53b957`, AMBE+2 channel bit order in
`dec76e4c`) and the earlier decoder fix (`347dd8e1`), with `tools/ambeserver/build.sh` deployed and
`ambeserver.service` active. This closes the codec-intelligibility half of IPSC-007.

Enhanced Privacy egress (hub-encrypted audio received by a radio) remains unverified on air and is a
separate check; the privacy rows in `PROJECT_STATUS.md` keep their status.

**Files**: none changed by this entry.

---

## 2026-12-11 14:30 UTC — IPSC-007 — Encoder parameter bits were in the wrong order (second bug)

**Finding**: the 14:10 FEC fix made browser→radio frames *valid*, but still wrong. `opendmr_encode`
packed the nine vocoder parameters sequentially (`b0` 7 bits, `b1` 5, … `b8` 3, 49 bits). The AMBE+2
channel order is not that. `mbeenc.cpp`'s own `encode_49bit`, which the encoder runs after every frame
to update its decoder state (`encode_ambe` → `encode_49bit` → `mbe_decodeAmbe2450Parms`), lays the
bits out as **A:12, B:12, C:25** — exactly the split `apply_dmr_fec` and mbelib use. The radio was
therefore reconstructing a different parameter set than the encoder had analysed, and no amount of
correct Golay/PN FEC could make it intelligible.

**Fix**: `encode_ambe_info` in `tools/ambeserver/opendmr.cpp` now writes the 49 bits in
`encode_49bit` order (12 A bits, 12 B bits, 25 C bits) instead of concatenating parameters.

**Evidence**
- Independent confirmation of the layout: mbelib's `mbe_decodeAmbe2450Parms`
  (`decoder/ambe3600x2450.c`) reads `b0` from `ambe_d[0..3]` and `ambe_d[37..39]`, `b1` from
  `[4..7]` and `[35]`, `b2` from `[8..11]` and `[36]`, and so on — exactly the inverse of
  `encode_49bit`. The [A:12][B:12][C:25] split is therefore not an assumption; it is the bit order
  mbelib consumes.
- Objective closeness of the round trip (log-spectral distance after per-frame gain removal; lower is
  closer), map order vs the old sequential order:
  `browser-200.pcm` **1.3686 vs 1.7950**, `p0.raw` **1.4310 vs 1.9754**,
  `enc-40549.raw` **1.3362 vs 1.7661**.
- Deployed encoder on `browser-200.pcm` gives exactly the offline map-order distance (1.3686), so the
  build matches the analysed code.
- FEC still valid: the deployed slots pass dmrgo's independent `ambe.Decode` → `ambe.Encode`
  identity on 180/180 frames.
- Daemon conformance: `python3 tools/ambeserver/ambe-server-test.py 2460 /tmp/live-radio.ambe` →
  **PASS**.
- Rebuilt with `tools/ambeserver/build.sh`; `ambeserver.service` active.

**Not verified**: radio listening. Status remains `IMPLEMENTED`; the operator must confirm that the
radio now reproduces browser speech.

**Files**: `tools/ambeserver/opendmr.cpp`.

---

## 2026-12-11 14:10 UTC — IPSC-007 — Browser→radio encoder now emits the DMR vocoder slot FEC

**Root cause, measured offline**: DMRHub writes the AMBE server's 72-bit reply straight onto the
air (`transcode.Stream.frame` → `RawBurst.SetVoiceSlots`), and dmrgo's `dvsi.Codec.Encode` contract
is "one 72-bit frame with FEC". `opendmr_encode` instead packed the 9 vocoder parameters into the 49
information bits and returned them left-aligned with 7 zero padding bits: no Golay, no PN scramble,
no interleave. A radio cannot decode that as a vocoder frame, so browser→radio was unintelligible
regardless of the vocoder's quality.

A second defect sat next to it: OP25's `MBEEncoder::encode_dmr` used a 248-entry `PRNG_TABLE`
indexed by the 12-bit `aOrig` (out-of-bounds for `aOrig > 247`) whose contents are a permutation of
0..255, not the DMR B-block sequence. With the table, the canonical silence frame encoded to
`9BEAA1102773406A2F`. Replacing it with the 173/13849 LFSR that dmrgo's `ambe.scramble` and
mbelib's demodulator use makes it encode to the canonical `B9E881526173002A6B`. `encode_dmr` is not
on the live path today, so this is recorded as a latent defect, not the audio fix.

**Fix**: `tools/ambeserver/opendmr.cpp` now packs `b[9]` into the 49 information bits and applies the
ETSI frame FEC — Golay(24,12) on A, PN-scrambled Golay(23,12) on B, 25 raw C bits, interleaved into
the 9-byte slot — matching `dmrgo/vocoder.EncodeAMBE72` exactly. `build.sh` comments and behaviour
updated; no new dependency.

**Evidence**
- Silence oracle: the new encoder path's FEC of `AMBESilence` is `B9E881526173002A6B`, the slot
  dmrgo documents for `EncodeAMBE72(AMBESilence())`.
- C++ port fidelity: on 684 real radio slots, `pack72(unpack72(slot))` now equals dmrgo's own
  `Encode(Decode(slot))` byte-for-byte (`frames=684 identical=0 differing=684 mean_bitdiff=5.34`);
  a second pass is identical on all 684, so the residual 5.34 is one-shot FEC correction of the
  captured frames, not a loop bug.
- Live daemon: `python3 tools/ambeserver/ambe-server-test.py 2460 /tmp/live-radio.ambe` → **PASS**,
  684 frames decoded (rms 3878, peak 31128), 684 re-encoded, lost-frame repeats and resync OK.
- Deployed with `tools/ambeserver/build.sh`; `ambeserver.service` active.
- Live-path FEC proof: the deployed encoder was run on three recordings that DMRHub itself made
  during the user's 14:05–14:08 browser calls (`browser-200.pcm`, `browser-201.pcm`,
  `radio-199.pcm`). Feeding the resulting 9-byte slots through dmrgo's independent `ambe.Decode` →
  `ambe.Encode` reproduced every slot exactly: `frames=90 identical=90 differing=0`,
  `frames=180 identical=180 differing=0`, `frames=126 identical=126 differing=0`. Every slot is a
  valid FEC codeword, so a radio's decoder recovers the intended 49 bits; the old raw-bit output was
  not a codeword at all.
- Levels: none of the three recordings clips (`>= 32700` samples: 0 of 20 160 / 28 800 / 14 400).
  `radio-199.pcm` peaks at 31 128 (0.95 FS) with rms 11 939, so it is loud but not clipped.

**Not verified**: radio listening, which is the only remaining acceptance check. Offline
encode→decode runs with 0 failures, but pocketsphinx does not transcribe the source recordings
reliably even before encoding (`browser-200.pcm` → "the shah and why", as the radio would hear it →
"it hmyep"), so ASR is not a usable oracle. Status `IMPLEMENTED`, not `VERIFIED`, until a radio
reports intelligible browser audio.

**Files**: `tools/ambeserver/opendmr.cpp`, `tools/ambeserver/build.sh`.

---

## 2026-12-11 10:05 UTC — IPSC-007 — Decoder now inverts dmrgo's 72-bit slot (FIX VERIFIED OFFLINE)

**Note (2026-12-11 14:10 UTC)**: the sentence below that "the encoder half stays raw, which is
correct" was superseded by the 14:10 entry. The reply must carry the same frame FEC as the on-air
slot; the encoder was fixed there.

**Root cause, measured from a loopback capture during a real radio PTT**: DMRHub's DVSI client sends
**72-bit interleaved slots**, not 49 raw AMBE bits and not mbelib's 24/23/11/14 split. The 684 frames
captured on `127.0.0.1:2460` start `B9 E8 81 52 61 73 00 …`, the dmrgo silence slot
`B9E881526173002A6B`, and their seventh byte carries FEC bits past bit 49 — which is why neither
previous layout could work.

The decoder now mirrors `dmrgo/internal/fec/ambe.Decode`: `columns()` deinterleave, Golay(24,12) on
section A, PN descramble of section B from A's mask, Golay(23,12) on B, then the 7-byte frame into
mbelib. The encoder half stays raw, which is correct: the reply's first 49 bits are the on-air payload.

**Offline evidence**
- dmrgo silence slot `B9E881526173002A6B` → **rms 9, peak 28** (digital silence). Before: rms 28087, peak 31128.
- 684 real frames from the user's PTT → 109 440 samples, rms 3878 (was 11853 of noise), `radio-fec-fixed.wav`.
- Daemon conformance test: **PASS**, decoded 7 200 samples rms 8430.

**Deployed**: rebuild through `tools/ambeserver/build.sh`, `ambeserver.service` restarted, conformance
re-run against the live socket. Live radio/browser check pending the operator.

---

## 2026-12-11 09:40 UTC — IPSC-007 — ambeserver source vendored and rebuilt with the codec fix

- `tools/ambeserver/` now holds the daemon source (`ambe-server.c`), its unit, the build and
  verification scripts, and `opendmr.cpp`, the corrected codec source.
- `build.sh` copies `opendmr.cpp` over the OpenDMR checkout before building, so the 49-bit fix is
  reproduced by the script instead of living only as a host edit. Re-pinning the upstream commit is
  opt-in (`OPENDMR_REPIN=1`), because the pinned repository is not reachable from this host
  (`git fetch` needs credentials, it is not public).
- Built and installed on srv-dmrhub: `/usr/local/sbin/ambeserver` 08:47, service active.

---

## 2026-12-11 09:25 UTC — IPSC-007 — Vocoder codec FIXED; ambeserver front-end still embeds the old library

**Fix (host only, `/opt/opendmr`)**: DMR carries the 49 AMBE+2 parameter bits raw — seven bits per
octet plus seven padding bits — and has no AMBE-level FEC. OpenDMR was Golay-protecting those bits as
if the frame were a DVSI channel frame, on both encode and decode. Both functions now pass the 49 bits
straight through.

**Verified**: decoding the standard silence vector `F8 01 A9 9F 8C E0 80` now yields **rms 9, peak 28**
(digital silence) where it previously produced noise. An encoded silence frame now ends in `0x80` with
the padding bits clear, matching the standard layout. Speech round trip rebuilt as
`vocoder-fixed-rt.wav` for listening.

**Remaining blocker**: `/usr/local/sbin/ambeserver` statically links `libopendmr.a`, and its source is
not on this host (built elsewhere on 2026-12-04), so rebuilding `/opt/opendmr` does not change the
running service and `LD_PRELOAD` cannot interpose (symbols are not exported). DMRHub still talks to the
old code until the front-end is relinked or replaced with a small DVSI-protocol server built against
the fixed library.

---

## 2026-12-11 09:10 UTC — IPSC-007 — Vocoder rebuilt on mbelib's canonical decoder; still not fixed

**Changed (host only, `/opt/opendmr`, not in the repository)**: `opendmr_decode` no longer calls the
hand-rolled `decode_ambe_frame`. It unpacks the 72-bit frame into mbelib's `ambe_fr[4][24]` bitplanes
and calls `mbe_processAmbe3600x2450Frame`, so the Golay decode, the 23-bit PRNG descrambling and the
C2/C3 split are mbelib's own. The library and `dmr_codec` were rebuilt.

**Result: not fixed.** Two oracles still fail:

- digital silence still encodes to `B4 09 30 82 E2 09 CE …` instead of the standard silence vector
  `F8 01 A9 9F 8C E0 80`, so the encoder half is wrong independently of the decoder;
- silence encode → decode still yields noise (rms 1658), and the speech round trip is unchanged.

**Interpretation**: the encoder packs A(24)+B(23)+C(25) and applies `CGolay24128` itself, which does
not reproduce the reference frame. Fixing the decoder alone cannot help while the transmitted frame
is wrong. The remaining work is the encoder's parameter packing or its Golay generator, or replacing
the vocoder with a DVSI AMBE-3000.

**State**: the edit exists only on the host under `/opt/opendmr`; nothing in the repository changed
apart from this entry. `ambeserver` was not restarted, so the running service still uses the previous
library image.

---

## 2026-12-11 08:45 UTC — IPSC-007 — Root cause located in OpenDMR's hand-rolled AMBE frame decode

**Evidence**

- A **clear** radio transmission at 08:26:12 (`sub=""`, no PI header, no key lookup, no decryption) still
decoded to unintelligible audio (`radio-7.pcm`, WAV `hub-clear-radio.wav`). The fault is therefore
not privacy, not the key and not the MI.
- `/opt/opendmr/dmr_codec encode` then `decode` on known-good browser speech (`b2b.pcm`) is also
unintelligible (`opendmr-selftest.wav`): the library fails on its own, with no DMRHub, no ambeserver
and no radio in the path.
- Encoding **digital silence** should produce the AMBE+2 silence vector `F8 01 A9 9F 8C E0 80`. It
produces `B4 09 30 82 E2 09 CE …` instead: the frame the library emits is not the frame the standard
defines, so a radio cannot decode it and the library cannot decode a radio's frame.
- The cause is visible in `opendmr.cpp`: `decode_ambe_frame` and `encode_ambe_frame` reimplement the
72-bit↔49-bit mapping by hand, including `CGolay24128`, its own 23-bit PRNG mask and the C2/C3 split,
instead of calling mbelib's own `mbe_demodulateAmbe3600x2450Data`, which implements exactly that
step. The hand-rolled version is self-consistent (so its own round trip passes the CRC) but partitions
the 49 bits differently, which is why FEC checks pass, `Good Voice` is reported, and the audio is noise.

**Files**: none changed in the repository; evidence in `/tmp/{hub-clear-radio.wav,opendmr-selftest.wav}`.

**Tests**: `CGO_ENABLED=0 go test ./internal/dmr/privacy/` (pass) — the cipher side is pinned by the
published vector and is not implicated.

**Next safe step**: rebuild `opendmr_decode`/`opendmr_encode` on mbelib's canonical
`mbe_demodulateAmbe3600x2450Data` + `mbe_processAmbe3600x2450Data` pair, then verify with (a) the
silence vector, (b) the clear capture, (c) `dmr_codec` round trip. If the canonical path also fails,
replace the vocoder with a DVSI AMBE-3000 board.

---

## 2026-12-11 08:30 UTC — IPSC-007 — Cipher proven against a published vector; the vocoder is the only remaining cause

**Evidence**

- The published DMR Enhanced Privacy vector (key `373374ABE8`, MI `0x531699C4`, clear
  `F815F8CE4CBF00`/`F815F8CE4CFC80` to `AB67353A058400`/`D212DB39BAAD80`) now runs as a unit test:
  `privacy.Apply` reproduces the ciphertext and decrypts it back bit for bit, so the keystream, the
  49-bit span and the untouched padding bits are all confirmed by an implementation other than
  ours. The published PI header `21100F531699C40000010810` parses and re-encodes byte for byte,
  confirming the field layout and masked CRC.
- With the cipher settled, the failure that remains is shared by every failing path: AMBE bytes from
  a real radio, decrypted with the correct key, decode to noise; and clean PCM encoded then decoded
  through the vocoder is also not intelligible. The common component is the vocoder service
  (`/usr/local/sbin/ambeserver`, OpenDMR over mbelib).
- A decoded recording first scored 0.70 pitch continuity "as speech", while the same frames without
  any decryption scored 0.64. That metric cannot separate speech from noise on this material, so it
  is no longer used as evidence either way; the operator's ear is the judge.

**Files**: `internal/dmr/privacy/vector_test.go`.

**Tests**: `CGO_ENABLED=0 go test ./internal/dmr/privacy/` (pass, including both new vector tests).

**Next**: decode clear (privacy off) radio frames through the vocoder. That is the only way to feed
it frames known to be valid, and it separates a broken decoder from a broken encoder. The vocoder
cannot be replaced by another permissive implementation: mbelib is the only one.

---

## 2026-12-11 09:00 UTC — IPSC-007 — PI-header ingress hardening and the network-wide key library

**PI header on ingress** (`internal/dmr/hub/privacy.go`)

- A PI header whose CRC does not verify now seeds nothing and is logged; previously it was
  silently ignored, which left a damaged header looking like a clear call.
- A header for another algorithm is logged with its algorithm and feature set instead of vanishing.
- A header that arrives mid-call (rekey, or a receiver joining late) is treated as the authority: it
  replaces the key ID and the MI chain and resets the superframe mask. A change of key ID mid-call
  is logged by ID only.
- The temporary per-superframe MI log line is downgraded from Info to Debug.
- The embedded-MI fallback is unchanged: a verified embedded MI still wins over the LFSR
  prediction, and a header that disagrees with the chain is corrected at the next superframe.

**Global key library** (`internal/db/models/privacy_key.go`, migration `202612110900`)

- A key ID is fleet-wide in a codeplug, so the value now lives once in `privacy_keys` and repeaters
  assign the key IDs they may use. `EffectiveRepeaterPrivacyKeys` joins the assignment rows to the
  library, so rotating a key there rotates it for every repeater that assigns it.
- The migration seeds the library from the existing per-repeater keys, first row in ID order wins per
  key ID; a conflict is logged without the value. Assignments keep their own copy as a fallback, so
  deleting a library entry never silently changes which key a call decrypts with.
- `SetRepeaterPrivacyKeys` writes each value through to the library, which keeps the existing
  repeater page working unchanged. The hub cache reads the effective keys, off the packet path.

**Files**: `internal/dmr/hub/privacy.go`, `internal/dmr/hub/repeater_cache.go`,
`internal/dmr/hub/privacy_internal_test.go`, `internal/db/models/privacy_key.go`,
`internal/db/models/privacy_key_test.go`, `internal/db/models/repeater_privacy_key.go`,
`internal/db/migration/202612110900_privacy_key_library.go`,
`internal/db/migration/migrations.go`, `internal/db/db.go`.

**Tests**: `CGO_ENABLED=0 go test ./internal/dmr/hub/ -run TestDecryptPrivacy` (pass),
`./internal/db/models/ -run 'PrivacyKey|EffectiveRepeater|SetRepeaterPrivacy'` (pass),
`./internal/db/migration/ ./internal/dmr/hub/ ./internal/dmr/servers/ipsc/` (all pass),
`go vet ./internal/db/... ./internal/dmr/hub/` (clean), `git diff --check` (clean).

**Not done**: no admin API or UI for the library itself; the repeater key page is still the only
way to write a key, and it now rotates the fleet value of that key ID. No on-air check of either
change, because the vocoder still destroys intelligibility in both directions.

---

## 2026-12-10 11:05 UTC — IPSC-007 — Live verification: ingress proven, egress coherent, audio still silent

**What was measured** (capture `2026-12-10 10:31–10:34`, key ID 35, both directions)

- Ingress decryption is **correct and proven**. Of 36 candidate alignments (MI advanced 0–5,
  first superframe slot 0–5, 1/5/6 bursts per superframe, 56-bit and 49-bit strides) exactly one
  reproduces speech: MI from the PI header, slot 0, **six voice bursts per superframe**, 56-bit
  stride. AMBE pitch continuity 0.58 with 27 distinct pitch values, against 0.09/66 for the next
  best. This matches the known-good decryption of the 07:30 capture and the positions the ingress
  translator assigns (`translator.go`, `idx` 0..5).
- Egress encryption is **coherent**: 72 logged bursts, `idx` 0..5 in order, MI constant within a
  superframe and advanced once per superframe, no skips, no misses. On air the PI header carries
  key ID 35, destination `0xFFFFFF` and a CRC that verifies.
- The Voice LC Header and packet order match the radio's own keyup exactly: LC header, PI header,
  then A/B/C/D/E/F. The privacy bit is present in the service options (`0x40`, dmrgo's `IsPrivacy`).
- **Disproven:** the embedded next-superframe MI (IPSC-008) is not the blocker. The radio's own
  encrypted bursts carry the *same* embedded field in every superframe (`59 1e 3c 3a`, `39 3c 78 3c`,
  `36 77 05 77`, `18 4d 03 65`, `0c 1b 0c 27`) while its MI advances, so Motorola is not signalling
  the next MI there in this setup.
- **Disproven:** silence on the wire. Decrypting the hub's outbound with the verified model yields
  no AMBE silence frames and no all-zero frames, so the browser really does send audio.
- **Unproven either way:** whether the browser's re-encoded AMBE survives the transcode. Audio that
  is certainly unencrypted (the pre-deploy capture) has the same pitch statistics as ciphertext
  (0.02 continuity, 65 distinct pitches), because the browser audio reaches the hub as Codec2 and is
  re-encoded. That defeats all offline quality checks on the egress direction.

**Still open:** both directions are silent on the air although signalling works and both crypto
paths are coherent. Instrumentation was added and then reduced to the two useful warnings
(no superframe position, no call state); the per-burst Info line was removed after the test.

**Next safe step:** check the browser side, which no capture covers: whether the web radio receives
voice frames at all and whether it is unmuted, and compare with a Codec2-only peer. If the web radio
plays nothing while the hub forwards decrypted audio, the fault is in the WebSocket/playback path,
not in privacy.

**Commit hash**

`PENDING` — see the commit that follows.

---

## 2026-12-10 10:20 UTC — IPSC-007 — Encrypted calls wired in both directions

**Summary**

With a key configured, a privacy call now reaches the web radio, and audio the hub sends to a
privacy-configured repeater goes out encrypted. The key list belongs to the repeater (see the 09:30
entry): the Privacy Indicator header's key ID selects it, so group and private calls take the same
path.

- **Ingress.** When the hub sees a PI header whose key ID matches a key of the incoming repeater it
  keeps the MI on the stream and XORs each 49-bit voice frame back to clear before the transcoder
  and call tracker see it; the MI advances at the end of every superframe. The PI header and the
  LC are untouched, so the call is still marked as privacy on air. A stream the hub has no key for
  is forwarded as ciphertext instead of being guessed at.
- **Egress.** `IPSCServer.sendToDue` encrypts a call for a repeater with keys: the Voice LC Header
  gets the privacy bit, a PI header with a fresh random MI follows it, and every voice burst is
  encrypted with that MI's keystream, advancing per superframe. The lowest configured key ID is
  used, since a channel carries one active key and the list holds the spares. A packet already
  marked as ciphertext (`models.Packet.Encrypted`) is passed through rather than double-encrypted.
- **Storage and API.** `repeater_privacy_keys` table, migration `202612100930` (rollback drops it),
  `GET`/`PUT /repeaters/:id/privacy-keys` for the owner or an admin. Responses never carry a value,
  and an entry without a value keeps the stored key.
- **UI.** The repeater page has a Privacy keys card: name, key ID, 10-hex value, add/remove and save.
  A stored key shows `Stored` as its placeholder, so a rename never needs the secret again.

**Files**

`db/models/packet.go` (`Encrypted`), `db/models/repeater_privacy_key.go` + test,
`db/migration/202612100930_add_repeater_privacy_keys.go` + test, `db/db.go`, `db/migration/migrations.go`,
`dmr/hub/{codec,routing,transcoding,repeater_cache}.go`, `dmr/hub/privacy.go` + internal test,
`dmr/servers/ipsc/{server,privacy}.go` + test, `http/api/apimodels/repeater.go`,
`controllers/v1/repeaters/privacys.go` + test, `routes.go`, `services/repeater.ts`,
`RepeaterDetailsPage.vue`, `{en,fr}.json`.

**Tests executed**

- `CGO_ENABLED=0 go test -count=1 ./internal/dmr/privacy/ ./internal/dmr/hub/ ./internal/dmr/servers/ipsc/ ./internal/db/models/ ./internal/db/migration/ ./internal/http/api/controllers/v1/repeaters/` — all pass.
- New tests: `TestDecryptPrivacyTakesTheKeyOfTheHeader`, `TestDecryptPrivacyLeavesAnUnknownKeyEncrypted`,
  `TestEncryptForRepeaterSetsTheCallUp`, `TestEncryptForRepeaterPassesCiphertextThrough`,
  `TestEncryptForRepeaterLeavesARepeaterWithoutKeys`, `TestSetRepeaterPrivacyKeys*`,
  `TestAddRepeaterPrivacyKeys*`, `TestPrivacyKeysRoundTrip`, `TestPrivacyKeysAuthorization`,
  `TestPrivacyKeysValidation`.
- `CGO_ENABLED=0 go build ./...`, `go vet` on the touched packages and `gofmt` — clean.
- Frontend: `npm run build:tsc` clean, ESLint clean on both changed files, i18n catalog Vitest 3/3.

**Known limitations and risks**

- **Not verified on air.** No radio has received an encrypted call from the hub yet, and nothing has
  decrypted a live call through the product path (only through the temporary tool, whose proof is
  in the 09:30 entry). The task stays `PARTIALLY_IMPLEMENTED`.
- **The C3 embedded next-superframe MI is not written.** A radio that joins a call in progress has
  only its MI prediction to go on; a radio present from keyup should follow the LFSR. If a DP4401
  will not decode the outbound audio, this is the first thing to add (18 nibbles at bits 71/67/63/59,
  three Golay(24,12) codewords plus CRC-4, naming the NEXT superframe).
- Outbound encryption starts at the Voice LC Header. A stream that begins mid-call (late entry) gets
  no PI header and therefore no encryption until the next call.
- Only IPSC egress is encrypted; OpenBridge and MMDVM pass calls through as before.
- A repeater with several keys always uses the lowest key ID on egress; per-talkgroup key selection
  would be a later change.

**Remaining work**

Set key ID 35 (10 hex digits) on repeater `13000203` in the web UI, then check: a radio call appears
in the web radio as speech, a browser call is intelligible on the DP4401, and the capture shows a PI
header from the hub. If the radio stays silent, add the C3 embedded MI. Cleanup of the transient
state maps on call end is also worth adding.

**Deployment (dev server only)**

- Built `bin/DMRHub` from `d383c7a8` (frontend `npm run build` first, then `CGO_ENABLED=0 go build -o bin/DMRHub .`).
- Backed up the running binary to `/usr/local/bin/DMRHub.bak-20261210-102428`, installed the new one, restarted `dmrhub.service` at 10:24:30 CET.
- `systemctl is-active` → `active`; `GET /` → `200`; HTTP on `0.0.0.0:3005`, IPSC on `0.0.0.0:62050`; `IPSC peer registered peerID=13000203` at 10:24:33; no errors or panics in the journal.
- Migration applied on the upgraded database: `migrations` holds `202612100930`, and `repeater_privacy_keys` exists with unique index `idx_repeater_privacy_keys_repeater_keyid`; 0 rows, since no key is entered yet.
- `GET /api/v1/repeaters/13000203/privacy-keys` without a token → `401`, so the route is authenticated.
- Note for the next agent: `/etc/dmrhub/DMRHub.db` runs in WAL mode. Copying only the `.db` file gives a stale snapshot (the migration then looks missing); query it as the `dmrhub` user or copy `.db-wal` too.

**Commit hash**

`d383c7a8`

---

## 2026-12-10 09:30 UTC — IPSC-007 — Enhanced Privacy proven on the live capture, cipher core added

**Summary**

Start of Enhanced Privacy (DMRA algorithm `0x21`, RC4 with a 40-bit key), so that the web radio can
talk to radios that keep privacy switched on. Keys belong to the **repeater's key list** rather than
to a talkgroup: in CPS the privacy key is a property of the channel, and a private call has no
talkgroup at all, so a talkgroup-only design could never carry one. Each entry is a name, a key ID
and 10 hex digits (40 bits). The PI header's key ID selects the entry on ingress; egress uses the
same list.

**Proof from the user's own traffic**

The live capture `/tmp/ipsc-live.pcap` (calls at 07:30–07:57 UTC, key ID 35) was decrypted offline
with the configured key using RC4(key‖MI), the 256-octet drop, 7 octets per 49-bit frame, 18 frames
per superframe and the MI LFSR. Result judged by pitch continuity (fraction of consecutive frames
whose fundamental moves by at most 10, speech ≥ 0.5, ciphertext ≈ 0.15):

```
right key: 0.72, 0.79, 0.89    wrong key: 0.19, 0.18, 0.19
```

Decoded audio is 6.1 s of speech with mean RMS 4285 and 227 of 305 frames above the noise gate. The
three captured PI headers also pin the layout and the CRC: `21 10 23 …` is RC4 / feature set 0x10 /
key ID 35, and CRC-CCITT (poly 0x1021, init 0) XOR `0x9696` reproduces `2D E0`, `CA EA` and `52 11`
exactly. A parsing correction for later work: the IPSC authentication trailer is **10** octets
(`ipscauth.TrailerLen`), not 4; a captured voice packet does not decode until 10 octets are stripped.

**Files**

- `internal/dmr/privacy/ep.go`: `Key` + `ParseKey` (case-insensitive, 10 hex digits, never formats
  its value), `Keystream`, `AdvanceMI`, `Apply` (49-bit XOR, silence vector in clear), `Header`
  parse/build with the masked CRC.
- `internal/dmr/privacy/ep_test.go`: three on-air header vectors, independent RC4 and LFSR literal
  vectors, round-trip, silence pass-through, key parsing and secret-absence assertions.
- `IMPLEMENTATION_PLAN.md`: new task IPSC-007 with the key-location decision and the contract.

**Tests executed**

- `CGO_ENABLED=0 go test ./internal/dmr/privacy/` — pass (9 tests, 3 subtests).
- `CGO_ENABLED=0 go vet ./internal/dmr/privacy/` — clean.
- `gofmt -l internal/dmr/privacy/` — empty.

**Results**

The cipher core is `TESTED` against real on-air headers and an independent RC4 implementation. No
storage, API, UI or protocol wiring exists yet, so the task is `PARTIALLY_IMPLEMENTED`: radios with
privacy on are still recorded as ciphertext.

**Known limitations**

- The decryption proof ran in a temporary tool (`tmp_ep_decrypt/`), not in the product pipeline, and
  that tool is not committed.
- The key used for the proof is not in the repository, and must not be: the operator enters it, and a
  test key is used for the unit tests.
- Egress encryption needs the PI header written between the Voice LC Header and the first voice
  burst, plus the embedded next-superframe MI in the C3 bits of each superframe; neither is written.

**Remaining work**

Key model and migration, owner/admin API that never returns the value, ingress decrypt in the IPSC
path, egress encryption with the PI header and MI chain, the Radio Configuration key list UI, and
integration tests on a privacy-configured repeater.

**Commit hash**

`PENDING` — commit made with this entry.

---

## 2026-12-10 08:00 UTC — IPSC-006 — Air check: the privacy bit is still set on every radio PTT

**Summary**

Decoded the Voice LC Header of every IPSC call in the live capture instead of trusting the
`calls.sub_kind` column. Calls from `13000003` still carry a Service Options octet of **0x48**
(privacy set) and a PI header, so the DP4401 has not stopped transmitting Enhanced Privacy. Browser
calls on the same repeater carry **0x00** (clear), which is why they transcode.

**Evidence (capture `/tmp/ipsc-privacy.pcap`, 07:46:37–07:57:49 UTC)**

```
time     peer     source    dest      SO     privacy   Voice LC
07:57:48 13000203 13000003  16777215  0x48  ENCRYPTED 00 10 48 FF FF FF C6 5D 43
07:56:53 13919479 198198    16777215  0x00  CLEAR     00 00 00 FF FF FF 03 06 36
07:51:31 13919479 1947      16777215  0x00  CLEAR     00 00 00 FF FF FF 00 07 9B
```

- 158 PI headers in the window, all from `13000203`, i.e. the repeater announces privacy on every
  radio call. A PI header is only sent for a privacy call.
- `calls` rows 230–246 agree: every `13000003` call is `sub_kind=encrypted`; browser calls 231,
  234–236, 238, 240, 243–245 are clear.
- Journal: `Transmission ended kind=voice sub=encrypted src=13000003` at 08:52, 08:53, 08:55 (x2),
  08:56 and 08:57 CEST.
- The LC layout confirms the earlier identification: FLCO `00`, FID `10`, Service Options `48`,
destination `FFFFFF`, source `C65D43` (13000003).

**Files**

`CHANGELOG_DEV.md`, `PROJECT_STATUS.md`. A temporary analyzer, `tmp_privacy_check/`, was used to
read the capture; it is **not** committed and must be deleted before handover.

**Tests executed**

Only the analyzer itself (`go run ./tmp_privacy_check -pcap ...`). No product test was run; no
product code changed.

**Known limitations**

- The CPS change has not happened yet, so the clear-voice path for a radio call is still unproven in
  either direction.

**Remaining work**

- Set Privacy = None on the channel, write the codeplug, power-cycle, and re-run the same capture
  check; the same table must show `0x00 CLEAR` for `13000003` and the PI headers must disappear.

**Commit hash**

`PENDING` — documentation-only commit made with this entry.

---

## 2026-12-10 08:52 UTC — IPSC-006 — The radio's privacy is Enhanced Privacy (RC4), not RSA

**Summary**

Follow-up to the 08:30 entry. The DP4401 codeplug uses privacy **key ID 35 with a 40-bit key**.
That is Motorola **Enhanced Privacy: RC4/ARC4 with a 40-bit key**, signalled on air with DMRA
algorithm ID `0x21`. It is not RSA (asymmetric, never used for DMR voice), not AES-256
(Enhanced Privacy with AES uses a 64-hex-digit key and algorithm ID `0x25`), and not Motorola
Basic Privacy (a 16-bit scrambler selected by a key number 1–256, with no user-entered key
value at all). The key value is deliberately not recorded in this repository.

DMRHub has no decryption path: `internal/dmr/transcode/codec.go` only *detects* the privacy bit
(`Encrypted`) and skips transcoding, so a privacy-encrypted call cannot be turned into audio for
the web radio. The only product-side remedies are to disable privacy on the channel or to add
an RC4 decryptor, which needs Motorola's proprietary key/MI derivation and is not implemented.

**Evidence**

- Calls 222–225 (2026-12-10 07:41–07:43 UTC, after the 07:29 UTC restart of the fixed binary) all
  logged `Transmission ended kind=voice sub=encrypted src=13000003 repeater=13000203`, with an
  identical Full LC header, so privacy was still on during the test.
- `grep -rniE "privacy|rc4|arc4|decrypt"` over the Go sources finds only the detector in
  `internal/dmr/transcode/codec.go:182-186`; there is no key configuration and no cipher.
- Key ID 35 plus a 40-bit key identifies Enhanced Privacy/RC4; see the references in the
  diagnosis below.

**Files**

`CHANGELOG_DEV.md`, `PROJECT_STATUS.md` only. No product code changed.

**Tests executed**

None: this entry records hardware-configuration evidence. No build or test was run for it.

**Results**

Radio→web audio stays encrypted and undecodable until the radio stops sending privacy frames.

**Known limitations**

- Browser→radio audio was not re-verified in this session; the EMB color-code fix from the 08:30
  entry is in the running binary and was confirmed only in the packet capture, not by ear.
- The DP4401 was never viewed in a browser, and the updated Radio Configuration card was not
  viewed by a person either.

**Remaining work**

- In CPS, set **Privacy = None** on the channel (and every channel in the zone), clear the key
  list and the Privacy/Enhanced Privacy option, then write the codeplug and power-cycle the
  radio; DMRHub should then record calls without `sub_kind=encrypted`.
- If encryption must stay on, treat RC4 decrypt support as a separate, explicitly scoped task;
  it is not a configuration fix.

**Commit hash**

`PENDING` — documentation-only commit made with this entry.

---

## 2026-12-10 08:30 UTC — IPSC-006 — Radio Configuration details and outbound color code

**Summary**

Two changes from the SLR 5500 / web-radio session.

1. The Radio Configuration card showed `- Hz`, `0W` and no height for IPSC
   repeaters because IPSC reports none of them: only MMDVM repeaters send an
   RPTC configuration. The card now lets an owner or an admin edit the RX and
   TX frequency (MHz in the form, Hz in the API and database), TX power (0–99 W)
   and height (0–999 m) through the same `PATCH /repeaters/:id` as the color
   code and timeslots.
2. Outbound IPSC voice carried the color code of the source hotspot inside the
   EMB. A capture of UDP 62050 showed every outbound voice burst B–F with
   `EMB cc=1` while the SLR 5500 channel and its radios are CC 7; the radio
   therefore saw a color-code change in the middle of the call. `IPSCServer.sendToDue`
   now stamps the color code stored for the target repeater (when it is set) in
   the EMB of voice bursts B–F. Burst A has a SYNC pattern and no EMB, and data
   bursts are left alone.

**Diagnosis from this session**

The newest browser call (call 190, 06:47 UTC, Codec2 3200, 116 bursts) was
replayed from `calls.call_data` through the hub's own chain: Codec2 decode →
AMBE server encode → AMBE decode. All 342 frames decoded, the result is speech
(a pocketsphinx pass recognises words), and the AMBE server round trip is
byte-identical to the reference OpenDMR encoder, 408/408 `Good/Voice` frames.
The AMBE server is not the fault. Radio→web audio remains impossible while the
radios transmit privacy-encrypted calls (previous entry); browser→radio audio
was reaching the SLR with the wrong EMB color code.

**Files**

`apimodels/repeater.go`, `controllers/v1/repeaters/repeaters.go`, `radio_test.go`,
`models/repeater_configuration.go`, `RepeaterDetailsPage.vue`, `{en,fr}.json`,
`internal/dmr/servers/ipsc/server.go`, `internal/dmr/servers/ipsc/colorcode_test.go`,
`internal/dmr/hub/repeater_cache.go`.

**Tests executed**

- `go test ./internal/http/api/controllers/v1/repeaters -run TestPATCHRepeater` (pass)
- `go test ./internal/dmr/servers/ipsc -run 'TestWithColorCode|TestTranslate|TestBuildVoice'` (pass)
- `go test ./internal/dmr/servers/ipsc -run 'TestEgressCarriesTheRepeatersColorCode'` (pass):
  a burst B with EMB CC 1 sent through the egress translator of a repeater stored
  with CC 7 leaves as an IPSC voice packet with EMB CC 7
- frontend `npm run test:unit` (793/793), `npm run build` (vue-tsc + Vite, pass)
- `go vet` on the touched backend packages and `CGO_ENABLED=0 go build ./...` (pass)
- AMBE server check: 408 frames encoded/decoded from espeak speech, no errors,
frames identical to `/opt/opendmr/dmr_codec`
- browser call replay: 342 frames, AMBE encode errors 0

**Results and limitations**

The binary was installed to `/usr/local/bin/DMRHub` and `dmrhub.service`
restarted; the SLR re-registered (`IPSC peer registered peerID=13000203`).
A `tcpdump` on `ens160`, UDP 62050, captured live browser calls after the
restart (`/tmp/ipsc-live.pcap`, 402 outbound voice packets). Every voice burst
B–F carries EMB **CC 7** (335 packets); the 67 burst-A packets carry 0, which is
correct because burst A has a SYNC pattern and no EMB. The 1206 AMBE frames
unpacked cleanly and decode with 0 corrected bits; the decoded audio has mean
RMS 3107, max 25704, and pocketsphinx recognises continuous speech. The human
listening check in the radio is still pending. The egress path is also covered
by `TestEgressCarriesTheRepeatersColorCode`. The new card inputs were not viewed
in a browser. `go test ./...` was not run. The operator confirmed that the
DP4401 handhelds carry an encryption key, which is why the earlier capture showed
the privacy bit set on every radio call.

**Remaining work**

- Confirm by ear that the radio now plays the browser audio (the capture proves
  the AMBE and the color code are right).
- Disable Privacy/Enhanced Privacy and remove the encryption key from the
  DP4401 channels in CPS so radio→web audio can be decoded.

**Commit hash**

Pending (not committed in this entry).

---

## 2026-12-09 15:25 UTC — Diagnosis — PAGE: privacy bit confirmed set on 13000203 (no code change)

The questions from the previous entry are answered. A 15-minute capture of UDP
62050 (`/tmp/ipsc-privacy.pcap`, 1170 packets) caught five voice calls from
172.21.11.155. Every inbound user packet had IPSC call-info octet 17 bit 7
(private) clear, but the Full LC of every Voice LC Header was
`00 10 48 ff ff ff c6 5d 43 0d 93 db`: FLCO 0 group voice, FID 0x10 Motorola,
**Service Options 0x48**, destination 16777215, source 13000003. Decoding 0x48
with `layer3.DecodeServiceOptions` gives `privacy=true` (and `broadcast=true`),
so the radios really are transmitting with privacy/encryption enabled. The
SLR also sends one PI Header (burst type 0) per call, but its proprietary
values are not the deciding field.

A tentative change that dropped PI headers whose IPSC call-info bit was clear
was reverted: it broke `TestTranslateToMMDVMKeepsCapturedLC` and
`TestTranslateToIPSCDataCarriesPayload`, and the voice LC header would still
mark the transcoder encrypted. The working tree is clean and no code changed
in this entry.

**Remaining work**

- Disable Privacy/Encryption (including Enhanced Privacy) in CPS on the
  channel the handhelds use; DMRHub does not decrypt.
- If privacy must stay, the web radio cannot play that traffic by design.

---

## 2026-12-09 14:10 UTC — IPSC-006 — Edit a repeater's color code and timeslots

**Summary**

The Radio Configuration card showed empty frequencies, `0W`, color code `0`
and no timeslots row for IPSC repeaters with an internally allocated 8-digit
ID. Those fields are filled from RadioID.net at enrollment, and an internal
ID has no directory entry, so they stay at zero; IPSC itself carries no color
code or timeslot count, so the repeater never supplies them either. An owner
or an admin can now enter the color code (0–15) and the timeslots (0–4) from
the card with `PATCH /repeaters/:id`. The color code is not decoration: the
hub stamps outbound voice for that repeater (prompts, store-and-forward) with
the stored value, so an SLR configured for color code 7 was being sent color
code 0.

**Investigation note (no code change):** every voice call from repeater
`13000203` is stored with `sub_kind = encrypted`, while calls from the MMDVM
hotspot are not. `CallTracker` sets `encrypted` only for a `FrameDataSync`
burst whose data type is `DataTypePIHeader` (0), i.e. a PI Header sent by the
repeater itself; DMRHub does not derive it from the color code or the
configuration. A PI Header means the repeater is declaring the call as
privacy/encrypted, which is why the web radio has no audio to decode. The
fix is on the repeater/radio side (CPS privacy setting for that channel), not
in DMRHub; no capture with the service options was available in this session
to prove the bit, only the call rows.

**Files**

- `internal/http/api/apimodels/repeater.go` (`color_code`, `slots` in `RepeaterPatch`)
- `internal/http/api/controllers/v1/repeaters/repeaters.go` (validation and apply)
- `internal/http/api/controllers/v1/repeaters/radio_test.go` (new)
- `internal/db/models/repeater_configuration.go` (`MaxColorCode`, `MaxRepeaterSlots`)
- `internal/http/frontend/src/views/repeaters/RepeaterDetailsPage.vue`
- `internal/http/frontend/src/lib/i18n/locales/{en,fr}.json`

**Tests executed**

- `CGO_ENABLED=0 go test ./internal/http/api/controllers/v1/repeaters -run TestPATCHRepeaterRadioConfiguration -count=1`
- `go vet ./internal/http/api/controllers/v1/repeaters ./internal/http/api/apimodels ./internal/db/models`
- `npx vitest run src/lib/i18n/__tests__/catalog.test.ts` (3/3)
- `npx vue-tsc --noEmit`, `npm run build`, `CGO_ENABLED=0 go build -o bin/DMRHub .`

**Results**

All of the above passed. `gofmt -l` lists only the pre-existing
`authkey_session_test.go`, untouched here. The frontend was not opened in a
browser, so the new inputs are type-checked and built but not visually
inspected.

**Known limitations**

- Frequencies, TX power and location still come only from enrollment; they
  are informational for IPSC and were not made editable.
- The encrypted flag was not proven from a packet capture.

**Remaining work**

- Once radios stop sending PI Headers, verify audio playback and transcoding
  end-to-end for `13000203`.
- The commit that holds this entry was not pushed: the local clone has no
  stored GitHub credentials.

## 2026-12-09 11:25 UTC — MON-004 — MMDVM connection and authentication events

**Summary**

The MMDVM server emitted no structured monitoring events, so the Live Events
page showed IPSC traffic only. `Server` now has a `monitoring.Emitter`
(process-wide by default, replaced by tests) and records:

- `mmdvm.connection.accepted` (INFO) when a session starts to run, with the
  repeater ID and source address; this also covers a resumed session.
- `mmdvm.connection.rejected` (WARNING) when the password lookup refuses the
  login, with `unknown_repeater` or `invalid_auth_key`.
- `mmdvm.auth.succeeded` (INFO) once the config arrives after the token
  exchange, and `mmdvm.auth.failed` (WARNING, `auth_response_mismatch`) when a
  wrong token is refused.
- `mmdvm.config.accepted` and `mmdvm.config.rejected` (`unknown_repeater` when
  the repeater cannot be read, `malformed_packet` when its config does not
  parse).
- `mmdvm.connection.timeout` / `mmdvm.connection.closed` when a running
  session ends, and `mmdvm.packet.rejected` for DMRD/DMRA/DMRG packets that do
  not decode.

No event carries the password, the token or any metadata. Sending stays on the
in-memory emitter like IPSC; nothing runs on the packet path beyond the
recorder's mutex.

**Files**

- `internal/dmr/servers/mmdvm/monitoring.go` (new)
- `internal/dmr/servers/mmdvm/monitoring_internal_test.go` (new)
- `internal/dmr/servers/mmdvm/server.go`
- `internal/dmr/servers/mmdvm/session.go`
- `IMPLEMENTATION_PLAN.md`, `PROJECT_STATUS.md`

**Tests executed**

- `CGO_ENABLED=0 go test ./internal/dmr/servers/mmdvm -count=1`: pass, including
  the new accepted-login, unknown-repeater, wrong-token, undecodable-packet and
  down-naming tests.
- `go vet ./internal/dmr/servers/mmdvm`: clean.
- `gofmt`, `git diff --check`: clean.

**Known limitations**

No event for an accepted reconnect that resumes without a config exchange, and
none for call start/end or identity checks (MON-005/MON-006). The tests drive
the server through its session entry points, not a real repeater over UDP.

**Remaining work**

MON-005 (radio identity), MON-006 (calls) and MON-007 (routing) are still
`NOT_STARTED`.

**Commit**

Not committed in this session.

## 2026-12-09 11:25 UTC — MON-014 — device filters and pagination for Live Events

**Summary**

The Live Events filters covered severity, category, protocol, result and free
text but not which device an event was about, and the page always showed the
newest 500 merged events with no way to look further back.

The events API now accepts `repeater_id`, `radio_id` and `talkgroup_id`
(positive integers, 400 otherwise) and an `offset` for the newest-first match
list. `radio_id` matches `radio_id`, `source_radio_id` or
`destination_radio_id`; `matched` still counts every match, not the page. The
export shares the new filters and ignores `offset`. The page gains three
numeric inputs plus a per-page selector (50/100/200/500), Previous/Next and a
`Page x of y` indicator. Only page 1 keeps polling and merging; older pages are
snapshots, which keeps paging stable while new events arrive.

**Files**

- `internal/http/api/controllers/v1/monitoring/events.go`
- `internal/http/api/controllers/v1/monitoring/events_test.go`
- `internal/http/frontend/src/services/monitoring.ts`
- `internal/http/frontend/src/views/monitoring/LiveEventsPage.vue`
- `internal/http/frontend/src/lib/i18n/locales/{en,fr}.json`
- `internal/http/frontend/tests/unit/services/monitoring.test.ts`
- `internal/http/frontend/tests/unit/views/LiveEventsPage.test.ts`
- `IMPLEMENTATION_PLAN.md`, `PROJECT_STATUS.md`

**Tests executed**

- `CGO_ENABLED=0 go test ./internal/http/api/controllers/v1/monitoring -count=1`:
  pass (device filters, paging without overlap, out-of-range offset, export
  ignoring offset, new bad-filter cases).
- `npx vitest run tests/unit/services/monitoring.test.ts
  tests/unit/views/LiveEventsPage.test.ts --pool=forks --maxWorkers=1`: 18/18
  pass.
- `npx vue-tsc --noEmit -p tsconfig.app.json`: pass.
- `npx eslint` on the touched frontend sources and tests: clean.
- `go vet ./internal/http/api/controllers/v1/monitoring ./internal/http/api`: clean.

**Known limitations**

Older pages are not live and shift when events are evicted. The page-size
choice and filters are not saved, and filters are not in the URL. No browser
check of the new controls was run; Vitest exercises them.

**Remaining work**

Saved filters or shareable filter URLs, and virtual scrolling if the recorder
ever grows past 500 rows per page.

**Commit**

Not committed in this session.

## 2026-12-09 08:13 UTC — MON-016 — CSV and JSON export for Live Events

**Summary**

The Live Events page could show the matching events but not take a copy of
them away. MON-016 adds an admin-only `GET /api/v1/monitoring/events/export`
with `format=csv` (default) or `format=json`, an attachment filename, and the
same severity/category/protocol/result/since/q filters as the list. CSV has one
column per event field and escapes commas, quotes and newlines; JSON is the
array of events; neither adds any secret field. The page has Export CSV and
Export JSON buttons beside pause and clear, which download the current filters
and the current clear boundary.

**Files**

- `internal/http/api/controllers/v1/monitoring/events.go`
- `internal/http/api/controllers/v1/monitoring/events_test.go`
- `internal/http/api/routes.go`
- `internal/http/frontend/src/services/monitoring.ts`
- `internal/http/frontend/src/views/monitoring/LiveEventsPage.vue`
- `internal/http/frontend/tests/unit/services/monitoring.test.ts`
- `internal/http/frontend/tests/unit/views/LiveEventsPage.test.ts`
- `IMPLEMENTATION_PLAN.md`, `PROJECT_STATUS.md`

**Tests executed**

- `CGO_ENABLED=0 go test ./internal/http/api/controllers/v1/monitoring -count=1`: pass (export
  authentication, filtered rows, CSV escaping and header, JSON newest-first,
  bad format and bad filters, no password/auth-key columns).
- `npx vitest run tests/unit/services/monitoring.test.ts tests/unit/views/LiveEventsPage.test.ts
  --pool=forks --maxWorkers=1`: 15/15 pass.
- `npx eslint` on the four frontend files: clean.
- `npx vue-tsc --noEmit -p tsconfig.app.json`: pass.
- `go vet ./internal/http/api/controllers/v1/monitoring ./internal/http/api`: clean.

**Known limitations**

The export reads the in-memory recorder, so it covers what is still buffered
(the same events the page can show), not a persisted history. No browser or
Cypress check of the download was run; the Vitest page test exercises both
buttons and the service request.

**Remaining work**

None for MON-016. MON-017 still lacks reconnect and e2e checks.

**Commit**

Not committed in this session.

## 2026-12-09 07:47 UTC — ad hoc bugfix — a refused talkgroup change no longer logs the user out

**Summary**

Editing TS1/TS2 static talkgroups on repeater 13000203 redirected the browser to
`/login`. The journal showed `POST /api/v1/repeaters/13000203/talkgroups`
answering `403`, which the SPA's response interceptor treated as a dead session.
The 403 was the legitimate refusal of `linkAllowed`: talkgroup 1 is restricted
to repeaters 9000001, 9000002, 13000201 and 13000202, and 13000203 is not one of
them. Only `401` now sends the browser to `/login`; a `403` stays with the
caller's error handling, so the repeater table shows the refusal instead of
appearing to log the user out. The must-change-password `403` still goes to
Settings.

**Files**

- `internal/http/frontend/src/services/API.ts`
- `internal/http/frontend/tests/unit/views/MustChangePassword.test.ts`

**Tests executed**

- `npx vitest run tests/unit/views/MustChangePassword.test.ts --pool=forks --maxWorkers=1`: 6/6 pass.
- `npx eslint src/services/API.ts tests/unit/views/MustChangePassword.test.ts`: clean.
- `npx vue-tsc --noEmit -p tsconfig.app.json`: pass.

**Known limitations**

The installed binary at `/usr/local/bin/DMRHub` was not rebuilt or restarted, so
the fix is not in the running instance. The data cause remains: 13000203 must be
added to talkgroup 1's approved repeaters (or talkgroup 1 made open) through the
talkgroup Access settings before it can carry it.

**Remaining work**

None in the repository. Rebuild and redeploy to pick up the frontend change.

**Commit**

Not committed in this session.

## 2026-12-08 20:05 UTC — A4 — admin Live Events page over the monitoring recorder

**Summary**

The recorder had no way to be read: operators could only see the ad-hoc slog
and `connlog` lines. The Live Events page now reads it through an admin-only
REST poll:

- `GET /api/v1/monitoring/events` returns the matching recorded events newest
  first, with severity counts, the number matched and the eviction counter.
  Filters are a severity minimum, category, protocol, result, a free-text
  search over the event's facts (type, reasons, explanation, IDs, source IP)
  and an optional `since`; unknown values are rejected with `400`.
- The route requires an admin: unauthenticated callers get `401`, signed-in
  non-admins get `403`, and the page shows an admin-only message instead of an
  empty table.
- `views/monitoring/LiveEventsPage.vue` at `/monitoring/events`, linked from
  both the desktop admin dropdown and the mobile admin section, polls every
  two seconds and merges answers by event ID, newest first. It shows the real
  severity counts and matched/evicted totals, pauses polling without losing
  the rows it has, resumes with an immediate fetch, and clears only the page's
  copy (the recorder keeps the events). Loading, empty, error and retry states
  are included, and every string is keyed in English and French.

**Files**

- `internal/http/api/controllers/v1/monitoring/events.go` (new)
- `internal/http/api/controllers/v1/monitoring/events_test.go` (new)
- `internal/http/api/routes.go`
- `internal/http/frontend/src/views/monitoring/LiveEventsPage.vue` (new)
- `internal/http/frontend/src/services/monitoring.ts` (new)
- `internal/http/frontend/src/router/routes.ts`
- `internal/http/frontend/src/components/AppHeader.vue`
- `internal/http/frontend/src/lib/i18n/locales/{en,fr}.json`
- `internal/http/frontend/tests/unit/views/LiveEventsPage.test.ts` (new)
- `internal/http/frontend/tests/unit/services/monitoring.test.ts` (new)

**Tests executed**

- `go test ./internal/http/api/controllers/v1/monitoring -count=1`: pass
  (admin and non-admin authorization, 401/403, newest-first order and counts,
  severity/category/protocol/result filters, limit, since, bad filters).
- `go build ./internal/...`: pass.
- `npx vitest run tests/unit/views/LiveEventsPage.test.ts
  tests/unit/services/monitoring.test.ts --pool=forks --maxWorkers=1`: 13/13
  pass.
- `npm run build:tsc`: pass; ESLint on the touched files: clean.
- Catalog parity: 1485 keys in each locale.

**Known limitations**

- The page polls over REST; the WebSocket transport, reconnect handling and
  session expiry of MON-010 are still missing.
- Filters cover severity/category/protocol/result and text search only; there
  are no device/radio/talkgroup filters and no pagination or virtual scroll.
  The page keeps at most 500 merged events.
- Nothing is persisted: the events are the recorder's in-memory newest 1,024
  and disappear at restart. Only IPSC emits events today, so the page is quiet
  unless IPSC peers connect.
- No event detail/correlation view (MON-015) and no export (MON-016).

---

## 2026-12-08 19:20 UTC — A3 — monitoring emitter and IPSC connection/auth events

**Summary**

The monitoring model had no way to be emitted: every protocol path still wrote
text logs and per-repeater connection rows. The pipeline now starts with:

- `monitoring.Emitter`: gives an event its ID and timestamp, validates it and
  hands it to a `Sink`. Invalid events are dropped rather than stored with
  invented facts, and a nil emitter is safe to call.
- `monitoring.Recorder`: a bounded ring of the newest 1024 events with
  `Recent`, an eviction counter, and `Subscribe` channels that never block the
  protocol path (a slow reader misses events instead of stalling the server).
- `DefaultEmitter()` / `DefaultRecorder()`: one process-wide pipeline for the
  protocol servers, ready for the admin API and Live Events page.
- IPSC now records, with repeater ID and source address:
  - `ipsc.connection.accepted` on registration;
  - `ipsc.connection.rejected` with `unknown_peer` or `invalid_auth_key` when
    the key lookup fails (the not-found error now wraps `ErrUnknownPeer` so
    the reason is a fact, not a guess);
  - `ipsc.connection.timeout` (`peer_timeout`, WARNING) and
    `ipsc.connection.closed` (`peer_closed`);
  - `ipsc.auth.succeeded` for a keyed registration and `ipsc.auth.failed`
    with `auth_response_mismatch` for a packet whose signature does not match
    the key.

**Files**

- `internal/monitoring/emitter.go` (new)
- `internal/monitoring/emitter_test.go` (new)
- `internal/monitoring/event.go` (peer-closed/peer-timeout reason codes)
- `internal/dmr/servers/ipsc/server.go`
- `internal/dmr/servers/ipsc/monitoring_internal_test.go` (new)

**Tests executed**

- `go test ./internal/monitoring -count=1` and `-race`: pass.
- `go test ./internal/dmr/servers/ipsc -count=1` (full package): pass, including
  the four new tests (accepted registration plus auth success, wrong-key auth
  failure, timeout, unknown-peer rejection with source address).
- `TestAuthKeyFromEndpointLogsInIPSCSession` (HTTP key write to a real IPSC UDP
  login): pass.
- `go vet ./internal/monitoring ./internal/dmr/servers/ipsc`: clean.
- `CGO_ENABLED=0 go build`: pass.

**Known limitations**

- Only IPSC is instrumented; MMDVM, Radio ID, call, packet and routing events
  (MON-004..007) are still text logs.
- No incoming/reconnect events, no correlation IDs, and the existing
  `connlog`/slog lines remain, so a connection is described twice until
  MON-008/010 consume the events.
- The recorder is in memory only: nothing persists it, nothing exposes it over
  the API, and a restart loses it.

---

## 2026-12-08 18:55 UTC — A6 — relative times follow the interface language

**Summary**

French pages still showed English ages (`3 days ago`, `just now`) in every
table that uses `RelativeTimestamp`, in the positions lists and in the radio
position subtitle. The ages now follow the interface language:

- `RelativeTimestamp.vue` passes the date-fns French locale when the
  interface is French, re-renders on a language switch, and shows `-` for an
  unreadable time instead of an invalid-distance error.
- `formatAgo` and `formatAge` in `services/positions.ts` resolve their words
  through the catalogs (`text.timeJustNow`, `timeMinuteAgo`, `timeMinutesAgo`,
  `timeHourAgo`, `timeHoursAgo`, `timeDayAgo`, `timeDaysAgo`,
  `timeSecondsAgo`) and gained the missing singular forms.
- `RadioPositionsPage` subtitle and `LastHeard.vue` document title use keys
  (`lastReportAgo`, `noReportInTheLastDay`, `text.lastHeard`).

**Files**

- `src/components/RelativeTimestamp.vue`
- `src/services/positions.ts`
- `src/views/positions/RadioPositionsPage.vue`
- `src/views/LastHeard.vue`
- `src/lib/i18n/locales/{en,fr}.json`
- `tests/unit/components/RelativeTimestamp.test.ts` (new)
- `tests/unit/services/positions.test.ts`

**Tests executed**

- Vitest: 774/774 across 92 files, exit 0 (4 new `RelativeTimestamp` tests,
  one new French-age test; existing English assertions unchanged).
- `npm run build:tsc`, `npm run lint`, `npm run build`: pass.
- Chrome, French, against the rebuilt binary: `/lastheard` titles itself
  `Derniers appels`, `/repeaters` shows `il y a 2 heures` for the last
  connection, and `/positions` is titled `Positions` with French window
  labels; screenshot `19-repeaters-fr.png`.

**Known limitations**

The fine-grained transmission detail prose in `lib/transmissions.ts`
(`Confirmed`, SAP names, undeliverable lines) is still English.

---

## 2026-12-08 18:25 UTC — A8 — REL-002/REL-003 operator upgrade and rollback

**Summary**

Operators had no written path through an upgrade or back out of one. Two new
pages under `doc/onpc/` cover it against this fork's actual behavior:

- `upgrade.md`: what to record before an upgrade, database backups for
  SQLite (`.backup` while running, file plus WAL while stopped),
  PostgreSQL (`pg_dump -Fc`) and MySQL/MariaDB (`mysqldump
  --single-transaction`), a fresh install with `make build`, an in-place
  upgrade with the migration that runs at start and the order to verify it,
  the local Docker build-and-replace, and the `secret`/`password-salt`
  warnings.
- `rollback.md`: restore per backend (including removing a stale
  `-wal`/`-shm`, which would otherwise mix two database states), putting the
  previous binary or image back, what a restore loses (newer calls,
  messages, positions, sessions and tokens), and why there is no supported
  run of an older binary against a newer schema.

**Verification**

Documentation review plus a real SQLite backup/restore drill on the local
binary: the database (with its 4 MB WAL) was copied, the live files removed,
the copy restored, and the server restarted. Login answered 200 and the API
still reported 1 repeater, 1 user and 1 talkgroup. `GET
/api/v1/network/features` answers 200 without a session, as the upgrade
checklist assumes.

**Files**

- `doc/onpc/upgrade.md` (new)
- `doc/onpc/rollback.md` (new)

**Known limitations**

- The upgrade path is only exercised on SQLite; PostgreSQL/MySQL need Docker,
  which is not available here.
- The fork publishes no images, so the Docker section builds locally.
- Nothing links these pages from the docs index yet.

---

## 2026-12-08 18:15 UTC — A5/A7 — MAP-003 viewport, MAP-004 map UX

**Summary**

The map forgot where the operator was every time the page reloaded. It now
saves the viewport in `localStorage` (validated and zoom-clamped) on `moveend`
and restores it on the next visit, and `PositionsMap` skips its first fit when
a saved view was restored so the preference is not undone. A fresh install
still opens on the Tunisia default, and a corrupt or out-of-range value is
thrown away instead of breaking the map.

The positions page also stopped being partly English and stopped showing a
blank page while it loaded:

- New loading card while `/positions` and `/positions/radios` are in flight.
- Window buttons were hard-coded English (`24 hours`, `7 days`, `30 days`)
  and are now `24 heures`, `7 jours`, `30 jours` in French.
- Tracking and shared-radio status lines use catalog keys
  (`trackingEveryMinutes`, `aprsIsAs`, `sharedBy`, `sharedRadio`).
- The map popover shows the connection time in the operator's locale and the
  talkgroups a repeater carries, and the radio popover localizes `via <id>
  TS<slot>`. The page title is translated too.

**Files**

- `src/lib/map/viewport.ts` (new)
- `tests/unit/lib/viewport.test.ts` (new)
- `src/components/map/{BaseMap,PositionsMap}.vue`
- `src/views/positions/PositionsPage.vue`
- `tests/unit/views/PositionsPage.test.ts`
- `src/lib/i18n/locales/{en,fr}.json`

**Tests executed**

- Vitest: 769/769 across 91 files (viewport 7, PositionsPage 18), exit 0.
- `npm run build:tsc`, `npm run lint`, `npm run build`: pass.
- Chrome against the rebuilt binary at `/positions` in French: the map loads
  (one canvas, no failed tile requests), labels are French, and zooming the
  map writes `{"center":[9.5375,33.8869],"zoom":7}` to
  `dmrhub:map-viewport`; screenshot `18-positions-fr.png`.

**Known limitations**

- MAP-003 still lacks a location search: no geocoder exists in the UI.
- The saved viewport is shared by both map pages and is not scoped to a user.
- Relative times (`formatAgo`, `formatDistanceToNowStrict`) remain English.

---

## 2026-12-08 17:20 UTC — A2/A5 — IPSC-005 endpoint evidence, UI-003 dashboard

**Summary**

The key card said a manual key was saved but nothing proved a repeater could
actually log in with it. Added a test that writes the key through
`PUT /api/v1/repeaters/:id/auth-key` and then logs in on a real IPSC UDP
socket with that key, expecting `OpRegisterReply`; it passes and also shows
the endpoint never echoes a manual key.

Built the first operational dashboard (`/` became the landing page instead of
redirecting to Last Heard). It uses only the existing APIs and shows no
fabricated data:

- Admin: connected/total repeaters (counting `connected_time` against a null
  or older `disconnected_time`), users, talkgroups, and OpenBridge peers when
  the feature is on.
- Members: their own repeaters and talkgroups. Visitors: public talkgroup
  totals.
- The five most recent calls with the existing time, type and user cells.
- Loading, empty and error states, and separate errors for totals and calls.

Waits for the shell's `/users/me` answer (`userStore.loaded`) before calling
private endpoints, so the first paint is not the anonymous layout, and added
the dashboard link to both the desktop and mobile headers. All strings are
keyed in `en.json` and `fr.json` (1605 keys per locale).

**Files**

- `internal/http/api/controllers/v1/repeaters/authkey_session_test.go` (new)
- `internal/http/frontend/src/views/DashboardPage.vue` (new)
- `internal/http/frontend/tests/unit/views/DashboardPage.test.ts` (new)
- `src/router/routes.ts`, `src/components/AppHeader.vue`, `src/store/index.ts`,
  `src/App.vue`, `src/lib/i18n/locales/{en,fr}.json`

**Tests executed**

- `go test ./internal/http/api/controllers/v1/repeaters/ -run TestAuthKeyFromEndpointLogsInIPSCSession`
  (and `-count=8`): pass, log shows `IPSC peer registered peerID=13000201`.
- `go test ./internal/http/api/controllers/v1/repeaters/`: flaky in this
  environment; repeated runs fail 5-20 other tests with login 401s, and the
  same runs without the new test fail as often or more, so it is not caused
  by this change.
- `go vet ./internal/http/api/controllers/v1/repeaters/`: clean.
- Vitest `tests/unit/views/DashboardPage.test.ts`: 6/6.
- `npm run build:tsc`, `npm run lint`, `npm run build`: pass.
- Chrome against the rebuilt local binary: dashboard renders in French and
  English with real totals (`0 / 1` repeaters, 1 user, 1 talkgroup), no error
  banner; a visitor sees the public talkgroup total and no private cards;
  screenshots `15-dashboard-fr.png`, `16-dashboard-en.png` and
  `17-dashboard-anon-fr.png`.

**Known limitations**

- Live metrics, events, IPSC/MMDVM status and auth failures need the MON
  contracts; the dashboard reads on mount and on the feature-flag answer.
- PostgreSQL/MySQL still cannot be run locally (no Docker daemon), so
  features 8 and the cross-backend parts of 6/7 remain unverified.

---

## 2026-12-08 16:25 UTC — A6/A8 — I18N-003 (table leftovers), local run evidence

**Summary**

Ran the project locally and drove Chrome through it, which exposed the last
English structural strings: table headers, the type filter chips, pagination,
empty/loading states and three page headings. Fixed them, then re-ran the same
browser flow to confirm.

Local run:

- TinyGo 0.43.0 was downloaded to `/tmp` (not installed system-wide), the
  built-in plugin module was generated with `go generate`, the frontend was
  built, and `CGO_ENABLED=0 go build` produced a working binary on a fresh
  SQLite database.
- Chrome (headless, via `puppeteer-core`) created the first admin through the
  French setup page, signed in, and visited Last Heard, Settings, new
  repeater, repeater list, admin nets/messages and the approval table.

Localization fixes:

- `DataTablePagination` now uses `text.pageNumber`, `text.pageOf`,
  `text.previous` and `text.next`.
- Table headers and empty/loading texts in the Last Heard, user, repeater,
  peer, talkgroup, message and nets tables now use catalog keys; the Last
  Heard type filter chips use the new `text.*Type` keys via `TYPES[i].labelKey`.
- Fixed three untranslated page headings (`Messages`, `Nets`, admin
  `Messages`) and the setup wizard toast summaries (`common.success` /
  `common.error`), plus one leftover "Error registering repeater" literal.
- Added 44 `text.*` keys to both catalogs (1591 keys per locale).

**Files**

- `src/components/ui/data-table/DataTablePagination.vue`
- `src/components/{LastHeardTable,MessageTable,PeerTable,RepeaterTable,TalkgroupTable,TypeFilter,UserTable}.vue`
- `src/lib/{lastHeardColumns.ts,transmissions.ts}`
- `src/views/{messages/MessagesPage,admin/MessagesPage,admin/NetsPage,nets/NetsPage}.vue`
- `src/views/{repeaters/NewRepeaterPage,setup/InitialUserPage,talkgroups/TalkgroupDetailsPage,users/UserDetailsPage}.vue`
- `src/lib/i18n/locales/{en,fr}.json`, `PROJECT_STATUS.md`

**Tests executed**

- `npm run build:tsc` — clean
- `npm run lint` — clean
- `npx vitest run --no-file-parallelism --pool=forks --maxWorkers=1` — 754/754 across 89 files
- `npm run build` — pass; `CGO_ENABLED=0 go build` — pass (117 MB binary)
- Chrome run against the local binary: French setup, login failure toast
  (`Échec de l'authentification.`), language switch `fr`→`en`→`fr` with
  persistence across reload, Last Heard headers `HEURE/TS/TYPE/...`, `Page 1
  sur 1`, `Précédent/Suivant`, repeater list, admin nets and approval headers.
- API check in the browser: `POST /users/me/radio-ids {id:16777216}` answers
  `400 {error:"Enter a 7- or 8-digit DMR ID", code:"radioIDs.invalid"}`.
- `git diff --check` — clean; catalog parity — 1591 keys per locale.

**Known limitations**

- The fine-grained transmission detail lines in `lib/transmissions.ts`
  (`Confirmed`, `Unconfirmed`, `SAP` names, block/burst counts and the
  undeliverable-repeater prose) are still English; they only appear once calls
  exist.
- Module-level column headers are evaluated when the table is built, so a live
  language switch updates them after the next table refresh or reload.
- The local binary used generated plugin assets; `make build` itself was not
  run and the artifact is not committed.
- This checkout's Go module cache had a corrupted `ugorji/go/codec@v1.3.2`
  file, which blocked `go build`; it was re-downloaded and `go mod verify`
  passes.

**Remaining work**

- Translate the transmission detail prose and the undeliverable lines.
- Extend I18N-006 codes to the remaining controllers.

**Commit hash**

Pending (this entry is committed with the change and tracking updates).

---

## 2026-12-08 14:24 UTC — A6 — I18N-006 (backend error codes, first slice)

**Summary**

Started I18N-006. API error responses can now carry a stable `code` and
optional `params` beside the English `error` message, and the frontend shows
the message from the `apiErrors.<code>` catalog entry in the active language.
A code is a contract: rewording the English copy never changes it. Errors
without a code keep their server message, so older endpoints behave exactly
as before.

- Added `apimodels.Error` / `apimodels.NewError` and the code constants.
- Coded the login handler (invalid body, missing identifier, backoff, suspended,
  not approved, wrong password), the repeater auth-key endpoint, repeater
  password rotation, repeater enrollment validation, and the radio-ID
  add/remove paths. Parameterized messages carry `params` (`id`, `quota`).
- Added `src/lib/i18n/apiErrors.ts` and taught `errorText` in
  `services/settings.ts` to prefer the localized code, then the server text,
  then the caller's fallback.
- Added 29 `apiErrors.*` keys to both catalogs (1547 keys per locale).
- Fixed a double response in `POSTLogin`: a malformed body wrote a 400 error
  and then fell through to the final 401, producing two JSON bodies. It now
  returns after the 400.

**Files**

- Added `internal/http/api/apimodels/errors.go`
- Modified `controllers/v1/auth/auth.go`, `controllers/v1/repeaters/authkey.go`,
  `controllers/v1/repeaters/repeaters.go`, `controllers/v1/users/settings.go`
- Added `internal/http/frontend/src/lib/i18n/apiErrors.ts` and its test
- Modified `src/services/settings.ts`, `src/lib/i18n/locales/{en,fr}.json`
- Added code tests to `auth_test.go`, `authkey_test.go`, `settings_test.go`
- Updated `PROJECT_STATUS.md`, `IMPLEMENTATION_PLAN.md`

**Tests executed**

- `CGO_ENABLED=0 go test ./internal/http/api/apimodels/ ./internal/http/api/controllers/v1/repeaters/` — pass
- `CGO_ENABLED=0 go test ./internal/http/api/controllers/v1/users/ -skip 'TestRadioIDChecksTurnOnAndOffOneByOne|TestRegistrationModes'` — pass
- `CGO_ENABLED=0 go test ./internal/http/api/controllers/v1/auth/ -parallel 1` — pass except the two pre-existing failures `TestLoginBackoffRefusesAnAccountAfterTenFailures` and `TestExpiredLinkDoesNotVerify`
- `go vet` on apimodels, auth, repeaters, users — clean
- `npx vitest run --no-file-parallelism` — 754/754 pass across 89 files
- `npm run build:tsc` — clean (one retry after a host SIGSEGV)
- `npm run lint` — clean
- `npm run build` — pass
- `git diff --check` — clean
- Catalog parity — 1547 keys per locale, no missing referenced keys

**Known limitations**

- Only the login, repeater auth-key/rotation/enrollment and radio-ID paths are
  coded. The users, registration, peers, nets, talkgroups, plugins, settings,
  TOTP and positions controllers still answer with English-only messages and
  are the remaining I18N-006 work.
- The auth package is flaky under its default parallelism (synctest + argon2
  timing floor); the two failures above reproduce on the untouched baseline.
  `TestRadioIDChecksTurnOnAndOffOneByOne` and `TestRegistrationModes` also fail
  on the baseline in this environment.
- No browser spot review of the French error messages.

**Remaining work**

- Extend the codes to the remaining controllers, then move I18N-006 to
  `TESTED` after a browser spot review.

**Commit hash**

Pending (this entry is committed with the change and tracking updates).

---

## 2026-12-08 13:36 UTC — A6 — I18N-003 (setup menus)

**Summary**

Localized the setup menu and its helpers: the 287 strings in
`src/lib/setupMenu.ts` now use `tr(...)` keys, including dynamic validation and
help sentences, hang-time help, IP-list warnings, seconds/minutes/hours/days
formatting, and duplex/simplex mode labels. Also keyed the setup wizard and
admin setup page toasts/errors, setting notes and source chips, modem port/test
widgets, prompt-list and transcoding aria labels, and the setting labels,
source text and value formatting in `setupState.ts` / `modem.ts`.

- Added keys to both catalogs; `en` and `fr` now hold 1389 `text` keys each in
  step. English values preserve the previous copy, so English-asserting tests
  still pass.
- Resolved three key collisions with explicit names: `offMode`,
  `openbridgePeersTitle`, `peerSingular`.
- Added the missing `tgListFile` key referenced by the enroll client steps.

**Files**

- `src/lib/setupMenu.ts`, `src/lib/setupState.ts`, `src/lib/modem.ts`
- `src/components/setup/SettingNote.vue`
- `src/components/setup/menu/{ModemPortSelect,ModemTest,PromptList,SetupField,SetupMenu,SourceChips,TranscodingTab}.vue`
- `src/views/SetupWizard.vue`, `src/views/admin/SetupPage.vue`
- `src/lib/i18n/locales/{en,fr}.json`
- `PROJECT_STATUS.md`, `IMPLEMENTATION_PLAN.md`

**Tests executed**

- `npx vitest run --no-file-parallelism` — 748/748 pass across 88 files
- `npm run build:tsc` — clean
- `npm run lint` — clean
- `npm run build` — pass
- `git diff --check` — clean
- Catalog parity check — 1389 keys per locale, no missing referenced keys

**Known limitations**

- No browser spot review of the French setup pages yet; I18N-003 is `TESTED`,
  not `VERIFIED`.
- Backend-facing validation messages remain English (I18N-006).
- Parallel Vitest jsdom workers and repeated `vue-tsc`/build runs intermittently
  crash with SIGSEGV on this host; the full suite was run sequentially and the
  production build re-run to get reliable results.
- Module-level strings built at import (for example `TABS` labels) do not
  change on a live language switch; they are correct after a reload.

**Remaining work**

- Browser spot review of the French setup menus and wizard.
- Translate backend validation messages under I18N-006.

**Commit hash**

`a201ab2f`.

---

## 2026-12-07 23:05 UTC — A6 — I18N-003 (repeater pages)

**Summary**

Localized the remaining repeater-page literals: connection status, reset and
auth-key dialogs, last-heard table states, codec labels, the connect page
title/lead/live status and rotation error, local-group labels, and filter/toast
text. The connect page now builds its sentences from catalog keys with named
parameters instead of string concatenation.

- Added 32 `text.*` keys to both catalogs (902 each, in step).
- English values preserve the previous copy, so English-asserting tests pass.

**Files**

- `src/views/repeaters/RepeaterDetailsPage.vue`, `RepeaterConnectPage.vue`
- `src/views/repeaters/RepeatersPage.vue`, `LocalGroupPage.vue`, `NewRepeaterPage.vue`
- `src/lib/i18n/locales/{en,fr}.json`
- `PROJECT_STATUS.md`, `IMPLEMENTATION_PLAN.md`

**Tests executed**

- `npm run test:unit` — 748/748 pass across 88 files
- `npm run lint` — clean
- `npm run build:tsc` — clean
- `npm run build` — pass
- `git diff --check` — clean

**Known limitations**

- Setup menus and a few setup/script literals remain English, so I18N-003 stays
  `PARTIALLY_IMPLEMENTED`.
- No browser visual review of the French repeater pages.
- Module-level document titles (`tr(...)` at import) do not update on a live
  language switch; they are correct after reload.

**Remaining work**

- Finish setup menus and the remaining setup/script literals, then run the
  completeness and spot review for I18N-003.

**Commit hash**

`a8b6b87e`.

---

## 2026-12-07 21:58 UTC — A6 — I18N-003 (enroll prose and step tables)

**Summary**

Finished the enroll slice of I18N-003: the client and peer step tables now take
their headers and field labels from the catalogs, and the remaining English
connective prose in the Pi-Star, WPSD, DMRGateway and DroidStar instructions is
keyed. The three software names that must match the client application
(`Connect`, `TX`, and protocol/config values) stay literal.

- Added 71 `text.*` keys to both catalogs (870 each, in step).
- Rewrote `ClientSteps.vue`, `DroidStarSteps.vue`, `PeerSteps.vue` and the one
  literal on `RepeaterConnectPage.vue`.
- English values equal the previous literals, so existing tests that assert
  English copy still pass.

**Files**

- `src/components/enroll/ClientSteps.vue`, `DroidStarSteps.vue`
- `src/components/peer/PeerSteps.vue`
- `src/views/repeaters/RepeaterConnectPage.vue`
- `src/lib/i18n/locales/{en,fr}.json`
- `PROJECT_STATUS.md`, `IMPLEMENTATION_PLAN.md`

**Tests executed**

- `npm run test:unit` — 748/748 pass across 88 files
- `npm run lint` — clean
- `npm run build:tsc` — clean
- `npm run build` — pass
- `git diff --check` — clean

**Known limitations**

- Setup menus, repeater-detail tables and a few script-defined table literals
  remain English, so I18N-003 stays `PARTIALLY_IMPLEMENTED`.
- Field names that mirror third-party software (Pi-Star, WPSD, DMRGateway,
  DroidStar) are translated for the French UI but will not match the English
  labels inside those programs.
- No browser visual review of the French pages.

**Remaining work**

- Finish setup menus, repeater-detail tables and script-defined table labels,
  then run the completeness and spot review for I18N-003.

**Commit hash**

`ee75d981`.

---

## 2026-12-07 21:55 UTC — A2 — IPSC-004 (key preservation through restart/upgrade)

**Summary**

Closed the restart/upgrade gap in IPSC-004. A new SQLite test writes a manual
IPSC key, closes the pool, reopens the same file through `db.MakeDB` (which
runs the migration set again, as an upgrade does), and reads the key back
unchanged. The audit now records the upgrade and rollback position: no
migration touches `repeaters.password`, so a binary rollback needs no database
change and must never regenerate a key.

**Files**

- Added `TestAnAuthKeySurvivesRestartAndMigration` to
  `internal/db/models/repeater_password_test.go`.
- Added an "Upgrade and rollback" note to `doc/onpc/technical-audit.md`.
- Updated `PROJECT_STATUS.md` row 7 and `IMPLEMENTATION_PLAN.md` IPSC-004.

**Tests executed**

- `CGO_ENABLED=0 go test ./internal/db/models/ -run TestAnAuthKeySurvivesRestartAndMigration -v` — pass
- `CGO_ENABLED=0 go test ./internal/db/models/` — pass
- `go vet ./internal/db/models/` — clean
- `gofmt -l` on the touched test — clean

**Known limitations**

- Only SQLite was exercised; PostgreSQL/MySQL restart evidence remains with
  row 8 and the Docker-backed integration suite.

**Remaining work**

- Run the restart/upgrade case against PostgreSQL and MySQL in CI or a Docker
  environment before marking the database-compatibility row complete.

**Commit hash**

Pending (this entry is committed with the test and tracking updates).

---

## 2026-12-07 21:50 UTC — A2 — IPSC-005 (7/8-digit peer key authentication)

**Summary**

Covered the last open behaviour of IPSC-005 at the IPSC server: 7-digit and
8-digit repeater IDs authenticate with the key stored in
`repeaters.password`, and an 8-digit peer that signs with a different key is
ignored and never registers. This exercises the real `lookupPeerAuthKey`
database path, not a stubbed key function.

**Files**

- Added `internal/dmr/servers/ipsc/radioid_test.go`.
- Updated `PROJECT_STATUS.md` feature row 6 and the last-run line.
- Updated `IMPLEMENTATION_PLAN.md` IPSC-005 status to `IMPLEMENTED`.

**Tests executed**

- `CGO_ENABLED=0 go test ./internal/dmr/servers/ipsc/ -run 'TestSevenAndEightDigitPeersAuthenticateWithStoredKey|TestEightDigitPeerWithWrongKeyIsRejected' -v` — pass
- `CGO_ENABLED=0 go test ./internal/dmr/servers/ipsc/` — pass
- `go vet ./internal/dmr/servers/ipsc/` — clean
- `gofmt -l` on the new file — clean
- `git diff --check` — clean

**Known limitations**

- The existing rotation integration tests in `internal/dmr` (`forAllBackends`)
  could not be run here: Docker/PostgreSQL is unavailable, and the backend
  list always includes Postgres. They remain the evidence gate for `TESTED`.
- `golangci-lint` is not installed in this environment.

**Remaining work**

- Run `internal/dmr` integration tests with Docker to confirm the rotation
  cases, then move IPSC-005 to `TESTED`/`VERIFIED`.
- Add a direct endpoint-to-IPSC-session test if the API-level key write is to
  be proven end to end without the database shortcut.

**Commit hash**

Pending (this entry is committed with the test and tracking updates).

---

## 2026-12-07 21:45 UTC — A6 — I18N-003 (dashboards, admin, tables)

**Summary**

Continued I18N-003 with the dashboard/admin/tables slice: page headings,
admin views, shared tables and cards now read from the catalogs. The catalogs
grew by ~800 keys and both languages stay in step.

- Translated user and admin pages: nets, messages (user and admin), positions,
  radio positions, setups, plugins, invites, approval, users, repeaters,
  talkgroups, OpenBridge peers and the Radio ID drift page.
- Translated shared tables and cards: repeater, user, talkgroup, peer, message
  and local-group tables; rules, cosysops, invites, location subscription,
  on-air code, tokens, apps, e-mail and store-forward cards.
- Localized the enroll secret placeholders (auth key, hotspot/repeater
  password) through the catalogs instead of hardcoded French, and gave the
  plugin-switch status its own `text.onStatus`/`text.offStatus` keys so `On.`
  renders unchanged in English.
- Fixed two test files that had been edited to expect French while the test
  locale is English; the tests now assert the English defaults again.
- Relaxed the catalog placeholder check to compare the distinct placeholder
  names, so a translation may mention a value once where English repeats it.

**Files**

- Modified ~85 files under `src/views`, `src/components` and
  `src/lib/enroll.ts`, plus `src/lib/i18n/locales/{en,fr}.json` and
  `src/lib/i18n/__tests__/catalog.test.ts`.

**Tests executed**

- `npm run test:unit` — 748/748 pass across 88 files
- `npm run lint` — clean
- `npm run build:tsc` — clean
- `npm run build` (vue-tsc + sitemap + Vite) — pass
- `git diff --check` — clean

**Known limitations**

- Enroll prose (ClientSteps/DroidStarSteps) still has English connective
  fragments and English field labels in the step tables, because those mirror
  the client software's own labels.
- Setup menus and repeater-detail tables keep some English literals; column
  headers and status strings in a few script-defined tables are still literal.
- No Cypress e2e or browser visual check of the French pages.

**Remaining work**

- I18N-003: finish enroll prose, setup menus, repeater-detail tables and the
  remaining script literals.
- I18N-006: map backend validation to stable keys.
- Adopt `format.ts` in views that still use literal `date-fns` patterns.

**Commit hash**

`d478627e` (implementation; this documentation update follows).

---

## 2026-12-07 21:20 UTC — A6 — I18N-003 (auth flow + settings), I18N-005

**Summary**

Continued I18N-003 by moving the whole authentication flow and the user
settings page onto the catalogs, and closed I18N-005 with locale-aware
formatting helpers and automated catalog checks.

- Translated the login-adjacent flow: registration (closed/invite notices and
  the registration card), forgot-password, reset-password, verify-email, and
  the OAuth consent page. Toasts and inline errors now use `common.*` and
  `auth.*` keys.
- Translated the settings page: page heading, anonymous and error states, SMS
  Storage copy and confirmation, Radio IDs table, add/remove form, and its
  validation/status messages.
- Added `src/lib/i18n/format.ts` with `formatDate`, `formatTime`,
  `formatDateTime`, `formatNumber` and `formatPercent`. Each takes an optional
  locale (defaulting to the active one) and returns invalid input unchanged.
- Added catalog tests that fail when `fr` misses a key, drops or renames an
  interpolation placeholder, or contains an empty message.
- Added formatting tests covering French/English dates, number grouping,
  percentages, active-locale defaults and invalid input.

**Files**

- Added `src/lib/i18n/format.ts`, `src/lib/i18n/__tests__/format.test.ts`,
  `src/lib/i18n/__tests__/catalog.test.ts`
- Modified `src/views/auth/{RegisterPage,ForgotPasswordPage,ResetPasswordPage,VerifyEmailPage,OAuthAuthorizePage}.vue`,
  `src/components/UserRegistrationCard.vue`,
  `src/views/users/SettingsPage.vue`,
  `src/lib/i18n/locales/{en,fr}.json`

**Tests executed**

- `npm run build:tsc` — pass
- `npm run test:unit` — 748/748 pass across 88 files
- `npm run lint` — clean
- `npm run build` (vue-tsc + sitemap + Vite) — pass
- `git diff --check` — clean

**Known limitations**

- Dashboards, admin pages, nets, messages, positions, peers and the remaining
  shared cards still render English literals.
- Vuelidate default messages ("Value is required") are not localized yet;
  only their field names are interpolated in the active language.
- OAuth scope descriptions come from the server catalog and stay English.
- No Cypress reload test and no browser visual check of the French pages.

**Remaining work**

- I18N-003: migrate dashboards, admin and remaining shared components.
- I18N-006: map backend validation to stable keys instead of English text.
- Adopt `format.ts` in views that still use `date-fns` literals.

**Commit hash**

`14e5cca1` (implementation; this documentation update follows).

---

## 2026-12-07 19:55 UTC — A6 — I18N-002 / I18N-004, first I18N-003 slice

**Summary**

Added the localization layer with `vue-i18n` 11.4.26, English and French
catalogs, and a persisted language selector. The shared shell (header, mobile
navigation, footer) and the login page are translated. The remaining views
still use English literals and migrate incrementally under I18N-003.

- Locale is read from `localStorage.locale` (the contract key), then the first
  supported browser language, then English. An explicit choice is saved and
  survives reloads; `<html lang>` follows the active locale.
- Added `LanguageSelect` to desktop and mobile navigation. It lists `English`
  and `Français` by their own names and updates the interface immediately.
- Catalogs live under `src/lib/i18n/locales/{en,fr}.json` with lower-camel key
  segments (`app.nav.lastHeard`, `auth.login.title`). English remains the
  fallback.
- French terminology uses `Répéteurs`, `Derniers appels`, `Réseaux`,
  `Administration`, `Paramètres`, while DMR identifiers such as `Talkgroups`
  and `RadioID` are preserved.

**Files**

- Added `src/lib/i18n/index.ts`, `src/lib/i18n/locale.ts`,
  `src/lib/i18n/locales/en.json`, `src/lib/i18n/locales/fr.json`
- Added `src/components/LanguageSelect.vue` and its test
- Added `tests/unit/lib/i18n.test.ts`
- Modified `main.ts`, `AppHeader.vue`, `AppFooter.vue`, `LoginPage.vue`,
  `package.json`, `package-lock.json`, and `tests/unit/setup.ts`

**Tests executed**

- `npm run build:tsc` — pass
- `npm run test:unit` — 738/738 pass
- `npm run build` (vue-tsc + Vite) — pass
- `git diff --check` — clean

**Known limitations**

- Only the shell and login page are translated; dashboards, admin pages,
  forms, dialogs, validation messages and toasts still show English.
- No Cypress reload test and no browser visual check of the selector or French
  layout.
- Dates and numbers are not yet routed through locale-aware formatters; that
  belongs to the remaining I18N-003/005 work.

**Commit hash**

`bd0ae4c072b05f30c8d95d389456be843cb6cb57` (implementation and documentation committed together).

---

## 2026-12-07 19:12 UTC — A1/A2/A3/A7 — DMR-002..005, IPSC-002/003, MAP-002, MON-001

**Summary**

Implemented the first functional slice of the ONPC fork: shared Radio ID
validation with 7/8-digit support, manual IPSC auth-key management, the Tunisia
map default, and the typed monitoring event model. No schema migration was
needed; existing `repeaters.password` storage is reused.

Radio IDs:

- Added `internal/dmrid`, the single definition of the 24-bit range, the lengths
  each role accepts, owner-prefix hotspot detection, and canonical formatting.
  Eight-digit IDs are repeaters, never hotspots; the 9-digit hotspot proxy form
  remains exempt from the 24-bit cap.
- `userdb.IsValidUserID` now accepts 7- and 8-digit subscriber IDs within
  1..16777215. Registration and add-radio paths use it.
- Repeater enrollment now classifies by explicit `kind` (`repeater`/`hotspot`)
  or infers safely: 6/8 digits are repeaters, 9 digits are hotspots, and a
  7-digit ID is a hotspot only when it carries the owner's ID. RadioID.net
  lookups remain for 6-digit directory IDs; internally allocated 7/8-digit IDs
  are accepted without a directory entry.
- The add-radio form and error text accept 8-digit IDs; the connect page treats
  8-digit MMDVM IDs as repeaters; the enrollment form can send an explicit kind.

IPSC auth key:

- Added `PUT /api/v1/repeaters/:id/auth-key` with `keep` (default), `manual`,
  and `generate`. It is owner/admin only, rejects app-token-only requests, accepts
  exactly 40 hex characters, normalizes case without changing key bytes, writes
  through `models.SetRepeaterPassword`, and ends live sessions via
  `ReloadRepeater` + `RepeaterSecretChanged`.
- Manual keys are never echoed; generated keys are returned once so the operator
  can program the repeater. Stored keys remain absent from all reads and logs.
- Added the key-management card to the repeater details page: keep is the
  default, manual input is masked, replacement requires a confirmation, and a
  generated key is shown once with a copy action.

Map:

- Added `lib/map/defaults.ts` with Tunisia `[9.5375, 33.8869]` (MapLibre
  longitude/latitude) and zoom 6; `BaseMap` uses it. No bounds or markers change.

Monitoring:

- Added `internal/monitoring` with typed `Event`, severity ordering/filtering,
  category/protocol/result enums, stable reason codes, 24-bit validation for
  on-air IDs, and JSON omission of unknown fields. Nothing emits events yet.

**Files**

- Added `internal/dmrid/dmrid.go`, `internal/dmrid/dmrid_test.go`
- Added `internal/monitoring/event.go`, `internal/monitoring/event_test.go`
- Added `internal/http/api/controllers/v1/repeaters/authkey.go`,
  `authkey_test.go`, `radioid_test.go`
- Added `internal/http/frontend/src/lib/map/defaults.ts` and its test
- Modified `internal/userdb`, repeater/users controllers, `apimodels/repeater.go`,
  `routes.go`, `enroll.ts`, `BaseMap.vue`, `SettingsPage.vue`,
  `NewRepeaterPage.vue`, `RepeaterDetailsPage.vue`, and related tests

**Tests executed**

- `go test ./internal/dmrid ./internal/monitoring ./internal/userdb` — pass
- `go test ./internal/http/api/controllers/v1/repeaters` — pass
- `go test ./internal/http/api/controllers/v1/users -skip TestRegistrationModes` — pass
- `go test ./internal/dmr/servers/ipsc` — pass
- `go vet` on the changed packages — pass
- `npm run build` (vue-tsc + vite) — pass
- `npm run test:unit` — 729/729 pass
- `git diff --check` — clean

**Known limitations**

- `TestRegistrationModes` (expired invite) fails identically on the untouched
  baseline commit; it is recorded, not fixed, and excluded from this slice's
  verification.
- No full `make build`: TinyGo is absent, so `builtin.wasm.zst` cannot be
  generated. Frontend build and all changed Go packages compile and test.
- Only SQLite was exercised. PostgreSQL/MySQL, Docker-backed integration tests,
  browser e2e, and visual inspection were not run.
- Manual keys are verified at the storage/API boundary; the existing IPSC auth
  suite passes, but no new test performs an IPSC session with a key stored via
  the new endpoint (IPSC-005).
- Seven-digit repeaters are accepted by inference; a 7-digit repeater that
  begins with its owner's ID needs the explicit `kind`, which the enrollment
  form can now send.

**Remaining work**

- DMR-006: private/group-call, Last Heard, and existing-record end-to-end matrix.
- IPSC-004/005: restart/upgrade preservation and a direct manual-key IPSC test.
- MON-002..012: instrument IPSC/MMDVM, persist, correlate, transport.
- UI, French localization, dashboard, and Live Events page.

**Commit hash**

`956584b59e1acea46f1b702194eb63a4792ef133` (implementation and documentation committed together).

---

## 2026-12-07 16:27 UTC — A0 lead architect — CORE-001 / CORE-002 / CORE-003 + coordination bootstrap

**Summary**

Completed Phase 1 (baseline audit) and Phase 2 (multi-agent coordination system) of the ONPC
specification. No product source code was modified.

Key findings:

1. The specification's upstream `DMRHub/DMRHub` is a placeholder repository with one README
   commit. The canonical source is `USA-RedDragon/DMRHub`, and the fork HEAD
   (`5e4578724dc797eec1f3a6cea9c991e46173b9fd`) is exactly that repository's `main` tip. The
   `upstream` remote was corrected to `USA-RedDragon/DMRHub`.
2. Part A is genuinely required: user IDs are limited to 7 digits
   (`internal/userdb/userdb.go:69`), repeater enrollment to 6 digits and hotspots to 7/9 digits
   (`internal/http/api/controllers/v1/repeaters/repeaters.go:68,71`). Eight-digit IDs are rejected
   today. The 24-bit protocol range is already enforced separately.
3. Part B reuses existing storage: IPSC keys are 40 hex chars in `repeaters.password`, written only
   by `models.SetRepeaterPassword`, with live-session invalidation through
   `hub.RepeaterSecretChanged`. No migration is expected.
4. Part C: a design system and light/dark themes already exist; there is no dashboard and no
   monitoring UI.
5. Part D: there is no i18n framework or catalog at all; every string is hardcoded English.
6. Part E: the map defaults to the continental US (`[-96, 38]`, zoom 3) and must use MapLibre's
   `[lng, lat]` order for Tunisia.
7. Part F: `connlog`, authenticated WebSockets, pub/sub, and retention already exist, but there is
   no unified event model, monitoring persistence, monitoring API, or Live Events page.

**Files**

- Added `AGENTS.md`
- Added `PROJECT_STATUS.md`
- Added `IMPLEMENTATION_PLAN.md`
- Added `CHANGELOG_DEV.md`
- Added `doc/onpc/technical-audit.md`
- Changed git remote `upstream` (local configuration only, not committed)

**Tests executed**

- `git ls-remote` against `DMRHub/DMRHub` and `USA-RedDragon/DMRHub`
- Repository inspection (`git log`, `git status`, `git remote -v`)
- `CGO_ENABLED=0 go build ./...` (probe only)
- `go version`, `node --version`, `npm --version`

**Results**

- Baseline commit confirmed at canonical upstream `main`; fork is not behind.
- The Go build probe failed on two missing generated embeds: `internal/http/frontend/dist` and
  `internal/plugins/builtin/builtin.wasm.zst`. This is expected before `make build`; it is **not** a
  passing build and must not be reported as one.
- No unit, integration, frontend, or migration test was run in this entry.

**Known limitations**

- No functional implementation started.
- Frontend dependencies were not installed and the SPA was not built.
- Docker-backed database integration tests were not attempted.
- Build and test baselines remain unestablished until `make build` and the suites are run.

**Remaining work**

- Begin `DMR-002` (central Radio ID contract), `MON-001` (event model), `MAP-002` (Tunisia default),
  and `UI-002` (design system/nav) per `IMPLEMENTATION_PLAN.md`.
- `A2` and `A4` wait for their frozen contracts; `A6` waits for the UI shell.

**Commit hash**

`c7dd1346` — tracking bootstrap commit containing this entry.

---

## 2026-12-10 — userdb lookup falls back to locally allocated IDs

**Task**: unblock the ONPC web radio's ID resolution (found while debugging silent audio).

**Why**: the web radio (`srv-dmrhub-radio`, Rust API) resolves every lastheard source ID
through `GET /api/v1/userdb/:id`. DMRHub only answered from the RadioID.net mirror, so
ONPC's internally allocated IDs (`13000003`, `13000000`) returned 404 and the web radio
turned them into 502 for the browser on every poll. That path failed identically for
clear and encrypted calls, which matches the report that the browser never had audio even
before privacy was added.

**What changed**: `internal/http/api/controllers/v1/userdb/userdb.go` now falls back to
`models.RadioIDOwner` when RadioID has no entry: a user's own ID or any second radio ID
they own answers 200 with that user's callsign. Unknown IDs still answer 404, invalid IDs
400, and a database failure 500. No new endpoint, no contract change; the response is the
existing `UserDBResponse` shape.

**Behaviour change**: an ID that is not in RadioID but belongs to a local user is now
reported as found instead of 404. This is deliberate: the hub hands those IDs out itself,
so it can never be correct to reject them as unknown to an external registry.

**Not addressed**: `13000000` (the network master ID used in CSBK) still answers 404
because it belongs to no user or repeater. That is accurate, not a bug.

**Tests**: `CGO_ENABLED=0 go test ./internal/http/api/controllers/v1/userdb/` — pass
(new: local user ID, owned radio ID, unknown ID, invalid ID). `go vet` on the package
clean, `gofmt` clean.

**Verified end to end**: binary built, installed, `dmrhub.service` restarted (active).
Before the fix the web radio log showed `404 User not found in RadioID database` → 502;
after it, DMRHub logs `200 GET /api/v1/userdb/13000003` and the web radio logs a single
502 only for `13000000`.

**Next**: re-test browser audio with a call from the radio; if audio still does not play,
the remaining suspect is the web radio's AMBE playback path, not the hub.

## 2026-12-10 — Enhanced Privacy: follow the embedded next-superframe MI (IPSC-007/008)

**Feature**: Motorola Enhanced Privacy audio in both directions
**Status**: `PARTIALLY_IMPLEMENTED` — code and unit tests are in, on-air verification is not.

**What changed**

- `internal/dmr/privacy/iv.go` (new): `RewindMI`, `CRC4`, `GolayEncode2412`/`GolayDecode2412`,
  `IVNibbles`, `SetIVNibble`, `EmbedIV`, `ExtractEmbeddedIV`, and a `Tracker` for the MI chain.
  The decoder verifies codewords and repairs only the overall-parity bit; anything it cannot
  trust is reported as damaged so the caller falls back on the LFSR prediction.
- `internal/dmr/hub/{codec,privacy}.go`: the stream codec collects the on-air frames of each
  superframe (`raw.VoiceSlots()`, before the rebuild), and at the last burst takes the embedded
  MI when the codewords verify, using `AdvanceMI` only as a fallback. A disagreement logs
  `Enhanced Privacy embedded MI disagreed with its prediction` with the counters.
- `internal/dmr/servers/ipsc/privacy.go`: outbound encrypted superframes now carry their
  successor's MI in the C3 bits, so a radio can verify the chain and join late.
- `internal/dmr/transcode/record.go` + two call sites: diagnostic per-call PCM recorder, enabled
  only by `DMRHUB_RECORD_AUDIO`. Remove or document before calling this done.

**Why**: a radio repeats the NEXT superframe's MI in the C3 bits of the frames it sends, and
applies the MI a superframe in advance. Our blind once-per-superframe `AdvanceMI` went out of
step the moment one superframe was missed, which is exactly what "speech-shaped but unreadable"
sounds like. Protocol facts were taken from Motorola patent EP2347540B1 and the GopherTrunk
protocol notes (`internal/radio/dmr/voice/ep.go`, `gophertrunk.org/dmr-encryption.html`); no code
was copied. Earlier conclusions in this file and in `PROJECT_STATUS.md` that the embedded MI was
"not the blocker" came from inspecting the wrong four bits and are withdrawn.

**Also settled**: `privacy.Apply` already leaves the AMBE+2 silence vector in clear while
consuming its 7 keystream bytes, so the superframe does not drift across a pause.

**Tests**: `CGO_ENABLED=0 go test ./internal/dmr/privacy/ ./internal/dmr/servers/ipsc/` pass
(3.9 s), `./internal/dmr/hub/` passes (45 s). New coverage: IV nibble round-trip, rewind,
tracker cases, and a hub test where a verified embedded MI overrides a wrong PI header.

**Verified end to end**: build `CGO_ENABLED=0 go build -o bin/DMRHub .` installed to
`/usr/local/bin/DMRHub` (12-10 13:26) and `dmrhub.service` restarted, active, browser reconnected.
The earlier binary (11:57) predated the fix, so recordings up to `radio-54.pcm` were made with
pre-fix code.

**Not verified**: no radio has been keyed up against the new build yet. Ingress and egress
intelligibility, and whether overwriting the C3 bits damages vocoder FEC on egress, are open.

**Next**: key up from `13000003` and from the browser, listen to the new `radio-*.pcm` /
`browser-*.pcm`, and read the mismatch log line if audio is still wrong.

## 2026-12-10 — Decisive finding: the software AMBE vocoder is the fault, not privacy

**Method**: took the browser recording already confirmed good (`hub-browser-2`, Codec2 path, no
AMBE involved), encoded it to AMBE and decoded it straight back with the same
`ambeserver` (`/usr/local/sbin/ambeserver`, OpenDMR/mbelib, `mbe_processAmbe2450Data`) at
`127.0.0.1:2460`, and had the user listen. **Result: not intelligible.** The same user listened to
a full offline replica of the radio path — capture from the wire, decrypt with the operator key
and MI chain, decode with that vocoder — and reported it identical to the live recording.

**Conclusion**: every radio call crosses that vocoder in both directions. It destroys clean
speech on its own, which explains the observations that the cipher could not: radio audio
unintelligible no matter what the decryption does, decrypt-vs-clear measurements barely differing,
the radio not hearing the browser, and the browser direction being fine because Codec2 never
touches AMBE.

**Ruled out, with evidence**: MI chain (live `mask=63 embedded=true corrected=0 mismatches=0` on
every superframe, and four captures); the operator key (database value equals the configured key,
compared without printing it); the RC4 construction (matches GopherTrunk's documented
implementation exactly); bit order, frame order, 56-bit vs 49-bit span, slot-level XOR and
byte-swapped MI (all tested against a real call through the vocoder, none helps).

**Status**: `PARTIALLY_IMPLEMENTED` and unchanged for privacy. The blocker is now the vocoder
service. Next: establish whether the OpenDMR encoder or the mbelib decoder half is at fault
(`/opt/opendmr`, `dmr_codec.cpp`, `opendmr.cpp`), and replace or repair it. The round-trip test is
the regression check: clean PCM in must come back intelligible.

**Scaffolding**: `/tmp/epv` (`--rt`, `--decode`, `--michain`) and the PCM recorder remain
diagnostic only. The live capture is `/tmp/live-ep.pcap`.

## 2026-12-11 14:55 UTC — EP-001 — Enhanced Privacy egress used the destination's lowest key and sent EP calls clear to keyless repeaters

**Finding**: `IPSCServer.encryptForRepeater` chose the encryption key as `keys[0]`,
the **lowest key ID the destination repeater holds**, and decrypted/encrypted by the
destination's own key list, not by the key the call used. For a repeater with no
assigned keys it returned the packet **unchanged and clear**. So an EP call headed to
a repeater with no key went out in the clear, and a repeater holding several keys got
an arbitrary one (the lowest) instead of the key its call used. On the reported setup
(hotspot 1300194 key 35, SLR 5500 13000203 with no key, DP4401 13000003 on key 35)
the SLR5500 received an EP call as clear audio, which the DP4401 could not read.

**Change**
- `internal/db/models/packet.go`: added `PrivacyKeyID uint8` (not part of the DMRD
  packet), set by the hub ingress when a PI header is parsed, and included in
  `Packet.Equal`.
- `internal/dmr/hub/privacy.go`: `decryptPrivacy` copies the header's key ID onto
  the packet as `PrivacyKeyID`, so the egress re-encrypts every hop with the key the
  call actually used instead of guessing.
- `internal/dmr/servers/ipsc/privacy.go`: `encryptForRepeater` now takes the call key
  from `PrivacyKeyID` (falling back to the destination's first key only when the hub
  never saw a header), uses that key, and reports `false` so the caller drops the copy
  when the destination does not hold that key. A repeater with no key gets a call only
  when the call itself has no privacy (`PrivacyKeyID == 0`).
- `internal/dmr/servers/ipsc/server.go`: `sendToDue` drops the packet and reports it
  undeliverable instead of writing a clear copy.
- `internal/dmr/undeliverable/undeliverable.go`: new `ReasonNoKey` ("no_key") with a
  sentence, registered in `Reasons()`, so a dropped EP copy is counted and logged.

**Tests** (all pass, `go build ./...`, `go vet ./...`, `git diff --check` clean)
- `TestEncryptForRepeaterUsesTheKeyOfTheCall`: a repeater holding keys 1 and 35 gets
  key **35**, and the voice decrypts with 35 and not with 1.
- `TestEncryptForRepeaterDropsAnEncryptedCallFromARepeaterWithoutKeys`: an EP call to
  a keyless repeater is not sent (returns `false`), so it cannot leak clear.
- `TestEncryptForRepeaterLeavesARepeaterWithoutKeys`: a **clear** call still goes to a
  keyless repeater (no regression).
- `TestDecryptPrivacyKeepsTheKeyIDOnThePacket`: the ingress carries the header's key
  ID on the packet.
- `TestEveryReasonIsAPlainSentence` updated with the new `no_key` sentence (contract
  test for the reason vocabulary, not weakened).

**Known limitations / not done**
- The EP→SLR5500→DP4401 topology still needs the SLR5500 to honour EP on its IP port;
  the pasted SLR5500 conf shows a plain IP Site Connect channel with no EP field, so
  this fix removes the clear leak and correct key selection, but the radio path still
  depends on the SLR5500 doing EP. Not re-tested on air.
- The AMBE codec fixes are `VERIFIED` by the operator on 2026-12-11 (browser↔radio
  intelligible), so they are not a blocker here; this change does not touch the codec.

**Status**: IMPLEMENTED, TESTED (unit). Not VERIFIED on air — needs a live key-up and
listening, and a decision on whether the SLR5500 IP port does EP.

**Files**: `internal/db/models/packet.go`, `internal/dmr/hub/privacy.go`,
`internal/dmr/hub/privacy_internal_test.go`, `internal/dmr/servers/ipsc/privacy.go`,
`internal/dmr/servers/ipsc/privacy_test.go`, `internal/dmr/servers/ipsc/server.go`,
`internal/dmr/undeliverable/undeliverable.go`, `internal/dmr/undeliverable/undeliverable_test.go`,
`CHANGELOG_DEV.md`.

**Next**: key up the DP4401 behind the SLR5500 with the new build and listen; if still
silent, confirm in the SLR5500 CPS whether its IP port does EP, otherwise run the DP4401
out of EP or give it a direct path.

## 2026-12-11 16:08 UTC — EP-001 follow-up — SLR 5500 was assigned the wrong key ID (1) instead of 35; fixed in the database

**Finding**: after deploying the EP-001 build, a browser call to the radios still produced
nothing. The journal showed `Encrypting an outbound call repeater=13000203 keyID=1`. Inspecting
the live database `/etc/dmrhub/DMRHub.db` (the service's own DB — `/tmp/DMRHub.db` was a stale
leftover and is not used by the service) showed `repeater_privacy_keys` had
`13000203 -> key_id 1` (value `E967B0413A`), while the DP4401 and the browser hotspot use key
ID **35**. So the hub encrypted the SLR 5500 copy with key ID 1 and the DP4401, on key 35, got
noise — the "nothing heard" symptom. The code was correct; the configuration was wrong.

**Fix**: set `13000203` to key ID **35** with the operator's key, replacing the list via the
supported `models.SetRepeaterPrivacyKeys` path (seeds the library, keeps a fallback copy).
Done with a temporary helper that read the value from an environment variable (never argv, so
it stayed out of `ps` and shell history) and printed only the key ID and length. Backed up the
live DB with SQLite `.backup` to `/root/DMRHub.db.bak2` first. Key value not printed anywhere.

**Verified**: `SELECT repeater_id,key_id,length(key) FROM repeater_privacy_keys` now shows
`1300194 -> 35` and `13000203 -> 35`, both matching the key value. DMRHub restarted and active.

**Remaining**: the SLR 5500's own IP port must still honour Enhanced Privacy for the DP4401 to
decrypt (its pasted conf shows a plain IP Site Connect channel with no EP field). Not tested on
air. No source change in this step — it is a data correction to the deployment.

**Files**: database `/etc/dmrhub/DMRHub.db` (row `repeater_privacy_keys`, repeater 13000203),
backup `/root/DMRHub.db.bak2`, temporary helper removed.

## 2026-12-11 16:16 UTC — EP-001 follow-up 2 — radio→browser was failing because the hub heard the radio on the keyless SLR 5500

**Finding**: with the key on `1300194` (browser hotspot) only, browser→radio worked but
radio→browser was silence. The journal showed, for every radio EP call,
`Enhanced Privacy call without its key, leaving it encrypted repeater=13000203 keyID=35`.
The DP4401's EP audio arrives at the hub on the SLR 5500 IPSC leg `13000203`, and the hub had
no key for that repeater, so it forwarded the ciphertext to the browser. The browser hotspot's
key did not help because decryption is per-repeater, on the leg the call **arrived** on.

**Key point**: the SLR 5500 not needing a privacy key for its own RF/EP (the radio receives
clear/EP fine) is different from the hub needing a key to decrypt what arrives on that leg and
re-send it to the browser. Those are two separate things.

**Fix**: assigned key ID 35 to `13000203` (SLR 5500) as well, via
`models.SetRepeaterPrivacyKeys`, value through an env var (never argv). The hub now has key 35
on both legs, so `decryptPrivacy` succeeds on `13000203` and the egress re-encrypts toward
`1300194`. This does **not** make the SLR 5500 do EP on air; it lets the hub decrypt the
call that arrives on that leg.

**Verified**: `SELECT repeater_id,key_id ...` shows `1300194 -> 35` and `13000203 -> 35`;
service restarted, active. **Not yet observed on air**: no radio EP call was logged in the
window after the restart, so the "has its key" flip still needs a live key-up to confirm.

**Files**: database `/etc/dmrhub/DMRHub.db` (`repeater_privacy_keys`, repeater 13000203 -> 35),
backup `/root/DMRHub.db.bak2`. Temporary helper removed. No source change in this step.

## 2026-12-11 16:22 UTC — EP-001 follow-up 3 — current state and the open question

**Observed** (live journal, key on `13000203` at the time):
- 16:14:39 `Encrypting an outbound call repeater=13000203 keyID=35` (browser→radio egress to the SLR 5500).
- 16:14:46 `Enhanced Privacy call has its key repeater=13000203 keyID=35` (radio→browser ingress from the SLR 5500).
So with the key on `13000203` the hub **decrypts radio ingress and encrypts browser egress** on that
leg — the logs look correct. Yet the operator reports browser↔radios not working with the key on,
and radio→browser working with it off. The asymmetry points at the **egress to `13000203`**: the
hub sends an EP/IPSC PI-header stream toward the SLR 5500, and whether the SLR 5500 forwards that
framing to the DP4401 is the open question (its conf shows a plain IP Site Connect channel).

**Current deployment state (keyless on the IPSC leg, per the operator's working radio→browser case)**:
`1300194` (mmdvm, browser hotspot) key 35; `9000002` (mmdvm) key 35; `13000201/13000202/13000203`
(ipsc) **no key**. DMRHub restarted, active.

**Open**: the operator reports that with the key on `13000203` browser↔radios break, and with it
off radio→browser works but browser→radio was silent earlier. One live observed call per
configuration (with the audio recorder) is needed to separate "hub bug" from "SLR 5500 does not
forward EP on its IPSC port". Not resolved by toggling keys; needs a measurement.

**Files**: `/etc/dmrhub/DMRHub.db` key assignments as above; backup `/root/DMRHub.db.bak2`.

## 2026-12-11 — EP-001: privacy delivery to a keyless SLR 5500 relay (browser hotspot holds the only key)

Feature: Enhanced Privacy across browser hotspot <-> SLR 5500 <-> DP4401
Status: IMPLEMENTED (unit-tested); on-air verification pending operator test
Completed:
- Cipher core re-verified against the published vector shared with
  mr-wolf-gb/mototrbo-arc4-service (RC4 key||MI, drop 256, 49-bit XOR,
  LFSR MI advance, PI CRC 0x9696). No change needed there.
- Bug: `PrivacyKeyID` was stamped only on the PI-header packet; the Voice LC
  Header and voice bursts egress inspects always saw 0, so an EP call was
  indistinguishable from clear at IPSC egress. The stream codec now stamps
  the call key ID on every packet of the stream (hub stamps + envelope).
- Bug: `PrivacyKeyID`/`Encrypted` were `msg:"-"` on Packet and absent from
  RawDMRPacket, so they vanished at the publish boundary. They now ride the
  envelope (regenerated msgp; field names privacy_key_id/encrypted).
- Hub ingress falls back to a key with the PI header's ID configured on ANY
  repeater when the source repeater has none, so a key held only on the
  browser hotspot (1300194) decrypts the SLR leg for the web egress.
- IPSC egress encrypts an EP copy for a keyless destination when the hub
  holds the call key anywhere (transparent relay: SLR 5500 forwards the EP
  call through its IPSC port to radios behind it); it refuses (ReasonNoKey)
  only when the hub holds that key nowhere. An EP voice burst with no call
  state is dropped rather than sent clear.
- IPSC translator now sets CallInfo privacy bit (0x80) on user packets of
  privacy calls; the SLR sees the call flagged as EP.
Missing: on-air confirmation that the SLR 5500 relays EP from its IPSC port
  to the DP4401 (2016) with no EP configured on the SLR itself.
Tests: `go build ./...`; `go vet` on hub/ipsc/models; `go test ./internal/dmr/...
  ./internal/db/models/` all pass, incl. new
  TestDecryptPrivacyFallsBackToAKeyOnAnotherRepeater,
  TestDecryptPrivacyStampsTheKeyIDOnEveryPacket,
  TestEncryptForRepeaterRelayWithoutOwnKey, and the re-scoped
  TestEncryptForRepeaterDropsAnEncryptedCallFromARepeaterWithoutKeys
  (key 36 held nowhere -> refused). `git diff --check` clean.
Blockers: none in code; live 2-direction intelligibility needs the operator
  test with key 35 on 1300194 + DP4401 only (13000203 keyless).
Next agent: watch journal for "decrypted with a key configured on another
  repeater" and "Encrypting an outbound call repeater=13000203 keyID=35"
  during the operator test; if radio still hears nothing, capture IPSC
  frames toward the SLR and check CallInfo privacy bit + PI insertion order.

## 2026-12-11 — EP-001 follow-up: encrypt browser-origin calls and strip deciphered privacy signalling

Feature: Enhanced Privacy across browser hotspot <-> SLR 5500 <-> DP4401
Status: IMPLEMENTED (unit-tested); on-air verification pending operator test
Completed:
- Browser→radio (keyless SLR relay) root cause: a clear browser TX carries no
  PI header, so the hub never stamped a key ID and IPSC egress sent it clear.
  Hub ingress now stamps the source repeater's first configured key ID on PI-
  less clear calls, so egress encrypts them for the relay/keyed radios (and
  sends clear only where no key is involved).
- Radio→browser root cause: after decrypting, the hub forwarded the PI header
  and left the LC privacy bit set. The browser has no ARC4 implementation and
  the MMDVM path has no privacy handling, so it could discard/mute the call.
  Hub now drops a deciphered PI header (hop-local signalling) and clears the
  privacy bit in forwarded Voice LC Headers/Terminators, delivering plain
  clear audio to browser/MMDVM egress; IPSC egress re-encrypts per hop.
- prepareCopy now allows the LC-header copy even before a key is known, so a
  codec-copy target is not pinned to the original LC.

Missing: on-air confirmation (browser TX encrypted+intelligible at radio;
  radio TX intelligible in browser) with key 35 on 1300194+DP4401 only and
  13000203 keyless.

Tests: `CGO_ENABLED=0 go vet ./internal/dmr/hub/ ./internal/dmr/servers/ipsc/`;
  `CGO_ENABLED=0 go test ./internal/dmr/hub/ ./internal/dmr/servers/ipsc/ ./internal/dmr/privacy/ ./internal/db/models/` all pass (incl. new
  TestDecryptPrivacyStampsAClearCallFromAKeyedSource,
  TestDecryptPrivacyStripsPIAndLCPrivacyBit). `git diff --check` clean.

Deployed: sha256 2ebbea66d0d8fa2bee7bc456cd58513e9db37f4cdec35adf712cac5bd4f690ba
  at /usr/local/bin/DMRHub; `dmrhub.service` active; UDP 62050/62031/62032 listening.

Blockers: none in code; live 2-direction intelligibility needs operator test.
Next agent: watch journal for "Encrypting an outbound call repeater=13000203
  keyID=35" on browser TX and no ReasonNoKey; confirm radio hears encrypted
  audio and browser hears radio. If browser still silent, capture IPSC frames
  toward SLR and confirm CallInfo privacy bit + PI insertion; also confirm
  DP4401/CPS key value matches hub key 35.

## 2026-12-11 — EP-001: browser→radio — one stream recovered, streams that encrypt still unheard

Feature: Enhanced Privacy across browser hotspot <-> SLR 5500 <-> DP4401
Status: IMPLEMENTED (unit-tested); on-air browser→radio still pending operator test

What works:
- Radio→browser EP verified by operator: encrypted voice from the radio is heard clear in the browser hotspot (2026-12-11, build 2ebbea66).
- Journal on build 2ebbea66 showed most browser TXs DO encrypt toward SLR 13000203 ("Encrypting an outbound call repeater=13000203 keyID=35", nostate=0).
- Stream 622365375 (1.76 s) never created egress crypto state: first burst seen at idx=5 after a browser reconnect, all 31 voice bursts dropped "no call state" + reason=no_key.

Fix this entry: `encryptForRepeater` now recovers a stamped EP burst that has no egress state — creates a fresh session (random MI), emits a PI header, encrypts from that burst; an unknown key ID is still refused. Regression test `TestEncryptForRepeaterRecoversFromAFirstVoiceBurst` (idx=5 first, decryptable; next superframe uses advanced MI; key 99 refused).
Tests: go vet (hub/ipsc) clean; go test ./internal/dmr/hub/ ./internal/dmr/servers/ipsc/ all pass. `git diff --check` clean.
Deployed: sha256 e92a730560e4b7a95755427f60749afeadafd4f25a2d82913347a2b71e3c4a82; dmrhub.service active; UDP 62050/62031/62032 listening.
Missing: on-air confirmation that browser→radio is heard on the DP4401. Streams that already encrypted (1561060092, 3471050780, 2600503219) were silent at the radio, so framing/key/SLR-relay is suspect if the recovered stream is also silent — next: capture hub->SLR IPSC frames (tcpdump or /tmp/arc4svc /v1/inspect-ipsc) and verify PI/LC/CallInfo privacy bit, or A/B test with key 35 also assigned on 13000203.
Blockers: none in code; on-air test needs the operator.
Next agent: check journal for "mid-stream burst (missing LC header)" recoveries; if the radio still hears nothing on encrypting streams, do the wire capture.

## 2026-12-11 — EP-001: match SLR wire shape for privacy signalling to 13000203

Feature: Enhanced Privacy across browser hotspot <-> SLR 5500 <-> DP4401
Status: IMPLEMENTED (unit-tested); on-air browser→radio still pending operator test

Evidence (tcpdump UDP/62050 both directions, decoded with dmrgo ipsc.DecodeUser):
- Radio TX (SLR→hub, /tmp/ipsc-ep3.pcap): SLR sends Voice LC (×2), then the PI
  header as GroupVoice/0x80 burst 0x00 Info=0x20, encrypted voice Info=0x20,
  terminator Info=0x60. CallInfo privacy bit clear on EVERY packet; privacy
  is carried only in LC ServiceOptions (0x48) and the PI header.
- Browser TX (hub→SLR, /tmp/ipsc-ep2.pcap, previous build): hub sent LC×3
  Info=0xa0, PI as GroupData/0x83 burst 0x00 Info=0xa0, voice Info=0xa0,
  terminator Info=0xe0 with LC privacy bit clear. Encrypted voice itself was
  confirmed decryptable; SLR relayed nothing intelligible to the DP4401.

Fix (`internal/dmr/servers/ipsc/translator.go`):
- PI header now leaves on the voice opcode (GroupVoice/PrivateVoice, voice
  priority 0x02) with burst byte 0x00 and the 12 PI octets as payload
  (new `buildPIHeader`), instead of the data opcode — as the SLR itself sends it.
- CallInfo privacy bit no longer set on any IPSC packet (EP included); a
  synthesized Full LC of an EP call now carries the privacy bit in its
  Service Options instead, matching the heard-LC path.

Tests: new `TestTranslateToIPSCPIPacketShape` and
`TestTranslateToIPSCSynthesizedEPHeaderKeepsPrivacyBit` in fulllc_test.go;
`TestTranslateToIPSCDataCarriesPayload` no longer expects PI on the data
opcode. `CGO_ENABLED=0 go vet ./internal/dmr/hub/ ./internal/dmr/servers/ipsc/`
clean; `go test ./internal/dmr/hub/ ./internal/dmr/servers/ipsc/ -count=1` all pass;
`git diff --check` clean.

Deployed: sha256 ff254c9eb8fe73b8ad6f4741fd40fb0d95274e41ade438fbebed06e3fec72a1b at /usr/local/bin/DMRHub; dmrhub.service active.
Handover: operator browser PTT with EP key 35, ~5 s — DP4401 must hear clear
audio. Ideally re-capture 62050 and confirm PI is now GroupVoice Info=0x20.
If still silent, remaining suspects in order: DP4401/CPS key value ≠ hub key 35
(hub-side values provably identical, radio side unverifiable from this host),
SLR not relaying EP from its IPSC port to RF, terminator-LC privacy bit
(hub terminator LC octet2 0x00 vs SLR's privacy-set — noted, not yet changed).

## 2026-12-11 EP-001 browser->radio EP colour-code/terminator fix (deployed b80748c70bfb)
Wire capture /tmp/ipsc-ep4.pcap (build ff254c9e, hub->SLR 13000203) decoded: opcode/priority/CallInfo/PI shape now match SLR, but data bursts rebuilt by encryptForRepeater carried source SlotType CC=1 (browser hotspot) vs SLR-sent CC=7 (LC trailer 00 11 vs 00 71, PI 00 10 vs 00 70); terminator LC ServiceOptions 0x00 vs SLR 0x48 (privacy clear). Voice EMB CC7 was correct. No drops in journal (Encrypting keyID=35).
Fix (internal/dmr/servers/ipsc/privacy.go): rebuilt Voice LC Header, PI header (incl. mid-stream recovery) and Terminator With LC now stamped with destination repeater color code (hub RepeaterColorCode, fallback source CC); terminator LC privacy bit set+resealed for EP calls via shared setLCPrivacy. Clear/keyless calls untouched (len(keys)==0 early return).
Test: TestEncryptForRepeaterStampsDestinationColorCode (CC1 source -> CC7 LC/PI/terminator, terminator privacy, clear terminator untouched). PASS. gofmt/vet clean; go test ./internal/dmr/hub/ ./internal/dmr/servers/ipsc/ -count=1 PASS; git diff --check clean.
Deployed sha256 b80748c70bfb9b0644cdd9366ca6a3d020ae27fce52adf41fbecc20bfd1b74a9 to /usr/local/bin/DMRHub, service active. EP-001 remains IMPLEMENTED (not VERIFIED) pending operator browser PTT EP key35 -> DP4401 on-air confirmation. If still silent with proven wire parity, remaining suspects: DP4401 CPS key value mismatch, SLR IPSC->RF EP relay setting.

## 2026-12-11 EP-001 VERIFIED (browser->radio EP now intelligible)
Operator: "now recieved with privacy good" — browser PTT with EP key 35 heard clear/intelligible on DP4401 behind SLR 13000203, on build b80748c70bfb. Captures during/after test (/tmp/ipsc-ep5.pcap) decode stCC=7 on LC/PI/terminator, PI GroupVoice burst 0x00 keyID 0x23=35, terminator LCpriv=true SO=0x40, voice EMB CC=7 — matching SLR-sent reference ep3. Radio->browser EP was already operator-confirmed clear; clear mode works both directions. EP-001 now VERIFIED both directions at build b80748c70bfb9b0644cdd9366ca6a3d020ae27fce52adf41fbecc20bfd1b74a9.

## 2026-12-11 EP-001 browser->radio intermittent regression (under investigation)
Operator after VERIFIED note: "when you capturing it worked but after not", then "no not working" during /tmp/ipsc-ep6.pcap capture. Hub up since 18:32:59 build b80748c70bfb, no restart. ep6 decode: 9+ calls all stCC=7 LC/PI/term priv=true keyID35, lengths/sequence normal; journal: every browser stream "Encrypting an outbound call keyID=35", loss=0, no drops/no_key; radio->browser EP decrypts fine in same window (streams 641423731+). One stream (3141447756) used mid-stream recovery idx=1 (LC header missed at egress) - recovery PI goes out mid-superframe, radio cannot decode audio before it, a plausible contributor for that call only. Hub-side wire for normal calls indistinguishable from the one-time-working call. VERIFIED claim downgraded: intermittent; next step operator A/B: does reload of browser hotspot / SLR restart / hub restart restore it (state vs persistent), and which PTTs are heard. Suspects narrowed to SLR/DP4401 EP state (key/MI sync requires fresh LC+PI; missed PI -> silence until next call) or RF link quality. Do not mark VERIFIED until repeated PTTs all heard.

## 2026-12-11 EP-001 intermittent: decrypted-audio check done
Operator: RX activity but silence on DP4401 for browser EP PTTs; worked once (ep5). Decrypted first ep6 call (72 bursts/216 frames, PI MI 45b4f6b2) offline with hub key35 (key read via sudo file /tmp/epkey.hex, never printed, deleted after): all ciphertext frames decrypt to distinct non-silence AMBE (0 silence frames; first clear frame b032b94f82e780 identical in structure to ep5 working call first frame b032b94f82e200 modulo C3 IV bits). So hub egress audio is real speech, not silent transcode, on silent-at-radio calls. Fault is downstream of hub IPSC egress: SLR relay / DP4401 EP sync (radio has carrier/RX but does not decrypt to audio). epi5 vs ep6 wire shape/CC/PI/CallControl sequences equivalent apart from monotonic Translator counters (working call was CallControl=1/CallSeq=0 immediately after translator creation; silent calls 10+/9+ - no causal mechanism found, noted only). Next isolation is SLR/DP4401-side (EP relay transparent? DP4401 key35 + privacy programmed per channel? try same browser EP call with DP4401 RX on already-synced channel / SLR restart A/B). EP-001 stays IMPLEMENTED.

### 2026-12-11 EP-001 CallControl seeding (build 52b200b1)

Feature: Browser-to-radio EP via SLR 5500 relay
Status: IMPLEMENTED (pending on-air retest)
Completed: IPSCTranslator now seeds nextCallControl/nextCallSeq from crypto/rand in newTranslator (CallControl >= 0x10000, previously started at 1/0 and incremented; SLR reference uses large values and CallSeq ~200). Regression test TestTranslateToIPCSeededCallControlNotSmall pins first CallControl >= 0x10000 and +1 on the next call. gofmt/vet clean; `go test ./internal/dmr/servers/ipsc/ ./internal/dmr/hub/ -count=1` pass; git diff --check clean. Deployed sha256 52b200b11eefbb7b5ec45cb6ba1a5511a200044091cf5672995a2dccce2f432a, service active.
Missing: coordinated on-air retest (multiple EP PTTs from browser heard on DP4401); capture /tmp/ipsc-ep7.pcap started 2026-12-11 ~19:0x CET for 240s.
Tests: unit tests pass; on-air EP test pending.
Blockers: none hub-side; if still silent, remaining suspects are SLR EP relay state/CPS and DP4401 EP sync (hub audio proven real speech, wire shape matches SLR reference, User.ID is configured NetworkID, SSRC 0 is MOTOTRBO-correct).
Next agent: decode ep7 CallControl/CallSeq per call and correlate with operator heard/silent per PTT; mark VERIFIED only on repeated consecutive successes.

### 2026-12-11 EP-001 CallControl seeding ruled out; sub label explained

Feature: Browser-to-radio EP via SLR 5500 relay
Status: IMPLEMENTED (intermittent; one success ever)
Completed: Deployed seeding build 52b200b1; ep7 capture shows seeded CallControl (884167...) / CallSeq (29...) on hub egress, 3 LC + PI (stCC 7) + voice EMB CC7 per call, journal Encrypting loss=0, still no audio heard on DP4401 (RX activity only). CallControl hypothesis ruled out. "sub=" label explained: calltracker sets sub=encrypted only on an ingress PI-header packet (data.go DataTypePIHeader -> encrypted=true); browser sends clear AMBE with no PI, so its calls correctly show sub="" - cosmetic, not the cause.
Missing: on-air success beyond the single ep5 instance.
Tests: unit tests pass; on-air EP test still failing.
Blockers: SLR/DP4401-side EP sync/relay (hub audio proven real speech, wire matches SLR reference on opcode/Info/CC/EMB/PI-order after LC). Remaining hub-side checks: verify which key VALUE encryptForRepeater selects for SLR egress (PrivacyKeyByID fallback) equals radio-held key (values never printed; compare fingerprints only).
Next agent: fingerprint-compare the egress-selected key vs repeater_privacy_keys(1300194,35); if equal, escalate SLR/CPS checks (channel EP transparent relay, DP4401 privacy programming).

### 2026-12-11 EP-001 Motorola FID + Broadcast on EP LC rebuilds (build b99a9806)

Feature: Browser-to-radio EP via SLR 5500 relay
Status: IMPLEMENTED (pending on-air retest)
Completed: setLCPrivacy now stamps FID=H10 Motorola (LC octet 1) and, for group calls, the Broadcast SO bit, matching the SLR reference LC 00 10 48 on Voice LC Header and Terminator (previously 00 00 40 from the browser synthesized LC). Tests extended (TestEncryptForRepeaterSetsTheCallUp, TestEncryptForRepeaterStampsDestinationColorCode) pin FIDMotorola + IsBroadcast on header and terminator. gofmt/vet clean; `go test ./internal/dmr/servers/ipsc/ ./internal/dmr/hub/ -count=1` pass; git diff --check clean. Deployed sha256 b99a98060ccb93d2e51d17ea689239acec550841a0575a03f368d18178ebebbd, service active, ep8 capture started (240 s).
Missing: on-air retest - 3-4 browser EP PTTs heard on DP4401.
Tests: unit pass; on-air pending.
Blockers: if still silent, remaining delta is CPS/SLR-side (DP4401 channel privacy programming, SLR transparent EP relay).
Next agent: decode ep8 lcso (expect 00 10 48), correlate per-PTT heard/silent; VERIFIED only on repeated consecutive successes.

### 2026-12-11 EP-001 VERIFIED on air (build b99a9806)

Feature: Enhanced Privacy (EP/ARC4 key 35) browser hotspot <-> DP4401 via SLR 5500 relay
Status: VERIFIED
Completed: Operator confirmed 2026-12-11 ~19:14 CET: "now working in the 2 direction and clear" - browser->radio EP heard intelligible on DP4401 and radio->browser EP clear in browser, on build b99a98060ccb93d2e51d17ea689239acec550841a0575a03f368d18178ebebbd. ep8 capture decode confirms the fix on the wire: every hub->SLR EP call carries LC 00 10 48 (FID Motorola 0x10, SO privacy+Broadcast 0x48) on header/terminator, PI GroupVoice burst 0x00 keyID 35, stCC 7, voice EMB CC7; journal clean (Encrypting keyID=35 / decrypted keyID=35, loss=0). The decisive delta was the Motorola FID + Broadcast bit in setLCPrivacy; CallControl seeding (previous build) was ruled out and retained as SLR-matching hygiene.
Missing: none for EP-001 scope.
Tests: `go test ./internal/dmr/servers/ipsc/ ./internal/dmr/hub/ -count=1` pass incl. FID/Broadcast assertions; gofmt/vet/git diff --check clean; ep8 wire decode; operator on-air confirmation both directions.
Blockers: none.
Next agent: none for EP-001; keep c3 MI/terminator/FID behaviours covered by tests.
