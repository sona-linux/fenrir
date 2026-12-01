// Copyright (c) 2026 Storm Dragon
// SPDX-License-Identifier: GPL-3.0-or-later

package speech

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"git.stormux.org/storm/screenreader-common/hardware"
	"git.stormux.org/storm/screenreader-common/hardware/transport"
)

// Hardware device settings take effect at launch. Serial paths are explicit;
// DECtalk USB finds a single native device, without probing serial ports.
type HardwareOptions struct {
	Device   string
	BaudRate int
}

// BaudRates supplies validation and settings choices from the same list.
// Zero retains the saved default, which selects 9600 on open.
func BaudRates() []int { return append([]int{0}, transport.BaudRates()...) }

func hardwareDriver(id string) bool {
	switch id {
	case "dectalk", "dectalk-usb", "litetalk", "doubletalk", "tripletalk":
		return true
	}
	return false
}

func ValidateDriverOptions(id string, options Options) error {
	if err := ValidateSelection(options.Module, options.Language, options.Voice); err != nil {
		return err
	}
	if !hardwareDriver(id) {
		return nil
	}
	if options.Module != "" || options.Language != "" || options.Voice != "" {
		return fmt.Errorf("%s supports default module, language and voice only", id)
	}
	if id == "dectalk-usb" {
		return nil
	}
	device := options.Hardware.Device
	if device == "" || !filepath.IsAbs(device) || strings.ContainsAny(device, "\x00\r\n") {
		return fmt.Errorf("%s requires an explicit absolute hardware_device path", id)
	}
	if slices.Contains(BaudRates(), options.Hardware.BaudRate) {
		return nil
	}
	return fmt.Errorf("unsupported hardware_baud_rate %d", options.Hardware.BaudRate)
}

// openHardware opens the shared transport for a validated hardware driver.
func openHardware(id string, options Options) (Transport, error) {
	if err := ValidateDriverOptions(id, options); err != nil {
		return nil, err
	}
	if err := hardwareParameters(options); err != nil {
		return nil, err
	}
	port, err := transport.Open(id, options.Hardware.Device, options.Hardware.BaudRate)
	if err != nil {
		return nil, err
	}
	return newHardwareClient(id, options, port), nil
}

type HardwareClient struct {
	port            transport.Port
	dectalk         bool
	usb             bool
	mu              sync.Mutex // Serialized settings/text; cancellation never takes this lock.
	parameters      Parameters
	cache           [3]string
	cacheGeneration uint64
	generation      atomic.Uint64
	closed          atomic.Bool
}

func newHardwareClient(id string, options Options, port transport.Port) *HardwareClient {
	parameters := Parameters{Rate: options.Rate}
	if options.Pitch != nil {
		parameters.Pitch = *options.Pitch
	}
	if options.Volume != nil {
		parameters.Volume = *options.Volume
	}
	return &HardwareClient{port: port, dectalk: id == "dectalk" || id == "dectalk-usb", usb: id == "dectalk-usb", parameters: parameters}
}

func hardwareParameters(options Options) error {
	parameters := Parameters{Rate: options.Rate}
	if options.Pitch != nil {
		parameters.Pitch = *options.Pitch
	}
	if options.Volume != nil {
		parameters.Volume = *options.Volume
	}
	return parameters.Validate()
}

func (c *HardwareClient) profile() hardware.Protocol {
	if c.usb {
		return hardware.DECtalkUSB()
	}
	return hardware.Serial(c.dectalk)
}
func (c *HardwareClient) commands() [3]string {
	rate, pitch, volume := float64(c.parameters.Rate), float64(c.parameters.Pitch), float64(c.parameters.Volume)
	return c.profile().Commands(hardware.Parameters{Rate: &rate, Pitch: &pitch, Volume: &volume})
}

func (c *HardwareClient) write(data []byte, generation uint64) error {
	if c.closed.Load() {
		return errors.New("hardware speech closed")
	}
	return c.port.Write(data, func() bool { return c.closed.Load() || c.generation.Load() != generation })
}

func (c *HardwareClient) configure(generation uint64) error {
	if c.cacheGeneration != generation {
		c.cache = [3]string{}
		c.cacheGeneration = generation
	}
	for index, command := range c.commands() {
		if command == c.cache[index] {
			continue
		}
		if err := c.write([]byte(command), generation); err != nil {
			return err
		}
		c.cache[index] = command
	}
	return nil
}

func ignoreHardwareCancel(err error) error {
	if errors.Is(err, transport.ErrCanceled) {
		return nil
	}
	return err
}

func (c *HardwareClient) Configure(parameters Parameters) error {
	if err := parameters.Validate(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.parameters = parameters
	return ignoreHardwareCancel(c.configure(c.generation.Load()))
}

func (c *HardwareClient) SetPitch(pitch int) error {
	if pitch < -100 || pitch > 100 {
		return fmt.Errorf("speech pitch must be between -100 and 100")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.parameters.Pitch = pitch
	return ignoreHardwareCancel(c.configure(c.generation.Load()))
}

func (c *HardwareClient) Say(text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	generation := c.generation.Load()
	if err := c.configure(generation); err != nil {
		return ignoreHardwareCancel(err)
	}
	return ignoreHardwareCancel(c.write(c.profile().Text(text), generation))
}

func (c *HardwareClient) Cancel() error {
	c.generation.Add(1)
	if c.closed.Load() {
		return nil
	}
	command := c.profile().Cancel()
	return c.port.Cancel(command)
}

func (c *HardwareClient) Close() {
	if c.closed.Swap(true) {
		return
	}
	c.generation.Add(1)
	// Cancel audible device buffers before releasing ownership. Port writes
	// are bounded, including when the device is disconnected or flow-stopped.
	command := c.profile().Cancel()
	_ = c.port.Cancel(command)
	c.port.Close()
}
