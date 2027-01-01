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

package sound

/*
#cgo pkg-config: libpulse
#include <pulse/pulseaudio.h>
#include <stdlib.h>

static void fenrir_pulse_started(pa_stream *stream, void *result) {
    (void)stream;
    *(int *)result = 1;
}

static int fenrir_pulse_start(pa_context *context, pa_stream **stream, uint32_t rate, int *started) {
    pa_sample_spec format = { .format = PA_SAMPLE_FLOAT32NE, .rate = rate, .channels = 2 };
    pa_buffer_attr buffer = {
        .maxlength = (uint32_t)-1,
        .tlength = pa_usec_to_bytes(20000, &format),
        .prebuf = (uint32_t)-1,
        .minreq = (uint32_t)-1,
        .fragsize = (uint32_t)-1,
    };
    *stream = pa_stream_new(context, "Fenrir sound cues", &format, NULL);
    if (*stream == NULL)
        return -1;
    pa_stream_set_started_callback(*stream, fenrir_pulse_started, started);
    return pa_stream_connect_playback(*stream, NULL, &buffer, PA_STREAM_ADJUST_LATENCY, NULL, NULL);
}

static void fenrir_pulse_drain_result(pa_stream *stream, int success, void *result) {
    (void)stream;
    *(int *)result = success ? 1 : -1;
}

static pa_operation *fenrir_pulse_drain(pa_stream *stream, int *result) {
    return pa_stream_drain(stream, fenrir_pulse_drain_result, result);
}

static int fenrir_pulse_iterate(pa_mainloop *loop, int timeout_usec) {
    if (pa_mainloop_prepare(loop, timeout_usec) < 0 || pa_mainloop_poll(loop) < 0)
        return -1;
    return pa_mainloop_dispatch(loop);
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

type pulsePlayback struct {
	loop    *C.pa_mainloop
	client  *C.pa_context
	stream  *C.pa_stream
	samples []float32
}

const pulseSampleBytes = int(unsafe.Sizeof(float32(0)))
const pulseFrameBytes = 2 * pulseSampleBytes

func openPulse(s *Service, _ string) error {
	addresses := strings.Fields(Server(os.Getenv("PULSE_SERVER"), os.Getenv("SUDO_UID")))
	if len(addresses) == 0 {
		return errors.New("PULSE_SERVER has no addresses")
	}
	started := make(chan error, 1)
	s.startPlayback(nil, func() error {
		// libpulse's main loop belongs to one OS thread, including setup,
		// callbacks and cleanup.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		playback, err := startPulse(addresses)
		started <- err
		if err != nil {
			return nil
		}
		defer playback.close()
		return playback.run(s)
	}, "PulseAudio playback")
	err := <-started
	if err != nil {
		s.workers.Wait()
	}
	return err
}

func startPulse(addresses []string) (*pulsePlayback, error) {
	// Leave time for the result to reach the player's three-second watchdog.
	ctx, cancel := context.WithTimeout(context.Background(), 2750*time.Millisecond)
	defer cancel()
	// Explicitly try the next address even after a server accepts the socket
	// but rejects authentication or fails to finish the handshake.
	var failures []error
	for _, address := range addresses {
		playback, err := connectPulse(ctx, address)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", address, err))
			if ctx.Err() != nil {
				break
			}
			continue
		}
		if err := playback.start(ctx); err != nil {
			playback.close()
			return nil, fmt.Errorf("start PulseAudio playback: %w", err)
		}
		return playback, nil
	}
	return nil, fmt.Errorf("connect sound server: %w", errors.Join(failures...))
}

func connectPulse(ctx context.Context, address string) (*pulsePlayback, error) {
	name := C.CString("Fenrir sounds")
	defer C.free(unsafe.Pointer(name))
	server := C.CString(address)
	defer C.free(unsafe.Pointer(server))
	p := &pulsePlayback{loop: C.pa_mainloop_new()}
	if p.loop == nil {
		return nil, errors.New("create PulseAudio main loop")
	}
	p.client = C.pa_context_new(C.pa_mainloop_get_api(p.loop), name)
	if p.client == nil {
		p.close()
		return nil, errors.New("create PulseAudio context")
	}
	if C.pa_context_connect(p.client, server, C.PA_CONTEXT_NOAUTOSPAWN, nil) < 0 {
		err := p.failure("connect")
		p.close()
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, pcmTimeout)
	defer cancel()
	err := p.wait(ctx, nil, func() (bool, error) {
		switch state := C.pa_context_get_state(p.client); state {
		case C.PA_CONTEXT_FAILED, C.PA_CONTEXT_TERMINATED:
			return false, p.failure("connect")
		default:
			return state == C.PA_CONTEXT_READY, nil
		}
	})
	if err != nil {
		p.close()
		return nil, err
	}
	return p, nil
}

func (p *pulsePlayback) start(ctx context.Context) error {
	started := (*C.int)(C.malloc(C.sizeof_int))
	defer C.free(unsafe.Pointer(started))
	*started = 0
	result := C.fenrir_pulse_start(p.client, &p.stream, sampleRate, started)
	if p.stream != nil {
		defer C.pa_stream_set_started_callback(p.stream, nil, nil)
	}
	if result < 0 {
		return p.failure("create stream")
	}
	p.samples = make([]float32, sampleRate*2/50) // 20 ms of interleaved stereo
	// The server can create a stream before its output starts consuming audio.
	// Prime with silence and wait for the first playback event before admitting
	// a cue, including when reconnecting to a freshly started server.
	return p.wait(ctx, nil, func() (bool, error) {
		switch C.pa_stream_get_state(p.stream) {
		case C.PA_STREAM_FAILED, C.PA_STREAM_TERMINATED:
			return false, p.failure("start stream")
		case C.PA_STREAM_READY:
			if *started != 0 {
				return true, nil
			}
			count, err := p.writableSamples()
			if err != nil || count == 0 {
				return false, err
			}
			return false, p.write(p.samples[:count])
		default:
			return false, nil
		}
	})
}

func (p *pulsePlayback) close() {
	if p.client != nil {
		C.pa_context_disconnect(p.client)
		if p.stream != nil {
			C.pa_stream_unref(p.stream)
		}
		C.pa_context_unref(p.client)
	}
	C.pa_mainloop_free(p.loop)
}

func (p *pulsePlayback) failure(action string) error {
	code := C.pa_context_errno(p.client)
	if code == C.PA_OK {
		return fmt.Errorf("%s: sound server connection closed", action)
	}
	return fmt.Errorf("%s: %s", action, C.GoString(C.pa_strerror(code)))
}

func (p *pulsePlayback) iterate() error {
	// Wake promptly for protocol traffic, with a bounded idle poll so Go
	// cancellation is still observed when the server sends no events.
	if C.fenrir_pulse_iterate(p.loop, C.int(audioPeriod.Microseconds())) < 0 {
		return errors.New("PulseAudio event loop stopped")
	}
	return nil
}

func (p *pulsePlayback) wait(ctx context.Context, done <-chan struct{}, check func() (bool, error)) error {
	for {
		if ready, err := check(); ready || err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return context.Canceled
		default:
		}
		if err := p.iterate(); err != nil {
			return err
		}
	}
}

func (p *pulsePlayback) ready() bool {
	return C.pa_context_get_state(p.client) == C.PA_CONTEXT_READY &&
		C.pa_stream_get_state(p.stream) == C.PA_STREAM_READY
}

func (p *pulsePlayback) writableSamples() (int, error) {
	writable := C.pa_stream_writable_size(p.stream)
	if writable == ^C.size_t(0) {
		return 0, p.failure("query writable space")
	}
	size := int(min(writable, C.size_t(len(p.samples)*pulseSampleBytes)))
	return size / pulseFrameBytes * 2, nil
}

func (p *pulsePlayback) write(samples []float32) error {
	// With no free callback libpulse copies the Go samples during the call.
	if C.pa_stream_write(p.stream, unsafe.Pointer(&samples[0]), C.size_t(len(samples)*pulseSampleBytes), nil, 0, C.PA_SEEK_RELATIVE) < 0 {
		return p.failure("write samples")
	}
	return nil
}

func (p *pulsePlayback) run(s *Service) error {
	for {
		select {
		case <-s.done:
			return nil
		default:
		}
		if err := p.iterate(); err != nil {
			return err
		}
		if !p.ready() {
			return p.failure("stream")
		}
		count, err := p.writableSamples()
		if err != nil {
			return err
		}
		if count == 0 {
			continue
		}
		count, err = s.readSamples(p.samples[:count])
		switch {
		case errors.Is(err, errNotificationDrain):
			request := s.draining
			s.draining = nil
			if err := s.drainNotification(request, func(ctx context.Context) error {
				return p.drain(ctx, s.done)
			}); err != nil {
				return fmt.Errorf("drain notification: %w", err)
			}
		case errors.Is(err, errSoundFinished):
			ctx, cancel := context.WithTimeout(context.Background(), pcmTimeout)
			defer cancel()
			return p.drain(ctx, s.done)
		case err != nil:
			return err
		default:
			if err := p.write(p.samples[:count]); err != nil {
				return err
			}
		}
	}
}

func (p *pulsePlayback) drain(ctx context.Context, done <-chan struct{}) error {
	// Keep the callback result in native memory until the operation completes
	// or is canceled. No audio (including silence) is written during the drain.
	result := (*C.int)(C.malloc(C.sizeof_int))
	defer C.free(unsafe.Pointer(result))
	*result = 0
	operation := C.fenrir_pulse_drain(p.stream, result)
	if operation == nil {
		return p.failure("start drain")
	}
	defer C.pa_operation_unref(operation)
	defer C.pa_operation_cancel(operation)
	return p.wait(ctx, done, func() (bool, error) {
		if !p.ready() || *result < 0 || C.pa_operation_get_state(operation) == C.PA_OPERATION_CANCELLED {
			return false, p.failure("drain")
		}
		return *result > 0, nil
	})
}
