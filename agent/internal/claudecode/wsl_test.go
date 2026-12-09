// SPDX-License-Identifier: GPL-3.0-or-later

package claudecode

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestValidDistroAndLinuxPath(t *testing.T) {
	for n, ok := range map[string]bool{"Ubuntu-20.04": true, "Debian": true, "kali_linux.2": true, "": false, "-d": false,
		"Ubuntu 22.04": false, "a;b": false, "a/b": false, strings.Repeat("a", 65): false, `x"`: false} {
		if ValidDistro(n) != ok {
			t.Errorf("ValidDistro(%q) = %v", n, !ok)
		}
	}
	for p, ok := range map[string]bool{"/home/me": true, "/": true, "/home/me/My Projects": true, "/tmp/é": true,
		"": false, "home/me": false, "~/x": false, "/home/../etc": false, "/home/me/": false, "/a//b": false,
		"/a\nb": false, "/a\x00b": false, "/a\x7fb": false, "/" + strings.Repeat("a", MaxLinuxPath): false} {
		if LinuxPath(p) != ok {
			t.Errorf("LinuxPath(%q) = %v", p, !ok)
		}
	}
}

func TestLoginShell(t *testing.T) {
	for in, want := range map[string]string{"/usr/bin/bash": "/usr/bin/bash", "/bin/zsh": "/bin/zsh", "/usr/bin/fish": "/bin/sh",
		"": "/bin/sh", "/bin/bash -x": "/bin/sh", "bash": "/bin/sh", "/usr/sbin/nologin": "/bin/sh"} {
		if got := LoginShell(in); got != want {
			t.Errorf("LoginShell(%q) = %q, want %q", in, got, want)
		}
	}
}

func testWSL() *WSL {
	return &WSL{Exe: `C:\Windows\System32\wsl.exe`, Distro: "Ubuntu-20.04", Shell: "/usr/bin/bash",
		Mounts: Mounts{Distro: "Ubuntu-20.04", List: []Mount{{"C:", "/mnt/c"}, {"D:", "/mnt/d"}}}}
}

func TestWSLCommand(t *testing.T) {
	w := testWSL()
	a, err := w.command("/home/me/.local/bin/claude", "/home/me/My Projects", []string{"-p", "--model", "haiku"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-d", "Ubuntu-20.04", "--cd", "/home/me/My Projects", "--exec", "/usr/bin/bash", "-lc", `exec "$0" "$@"`,
		"/home/me/.local/bin/claude", "-p", "--model", "haiku"}
	if !reflect.DeepEqual(a, want) {
		t.Fatalf("command:\n%q\nwant\n%q", a, want)
	}
	w.Distro = "" // the default distribution: no -d
	if a, _ := w.command("/usr/bin/claude", "/home/me", nil); a[0] != "--cd" {
		t.Errorf("default distribution: %q", a)
	}
	for _, c := range []struct {
		w        WSL
		exe, dir string
	}{
		{WSL{Exe: "", Shell: "/bin/sh"}, "/usr/bin/claude", "/home/me"},
		{WSL{Exe: "wsl.exe", Distro: "Ubuntu;rm", Shell: "/bin/sh"}, "/usr/bin/claude", "/home/me"},
		{WSL{Exe: "wsl.exe", Shell: "/bin/sh"}, "claude", "/home/me"},
		{WSL{Exe: "wsl.exe", Shell: "sh"}, "/usr/bin/claude", "/home/me"},
		{WSL{Exe: "wsl.exe", Shell: "/bin/sh"}, "/usr/bin/claude", "~"},
		{WSL{Exe: "wsl.exe", Shell: "/bin/sh"}, "/usr/bin/claude", "/home/me/../x"},
		{WSL{Exe: "wsl.exe", Shell: "/bin/sh"}, "/usr/bin/claude\n-x", "/home/me"},
	} {
		if _, err := c.w.command(c.exe, c.dir, nil); err == nil {
			t.Errorf("%+v %q %q: no error", c.w, c.exe, c.dir)
		}
	}
}

func TestArgsWSL(t *testing.T) {
	o := Options{Exe: "/home/me/.local/bin/claude", Dir: "/home/me", Prompt: `C:\Users\Me\AppData\Local\Orbit\claude\prompt.txt`,
		MCPConfig: `C:\Users\Me\AppData\Local\Orbit\claude\meeting-1\mcp.json`, MCPServers: []string{MeetingServer},
		AddDirs: []string{`D:\Notes vault`}, Model: "haiku", NoWeb: true, WSL: testWSL()}
	a, err := Args(o)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Join(a, "\x00")
	for _, want := range []string{"--append-system-prompt-file\x00/mnt/c/Users/Me/AppData/Local/Orbit/claude/prompt.txt",
		"--mcp-config\x00/mnt/c/Users/Me/AppData/Local/Orbit/claude/meeting-1/mcp.json", "--add-dir\x00/mnt/d/Notes vault",
		"--tools\x00Read,Glob,Grep\x00", "--permission-mode\x00dontAsk"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in %q", want, a)
		}
	}
	for _, bad := range []func(*Options){
		func(o *Options) { o.Prompt = `Z:\prompt.txt` },           // a drive WSL doesn't mount
		func(o *Options) { o.MCPConfig = `\\nas\share\mcp.json` }, // a share it doesn't
		func(o *Options) { o.AddDirs = []string{`Q:\x`} },
		func(o *Options) { o.Prompt = "/home/me/prompt.txt" }, // Orbit's files are Windows paths
	} {
		b := o
		bad(&b)
		if _, err := Args(b); err == nil {
			t.Errorf("%+v: no error", b)
		}
	}
	o.Exe = "/home/me/claude.cmd" // cmd.exe never reads the arguments of Claude Code in WSL
	o.Prompt = `C:\100%\prompt.txt`
	if _, err := Args(o); err != nil {
		t.Errorf("a %% in a path WSL reads: %v", err)
	}
}

