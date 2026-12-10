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

package privacy

import "math/bits"

// Enhanced Privacy also carries the Message Indicator of the NEXT superframe
// in the speech bursts themselves, so that a radio which missed the Privacy
// Indicator header can still join: each of the 18 frames of a superframe
// donates a 4-bit nibble, taken from the four C3 bits that are not protected
// by the vocoder's own error correction, and the nibbles of bursts A to C and
// D to F form three extended Golay(24,12) codewords whose 36 data bits are
// the 32-bit MI and a 4-bit check.
//
// The construction is described in Motorola patent EP2347540B1 and in the
// protocol notes of the GopherTrunk project; it is implemented here from
// those descriptions.

// superframeFrames is the number of speech frames in a superframe, three per
// burst over six bursts.
const (
	superframeFrames    = 18
	framesPerBurst      = 3
	burstsPerSuperframe = superframeFrames / framesPerBurst
)

// rewindSteps is the number of LFSR steps between two superframes.
const rewindSteps = 32

// RewindMI returns the Message Indicator of the superframe before mi. The
// LFSR of AdvanceMI is a bijection on its 32-bit state, so the bit it shifted
// out is recovered from the bits the taps moved to: with taps at 3 and 1,
// which become 4 and 2 after a step, b31 = l[0] ^ l[2] ^ l[4].
func RewindMI(mi uint32) uint32 {
	l := mi
	for range rewindSteps {
		b31 := (l ^ (l >> 2) ^ (l >> 4)) & 1
		l = (l >> 1) | (b31 << 31)
	}
	return l
}

// CRC4 is the 4-bit check over the 32-bit embedded MI: polynomial x^4+x+1,
// a zero initial state, and the result inverted.
func CRC4(mi uint32) uint8 {
	var crc uint8
	for i := 31; i >= 0; i-- {
		feedback := (crc>>3)&1 ^ uint8((mi>>uint(i))&1) //nolint:gosec
		crc = (crc << 1) & 0xF
		if feedback != 0 {
			crc ^= 0x3
		}
	}
	return crc ^ 0xF
}

// golayGen is the generator polynomial of the Golay(23,12) code,
// x^11 + x^10 + x^6 + x^5 + x^4 + x^2 + 1.
const golayGen = 0xC75

// GolayEncode2412 returns the extended Golay(24,12) codeword of data, laid out
// as data, then parity, and then an overall even parity bit.
func GolayEncode2412(data uint16) uint32 {
	// Multiply by x^11 and take the remainder modulo the generator, one shift
	// at a time.
	var rem uint32 = uint32(data) << 11
	for i := 22; i >= 11; i-- {
		if rem&(1<<uint(i)) != 0 {
			rem ^= golayGen << uint(i-11)
		}
	}
	cw := uint32(data)<<12 | (rem&0xFFF)<<1
	if bits.OnesCount32(cw)%2 != 0 {
		cw |= 1
	}
	return cw
}

// syndrome returns the remainder of cw modulo the Golay generator.
func syndrome(cw uint32) uint32 {
	rem := cw
	for i := 22; i >= 11; i-- {
		if rem&(1<<uint(i)) != 0 {
			rem ^= golayGen << uint(i-11)
		}
	}
	return rem & 0x7FF
}

// GolayDecode2412 decodes an extended Golay(24,12) codeword and reports how
// many bits it repaired, or -1 when it cannot. The single-bit case it only
// repairs when the bad bit is the overall parity, which is the one damage a
// receiver can trust without a correction table; anything else is reported as
// damaged so that the caller falls back on its own prediction.
func GolayDecode2412(cw uint32) (uint16, int) {
	cw &= 0xFFFFFF
	if syndrome(uint32(cw>>1)) != 0 {
		return uint16(cw >> 12), -1 //nolint:gosec
	}
	if bits.OnesCount32(cw)%2 == 0 {
		return uint16(cw >> 12), 0 //nolint:gosec
	}
	return uint16(cw >> 12), 1 //nolint:gosec
}

// ivNibble returns the 4-bit fragment a 72-bit on-air frame carries, from the
// bits that the vocoder's error correction does not cover.
func ivNibble(frame [9]byte) uint8 {
	get := func(bit int) uint8 { return (frame[bit/8] >> uint(7-bit%8)) & 1 }
	return get(71)<<3 | get(67)<<2 | get(63)<<1 | get(59)
}

// setIVNibble writes a 4-bit fragment into the C3 bits of a 72-bit on-air
// frame, the bits the vocoder's error correction does not cover.
func setIVNibble(frame *[9]byte, nib uint8) {
	set := func(bit int, v uint8) {
		if v&1 != 0 {
			frame[bit/8] |= 1 << uint(7-bit%8)
		} else {
			frame[bit/8] &^= 1 << uint(7-bit%8)
		}
	}
	set(71, nib>>3)
	set(67, nib>>2)
	set(63, nib>>1)
	set(59, nib)
}

