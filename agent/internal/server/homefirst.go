// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"orbit/internal/config"
	"orbit/internal/platform"
)

// Home first (PROTOCOL 20.1, 20.9, 5.1): the home network is the default way in, on the networks the user
// confirmed; Tailscale ("Away from home") is optional. "Is this your home network?" is asked once per network: a
// "Yes" adds it to lan.networks (setup.go trustCurrentNetwork), a "Not here" to lan.notHome, and either answer
// stops the question for that network. Nothing here serves anything: syncLAN still binds only the adapters whose
// network is in lan.networks.

// homeQuestion is the network to ask "Is this your home network?" about now: the preferred adapter's named network
// (what GET /api/connections shows), not confirmed, not answered "Not here", not Windows' generic "Unidentified
// network", while the Home network switch is on and the list isn't "any network". ok false: nothing to ask.
func (s *Server) homeQuestion(c config.Config) (platform.LANNet, bool) {
	if !s.lanOn(c) || c.LAN.AnyNetwork {
		return platform.LANNet{}, false
	}
	for _, n := range s.opt.LANNets() {
		if n.Name == "" {
			continue
		}
		if TrustedLAN(c.LAN.Networks, n) || TrustedLAN(c.LAN.NotHome, n) || platform.GenericNetworkName(n.Name) ||
			utf8.RuneCountInString(n.Name) > 96 || len(c.LAN.Networks) >= config.MaxLANNetworks {
			return platform.LANNet{}, false
		}
		return n, true
	}
	return platform.LANNet{}, false
}

// notHomeNetwork records "Not here" for the network this PC is on whose tag is tag (setup fix lan.nothome.<tag>):
// the question isn't asked again for it. It never changes what is served.
func (s *Server) notHomeNetwork(tag string) error {
	name := ""
	for _, n := range s.opt.LANNets() {
		if n.Name != "" && netTag(n.Name) == tag {
			name = n.Name
		}
	}
	if name == "" {
		return errors.New("this PC is on another network now: check again")
	}
	if s.opt.Demo {
		return nil
	}
	_, err := s.cfg.Update(func(c *config.Config) error {
		if !slices.Contains(c.LAN.NotHome, name) {
			c.LAN.NotHome = cleanNotHome(append(c.LAN.NotHome, name), c.LAN.Networks)
		}
		return nil
	})
	return err
}

// cleanNotHome: trimmed, unique, at most 96 characters each, none that is also a home network, the newest
// config.MaxLANNetworks kept.
func cleanNotHome(list, home []string) []string {
	out := []string{}
	for _, n := range list {
		if n = strings.TrimSpace(n); n != "" && utf8.RuneCountInString(n) <= 96 && !slices.Contains(out, n) && !slices.Contains(home, n) {
			out = append(out, n)
		}
	}
	if len(out) > config.MaxLANNetworks {
		out = out[len(out)-config.MaxLANNetworks:]
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// homeNetName is how a network reads in the home question: the Wi-Fi name without the gateway part macOS and
// Linux add ("Home · gw 3c:… · 192.168.1.0/24" → "Home"), "this network" when only the gateway is known.
func homeNetName(n platform.LANNet) string {
	l := platform.NetworkLabel(n.Name, n.Adapter)
	if i := strings.Index(l, " · gw "); i > 0 {
		return l[:i]
	}
	if strings.HasPrefix(l, "gw ") {
		return "this network"
	}
	return l
}
