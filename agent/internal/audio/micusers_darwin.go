// SPDX-License-Identifier: GPL-3.0-or-later

package audio

import "unsafe"

// Who records from a microphone on a Mac (PROTOCOL 49.8: a call starts a meeting): Core Audio's process objects
// (macOS 14.2 and later), each client process of the audio system with whether it is recording now. Reading them
// opens no stream and needs no permission; it neither uses the microphone nor keeps a device awake. Before 14.2 there
// are none, and MicUsers fails (calls then aren't noticed; a meeting is started by hand).

var (
	propProcessList = fourCC("prs#") // kAudioHardwarePropertyProcessObjectList
	propProcPID     = fourCC("ppid") // kAudioProcessPropertyPID (pid_t)
	propProcBundle  = fourCC("pbid") // kAudioProcessPropertyBundleID (CFString)
	propProcInput   = fourCC("piri") // kAudioProcessPropertyIsRunningInput (UInt32)
)

// MicUsers lists the processes recording from any input device, each once, with its app's bundle ID. ids are not
// looked at: macOS says whether a process records, not from which device.
func MicUsers(ids ...string) ([]MicUser, error) {
	if !coreAudio() {
		return nil, errUnsupported
	}
	a := propAddr{propProcessList, scopeGlobal, 0}
	if !ca.has(systemObject, &a) {
		return nil, errUnsupported
	}
	var size uint32
	if err := osErr("list audio clients", ca.getSize(systemObject, &a, 0, nil, &size)); err != nil {
		return nil, err
	}
	procs := make([]uint32, size/4)
	if len(procs) == 0 {
		return nil, nil
	}
	if err := osErr("list audio clients", ca.get(systemObject, &a, 0, nil, &size, unsafe.Pointer(&procs[0]))); err != nil {
		return nil, err
	}
	var users []MicUser
	for _, p := range procs[:size/4] {
		if in, err := getU32(p, propAddr{propProcInput, scopeGlobal, 0}); err != nil || in == 0 {
			continue
		}
		pid, err := getU32(p, propAddr{propProcPID, scopeGlobal, 0})
		if err != nil {
			continue
		}
		users = append(users, MicUser{PID: pid, Bundle: getString(p, propAddr{propProcBundle, scopeGlobal, 0})})
	}
	return users, nil
}
