# Security policy

Orbit can lock, shut down and (optionally) remotely control your devices, so security reports get the highest
priority.

## Reporting a vulnerability

**Report privately through GitHub private security advisories. Never open a public issue for a vulnerability.**

1. Open the repository's **Security** tab → **Report a vulnerability** (this creates a private advisory that only
   you and the maintainers can see).
2. Include:
   - the Orbit version (`Orbit.exe version` / `orbit version`, or the phone app's *Settings → About*) and the OS
     version;
   - what an attacker needs (same tailnet? same Wi-Fi? a paired device? a local user account? Bluetooth range?);
   - steps or a proof of concept, and the impact you see.

Please don't put vulnerability details in public issues, discussions, pull requests or commits before a fix is
released. If private reporting isn't available on the repository for some reason, open an issue titled
"Security contact" **without any details** and we will set up a private advisory for you.

## What to expect

- **First response within 7 days** of your report.
- We confirm the issue, agree on severity with you, and work on a fix in the private advisory.
- We publish the advisory (with a CVE where it applies) when the fixed release is out, and credit you unless you
  prefer not to be named.
- Please give us 90 days, or until a fix ships if that's sooner, before publishing details yourself.

## Supported versions

Only the **latest release** receives security fixes. Older versions are not patched; update to the latest release
on Windows, Android, Ubuntu Linux and macOS. The iPhone app is experimental: reports are welcome and fixed in the
latest build only.

## Scope

In scope: the desktop agent on Windows, Ubuntu Linux and macOS (agent, dashboard, installer and packages), the
Android app (both the GitHub and Play builds), the experimental iPhone app, the protocol
(`docs/PROTOCOL.md`), and the build and release signing scripts.

Especially interesting:

- anything that lets a device that is **not paired**, or not on your own Tailscale account, run an action, read
  data, or pair silently;
- the home-network listener or discovery running on a network you didn't trust (for example a café Wi-Fi with the
  same name as yours), or an unpaired device on your home network learning more than "Orbit runs here";
- on the home network, a PC token working without that PC's pinned key, a pairing code reaching a key other than
  the one its check characters name, or a PC trusting a key it learnt from a discovery answer (PROTOCOL 20.1b);
- escaping a paired device's permissions (allow / ask / deny), or a remote device making a prompt look like a local
  one;
- remote control outside the intended scope: phone → PC control over anything other than Tailscale or your home
  network, phone → phone control, or PC → phone control other than through ADB or the phone's own control stream
  (PROTOCOL 52: opened by the paired phone itself over its pinned link and carried out by its *Control from your
  PC* Accessibility service);
- phone control through the Orbit app (PROTOCOL 52): `GET /api/control/stream`, `POST /api/control/reply` or
  `POST /api/control/screen` answering anything but the paired phone itself (not this PC's dashboard, another PC,
  another phone, or Bluetooth); a screen session id letting another device upload, or working twice or after 60 s;
  anything the dashboard sends reaching a phone other than through the placed arrangement or an open Phone screen;
- shared mouse and keyboard (PROTOCOL 51): `POST /api/sharemouse/in` taking input from anything other than a paired
  PC whose *screen control* permission isn't deny (and, on ask, after the person said yes) on a PC with *Let my other
  PCs use their mouse here* on; keys or clipboard text leaving over anything but that pinned link, the phone's adb
  link or the phone's own control stream, or reaching a log (screen frames from a phone included); the hooks staying in after the mouse came back or after Ctrl+Alt+Esc, or keys or buttons
  left held on a device the mouse left; this PC's mouse crossing while it is locked or on the secure desktop;
- a local, unprivileged process abusing Orbit (named pipe, D-Bus, toast activation, loopback API, files it opens)
  to do something the user didn't ask for;
- Orbit changing the system in a way that isn't listed in [docs/TRANSPARENCY.md](docs/TRANSPARENCY.md) or isn't
  undone by uninstall.

Out of scope: attacks that need an already compromised Tailscale account, admin/root on the PC, or physical access
to an unlocked device; denial of service from devices you paired yourself; antivirus false positives (see
[docs/TRANSPARENCY.md](docs/TRANSPARENCY.md#why-antivirus-might-still-warn); tell us in a normal issue).

By design: screenshots saved on a phone go to its public `Pictures/Orbit` folder, readable by any app with photo
access.

Known limit on shared PCs: while *Phone screen* over Wireless debugging is in use, Orbit's own adb server
(`127.0.0.1:15037`) answers any program on the PC, including another user's, and adb has no way to tell them apart.
Through it, that program can reach the connected phone as adb does. Orbit stops this server 2 minutes after the
phone's screen, its app windows and the shared mouse stop using it, and when Orbit quits (PROTOCOL 24). On a PC that
other people also sign in to, use the *Orbit app* setting for the phone's screen, which uses no adb.

Known limit of admin mode for screen sharing (Windows, PROTOCOL 48.4): its SYSTEM helper starts a session only for a
device that proves the admin password, which is set at the PC and checked by the helper itself, so a program running
as you can't start one on its own. Such a program can, though, read one challenge and the device's answer to it from
Orbit's memory and try passwords against them offline (PBKDF2-SHA256, 600,000 rounds): use a long password, such as a
phrase of several words. While you have an admin session open, such a program runs in the same account as Orbit and
can interfere with that session. Closing that as well would need every input event signed by the viewing device.

If an older Orbit (5.1.0) set admin mode up, its helper has no password and serves any program running as you until
you set a password or remove admin mode in Orbit's Settings (both ask for Windows' permission). Orbit can't remove it
on its own: until you do, it shows a security notification on that PC when it starts and once a day.

## Verifying releases

Every release publishes `SHA256SUMS`: check a download against it before you install it. Orbit doesn't update
itself; each device installs new versions by hand from the release page, the Microsoft Store or Google Play. The
release signing keys (Android keystore, Authenticode, Apple) are never in this repository; release builds load them
from the build machine or CI secrets. Forks sign with their own keys (see
[CONTRIBUTING.md](CONTRIBUTING.md#signing-your-own-builds)).
