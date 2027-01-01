// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package screen

import (
	"fmt"
	"strconv"
	"strings"
)

// Region uses inclusive screen-cell coordinates, independently of text width
// in bytes. ToLineEnd follows the current right edge when the terminal resizes.
// Other coordinates stay fixed and are clipped only while reading/filtering.
type Region struct {
	Left      int  `toml:"left"`
	Top       int  `toml:"top"`
	Right     int  `toml:"right"`
	Bottom    int  `toml:"bottom"`
	ToLineEnd bool `toml:"to_line_end"`
}

// ReadingRegions is a terminal-independent profile snapshot. Live region keys
// are the numbered slots 1 through 10, including gaps left by cleared slots.
type ReadingRegions struct {
	Window *Region           `toml:"window,omitempty"`
	Live   map[string]Region `toml:"live,omitempty"`
}

func (r *ReadingRegions) Validate() error {
	if r == nil {
		return nil
	}
	valid := func(region Region) bool {
		return min(region.Left, region.Top, region.Right, region.Bottom) >= 0 &&
			region.Bottom >= region.Top && (region.ToLineEnd || region.Right >= region.Left)
	}
	if r.Window != nil && !valid(*r.Window) {
		return fmt.Errorf("invalid reading window coordinates")
	}
	for slot, region := range r.Live {
		number, err := strconv.Atoi(slot)
		if err != nil || number < 1 || number > 10 || strconv.Itoa(number) != slot {
			return fmt.Errorf("live region slot must be between 1 and 10")
		}
		if !valid(region) {
			return fmt.Errorf("invalid live region %s coordinates", slot)
		}
	}
	return nil
}

func (r Region) RightEdge(cols int) int {
	if r.ToLineEnd {
		return cols - 1
	}
	return min(r.Right, cols-1)
}

func (r Region) Contains(x, y, cols int) bool {
	return x >= r.Left && x <= r.RightEdge(cols) && y >= r.Top && y <= r.Bottom
}

func (r Region) Text(s Snapshot) string {
	right := r.RightEdge(s.Cols)
	if r.Left > right || r.Top >= s.Rows {
		return ""
	}
	var lines []string
	for row := r.Top; row <= min(r.Bottom, s.Rows-1); row++ {
		lines = append(lines, strings.TrimRight(string(s.Line(row)[r.Left:right+1]), " \x00"))
	}
	return strings.Join(lines, "\n")
}
