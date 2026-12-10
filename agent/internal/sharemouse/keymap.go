// SPDX-License-Identifier: GPL-3.0-or-later

package sharemouse

// AndroidKey is the Android key code (android.view.KeyEvent.KEYCODE_*) for a Windows virtual key; 0 = none (the
// key isn't sent to a phone). Letters and digits are layout independent on both sides: the phone's keyboard layout
// turns them into characters, the same way a USB keyboard plugged into it would.
func AndroidKey(k Key) int {
	vk := k.VK
	switch {
	case vk >= 'A' && vk <= 'Z':
		return 29 + int(vk-'A') // KEYCODE_A … KEYCODE_Z
	case vk >= '0' && vk <= '9':
		return 7 + int(vk-'0') // KEYCODE_0 … KEYCODE_9
	case vk >= 0x60 && vk <= 0x69:
		return 144 + int(vk-0x60) // VK_NUMPAD0 … 9 → KEYCODE_NUMPAD_0 … 9
	case vk >= 0x70 && vk <= 0x7B:
		return 131 + int(vk-0x70) // VK_F1 … F12 → KEYCODE_F1 … F12
	case vk == 0x0D && k.Ext:
		return 160 // numpad Enter → KEYCODE_NUMPAD_ENTER
	}
	return androidKeys[vk]
}

var androidKeys = map[uint16]int{
	0x08: 67,  // Backspace → KEYCODE_DEL
	0x09: 61,  // Tab
	0x0D: 66,  // Enter
	0x10: 59,  // Shift → SHIFT_LEFT
	0xA0: 59,  // Left Shift
	0xA1: 60,  // Right Shift
	0x11: 113, // Ctrl → CTRL_LEFT
	0xA2: 113, // Left Ctrl
	0xA3: 114, // Right Ctrl
	0x12: 57,  // Alt → ALT_LEFT
	0xA4: 57,  // Left Alt
	0xA5: 58,  // Right Alt (AltGr)
	0x5B: 117, // Left Windows → META_LEFT
	0x5C: 118, // Right Windows → META_RIGHT
	0x5D: 82,  // Menu (application key) → KEYCODE_MENU
	0x13: 121, // Pause → KEYCODE_BREAK
	0x14: 115, // Caps Lock
	0x90: 143, // Num Lock
	0x91: 116, // Scroll Lock
	0x1B: 111, // Esc → KEYCODE_ESCAPE
	0x20: 62,  // Space
	0x21: 92,  // Page Up
	0x22: 93,  // Page Down
	0x23: 123, // End → MOVE_END
	0x24: 122, // Home → MOVE_HOME
	0x25: 21,  // Left → DPAD_LEFT
	0x26: 19,  // Up → DPAD_UP
	0x27: 22,  // Right → DPAD_RIGHT
	0x28: 20,  // Down → DPAD_DOWN
	0x2C: 120, // Print Screen → SYSRQ
	0x2D: 124, // Insert
	0x2E: 112, // Delete → FORWARD_DEL
	0x6A: 155, // Numpad * → NUMPAD_MULTIPLY
	0x6B: 157, // Numpad + → NUMPAD_ADD
	0x6D: 156, // Numpad - → NUMPAD_SUBTRACT
	0x6E: 158, // Numpad . → NUMPAD_DOT
	0x6F: 154, // Numpad / → NUMPAD_DIVIDE
	0xBA: 74,  // ;: → SEMICOLON
	0xBB: 70,  // =+ → EQUALS
	0xBC: 55,  // ,< → COMMA
	0xBD: 69,  // -_ → MINUS
	0xBE: 56,  // .> → PERIOD
	0xBF: 76,  // /? → SLASH
	0xC0: 68,  // `~ → GRAVE
	0xDB: 71,  // [{ → LEFT_BRACKET
	0xDC: 73,  // \| → BACKSLASH
	0xDD: 72,  // ]} → RIGHT_BRACKET
	0xDE: 75,  // '" → APOSTROPHE
	0xE2: 73,  // the extra key of ISO keyboards (\| or <>) → BACKSLASH
	0xAD: 164, // Volume Mute → VOLUME_MUTE
	0xAE: 25,  // Volume Down
	0xAF: 24,  // Volume Up
	0xB0: 87,  // Next track → MEDIA_NEXT
	0xB1: 88,  // Previous track → MEDIA_PREVIOUS
	0xB2: 86,  // Stop → MEDIA_STOP
	0xB3: 85,  // Play/Pause → MEDIA_PLAY_PAUSE
	0xA6: 4,   // Browser Back → KEYCODE_BACK
	0xAC: 3,   // Browser Home → KEYCODE_HOME
}

// AndroidWakeUp is KEYCODE_WAKEUP: sent when the mouse arrives on a phone, so its screen turns on.
const AndroidWakeUp = 224
