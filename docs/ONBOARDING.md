# First-run setup (v4.2; two pages since 5.1)

A new install sets up the PC and pairs a phone on two pages. Nothing blocks: **Continue** is always on and **Later**
closes setup at any time (it counts as done, as before). Existing installs don't see it again (the "onboarded"
flag); Settings → About → **Run setup again** opens the same two pages. Every platform gets them (Linux and
`--demo` have no OS permissions to ask for, so page 1 is shorter there).

## 1. The two pages (dashboard, `setup/Setup.svelte`)

1. **Set up this PC** — one screen, no scrolling at 1280×800:
   - **"Is ‘<Wi-Fi name>’ your home network?"** **Yes** / **Not here** (a cable: "Is this network your home
     network?"). The `lan` row's `fix` and `no` (PROTOCOL 20.9). Answered: a quiet tick "Home network · <name>".
   - Only the OS permissions still missing, each with its button (`FirstPerms` with `missingOnly`).
   - What Orbit fixes by itself (firewall, start with the computer, the listener) shows a line only when it failed,
     with **Fix**. Nothing else is listed; with nothing to do the card reads "This PC is ready".
   - One closed line, **Away from home (optional)**: opens the short Tailscale explanation (install it on this
     device and the others, same account) and its buttons in place. With Tailscale connected: "Away from home: on".
   - The privacy line, then **Later** and **Continue**.
2. **Add your phone** — the QR ("Scan it with Orbit on your phone", where to get Orbit) and, on a confirmed home
   network, the 16-character code grouped in fours ("Or type this code in Orbit on your Android phone, or on another
   PC"; the iPhone scans only). When a phone pairs the QR turns into "✓ <phone> is connected", the connection check
   (`POST /api/setup/test`) runs by itself and says something only about a device that failed, with its fix. Then
   **Learn Orbit** (the drill, primary) and **Open Orbit**. **Back**, **Later**.

Page 1 checks again every 3 s while it waits on something and when the window comes back (from System Settings).
Without a way in yet (no confirmed home network, no Tailscale), the pairing code answers "Connect this PC to your
home Wi-Fi first." with the button that marks the current network as home, and half a line about Tailscale.

People updating answer the home question once per network from Settings → Connections (a quiet card) or the line
above Home's devices.

## 2. Setup API (local dashboard session)

| Method | Path | Body → Result |
|---|---|---|
| GET | `/api/setup` | → `{"platform":"windows"\|"darwin"\|"linux", "checks":[Check…], "away":bool, "ready":bool}` (≤ 4 s; slow parts cached 5 s) |
| POST | `/api/setup/fix/{fix}` | → `{"ok":true, "checks":[Check…]}` or `{"ok":false,"error":"…"}` |
| POST | `/api/setup/test` | `{}` → `{"results":[{id?, name, ip, kind:"pc"\|"phone", paired, ok, ms?, via?:"direct"\|"relay"\|"lan", error?}]}` (≤ 8 s, in parallel) |

`Check` = `{id, group:"tailscale"|"network"|"permissions"|"phone", title, detail, state:"ok"|"warn"|"bad"|"unknown",
optional?:bool, fix?:{id, label}, no?:{id, label}, network?, wired?}`. 5.1: the `tailscale.*` rows and
`listen.tailscale` are always optional ("Away from home"); a PC with no Tailscale and a confirmed home network is
`ready` (every required row ok but the phone).

| id | ok when | Fixes |
|---|---|---|
| `tailscale.installed` | the CLI is found (`platform.TailscaleCLI`) | `tailscale.install` → opens https://tailscale.com/download |
| `tailscale.running` | `status --json` answers, `BackendState` = `Running` | `tailscale.open` → starts the Tailscale app (Windows `tailscale-ipn.exe`, macOS `open -a Tailscale`) |
| `tailscale.login` | logged in; detail “you@example.com · tailnet name” | `tailscale.open` (`NeedsLogin`: `tailscale.login` → `tailscale login` without a console, opens the browser) |
| `tailscale.address` | this PC has a 100.x address; detail “100.101.102.103 · desk.tailnet.ts.net” | — |
| `firewall` | Windows: Orbit's inbound rule exists and is enabled (allow TCP <port> for Orbit.exe; private + Tailscale's profile); macOS: application firewall off, or on and Orbit not blocked | Windows `firewall.allow` → adds the rule (one UAC prompt, the same helper the home-network transport uses); macOS `firewall.open` → System Settings → Network → Firewall |
| `listen.tailscale` | Orbit answers `GET http://<100.x>:<port>/health` from itself | `listen.restart` → re-binds the listeners |
| `lan` (required only without Tailscale) | home network transport on and listening; on a current network neither confirmed nor answered it asks “Is “<network>” your home network?”, with or without Tailscale (5.1) | `lan.on` → turns it on (`lanAuto`, `lan.enabled`); `lan.trust.<tag>` → “Yes”: trusts that network, only while the PC is still on it, and turns it on; `lan.nothome.<tag>` → “Not here”: never asked again for that network, nothing served |
| `os.<id>` | that OS permission granted | `os.<id>` → its System Settings page (existing `OpenOSPerm`) |
| `autostart` | Orbit starts with the computer | `autostart.on` |
| `phone.paired` | at least one phone paired | — (page 2 pairs) |

## 3. Pairing a phone from the PC over Tailscale (removed in 5.0.0)

Removed in 5.0.0: the PC no longer offers pairing to a phone. **Send to my phone** on the dashboard's *Your phone*
slide, `GET`/`POST /api/pair/tailnet`, the phone's listener on TCP 17801 of its Tailscale address, its “Pair with
<PC>?” dialog and notification, and Settings → Connections → *Pairing requests from PCs* are gone. A phone pairs by
scanning the PC's QR code, or by typing the PC's address and code in Orbit on the phone (PROTOCOL 19.2). Mixed
versions: PROTOCOL 37.

## 4. Android onboarding (two pages, HOMEFIRST)

No welcome page, no Tailscale page, no test page, no done page. Settings → About → **Run setup again** opens the same
two pages.

1. **Connect to your PC** — one helper line (“On your PC: open Orbit, then Add a phone.”), **Scan the code on your PC**
   (the camera is asked for then) and **Type a code instead** (the 16-character code the PC shows,
   `ABCD-EFGH-JKMN-PQRS`, PROTOCOL 20.1b: the phone finds the PC on the Wi-Fi by the existing discovery broadcast and
   pairs only with the PC whose key gives the typed check; a Tailscale address with the 8-character code is still
   there under **Use a Tailscale address instead**). No Tailscale is needed: a QR or code pairs over the home network.
   Once a PC is paired the page shows **✓ Connected to <PC>** while the connection test runs by itself (two
   authenticated pings over whatever transport answers); it speaks only when that fails (“Can't reach it: …”, a hint,
   **Try again**) and otherwise moves on to page 2 by itself after about a second. **Skip for now** goes on without a
   PC; **Add another PC** scans again.
2. **Allow what you'll use** — the **Permissions page** (the same page as Settings → Permissions, `ui/Permissions.kt`):
   - on top, the privacy line, the same words on Android, iPhone and Mac: “Your data stays on your own devices: on
     your home Wi-Fi, over Tailscale if you add it for away from home, or over Bluetooth between them. Nothing is sent
     to us or shared with anyone else.” and one sentence naming the exceptions (the phone's location comes from
     Android's location service, Google's on phones with Google services; Android's crash reports if the user allowed
     them; what the user sends to an AI agent on their PC), with **What leaves this device** (the short list of
     docs/TRANSPARENCY.md *Android app*);
   - **Allow all**: every runtime permission in one request (Android shows its dialogs one after another; location,
     SMS and calls show Orbit's prominent disclosure first), background location on its own once location is
     allowed, then each special access (unrestricted battery, notification access, full-screen alerts on 14+, Do Not
     Disturb access) one at a time as “Next: …” with **Open Settings** / **Skip** / **Stop**; coming back moves on.
     Nothing is asked twice in one run, and a permission Android stopped prompting for is left to its row;
   - one row per permission and special access this Android version has (8–12: notifications are a settings page;
     10+: location all the time; 12+: nearby devices; 13+: notifications prompt, videos; 14+: full-screen alerts;
     Calls & SMS rows only with phone service): what Orbit uses it for and what stops working without it, its state
     and one button (**Allow** / **Open Settings**);
   - every row is optional. At the bottom: **Learn Orbit** (primary: setup is marked done and the drill opens over
     Home — it no longer waits for setup to be finished) and **Open Orbit**.
   Allowing SMS or Phone here turns on Calls & SMS, allowing notification access turns on Notifications (with a toast
   saying where to turn them off); a module turned off later stays off.

Before → after (a new person with one PC, not counting permission prompts): 5 pages and 6 taps (Continue, Next on
the Tailscale page, Scan QR, Pair, Next on the test, Open Orbit) → 2 pages and 3 taps (Scan, Pair, then Learn Orbit or
Open Orbit; page 1 moves on by itself).

### iPhone

Still two screens, same order as before (the permissions page first, then Home's welcome card with **Connect to your
PC**). The permissions page no longer lists Tailscale as something Orbit needs: “What Orbit can use” (push and the
microphone rows), “Asked when needed” (Camera; Local Network, now “to reach your PCs over your home Wi-Fi”) and
“Optional”: **Away from home** (On / Off, how to add Tailscale, **Get Tailscale**). When the first PC is paired, Home
offers **Learn Orbit** once (“Connected to <PC>”: Learn Orbit / Later), which opens the drill.

After first run nothing asks for a permission by itself. A feature opened without its permission shows one
dismissible notice whose button opens the Permissions page at that row (Home: “Allow Nearby devices to show earbud
and watch battery.”). Asked in context, because the feature is useless without it or Android requires it then:
turning on a module (Calls & SMS, Notifications), *Show Wi-Fi name*, the calendar, screenshot and photo switches,
starting the microphone link, adding a Bluetooth device, **Scan QR** (the camera, when missing; refused: “Scanning
needs the camera. Or pair with Enter address and code.”), a PC asking for the camera, *Play on PC speakers* (Android's
screen-capture consent, every time) and picking a Bluetooth tag (Android's companion-device chooser).
