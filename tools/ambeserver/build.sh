#!/bin/sh
# Build and install the software AMBEserver for DMRHub on srv-dmrhub.
#
# The vocoder is OpenDMR (GPL-2.0): its decoder is mbelib-neo, its encoder
# is OP25's MBEEncoder. The commit below is the one deployed on
# 2026-12-04 and tested with DMRHub. See docs/software-ambe.md.
#
# Run as root on srv-dmrhub:  sh tools/ambeserver/build.sh
set -eu

OPENDMR_REPO=https://github.com/MW0MWZ/OpenDMR
OPENDMR_COMMIT=d28164b39ba4d91ad5948ff22707937f8944f70f
SRC=/opt/opendmr
HERE=$(cd "$(dirname "$0")" && pwd)

if [ "$(id -u)" != "0" ]; then
	echo "run this as root" >&2
	exit 1
fi

export DEBIAN_FRONTEND=noninteractive
command -v gcc >/dev/null && command -v g++ >/dev/null || \
	apt-get update -qq && apt-get install -y -qq build-essential

if [ ! -d "$SRC" ]; then
	git clone -q "$OPENDMR_REPO" "$SRC"
	git -C "$SRC" checkout -q "$OPENDMR_COMMIT"
fi
# Re-pin only when asked, so a patched tree is not fetched over. The deployed
# tree is already at the pinned commit.
if [ "${OPENDMR_REPIN:-0}" = "1" ]; then
	git -C "$SRC" fetch -q origin
	git -C "$SRC" checkout -q "$OPENDMR_COMMIT"
fi
# Our codec fix: DMR on-air vocoder frames carry the 49 AMBE+2 information
# bits with the ETSI frame FEC (Golay(24,12) + PN-scrambled Golay(23,12) +
# 25 raw bits, interleaved into 72 bits). DMRHub writes the AMBE server's
# 72-bit reply straight to the air, so both the decoder and the encoder must
# use that layout. Upstream's hand-rolled mapping and raw-bit encoder do not.
# Keep the corrected source next to this script.
cp "$HERE/opendmr.cpp" "$SRC/opendmr.cpp"
make -C "$SRC" clean >/dev/null 2>&1 || true
make -C "$SRC"

gcc -O2 -Wall -Wextra -I"$SRC" -c "$HERE/ambe-server.c" -o /tmp/ambe-server.o
g++ /tmp/ambe-server.o "$SRC/libopendmr.a" -lm -o /tmp/ambeserver
rm -f /tmp/ambe-server.o

id -u ambeserver >/dev/null 2>&1 || \
	useradd --system --no-create-home --home-dir /nonexistent \
	--shell /usr/sbin/nologin ambeserver
install -o root -g root -m 0755 /tmp/ambeserver /usr/local/sbin/ambeserver
install -o root -g root -m 0644 "$HERE/ambeserver.service" \
	/etc/systemd/system/ambeserver.service
systemctl daemon-reload
systemctl enable ambeserver >/dev/null
systemctl restart ambeserver
sleep 1
systemctl is-active ambeserver
echo "installed: $(/usr/local/sbin/ambeserver -h | head -1)"
