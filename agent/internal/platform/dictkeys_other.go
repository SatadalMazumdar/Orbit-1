// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !linux

package platform

// Dictation's shortcuts and typing (dictkeys.go) are Windows and Linux only for now: a Mac needs a key monitor for presses and
// releases and the Accessibility permission to type, neither of which Orbit uses yet.

var DictKeys []DictKey

func WatchDictKeys(keys map[string]string, on func(role string, ev DictEvent)) (stop func(), errs map[string]error) {
	errs = map[string]error{}
	for role, id := range keys {
		if id != "" {
			errs[role] = ErrUnsupported
		}
	}
	return func() {}, errs
}

func TypeText(text string) error { return ErrUnsupported }

func ModifiersDown() bool { return false }
