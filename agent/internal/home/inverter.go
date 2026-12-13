// SPDX-License-Identifier: GPL-3.0-or-later

package home

import (
	"math"
	"strings"

	"orbit/internal/home/tuya"
)

// Inverters and UPSes on Tuya (PROTOCOL 54.10; categories ups, nbq, inv, znrb: a home inverter such as Microtek's on
// the Smart Life app). Makers name their data points differently, so the readouts are found by the codes they use most
// and by words in the code, scaled with the thing model. What isn't recognised stays in the state's values.

// Inverter is what an inverter's data points say; nil fields weren't found.
type Inverter struct {
	Mode      string   `json:"mode,omitempty"`      // mains | battery | bypass | "" (not reported)
	OnBattery *bool    `json:"onBattery,omitempty"` // running from its battery (a power cut)
	Battery   *int     `json:"battery,omitempty"`   // %
	LoadW     *float64 `json:"loadW,omitempty"`
	LoadPct   *int     `json:"loadPct,omitempty"`
	InputV    *float64 `json:"inputV,omitempty"`
	OutputV   *float64 `json:"outputV,omitempty"`
	Charging  *bool    `json:"charging,omitempty"`
	Charge    string   `json:"charge,omitempty"` // the device's own word for its charging state ("float", "bulk", …)
}

var (
	invModeCodes    = []string{"work_mode", "ups_status", "power_status", "status", "work_state", "power_mode", "supply_mode", "mode", "power_source", "ac_status"}
	invBatteryCodes = []string{"battery_percentage", "battery_capacity", "battery_soc", "bat_capacity", "battery_power", "soc", "battery_level", "residual_electricity"}
	invLoadWCodes   = []string{"output_power", "load_power", "out_power", "active_power", "cur_power", "ac_output_power", "power"}
	invLoadPctCodes = []string{"load_percentage", "load_rate", "output_load", "load", "load_percent", "load_ratio"}
	invInVCodes     = []string{"input_voltage", "ac_input_voltage", "mains_voltage", "grid_voltage", "input_vol", "in_voltage", "ac_in_voltage"}
	invOutVCodes    = []string{"output_voltage", "ac_output_voltage", "out_voltage", "output_vol", "inv_voltage"}
	invChargeCodes  = []string{"charge_state", "charging_state", "charge_status", "battery_state", "charging", "bat_charge"}
	invMainsBools   = []string{"mains_status", "ac_input", "mains_on", "grid_status", "utility_power", "ac_in"}
	invBatteryBools = []string{"battery_mode", "on_battery", "bat_mode", "inverter_mode"}
)

// IsInverter: a device Home shows as an inverter.
func IsInverter(d Device) bool { return d.Kind == "inverter" }

// num reads a data point's number with its scale (or a number in text).
func num(d Device, vals map[string]any, code string) (float64, bool) {
	v, ok := tuya.Number(vals[code])
	if !ok {
		return 0, false
	}
	if dp, ok := dpByCode(d, code); ok && dp.Scale > 0 {
		v /= math.Pow10(dp.Scale)
	}
	return v, true
}

func firstNum(d Device, vals map[string]any, codes []string) (float64, bool) {
	for _, c := range codes {
		if v, ok := num(d, vals, c); ok {
			return v, true
		}
	}
	return 0, false
}

// powerWord reads a mode word: battery, mains, bypass or "".
func powerWord(s string) string {
	s = strings.ToLower(s)
	switch {
	case strings.Contains(s, "bypass"):
		return "bypass"
	case strings.Contains(s, "bat") || strings.Contains(s, "inverter") || strings.Contains(s, "inv") || s == "dc" ||
		strings.Contains(s, "backup") || strings.Contains(s, "discharg") || strings.Contains(s, "outage") || strings.Contains(s, "off_grid"):
		return "battery"
	case strings.Contains(s, "main") || strings.Contains(s, "grid") || strings.Contains(s, "line") || strings.Contains(s, "utility") ||
		s == "ac" || strings.Contains(s, "normal") || strings.Contains(s, "charg") || s == "online":
		return "mains"
	}
	return ""
}

// inverterOf reads an inverter's readouts out of its data points (by code).
func inverterOf(d Device, vals map[string]any) *Inverter {
	inv := &Inverter{}
	for _, c := range invModeCodes {
		if s, ok := vals[c].(string); ok {
			if w := powerWord(s); w != "" {
				inv.Mode = w
				break
			}
		}
	}
	if inv.Mode == "" {
		for _, c := range invMainsBools {
			if b, ok := vals[c].(bool); ok {
				inv.Mode = map[bool]string{true: "mains", false: "battery"}[b]
				break
			}
		}
	}
	if inv.Mode == "" {
		for _, c := range invBatteryBools {
			if b, ok := vals[c].(bool); ok {
				inv.Mode = map[bool]string{true: "battery", false: "mains"}[b]
				break
			}
		}
	}
	if v, ok := firstNum(d, vals, invBatteryCodes); ok && v >= 0 && v <= 100 {
		inv.Battery = ptr(int(math.Round(v)))
	} else if s, ok := vals["battery_state"].(string); ok {
		if p, ok := map[string]int{"low": 10, "middle": 50, "high": 100, "full": 100}[s]; ok {
			inv.Battery = &p
		}
	}
	if v, ok := firstNum(d, vals, invLoadWCodes); ok && v >= 0 {
		inv.LoadW = ptr(math.Round(v*10) / 10)
	}
	if v, ok := firstNum(d, vals, invLoadPctCodes); ok && v >= 0 && v <= 200 {
		inv.LoadPct = ptr(int(math.Round(v)))
	}
	if v, ok := firstNum(d, vals, invInVCodes); ok && v >= 0 && v < 1000 {
		inv.InputV = ptr(math.Round(v*10) / 10)
	}
	if v, ok := firstNum(d, vals, invOutVCodes); ok && v >= 0 && v < 1000 {
		inv.OutputV = ptr(math.Round(v*10) / 10)
	}
	for _, c := range invChargeCodes {
		switch x := vals[c].(type) {
		case bool:
			inv.Charging = ptr(x)
		case string:
			if c == "battery_state" && inv.Battery != nil {
				continue // a level word, read above
			}
			l := strings.ToLower(x)
			inv.Charge = x
			inv.Charging = ptr(strings.Contains(l, "charg") && !strings.Contains(l, "discharg") && !strings.Contains(l, "not") ||
				strings.Contains(l, "bulk") || strings.Contains(l, "absorb") || strings.Contains(l, "float"))
		default:
			continue
		}
		break
	}
	// No mode word: mains is there when the input has a voltage.
	if inv.Mode == "" && inv.InputV != nil {
		inv.Mode = map[bool]string{true: "mains", false: "battery"}[*inv.InputV >= 90]
	}
	if inv.Mode != "" {
		inv.OnBattery = ptr(inv.Mode == "battery")
	}
	if inv.Charging == nil && inv.OnBattery != nil && *inv.OnBattery {
		inv.Charging = ptr(false)
	}
	return inv
}
