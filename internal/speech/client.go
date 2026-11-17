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

// Package speech adapts shared Speech Dispatcher transport to console output.
package speech

import (
	"context"
	"fmt"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"git.stormux.org/storm/fenrir/internal/diagnostic"
	sd "git.stormux.org/storm/screenreader-common/speechdispatcher"
)

type Rejection = sd.Rejection

type Options struct {
	// Only Prepare enables startup during its prerequisite selection queries.
	autospawn bool
	context   context.Context
	Socket    string
	Rate      int
	Pitch     *int
	Volume    *int
	Module    string
	Language  string
	Voice     string
	Hardware  HardwareOptions
}

type Parameters struct {
	Rate, Pitch, Volume int
}

func (p Parameters) Validate() error {
	if p.Rate < -100 || p.Rate > 100 || p.Pitch < -100 || p.Pitch > 100 || p.Volume < -100 || p.Volume > 100 {
		return fmt.Errorf("speech rate, pitch and volume must be between -100 and 100")
	}
	return nil
}

type Client struct {
	client    *sd.Client
	options   Options
	closeOnce sync.Once
}

func optionContext(options Options) context.Context {
	if options.context != nil {
		return options.context
	}
	return context.Background()
}
func Open(options Options) (*Client, error) {
	if options.Rate < -100 || options.Rate > 100 {
		return nil, fmt.Errorf("speech rate must be between -100 and 100")
	}
	for _, value := range []*int{options.Pitch, options.Volume} {
		if value != nil && (*value < -100 || *value > 100) {
			return nil, fmt.Errorf("speech pitch and volume must be between -100 and 100")
		}
	}
	if err := ValidateSelection(options.Module, options.Language, options.Voice); err != nil {
		return nil, err
	}
	backend := sd.NewWithSettings(options.Socket, sd.Settings{
		ClientName: "fenrir", SystemFallback: true,
		Rate: &options.Rate, Pitch: options.Pitch, Volume: options.Volume,
		OutputModule: options.Module, Language: options.Language, SynthesisVoice: options.Voice,
		Punctuation: "NONE", Capitalization: "NONE",
	})
	if err := backend.Connect(optionContext(options)); err != nil {
		backend.Close(context.Background())
		return nil, err
	}
	options.context = nil
	return &Client{client: backend, options: options}, nil
}
func (c *Client) Reopen(ctx context.Context) (Transport, error) {
	options := c.options
	options.context = ctx
	return Open(options)
}
func (c *Client) Configure(parameters Parameters) error {
	if err := parameters.Validate(); err != nil {
		return err
	}
	return c.client.Configure(context.Background(), &parameters.Rate, &parameters.Pitch, &parameters.Volume)
}
func (c *Client) SetPitch(pitch int) error {
	return c.client.Configure(context.Background(), nil, &pitch, nil)
}
func (c *Client) Say(text string) error {
	started := time.Now()
	defer diagnostic.Timing("speech acknowledgement", started)
	if char, size := utf8.DecodeRuneInString(text); size == len(text) && size > 0 && utf8.ValidString(text) && !unicode.IsControl(char) && !unicode.IsSpace(char) {
		return c.client.SpeakCharacter(context.Background(), text)
	}
	return c.client.SpeakText(context.Background(), text)
}
func (c *Client) Cancel() error { return c.client.Cancel(context.Background()) }
func (c *Client) Close() {
	// Shutdown is best-effort teardown; there is no caller to report to.
	c.closeOnce.Do(func() { _ = c.client.Shutdown(context.Background()) })
}
func (c *Client) abort() { c.client.Abort() }

func connectOptions(options Options) (*sd.Query, error) {
	return sd.OpenQuery(optionContext(options), options.Socket, options.autospawn, true)
}
