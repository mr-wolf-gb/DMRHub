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

package transcode

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

// recordDir is where recordPCM appends the PCM it is given, or empty to
// record nothing. It is off unless the DMRHUB_RECORD_AUDIO environment
// variable names a directory, which exists so that an operator can hear what
// the transcoder actually handled while diagnosing a call.
var recordDir = os.Getenv("DMRHUB_RECORD_AUDIO")

var recordMu sync.Mutex

// recordSeq numbers the streams that are recorded, so that each call has its
// own file.
var recordSeq atomic.Uint64

// nextRecordID returns the number of the next recorded call.
func nextRecordID() uint64 { return recordSeq.Add(1) }

// recordPCM appends 8 kHz 16-bit little-endian PCM to the file of the
// direction it came from: "browser" for audio decoded from Codec2, "radio"
// for audio decoded from AMBE. Each call has its own file. It records nothing
// when recording is off.
func recordPCM(dir string, id uint64, pcm []int16) {
	if recordDir == "" || len(pcm) == 0 {
		return
	}
	buf := make([]byte, len(pcm)*2)
	for i, s := range pcm {
		binary.LittleEndian.PutUint16(buf[i*2:], uint16(s)) //nolint:gosec
	}
	recordMu.Lock()
	defer recordMu.Unlock()
	f, err := os.OpenFile(filepath.Join(recordDir, fmt.Sprintf("%s-%d.pcm", dir, id)), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(buf)
	_ = f.Close()
}
