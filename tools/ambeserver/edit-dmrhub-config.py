#!/usr/bin/env python3
"""Add dmr.transcoding.ambe-servers to /etc/dmrhub/config.yaml.

Idempotent: does nothing when the key already exists. Keeps a timestamped
backup next to the file and preserves its mode.
"""

import os
import shutil
import sys
import time

PATH = "/etc/dmrhub/config.yaml"
NEEDLE = "  disable-radio-id-validation: true\n"
BLOCK = """  # AMBE transcoding between Codec2 (browser radios) and AMBE (Motorola
  # radios). The software AMBEserver runs on the loopback interface; see
  # /usr/local/share/doc/ambeserver/README.onpc.md. calls: 1 is the one
  # vocoder channel it has.
  transcoding:
    ambe-servers:
      - address: "127.0.0.1:2460"
        calls: 1
"""

text = open(PATH, encoding="utf-8").read()
if "ambe-servers:" in text:
    print("already present, nothing to do")
    sys.exit(0)
if NEEDLE not in text:
    print("cannot find the anchor line", file=sys.stderr)
    sys.exit(1)

backup = "%s.bak-%s" % (PATH, time.strftime("%Y%m%d-%H%M%S"))
shutil.copy2(PATH, backup)
mode = os.stat(PATH).st_mode & 0o777
text = text.replace(NEEDLE, NEEDLE + BLOCK, 1)
with open(PATH, "w", encoding="utf-8") as f:
    f.write(text)
os.chmod(PATH, mode)
print("backup", backup)
print("added dmr.transcoding.ambe-servers")
