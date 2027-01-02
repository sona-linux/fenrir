// Fenrir console screen reader.
// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later
//
// This program is free software: you can redistribute it and/or modify it
// under the terms of the GNU General Public License as published by the Free
// Software Foundation, either version 3 of the License, or (at your option)
// any later version.
//
// This program is distributed in the hope that it will be useful, but WITHOUT
// ANY WARRANTY; without even the implied warranty of MERCHANTABILITY or
// FITNESS FOR A PARTICULAR PURPOSE. See the GNU General Public License for
// more details.
//
// You should have received a copy of the GNU General Public License along with
// this program. If not, see <https://www.gnu.org/licenses/gpl-3.0.html>.

//go:build linux && cgo

package terminal

/*
#include "native.h"
*/
import "C"

import (
	"fmt"
	"unsafe"

	"git.stormux.org/storm/fenrir/internal/screen"
)

type Emulator struct {
	native     *C.VTerm
	rows, cols int
	margins    marginTracker
}

func loadVTerm() error {
	switch C.terminal_vterm_load() {
	case 1:
		return fmt.Errorf("X11 terminal mode (-x) requires libvterm.so.0; the library could not be loaded")
	case 2:
		return fmt.Errorf("X11 terminal mode (-x) requires a compatible libvterm.so.0; required symbols are missing")
	}
	return nil
}

func newEmulator(rows, cols int) (*Emulator, error) {
	if !validSize(rows, cols) {
		return nil, fmt.Errorf("unsupported terminal geometry %dx%d", cols, rows)
	}
	if err := loadVTerm(); err != nil {
		return nil, err
	}
	vt := C.terminal_vterm(C.int(rows), C.int(cols))
	if vt == nil {
		return nil, fmt.Errorf("allocate terminal emulator")
	}
	return &Emulator{native: vt, rows: rows, cols: cols}, nil
}

func (e *Emulator) close() { C.terminal_vterm_free(e.native) }

// feed sends output to libvterm, which ignores insert and delete character
// (ICH and DCH) on rows outside the scroll region. xterm obeys them there, and
// programs such as GNU Screen edit an input line below the region with them.
// Lift the region around each one so the snapshot matches the real terminal.
func (e *Emulator) feed(bytes []byte) {
	start := 0
	for i, value := range bytes {
		edit := e.margins.next(value)
		if edit == "" {
			continue
		}
		e.write(bytes[start:i])
		start = i + 1
		var x, y C.int
		C.terminal_cursor(e.native, &x, &y)
		// libvterm already holds the sequence up to its final byte, perhaps
		// from an earlier read. CAN drops it. Setting a region homes the
		// cursor, so put it back each time.
		cursor := fmt.Sprintf("\x1b[%d;%dH", int(y)+1, int(x)+1)
		e.write([]byte("\x18\x1b[r" + cursor + edit + "\x1b[" + e.margins.region + "r" + cursor))
	}
	e.write(bytes[start:])
}

func (e *Emulator) write(bytes []byte) {
	if len(bytes) == 0 {
		return
	}
	C.terminal_vterm_input(e.native, (*C.char)(unsafe.Pointer(&bytes[0])), C.size_t(len(bytes)))
	// The outer terminal answers queries. Discard duplicate emulator replies.
	var discard [4096]byte
	for C.terminal_vterm_output(e.native, (*C.char)(unsafe.Pointer(&discard[0])), C.size_t(len(discard))) > 0 {
	}
}

func (e *Emulator) resize(rows, cols int) {
	C.terminal_vterm_resize(e.native, C.int(rows), C.int(cols))
	e.rows, e.cols = rows, cols
}

func (e *Emulator) snapshot(active, lock bool) screen.Snapshot {
	snapshot := screen.Snapshot{Terminal: 1, Active: active, NumLock: lock, Rows: e.rows, Cols: e.cols, Cells: make([]rune, e.rows*e.cols)}
	snapshot.Generation = uint64(C.terminal_generation(e.native))
	snapshot.Attributes = make([]screen.Attribute, len(snapshot.Cells))
	var x, y C.int
	C.terminal_cells(e.native, (*C.uint32_t)(unsafe.Pointer(&snapshot.Cells[0])), (*C.TerminalAttribute)(unsafe.Pointer(&snapshot.Attributes[0])), C.int(len(snapshot.Cells)), &x, &y)
	snapshot.X, snapshot.Y = min(int(x), e.cols-1), min(int(y), e.rows-1)
	return snapshot
}
