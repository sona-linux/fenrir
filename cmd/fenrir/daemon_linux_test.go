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
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Runs only in private subprocesses: no console, speech or keyboard devices.
func TestDaemonProcess(t *testing.T) {
	if os.Getenv(daemonStatusEnv) != "3" {
		return
	}
	os.Unsetenv(daemonStatusEnv)
	statusFile := os.NewFile(3, "daemon startup")
	mode := os.Args[len(os.Args)-2]
	recordPath := os.Args[len(os.Args)-1]
	switch mode {
	case "failure":
		os.Exit(run_daemon_child([]string{"--unknown"}, os.Stdout, statusFile))
	case "crash":
		os.Exit(17)
	case "ready":
		ctx, stop := termination_context()
		defer stop()
		sessionID, _, err := syscall.Syscall(syscall.SYS_GETSID, 0, 0, 0)
		if err != 0 || int(sessionID) != os.Getpid() || syscall.Getpgrp() != os.Getpid() {
			os.Exit(18)
		}
		if tty, err := os.Open("/dev/tty"); err == nil {
			tty.Close()
			os.Exit(19)
		}
		for _, fd := range []string{"0", "1", "2"} {
			target, err := os.Readlink("/proc/self/fd/" + fd)
			if err != nil || target != os.DevNull {
				os.Exit(20)
			}
		}
		cwd, _ := os.Getwd()
		record := fmt.Sprintf("%d\n%s\n%s", os.Getpid(), cwd, os.Getenv("FENRIR_DAEMON_TEST_VALUE"))
		if err := os.WriteFile(recordPath, []byte(record), 0600); err != nil {
			os.Exit(21)
		}
		json.NewEncoder(statusFile).Encode(daemonStatus{})
		statusFile.Close()
		select {
		case <-ctx.Done():
		case <-time.After(10 * time.Second):
		}
		os.Exit(0)
	}
	os.Exit(22)
}

func TestDaemonDetachesAndReportsReadiness(t *testing.T) {
	root := t.TempDir()
	t.Setenv("FENRIR_DAEMON_TEST_VALUE", "preserved")
	recordPath := filepath.Join(root, "child")
	child := exec.Command(os.Args[0], "-test.run=^TestDaemonProcess$", "--", "ready", recordPath)
	child.Dir = root
	var stderr bytes.Buffer
	if status := launch_daemon(child, &stderr); status != 0 {
		t.Fatal(status, stderr.String())
	}
	record, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	// Release invalidates child.Process.Pid. Read the child's own recorded PID
	// and reject process-group/broadcast values before any signal or wait.
	var pid int
	if _, err := fmt.Sscanf(string(record), "%d", &pid); err != nil || pid <= 1 {
		t.Fatal("invalid private child PID", pid, err)
	}
	privateChild, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	defer privateChild.Release()
	reaped := false
	defer func() {
		if !reaped {
			privateChild.Kill()
			syscall.Wait4(pid, nil, 0, nil)
		}
	}()
	if string(record) != fmt.Sprintf("%d\n%s\npreserved", pid, root) {
		t.Fatal("detached child lost working directory or environment", string(record))
	}
	if err := privateChild.Signal(syscall.Signal(0)); err != nil {
		t.Fatal("launcher did not return while child was running", err)
	}
	// The existing termination handler must still shut down a detached reader.
	if err := privateChild.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	var status syscall.WaitStatus
	waited, err := syscall.Wait4(pid, &status, 0, nil)
	reaped = waited == pid
	if err != nil || !status.Exited() || status.ExitStatus() != 0 {
		t.Fatal("detached child did not handle SIGTERM", status, err)
	}
}

func TestDaemonStartupFailuresReturnToLauncher(t *testing.T) {
	for _, mode := range []string{"failure", "crash", "missing-executable"} {
		t.Run(mode, func(t *testing.T) {
			child := exec.Command(os.Args[0], "-test.run=^TestDaemonProcess$", "--", mode, "unused")
			wantCode, wantText := 1, "daemon startup:"
			if mode == "failure" {
				wantCode, wantText = 2, "flag provided but not defined"
			}
			if mode == "missing-executable" {
				child = exec.Command(filepath.Join(t.TempDir(), "missing"))
				wantText = "start daemon:"
			}
			var stderr bytes.Buffer
			if code := launch_daemon(child, &stderr); code != wantCode || !strings.Contains(stderr.String(), wantText) {
				t.Fatal(code, stderr.String())
			}
		})
	}
}
