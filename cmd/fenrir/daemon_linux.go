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

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
)

const daemonStatusEnv = "FENRIR_DAEMON_STATUS_FD"

type daemonStatus struct {
	Code  int
	Error string
}

// Re-exec rather than forking a running Go runtime. Keep the working directory
// and environment so relative configuration paths and audio access still work.
func startDaemon(args []string, stderr io.Writer) int {
	executable, err := os.Executable()
	if err != nil {
		fmt.Fprintln(stderr, "fenrir: daemon executable:", err)
		return 1
	}
	child := exec.Command(executable, append(append([]string{}, args...), "-f")...)
	return launchDaemon(child, stderr)
}

func launchDaemon(child *exec.Cmd, stderr io.Writer) int {
	reader, writer, err := os.Pipe()
	if err != nil {
		fmt.Fprintln(stderr, "fenrir: daemon startup pipe:", err)
		return 1
	}
	defer reader.Close()
	defer writer.Close()
	child.Env = append(os.Environ(), daemonStatusEnv+"=3")
	child.ExtraFiles = []*os.File{writer}
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// Nil standard streams connect to /dev/null, releasing the launching TTY.
	if err := child.Start(); err != nil {
		fmt.Fprintln(stderr, "fenrir: start daemon:", err)
		return 1
	}
	writer.Close()
	var status daemonStatus
	if err := json.NewDecoder(reader).Decode(&status); err != nil {
		// A child that cannot report readiness must not keep input grabbed.
		// Best effort: the startup failure is what gets reported.
		_ = child.Process.Kill()
		_ = child.Wait()
		fmt.Fprintln(stderr, "fenrir: daemon startup:", err)
		return 1
	}
	if status.Code != 0 {
		// The child's reported status is authoritative; Wait only reaps it.
		_ = child.Wait()
		fmt.Fprint(stderr, status.Error)
		return status.Code
	}
	// The daemon keeps running; releasing the handle cannot change that.
	_ = child.Process.Release()
	return 0
}

func runDaemonChild(args []string, stdout io.Writer, statusFile *os.File) int {
	defer statusFile.Close()
	var diagnostics bytes.Buffer
	reported := false
	code := runWithReady(args, stdout, &diagnostics, func() error {
		if err := json.NewEncoder(statusFile).Encode(daemonStatus{}); err != nil {
			return fmt.Errorf("report daemon readiness: %w", err)
		}
		reported = true
		return statusFile.Close()
	})
	if !reported {
		// If the parent cannot read this, it reports its own startup error.
		_ = json.NewEncoder(statusFile).Encode(daemonStatus{Code: code, Error: diagnostics.String()})
	}
	return code
}
