// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"slices"
	"strings"
)

// BLE advertisement RSSI (ble_windows.go):
//
//	BLERSSI(ctx, d) (map[string][]int, error)  dBm readings per advertiser address (12 hex digits) heard within d
//
// RSSIMedian is the median of readings (ok false when there are none): one advertisement can be off by 10 dB.
func RSSIMedian(v []int) (int, bool) {
	if len(v) == 0 {
		return 0, false
	}
	s := slices.Clone(v)
	slices.Sort(s)
	return s[len(s)/2], true
}

// BTAddrKey turns "bt:AABBCCDDEEFF", "AA:BB:CC:DD:EE:FF" or "aabbccddeeff" into BLERSSI's key ("" if none).
func BTAddrKey(s string) string {
	s = strings.ToUpper(strings.NewReplacer("BT:", "", ":", "", "-", "").Replace(strings.ToUpper(strings.TrimSpace(s))))
	if len(s) != 12 || strings.Trim(s, "0123456789ABCDEF") != "" {
		return ""
	}
	return s
}
