# OpenDMR (vendored)

This directory is the OpenDMR AMBE+2 vocoder library used by the separate
`ambeserver` daemon in `tools/ambeserver`. It is third-party code, not part of
DMRHub.

| Item | Value |
| --- | --- |
| Upstream | https://github.com/MW0MWZ/OpenDMR |
| Pinned commit | `d28164b39ba4d91ad5948ff22707937f8944f70f` |
| Vendored | 2026-12-11 |
| Licence | GNU General Public License version 2 (`LICENSE`) |
| Decoder | mbelib-neo (`decoder/CREDITS`) |
| Encoder | OP25's MBEEncoder (`encoder/CREDITS`) |

The upstream repository was no longer reachable when this copy was taken, so
the complete buildable source lives here instead of being fetched by
`tools/ambeserver/build.sh`.

## ONPC changes

`opendmr.cpp` differs from the pinned commit: a DMR on-air vocoder slot is
decoded and encoded as 72 bits with the ETSI frame FEC (Golay(24,12) A,
PN-scrambled Golay(23,12) B, 25 raw C bits, interleaved), and the 49
information bits use the AMBE+2 channel order (A:12, B:12, C:25). The fixes
and their evidence are in `CHANGELOG_DEV.md` under IPSC-007, 2026-12-11.

## Licence and build

OpenDMR is GPL-2.0. It is built into a separate `ambeserver` executable that
DMRHub reaches over a loopback UDP socket; it is not linked into the DMRHub
binary. Keep `LICENSE`, `decoder/CREDITS` and `encoder/CREDITS` with any copy
of this directory or of the `ambeserver` binary.

`tools/ambeserver/build.sh` copies this directory to a temporary build tree,
runs `make` there, links `ambe-server.c` against the resulting
`libopendmr.a`, installs the daemon and these documents, and restarts
`ambeserver.service`. It needs no network access and does not modify this
directory.
