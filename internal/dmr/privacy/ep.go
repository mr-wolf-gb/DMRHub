// SPDX-License-Identifier: AGPL-3.0-or-later
// DMRHub - Run a DMR network server in a single binary
// Copyright (C) 2023-2026 Jacob McSwain
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>.
//
// The source code is available at <https://github.com/USA-RedDragon/DMRHub>

// Package privacy implements the DMR Enhanced Privacy voice scrambler, the
// DMRA algorithm 0x21 that Motorola calls Enhanced Privacy. It is the RC4
// stream cipher keyed with the operator key followed by the 32-bit Message
// Indicator, applied to the 49-bit AMBE+2 frames of a superframe.
//
// The same routine both hides and reveals voice frames, because the cipher is
// a XOR. Nothing here recovers a key: a call is only readable when the
// operator has configured the key that the Privacy Indicator header names.
package privacy

import (
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/USA-RedDragon/dmrgo/v2/vocoder"
)

// DMRA algorithm and feature-set identifiers. Only RC4 over the DMRA feature
// set is implemented; Hytera and Kirisun privacy are different ciphers.
const (
	AlgorithmRC4        uint8 = 0x21
	FeatureSetDMRA      uint8 = 0x10
	KeyLen                    = 5                                // 40-bit key, the Enhanced Privacy size
	FramesPerSuperframe       = 18                               // 6 bursts of 3 frames
	FrameBytes                = 7                                // a 49-bit AMBE+2 frame, padded to 7 octets
	SuperframeBytes           = FramesPerSuperframe * FrameBytes // 126
	HeaderLen                 = 12                               // BPTC(196,96) block of the PI header
	crcMask                   = 0x9696
	rc4AlgorithmBits          = 0x07
	rc4AlgorithmValue         = 0x01
)

// ErrKey is an Enhanced Privacy key that is not 40 bits of hexadecimal.
var ErrKey = errors.New("privacy: a key must be 10 hexadecimal digits")

// Key is one Enhanced Privacy key, which a repeater's key list gives a name
// and an ID.
type Key struct {
	// ID is the key ID that the Privacy Indicator header carries.
	ID uint8
	// Value is the 40-bit key. It is never formatted.
	Value [KeyLen]byte
}

// ParseKey returns the key with id from hexDigits, which must be exactly 10
// hexadecimal digits in either case. The key value does not appear in the
// error.
func ParseKey(id uint8, hexDigits string) (Key, error) {
	if len(hexDigits) != 2*KeyLen {
		return Key{}, ErrKey
	}
	raw, err := hex.DecodeString(hexDigits)
	if err != nil {
		return Key{}, ErrKey
	}
	var k Key
	k.ID = id
	copy(k.Value[:], raw)
	return k, nil
}

// String returns the key as its ID, never as its value, so that a key can be
// logged and formatted without leaking it.
func (k Key) String() string { return fmt.Sprintf("privacy key %d", k.ID) }

// Equal reports whether k and other hold the same key ID and value, in
// constant time.
func (k Key) Equal(other Key) bool {
	return k.ID == other.ID && subtle.ConstantTimeCompare(k.Value[:], other.Value[:]) == 1
}

// Zero reports whether the key value is unset.
func (k Key) Zero() bool {
	for _, b := range k.Value {
		if b != 0 {
			return false
		}
	}
	return true
}

// AdvanceMI returns the Message Indicator of the next superframe. The MI
// advances once per superframe through the 32-bit LFSR x^32+x^4+x^2+1.
func AdvanceMI(mi uint32) uint32 {
	for i := 0; i < 32; i++ {
		feedback := ((mi >> 31) ^ (mi >> 3) ^ (mi >> 1)) & 1
		mi = mi<<1 | feedback
	}
	return mi
}

// Keystream returns n octets of the keystream for key and mi: RC4 keyed with
// the five key octets followed by the four MI octets, most significant first,
// with the first 256 octets of the stream discarded.
func Keystream(key Key, mi uint32, n int) []byte {
	if n <= 0 {
		return nil
	}
	var seed [KeyLen + 4]byte
	copy(seed[:], key.Value[:])
	seed[KeyLen] = byte(mi >> 24)
	seed[KeyLen+1] = byte(mi >> 16)
	seed[KeyLen+2] = byte(mi >> 8)
	seed[KeyLen+3] = byte(mi)
	return rc4(seed[:], 256, n)
}

