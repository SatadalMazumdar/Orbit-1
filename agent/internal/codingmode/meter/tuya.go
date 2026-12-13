// SPDX-License-Identifier: GPL-3.0-or-later

// Package meter is Coding mode's power meter (phase 2): a Tuya-type smart plug read over the home network (the
// local LAN protocol in internal/home/tuya, no cloud), and the day's energy and its cost split between the cheap
// hours and the rest.
package meter

import (
	"context"
	"errors"
	"strings"
	"time"

	"orbit/internal/home/tuya"
)

// Settings say which plug to read.
type Settings struct {
	DeviceID string
	LocalKey string // 16 characters, from the Tuya developer site (tinytuya wizard)
	IP       string // host or host:port (6668)
	Version  string // 3.1 | 3.3 | 3.4 | 3.5
}

// Reading is one answer of the plug.
type Reading struct {
	Watts float64        `json:"watts"`
	Volts *float64       `json:"volts,omitempty"`
	Amps  *float64       `json:"amps,omitempty"`
	DPS   map[string]any `json:"dps,omitempty"`
	At    time.Time      `json:"at"`
}

// ErrNoPower: the plug answered without a power reading.
var ErrNoPower = errors.New("the plug answered but sent no power reading (no data point 19 or 5): is it a plug with energy monitoring?")

func (s Settings) device() tuya.Device {
	return tuya.Device{ID: s.DeviceID, Key: s.LocalKey, IP: s.IP, Version: s.Version}
}

// Check reports a setting that is missing or wrong, before any connection.
func (s Settings) Check() error { return plugWords(s.device().Check()) }

// Read connects to the plug, asks for its data points once and closes (ctx bounds the whole exchange).
func Read(ctx context.Context, s Settings) (Reading, error) {
	dps, err := tuya.Status(ctx, s.device())
	if err != nil {
		return Reading{}, plugWords(err)
	}
	return PowerOf(dps)
}

// plugWords says "plug" where the shared protocol code says "device": the settings page is about a plug.
func plugWords(err error) error {
	if err == nil || errors.Is(err, tuya.ErrBadKey) {
		return err
	}
	msg := strings.ReplaceAll(err.Error(), "the device", "the plug")
	return errors.New(msg)
}

// layouts are where plugs keep power (deci-watts), current (mA) and voltage (deci-volts): most plugs use 19/18/20
// (17 is energy added), older ones 5/4/6.
var layouts = [][3]string{{"19", "18", "20"}, {"5", "4", "6"}}

// PowerOf reads the power, current and voltage out of a plug's data points; ErrNoPower when there is no power.
func PowerOf(dps map[string]any) (Reading, error) {
	r := Reading{At: time.Now(), DPS: dps}
	for _, l := range layouts {
		p, ok := tuya.Number(dps[l[0]])
		if !ok {
			continue
		}
		r.Watts = p / 10
		if a, ok := tuya.Number(dps[l[1]]); ok {
			a /= 1000
			r.Amps = &a
		}
		if v, ok := tuya.Number(dps[l[2]]); ok {
			v /= 10
			r.Volts = &v
		}
		return r, nil
	}
	return r, ErrNoPower
}
