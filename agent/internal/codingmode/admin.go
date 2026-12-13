// SPDX-License-Identifier: GPL-3.0-or-later

package codingmode

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// `Orbit.exe coding-admin <scheme> <setting> <ac> <dc> [<setting> <ac> <dc>]` is the elevated helper (one UAC prompt)
// that writes the CPU boost (PERFBOOSTMODE) and maximum (PROCTHROTTLEMAX) on a power plan when Windows refuses
// them without admin rights. Its arguments are fixed in form and checked strictly: GUIDs only, the setting one of
// those two, each value a number in its range or "-" (left alone). Nothing else can be passed to it.

// AdminWrite is one setting the helper writes.
type AdminWrite struct {
	Setting string
	AC, DC  *uint32
}

var guidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// adminMax is each setting's highest value: PERFBOOSTMODE 0–6 (Windows' boost modes), PROCTHROTTLEMAX 0–100 %.
var adminMax = map[string]uint32{SetPerfBoostMode: 6, SetProcThrottleMx: 100}

// AdminArgs are the helper's arguments for values (Saved: the processor settings only; others are left out).
func AdminArgs(scheme string, values []Saved) []string {
	out := []string{strings.ToLower(scheme)}
	val := func(v *uint32) string {
		if v == nil {
			return "-"
		}
		return strconv.FormatUint(uint64(*v), 10)
	}
	for _, v := range values {
		if _, ok := adminMax[v.Setting]; ok {
			out = append(out, v.Setting, val(v.AC), val(v.DC))
		}
	}
	return out
}

// ParseAdminArgs checks the helper's arguments: a scheme GUID, then one or two (setting GUID, AC, DC) triples.
func ParseAdminArgs(args []string) (scheme string, writes []AdminWrite, err error) {
	if len(args) != 4 && len(args) != 7 {
		return "", nil, errors.New("usage: coding-admin <scheme> <setting> <ac> <dc> [<setting> <ac> <dc>]")
	}
	scheme = strings.ToLower(args[0])
	if !guidRe.MatchString(scheme) {
		return "", nil, fmt.Errorf("%q isn't a power plan GUID", args[0])
	}
	for i := 1; i < len(args); i += 3 {
		set := strings.ToLower(args[i])
		hi, ok := adminMax[set]
		if !ok {
			return "", nil, fmt.Errorf("%q isn't the CPU boost or maximum setting", args[i])
		}
		w := AdminWrite{Setting: set}
		for j, p := range []**uint32{&w.AC, &w.DC} {
			s := args[i+1+j]
			if s == "-" {
				continue
			}
			n, err := strconv.ParseUint(s, 10, 32)
			if err != nil || n > uint64(hi) || strconv.FormatUint(n, 10) != s {
				return "", nil, fmt.Errorf("%q isn't a value between 0 and %d", s, hi)
			}
			v := uint32(n)
			*p = &v
		}
		if w.AC == nil && w.DC == nil {
			return "", nil, errors.New("nothing to write")
		}
		for _, x := range writes {
			if x.Setting == set {
				return "", nil, errors.New("a setting is given twice")
			}
		}
		writes = append(writes, w)
	}
	return scheme, writes, nil
}

// RunAdmin is `Orbit.exe coding-admin …` itself (elevated): it writes the values and applies the plan again when it
// is the active one. Windows only.
func RunAdmin(args []string) error {
	scheme, writes, err := ParseAdminArgs(args)
	if err != nil {
		return err
	}
	if sysPower.Write == nil {
		return ErrUnsupported
	}
	for _, w := range writes {
		for _, v := range []struct {
			ac bool
			v  *uint32
		}{{true, w.AC}, {false, w.DC}} {
			if v.v == nil {
				continue
			}
			if err := sysPower.Write(scheme, SubProcessor, w.Setting, v.ac, *v.v); err != nil {
				return fmt.Errorf("writing %s: %w", w.Setting, err)
			}
		}
	}
	if sysPower.ActiveScheme != nil && sysPower.Apply != nil {
		if cur, err := sysPower.ActiveScheme(); err == nil && strings.EqualFold(cur, scheme) {
			return sysPower.Apply(scheme)
		}
	}
	return nil
}
