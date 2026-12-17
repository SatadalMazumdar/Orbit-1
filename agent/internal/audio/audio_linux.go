// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package audio

// Linux audio: the default output's volume and mute, and the list of outputs to switch between, through the sound
// server's command-line tools — wpctl (PipeWire's WirePlumber) when PipeWire runs, else pactl (PulseAudio, or
// PipeWire's pulse server). The devices for the dashboard and their defaults (Groups, SetDefault), ringing an
// accessory, a remote microphone through Orbit's own virtual mic (VirtualMic) and capturing what the PC plays go
// through the same server (stream_linux.go, cablemic_linux.go).

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// ErrUnknownEndpoint: an endpoint id that isn't one of this PC's active endpoints.
var ErrUnknownEndpoint = errors.New("audio: unknown endpoint")

// nodes lists the sound server's sinks and sources: from pw-dump when PipeWire answers (its object ids are what
// wpctl takes), else from pactl (PulseAudio, or PipeWire without its own tools).
func nodes() ([]linNode, error) {
	if have("pw-dump") {
		if out, err := run("pw-dump"); err == nil {
			if ns, err := parsePwDump([]byte(out)); err == nil && len(ns) > 0 {
				return ns, nil
			}
		}
	}
	if !have("pactl") {
		return nil, errNoTool
	}
	info, err := run("pactl", "info")
	if err != nil {
		return nil, err
	}
	sinks, err := run("pactl", "list", "sinks")
	if err != nil {
		return nil, err
	}
	sources, err := run("pactl", "list", "sources")
	if err != nil {
		return nil, err
	}
	return append(parsePactlNodes(sinks, true, parsePactlDefault(info, "Default Sink")),
		parsePactlNodes(sources, false, parsePactlDefault(info, "Default Source"))...), nil
}

// node finds endpoint id (Groups' "out:<sink>" / "in:<source>") among the shown nodes.
func node(id string) (linNode, error) {
	flow, name, ok := macEndpoint(id)
	if !ok {
		return linNode{}, ErrUnknownEndpoint
	}
	ns, err := nodes()
	if err != nil {
		return linNode{}, err
	}
	for _, n := range ns {
		if n.Name == name && n.Out == (flow == "render") && !n.Monitor {
			return n, nil
		}
	}
	return linNode{}, ErrUnknownEndpoint
}

// Groups lists the playback and recording devices grouped like Windows' physical devices (linGroups).
func Groups() ([]Group, error) {
	ns, err := nodes()
	if err != nil {
		if errors.Is(err, errNoTool) {
			return nil, nil
		}
		return nil, err
	}
	return linGroups(ns), nil
}

// SetDefault makes endpoint id (one of Groups) the default playback device or the default microphone: wpctl on
// PipeWire, pactl otherwise (which also moves the streams playing now, as PulseAudio doesn't).
func SetDefault(id string) error {
	n, err := node(id)
	if err != nil {
		return err
	}
	if !linShown(n) {
		return ErrUnknownEndpoint
	}
	if n.ID > 0 && useWpctl() {
		_, err := run("wpctl", "set-default", strconv.Itoa(n.ID))
		return err
	}
	if !have("pactl") {
		return errNoTool
	}
	if !n.Out {
		_, err := run("pactl", "set-default-source", n.Name)
		return err
	}
	return SetOutput(n.Name)
}

// MicName is the name of the microphone StartCapture("") records (the default source).
func MicName() string {
	ns, err := nodes()
	if err != nil {
		return ""
	}
	for _, n := range ns {
		if !n.Out && n.Default {
			return cmpOr(n.Desc, n.Name)
		}
	}
	return ""
}

// Renders lists the playback devices a ring could use, with the Bluetooth address of a Bluetooth one.
func Renders() []Render {
	ns, err := nodes()
	if err != nil {
		return nil
	}
	return linRenders(ns)
}

// HasOutput reports whether there is a default playback device (a real one, not PipeWire's or PulseAudio's
// dummy output).
func HasOutput() bool {
	ns, err := nodes()
	if err != nil {
		return false
	}
	for _, n := range ns {
		if n.Out && n.Default && n.Name != "auto_null" {
			return true
		}
	}
	return false
}

// run runs a sound tool with LANG=C (pactl's labels are translated otherwise) and a timeout.
func run(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LANG=C", "LC_ALL=C")
	cmd.WaitDelay = time.Second
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return string(out), fmt.Errorf("%s: %s", name, msg)
		}
		return string(out), fmt.Errorf("%s: %w", name, err)
	}
	return string(out), nil
}