// rc4 returns n octets of the RC4 stream after the first drop octets.
func rc4(key []byte, drop, n int) []byte {
	var s [256]byte
	for i := range s {
		s[i] = byte(i)
	}
	j := 0
	for i := 0; i < 256; i++ {
		j = (j + int(s[i]) + int(key[i%len(key)])) & 0xFF
		s[i], s[j] = s[j], s[i]
	}
	out := make([]byte, drop+n)
	i, j := 0, 0
	for k := range out {
		i = (i + 1) & 0xFF
		j = (j + int(s[i])) & 0xFF
		s[i], s[j] = s[j], s[i]
		out[k] = s[(int(s[i])+int(s[j]))&0xFF]
	}
	return out[drop:]
}

// SilenceFrame is the AMBE+2 silence vector, which radios transmit in clear
// even in a privacy call.
var SilenceFrame = vocoder.AMBEFrame{0xF8, 0x01, 0xA9, 0x9F, 0x8C, 0xE0, 0x80}

// Apply XORs the keystream onto the frames of one superframe, in place. Frames
// are in superframe order: bursts A to F, three frames each, so ks must hold
// SuperframeBytes octets from Keystream. A frame that holds the AMBE+2 silence
// vector is left in clear, as radios send it, and still uses its keystream, so
// the rest of the superframe stays aligned.
//
// Apply hides and reveals: applying it twice with the same MI restores the
// frames.
func Apply(frames []vocoder.AMBEFrame, ks []byte) {
	for i := range frames {
		off := i * FrameBytes
		if off+FrameBytes > len(ks) {
			return
		}
		if frames[i] == SilenceFrame {
			continue
		}
		for b := 0; b < 49; b++ {
			bit := (ks[off+b/8] >> (7 - uint(b)%8)) & 1
			frames[i][b/8] ^= bit << (7 - uint(b)%8)
		}
	}
}

// Header is the Privacy Indicator header that follows the Voice LC Header at
// keyup: the algorithm, its feature set, the key ID and the first Message
// Indicator of the call.
type Header struct {
	Algorithm   uint8
	FeatureSet  uint8
	KeyID       uint8
	MI          uint32
	Destination uint32
}

// ParseHeader returns the header of the BPTC(196,96) block b and whether its
// CRC is valid.
func ParseHeader(b []byte) (Header, bool) {
	if len(b) < HeaderLen {
		return Header{}, false
	}
	want := uint16(b[10])<<8 | uint16(b[11])
	if crcCCITT(b[:10])^crcMask != want {
		return Header{}, false
	}
	return Header{
		Algorithm:   b[0],
		FeatureSet:  b[1],
		KeyID:       b[2],
		MI:          uint32(b[3])<<24 | uint32(b[4])<<16 | uint32(b[5])<<8 | uint32(b[6]),
		Destination: uint32(b[7])<<16 | uint32(b[8])<<8 | uint32(b[9]),
	}, true
}

// Bytes returns the twelve octets of the header, with its CRC.
func (h Header) Bytes() [HeaderLen]byte {
	var b [HeaderLen]byte
	b[0] = h.Algorithm
	b[1] = h.FeatureSet
	b[2] = h.KeyID
	b[3] = byte(h.MI >> 24)
	b[4] = byte(h.MI >> 16)
	b[5] = byte(h.MI >> 8)
	b[6] = byte(h.MI)
	b[7] = byte(h.Destination >> 16)
	b[8] = byte(h.Destination >> 8)
	b[9] = byte(h.Destination)
	crc := crcCCITT(b[:10]) ^ crcMask
	b[10] = byte(crc >> 8)
	b[11] = byte(crc)
	return b
}

// IsRC4 reports whether the header names the DMRA RC4 algorithm, the only one
// this package implements.
func (h Header) IsRC4() bool {
	return h.FeatureSet == FeatureSetDMRA && h.Algorithm&rc4AlgorithmBits == rc4AlgorithmValue
}

// crcCCITT returns the CRC-CCITT of data with polynomial 0x1021 and an initial
// value of zero, which the PI header stores masked with crcMask.
func crcCCITT(data []byte) uint16 {
	var crc uint16
	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}
