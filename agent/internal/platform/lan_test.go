// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import "testing"

func TestNetworkLabel(t *testing.T) {
	const guid = "Ethernet {45DFB452-CDC7-11EC-AE03-806E6F6E6963}"
	for _, c := range []struct{ name, adapter, want string }{
		{guid, "Ethernet 2", "Ethernet 2"},                           // the adapter's own name
		{guid, "", "Ethernet"},                                       // none: plain Ethernet
		{guid, "  ", "Ethernet"},                                     // blank
		{guid, "{45DFB452-CDC7-11EC-AE03-806E6F6E6963}", "Ethernet"}, // never a GUID
		{guid, "Desk\u202e LAN\n", "Desk LAN"},                       // cleaned for display
		{"Network 3", "Ethernet", "Network 3"},                       // a profile name reads as it is
		{"Home Wi-Fi", "Wi-Fi", "Home Wi-Fi"},
		{"", "Ethernet", ""},
	} {
		if got := NetworkLabel(c.name, c.adapter); got != c.want {
			t.Errorf("NetworkLabel(%q, %q) = %q, want %q", c.name, c.adapter, got, c.want)
		}
	}
}