func have(name string) bool { _, err := exec.LookPath(name); return err == nil }

// useWpctl: PipeWire with WirePlumber (Ubuntu 22.10+, and 22.04 when switched) answers wpctl; pactl covers
// PulseAudio and pipewire-pulse.
func useWpctl() bool {
	if !have("wpctl") {
		return false
	}
	_, err := run("wpctl", "get-volume", "@DEFAULT_AUDIO_SINK@")
	return err == nil
}

var errNoTool = errors.New("audio: install wireplumber (wpctl) or pulseaudio-utils (pactl)")

// Volume reads the default output's volume (0..100) and mute.
func Volume() (level int, muted bool, err error) {
	if useWpctl() {
		out, err := run("wpctl", "get-volume", "@DEFAULT_AUDIO_SINK@")
		if err != nil {
			return 0, false, err
		}
		if l, m, ok := parseWpctlVolume(out); ok {
			return l, m, nil
		}
		return 0, false, errors.New("audio: unexpected wpctl output")
	}
	if !have("pactl") {
		return 0, false, errNoTool
	}
	sinks, def, err := pactlSinks()
	if err != nil {
		return 0, false, err
	}
	for _, s := range sinks {
		if s.Name == def && s.Volume >= 0 {
			return s.Volume, s.Muted, nil
		}
	}
	return 0, false, errors.New("audio: no default output")
}

// SetVolume sets the default output's volume (0..100).
func SetVolume(level int) error {
	level = min(max(level, 0), 100)
	if useWpctl() {
		_, err := run("wpctl", "set-volume", "@DEFAULT_AUDIO_SINK@", strconv.FormatFloat(float64(level)/100, 'f', 2, 64))
		return err
	}
	if !have("pactl") {
		return errNoTool
	}
	_, err := run("pactl", "set-sink-volume", "@DEFAULT_SINK@", strconv.Itoa(level)+"%")
	return err
}

// SetMute mutes or unmutes the default output.
func SetMute(on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	if useWpctl() {
		_, err := run("wpctl", "set-mute", "@DEFAULT_AUDIO_SINK@", v)
		return err
	}
	if !have("pactl") {
		return errNoTool
	}
	_, err := run("pactl", "set-sink-mute", "@DEFAULT_SINK@", v)
	return err
}

// pactlSinks lists the sinks and the default sink's name (pactl works on PulseAudio and PipeWire alike).
func pactlSinks() ([]pactlSink, string, error) {
	out, err := run("pactl", "list", "sinks")
	if err != nil {
		return nil, "", err
	}
	info, err := run("pactl", "info")
	if err != nil {
		return nil, "", err
	}
	return parsePactlSinks(out), parsePactlDefaultSink(info), nil
}

// Outputs lists the playback devices (sink names as ids), the default one marked.
func Outputs() ([]Output, error) {
	if !have("pactl") {
		return nil, nil
	}
	sinks, def, err := pactlSinks()
	if err != nil {
		return nil, err
	}
	var out []Output
	for _, s := range sinks {
		name := s.Description
		if name == "" {
			name = s.Name
		}
		if !pickable(name, "", "", "") {
			continue
		}
		out = append(out, Output{ID: s.Name, Name: name, Default: s.Name == def})
	}
	return out, nil
}

// OutputName is the default output's name ("" when unknown).
func OutputName() string {
	outs, err := Outputs()
	if err != nil {
		return ""
	}
	for _, o := range outs {
		if o.Default {
			return o.Name
		}
	}
	return ""
}

// SetOutput makes the sink id the default output (playing streams follow on PipeWire and on PulseAudio with
// module-switch-on-connect's defaults; pactl moves them otherwise).
func SetOutput(id string) error {
	outs, err := Outputs()
	if err != nil {
		return err
	}
	found := false
	for _, o := range outs {
		found = found || o.ID == id
	}
	if !found {
		return ErrUnknownEndpoint
	}
	if _, err := run("pactl", "set-default-sink", id); err != nil {
		return err
	}
	if inputs, err := run("pactl", "list", "short", "sink-inputs"); err == nil {
		for _, line := range strings.Split(inputs, "\n") {
			if f := strings.Fields(line); len(f) > 0 {
				run("pactl", "move-sink-input", f[0], id)
			}
		}
	}
	return nil
}