// IVNibbles returns the four-bit fragment that each of the 18 frames of a
// superframe carries for the Message Indicator iv, in burst order. The
// fragments are the 32 bits of iv, its 4-bit CRC and their extended Golay
// parity, so that any six consecutive bursts form three complete codewords.
func IVNibbles(iv uint32) [superframeFrames]uint8 {
	var out [superframeFrames]uint8
	data36 := uint64(iv)<<4 | uint64(CRC4(iv))
	for j := range 3 {
		data := uint16(data36>>uint(24-12*j)) & 0xFFF
		cw := GolayEncode2412(data)
		nib := [burstsPerSuperframe]uint8{
			uint8(cw >> 20 & 0xF), uint8(cw >> 16 & 0xF), uint8(cw >> 12 & 0xF),
			uint8(cw >> 8 & 0xF), uint8(cw >> 4 & 0xF), uint8(cw & 0xF),
		}
		for b := range burstsPerSuperframe {
			out[b*framesPerBurst+j] = nib[b]
		}
	}
	return out
}

// SetIVNibble writes the fragment that frame carries for iv into its C3
// bits. It is setIVNibble made importable for the egress path, which has one
// burst in hand at a time.
func SetIVNibble(frame *[9]byte, nib uint8) { setIVNibble(frame, nib) }

// ExtractEmbeddedIV reassembles the Message Indicator that the frames of a
// superframe carry. The value is the NEXT superframe's MI. ok is false when
// the codewords do not verify, and corrected reports how many bits had to be
// repaired.
func ExtractEmbeddedIV(frames [superframeFrames][9]byte) (iv uint32, corrected int, ok bool) {
	var frag [burstsPerSuperframe][framesPerBurst]uint8
	for b := range burstsPerSuperframe {
		for k := range framesPerBurst {
			frag[b][k] = ivNibble(frames[b*framesPerBurst+k])
		}
	}
	var data36 uint64
	for j := range 3 {
		data := uint32(frag[0][j])<<8 | uint32(frag[1][j])<<4 | uint32(frag[2][j])
		parity := uint32(frag[3][j])<<8 | uint32(frag[4][j])<<4 | uint32(frag[5][j])
		got, fixes := GolayDecode2412(data<<12 | parity)
		if fixes < 0 {
			return 0, corrected, false
		}
		corrected += fixes
		data36 = data36<<12 | uint64(got)
	}
	iv = uint32(data36 >> 4)
	if CRC4(iv) != uint8(data36&0xF) {
		return 0, corrected, false
	}
	return iv, corrected, true
}

// EmbedIV writes iv and its Golay parity into the frames of a superframe, as
// a radio does after encrypting them.
func EmbedIV(frames *[superframeFrames][9]byte, iv uint32) {
	nibs := IVNibbles(iv)
	for i := range frames {
		setIVNibble(&frames[i], nibs[i])
	}
}

// Tracker follows the Message Indicator of a call across its superframes. The
// Privacy Indicator header names the first superframe's MI; every superframe
// then carries the next one, and the LFSR fills in when that is damaged.
type Tracker struct {
	known bool
	next  uint32
	// Mismatches counts superframes whose verified embedded MI disagreed with
	// the prediction, which is what a wrong advance rule or a missed
	// superframe looks like.
	Mismatches int
	// Predicted counts superframes decrypted on the prediction alone.
	Predicted int
}

// SetHeaderMI seeds the tracker from a Privacy Indicator header.
func (t *Tracker) SetHeaderMI(mi uint32) {
	t.known = true
	t.next = mi
}

// Known reports whether the tracker holds an MI.
func (t *Tracker) Known() bool { return t.known }

// NextMI returns the MI the tracker predicts for the next superframe.
func (t *Tracker) NextMI() (uint32, bool) { return t.next, t.known }

// Reset forgets the chain.
func (t *Tracker) Reset() {
	t.known = false
	t.next = 0
}

// Next returns the MI of the superframe being decrypted, given the MI that
// superframe embeds, and advances the prediction. The embedded MI names the
// NEXT superframe, so the current one always decrypts with what was already
// known for it.
func (t *Tracker) Next(embedded uint32, embeddedOK bool, corrected int) (uint32, bool) {
	var mi uint32
	switch {
	case !t.known && embeddedOK:
		// Late entry: the embedded MI names the next superframe.
		mi = RewindMI(embedded)
		t.next = embedded
	case !t.known:
		return 0, false
	case embeddedOK && embedded == AdvanceMI(t.next):
		mi = t.next
		t.next = embedded
	case embeddedOK && corrected == 0:
		// Clean but unexpected: a superframe was missed, so re-derive.
		t.Mismatches++
		mi = RewindMI(embedded)
		t.next = embedded
	case embeddedOK:
		t.Mismatches++
		mi = t.next
		t.Predicted++
		t.next = AdvanceMI(mi)
	default:
		mi = t.next
		t.Predicted++
		t.next = AdvanceMI(mi)
	}
	t.known = true
	return mi, true
}
