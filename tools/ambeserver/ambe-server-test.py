#!/usr/bin/env python3
"""Conformance test for ambeserver against DMRHub's AMBE client sequence.

Mirrors the exact request order of dmrgo's dvsi.New(NoReset=true) and then
decodes a real AMBE+2 prompt file and encodes the PCM back.
"""

import math
import socket
import struct
import sys

PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 2460
AMBE_FILE = sys.argv[2] if len(sys.argv) > 2 else "/tmp/digit0.ambe"

TYPE_CONTROL, TYPE_CHANNEL, TYPE_SPEECH = 0x00, 0x01, 0x02


def packet(ptype, fields):
    body = bytes([0x61, 0, 0, ptype]) + bytes(fields)
    length = len(fields) + 2
    body = bytearray(body)
    body[1] = length >> 8
    body[2] = length & 0xFF
    body.append(0x2F)
    check = 0
    for b in body[1:]:
        check ^= b
    body.append(check)
    return bytes(body)


def parse(data):
    assert data[0] == 0x61, "not a packet: %r" % data[:8]
    length = (data[1] << 8) | data[2]
    ptype = data[3]
    fields = data[4:4 + length]
    assert 4 + length <= len(data), "packet runs past the datagram"
    assert fields[-2] == 0x2F, "no parity field"
    check = 0
    for b in data[1:4 + length - 1]:
        check ^= b
    assert fields[-1] == check, "bad parity byte"
    return ptype, fields[:-2]


sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
sock.settimeout(3)
sock.connect(("127.0.0.1", PORT))


def call(ptype, fields):
    sock.send(packet(ptype, fields))
    return parse(sock.recv(2048))


def expect(name, ptype, fields, want_type, want_prefix):
    got_type, got = call(ptype, fields)
    assert got_type == want_type, f"{name}: type {got_type} != {want_type}"
    assert got[:len(want_prefix)] == want_prefix, \
        f"{name}: fields {got.hex()} do not start with {want_prefix.hex()}"
    print(f"ok   {name}: {got.hex()}")
    return got


# The handshake of dvsi.New, in the order and with the fields it sends.
expect("parity mode on", TYPE_CONTROL, b"\x3f\x01", TYPE_CONTROL, b"\x3f\x00")
prod = call(TYPE_CONTROL, b"\x30\x31")
assert prod[0] == TYPE_CONTROL
text = prod[1]
assert text[0] == 0x30, text.hex()
end = text.index(0, 1)
print("ok   product:", text[1:end].decode())
assert text[end + 1] == 0x31, text.hex()
end2 = text.index(0, end + 2)
print("ok   version:", text[end + 2:end2].decode())
rate = bytes([0x0A, 0x04, 0x31, 0x07, 0x54, 0x24, 0x00,
              0x00, 0x00, 0x00, 0x00, 0x6F, 0x48, 0x0B, 0x03])
expect("DMR rate + init", TYPE_CONTROL, rate, TYPE_CONTROL, b"\x0a\x00\x0b\x00")
expect("speech format", TYPE_CONTROL, b"\x16\x00\x01", TYPE_CONTROL, b"\x16\x00")
expect("DCMODE clear", TYPE_CONTROL, b"\x06\x00\x00", TYPE_CONTROL, b"\x06\x00")

frames = open(AMBE_FILE, "rb").read()
assert len(frames) % 9 == 0
frames = [frames[i:i + 9] for i in range(0, len(frames), 9)]
print("decode", len(frames), "frames of", AMBE_FILE)

pcm = []
for i, slot in enumerate(frames):
    ptype, fields = call(TYPE_CHANNEL, bytes([0x01, 72]) + slot)
    assert ptype == TYPE_SPEECH, f"frame {i}: type {ptype}"
    assert fields[0] == 0x00 and fields[1] == 160, fields[:4].hex()
    assert len(fields) == 2 + 320 + 3, f"frame {i}: {len(fields)} bytes"
    assert fields[322] == 0x02, "no CMODE field"
    flags = (fields[323] << 8) | fields[324]
    assert flags & 0x0002, f"frame {i}: voice not active, flags 0x{flags:04x}"
    samples = struct.unpack(">160h", fields[2:322])
    pcm.extend(samples)

rms = math.sqrt(sum(x * x for x in pcm) / len(pcm))
peak = max(abs(x) for x in pcm)
assert rms > 500, f"decoded audio is silent (rms {rms:.0f})"
print(f"ok   decoded {len(pcm)} samples, rms {rms:.0f}, peak {peak}")

print("encode", len(pcm) // 160, "frames back")
out = []
for i in range(len(pcm) // 160):
    chunk = pcm[i * 160:(i + 1) * 160]
    ptype, fields = call(TYPE_SPEECH,
                         bytes([0x00, 160]) + struct.pack(">160h", *chunk))
    assert ptype == TYPE_CHANNEL, f"frame {i}: type {ptype}"
    assert fields[0] == 0x01 and fields[1] == 72, fields[:4].hex()
    assert len(fields) == 11, f"frame {i}: {len(fields)} bytes"
    out.append(fields[2:])

assert any(any(f) for f in out), "encoder returned all-zero frames"
rms2 = math.sqrt(sum(x * x for x in pcm) / len(pcm))
print(f"ok   encoded {len(out)} frames")

# A lost frame repeats the last frame twice, then comfort noise.
print("decode 2 more frames, then 4 lost frames")
for slot in frames[-2:]:
    call(TYPE_CHANNEL, bytes([0x01, 72]) + slot)
for i in range(4):
    ptype, fields = call(TYPE_CHANNEL, b"\x02\x00\x04")
    assert ptype == TYPE_SPEECH, f"lost {i}: type {ptype}"
    flags = (fields[323] << 8) | fields[324]
    if i < 2:
        assert flags == 0x0022, f"lost {i}: flags 0x{flags:04x} != 0x0022"
    else:
        assert flags == 0x0020, f"lost {i}: flags 0x{flags:04x} != 0x0020"
print("ok   lost frames: 2 repeats, then comfort noise")

# A product query still answers after the traffic (the client's resync).
expect("resync query", TYPE_CONTROL, b"\x30", TYPE_CONTROL, b"\x30A")
print("PASS")