func TestParseMounts(t *testing.T) {
	in := `none /usr/lib/wsl/drivers 9p ro,nosuid,nodev,noatime,aname=drivers;fmask=222 0 0
/dev/sdc / ext4 rw,relatime 0 0
C:\134 /mnt/c 9p rw,noatime,aname=drvfs;path=C:\;uid=1000;gid=1000;symlinkroot=/mnt/ 0 0
D:\134 /win/d\040drive 9p rw,noatime,aname=drvfs;path=D:\ 0 0
E: /mnt/e drvfs rw,noatime 0 0
\134\134nas\134share /mnt/nas 9p rw,aname=drvfs;path=UNC\nas\share 0 0
tmpfs /mnt/wsl tmpfs rw 0 0
X:\134 relative 9p rw 0 0
`
	want := []Mount{{"C:", "/mnt/c"}, {"D:", "/win/d drive"}, {"E:", "/mnt/e"}, {`\\nas\share`, "/mnt/nas"}}
	if got := ParseMounts(in); !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseMounts:\n%q\nwant\n%q", got, want)
	}
}

func TestMountsLinux(t *testing.T) {
	m := Mounts{Distro: "Ubuntu-20.04", List: []Mount{{"C:", "/mnt/c"}, {"D:", "/win/d drive"}, {`\\nas\share`, "/mnt/nas"}}}
	for in, want := range map[string]string{
		`C:\Users\Me\AppData\Local\Orbit\claude\prompt.txt`: "/mnt/c/Users/Me/AppData/Local/Orbit/claude/prompt.txt",
		`c:\x`:                                 "/mnt/c/x",
		`C:\`:                                  "/mnt/c",
		`C:/Users/Me/x`:                        "/mnt/c/Users/Me/x",
		`D:\Notes\Meetings\2026-12-08`:         "/win/d drive/Notes/Meetings/2026-12-08",
		`\\NAS\Share\vault`:                    "/mnt/nas/vault",
		`\\wsl.localhost\Ubuntu-20.04\home\me`: "/home/me",
		`\\wsl$\ubuntu-20.04\home\me\x`:        "/home/me/x",
		`\\wsl.localhost\Ubuntu-20.04`:         "/",
	} {
		got, err := m.Linux(in)
		if err != nil || got != want {
			t.Errorf("Linux(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{`Z:\x`, `\\other\share\x`, `\\wsl.localhost\Debian\home`, `relative\x`, "", `C:x`,
		`C:\a\..\..\etc`, "C:\\a\nb", `\\nas\shared\x`} {
		if got, err := m.Linux(in); err == nil {
			t.Errorf("Linux(%q) = %q, no error", in, got)
		}
	}
	if _, err := m.Linux(`Z:\x`); err == nil || !strings.Contains(err.Error(), "isn't reachable from WSL") {
		t.Errorf("a drive WSL doesn't mount: %v", err)
	}
}

func utf16le(s string, bom bool) []byte {
	var b []byte
	if bom {
		b = []byte{0xff, 0xfe}
	}
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return b
}

func TestParseDistros(t *testing.T) {
	out := "  NAME                   STATE           VERSION\r\n" +
		"* Ubuntu-20.04           Running         2\r\n" +
		"  fsck-helper            Stopped         2\r\n" +
		"\r\n" +
		"  docker-desktop         Stopped         2\r\n" +
		"  docker-desktop-data    Stopped         2\r\n" +
		"  Ubuntu-20.04           Running         2\r\n" + // twice: once
		"  Bad;Name               Stopped         2\r\n" +
		"  Debian                 Stopped         1\r\n"
	want := []Distro{{"Ubuntu-20.04", true}, {"fsck-helper", false}, {"Debian", false}}
	for _, b := range [][]byte{utf16le(out, false), utf16le(out, true), []byte(out)} { // UTF-16, with a BOM, WSL_UTF8
		if got := ParseDistros(b); !reflect.DeepEqual(got, want) {
			t.Errorf("ParseDistros:\n%+v\nwant\n%+v", got, want)
		}
	}
	de := "  NAME          STATUS          VERSION\r\n* Ubuntu        Wird ausgeführt 2\r\n" // another language's header
	if got := ParseDistros(utf16le(de, false)); !reflect.DeepEqual(got, []Distro{{"Ubuntu", true}}) {
		t.Errorf("German: %+v", got)
	}
	for _, b := range [][]byte{nil, utf16le("Windows Subsystem for Linux has no installed distributions.\r\n", false)} {
		if got := ParseDistros(b); len(got) != 0 {
			t.Errorf("none: %+v", got)
		}
	}
}

func TestParseProbe(t *testing.T) {
	out := "Welcome to my shell!\n@orbit distro=Ubuntu-20.04\n@orbit home=/home/me\n@orbit shell=/usr/bin/zsh\n" +
		"@orbit interop=1\n@orbit mount=C:\\134 /mnt/c 9p rw,aname=drvfs;path=C:\\ 0 0\n@orbit mount=proc /proc proc rw 0 0\n" +
		"some profile output @orbit claude=/evil\n\n@orbit claude=/home/me/.local/bin/claude\r\n@orbit config=\n" +
		"@orbit version=2.1.337 (Claude Code)\n"
	got := ParseProbe(out)
	want := WSLInfo{Distro: "Ubuntu-20.04", Home: "/home/me", Shell: "/usr/bin/zsh", Claude: "/home/me/.local/bin/claude",
		Version: "2.1.337 (Claude Code)", Interop: true, Mounts: []Mount{{"C:", "/mnt/c"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseProbe:\n%+v\nwant\n%+v", got, want)
	}
	if got.ConfigFile() != "/home/me/.claude.json" {
		t.Errorf("ConfigFile: %q", got.ConfigFile())
	}
	bad := ParseProbe("@orbit distro=a b\n@orbit home=relative\n@orbit shell=/usr/bin/fish\n@orbit claude=claude\n@orbit config=/cfg\n")
	if bad.Distro != "" || bad.Home != "" || bad.Shell != "/bin/sh" || bad.Claude != "" || bad.Interop {
		t.Errorf("bad values kept: %+v", bad)
	}
	if bad.ConfigFile() != "/cfg/.claude.json" {
		t.Errorf("CLAUDE_CONFIG_DIR: %q", bad.ConfigFile())
	}
}

func TestDecodeWSL(t *testing.T) {
	if got := DecodeWSL(utf16le("There is no distribution with the supplied name.\r\n", true)); got != "There is no distribution with the supplied name.\n" {
		t.Errorf("%q", got)
	}
	if got := DecodeWSL([]byte("plain\r\n")); got != "plain\n" {
		t.Errorf("%q", got)
	}
}
