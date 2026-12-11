#!/bin/sh
# Build and install the software AMBEserver for DMRHub on srv-dmrhub.
#
# The vocoder is OpenDMR (GPL-2.0): its decoder is mbelib-neo, its encoder
# is OP25's MBEEncoder. The complete source is vendored under
# third_party/opendmr, pinned to the commit deployed on 2026-12-04 and
# carrying the ONPC AMBE slot fixes. It is built from that copy, so a build
# never depends on a network clone or a tree under /opt.
# See third_party/opendmr/README.onpc.md.
#
# Run as root on srv-dmrhub:  sh tools/ambeserver/build.sh
set -eu

HERE=$(cd "$(dirname "$0")" && pwd)
SRC=$(cd "$HERE/../../third_party/opendmr" && pwd)
WORK=$(mktemp -d /tmp/opendmr-build.XXXXXX)
trap 'rm -rf "$WORK"' EXIT INT TERM

if [ "$(id -u)" != "0" ]; then
	echo "run this as root" >&2
	exit 1
fi

if [ ! -f "$SRC/opendmr.cpp" ] || [ ! -f "$SRC/Makefile" ]; then
	echo "vendored OpenDMR source missing under $SRC" >&2
	exit 1
fi

export DEBIAN_FRONTEND=noninteractive
if ! command -v gcc >/dev/null || ! command -v g++ >/dev/null; then
	apt-get update -qq
	apt-get install -y -qq build-essential
fi

# Build out of tree: the checked-in source stays untouched and no object or
# library file can be committed by accident.
cp -a "$SRC"/. "$WORK"/
make -C "$WORK"

gcc -O2 -Wall -Wextra -I"$WORK" -c "$HERE/ambe-server.c" -o "$WORK/ambe-server.o"
g++ "$WORK/ambe-server.o" "$WORK/libopendmr.a" -lm -o "$WORK/ambeserver"

id -u ambeserver >/dev/null 2>&1 || \
	useradd --system --no-create-home --home-dir /nonexistent \
	--shell /usr/sbin/nologin ambeserver
install -o root -g root -m 0755 "$WORK/ambeserver" /usr/local/sbin/ambeserver
install -d -o root -g root -m 0755 /usr/local/share/doc/ambeserver
install -o root -g root -m 0644 "$SRC/README.md" \
	/usr/local/share/doc/ambeserver/README.md
install -o root -g root -m 0644 "$SRC/README.onpc.md" \
	/usr/local/share/doc/ambeserver/README.onpc.md
install -o root -g root -m 0644 "$SRC/LICENSE" \
	/usr/local/share/doc/ambeserver/LICENSE
install -o root -g root -m 0644 "$SRC/decoder/CREDITS" \
	/usr/local/share/doc/ambeserver/CREDITS-decoder
install -o root -g root -m 0644 "$SRC/encoder/CREDITS" \
	/usr/local/share/doc/ambeserver/CREDITS-encoder
install -o root -g root -m 0644 "$HERE/ambeserver.service" \
	/etc/systemd/system/ambeserver.service
systemctl daemon-reload
systemctl enable ambeserver >/dev/null
systemctl restart ambeserver
sleep 1
systemctl is-active ambeserver
echo "installed: $(/usr/local/sbin/ambeserver -h | head -1)"
