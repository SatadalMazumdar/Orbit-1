# Orbit privacy

*Last updated: 8 December 2026*

Orbit is free, open-source software. It connects your own PCs and phones to each other. We, its maintainer and
contributors, run no Orbit server and have no account system, so your data never reaches us and we store none of
it. What Orbit keeps stays on your own devices. The one thing that can reach us is a crash report, and only if you
let your phone send them (see below).

## Who we are

Orbit is published at [github.com/pyANSH/Orbit](https://github.com/pyANSH/Orbit). To reach us, open an issue there.
For anything private, use the repository's **Security** tab → **Report a vulnerability**: only you and the
maintainers can see it ([SECURITY.md](SECURITY.md)).

## The short version

- No account, no sign-up, no Orbit server.
- No analytics, no tracking, no ads. We don't sell or share anything about you.
- Your devices talk to each other directly: over your own Tailscale network, your home Wi-Fi, or Bluetooth.
- Orbit doesn't check for updates and never updates itself.
- A few things leave your devices, each one named below, and almost all of them only when you turn them on.

## What stays on your devices

Settings, pairings, logs, clipboard history, Orbit Notes, meeting recordings and files you receive are kept on the
device they belong to. Logs leave out message text, phone numbers and tokens; on a PC with voice on, they do note
the commands and questions you say to Orbit.

The music screen (Windows, off until you turn it on) listens to what your PC plays and reads the captions Windows
Live Captions or your browser already shows, to put the words, bars and a mood on your screens. It shows them and
keeps nothing: the sound is looked at a fraction of a second at a time, the last few caption lines stay in memory
only while the song plays, nothing is written to disk or the log, and nothing leaves the PC.

On iPhone, the app shares your paired PCs, the last device list and a copy of each PC's pairing token with its own
widgets and share extension, on that iPhone only, so they can reach your PCs while the app is closed. Files your PCs
send to it are saved in Files › On My iPhone › Orbit.

What one of your devices shares with another goes only to the devices you paired yourself, and only for the
features you turned on: notifications, texts, calls, contacts' names, files, clipboard, photos, battery, location,
calendar, what's playing, screen and sound. It travels:

- **over Tailscale**, encrypted end to end (WireGuard). Orbit accepts only devices on your own Tailscale account;
- **over your home Wi-Fi**, if you turn that on, encrypted (TLS 1.3, with keys checked at pairing). On it, Orbit
  announces itself so your devices find each other; an unpaired device learns only that Orbit is there;
- **over Bluetooth**, between devices next to each other.

## When something leaves your devices

Each of these is listed with what is sent and to whom. Everything not listed here stays between your own devices.

| What | When | What is sent, and to whom |
|---|---|---|
| **Tailscale** | Whenever you use Tailscale | Tailscale's service knows your devices' names and addresses, and relays traffic it can't send directly. That traffic stays end-to-end encrypted: Tailscale can't read it. [Tailscale's privacy policy](https://tailscale.com/privacy-policy) covers your Tailscale account. |
| **Speech models** (Windows) | Only when you turn on voice commands, or install the Heavy model or the natural voice | Orbit downloads the files once from the sherpa-onnx project on GitHub and checks each against a fingerprint built into Orbit. GitHub sees the download, like any download. Your voice is never sent: speech is turned into text on your PC. |
| **Ask Claude** (Windows) | Only with *Ask Claude* on, when you ask a question | The words you said after “Orbit, ask Claude” go, as text, to Claude Code on your PC, which sends them to Anthropic under your own Claude account. Claude Code may read the folder you chose and your Orbit Notes, and search the web. Audio is never sent. |
| **Meeting answers** (Windows) | Only when you ask for an answer during a meeting | The last few minutes of the meeting's transcript (at most about 8,000 characters) and your *Instructions for Claude in meetings* go to your Claude Code, as above. Until you ask, the transcript stays in memory on your PC. |
| **Meeting notes** (Windows) | Only with *Record meetings* and *Ask Claude* on, after a recorded meeting | The whole transcript goes to your Claude Code, which may look at the meeting's screenshots and your notes to write the notes. The audio is never sent. |
| **AI agents you connect** | When an agent on your PC uses Orbit (Orbit MCP or hooks), or you answer an agent from your phone | What Orbit gives that agent (your answers, notes it reads) goes wherever that agent sends it. For Claude Code, that is Anthropic. |
| **A notes vault in a cloud folder** | Only if you put Orbit Notes in Google Drive, OneDrive, iCloud or another synced folder | That app uploads the folder, including any meeting recordings saved in it. Orbit itself sends nothing to it. |
| **Phone location** (Android) | Only with location allowed (Locate, left-behind alerts) | Orbit asks Android for the location. On phones with Google services, Android's location service is Google's and follows Google's terms. Orbit sends nothing to Google itself and contains no Google library. While your phone is still on the same Wi-Fi, the left-behind watch asks for no location at all. |
| **Find Hub tags** (Android) | When you tap Find on a Find Hub tag | Orbit opens Google's Find Hub app or its website. Orbit can't ring or locate those tags itself. |
| **iPhone push** (preview) | Only with Settings → Labs → *iPhone push* on, and only for an iPhone that registered for it | An AI agent's question or call, and links, text, files and Find my phone a PC sends that iPhone, go through the push relay the iPhone registered to Apple's push service, sealed so the relay and Apple can't read them. On the iPhone it is off until you turn on *Notifications while closed* and type a relay's address. |
| **Links you open** | Only when you click or tap one | A map of a location (Google Maps), Find Hub, the Play Store or Tailscale's download page opens in your browser or that app. |
| **Crash reports** | Only if you let your phone share diagnostics | Orbit has no crash reporting of its own. If you allowed it, Android (Google) or iOS (Apple, also in TestFlight) can pass a crash report to us: where in the code it crashed, the device model and the system version. Not your data. |
| **App stores** | If you install from Google Play or the Microsoft Store | The store installs and updates Orbit under its own privacy policy and gives us its usual statistics, such as install counts. Downloads from GitHub show us only a download count. |

## Phone permissions

Every permission is optional. Orbit explains each one before Android asks, and works without it; only the feature
that needs it stays off. You can take any of them back in Android's settings.

| Permission | What it is for |
|---|---|
| Notifications | Rings, files, messages and alerts from your other devices |
| Notification access | Your phone's notifications and what's playing, on your PCs |
| SMS | Read and reply to your texts on your PCs |
| Phone, call log and contacts | Who's calling, with their name; answer, decline or place calls from your PCs |
| Location, and location all the time | The Wi-Fi name, where your phone and accessories were last seen, left-behind alerts |
| Nearby devices (Bluetooth) | Your earbuds' battery, ringing a tag, knowing when your phone is near your PC |
| Calendar | Your next meetings on your PCs, if you turn that on |
| Photos and videos | New screenshots to your PC, and browsing your photos from your PC, if you turn those on |
| Microphone | Your phone as your PC's microphone, while you use it |
| Camera | Scanning a PC's pairing code, and your phone's camera on your PC, while you use it |
| Do Not Disturb access | Do Not Disturb and focus set from your PC |
| Screen capture (asked each time) | Your phone's screen, or its sound, on your PC |
| Unrestricted battery, full-screen alerts | Rings and calls that arrive while the phone sleeps |

The iPhone app asks for the camera only when you open its pairing scanner (the Camera app scans the code too), for
Local Network only when you turn on Home network or scan a code from a PC without Tailscale, for the microphone only
when you use the iPhone as a PC's microphone (the sound goes only to that PC, and only while that screen is open),
and for notifications only when you turn on *Notifications while closed*. On a PC, what Orbit asks
for (microphone for voice, Accessibility and Screen Recording on a Mac, one firewall rule on Windows) and why is in
[docs/TRANSPARENCY.md](docs/TRANSPARENCY.md).

## Meeting recordings

Recording is off until you turn on *Record meetings* (Windows). Before anything is saved, Orbit offers a message you
can paste into the meeting chat to tell the others, and waits for **Start recording**; **Skip** deletes that
meeting's recording. Recording other people usually needs their consent, and asking for it is up to you. Recordings
are saved in your Orbit Notes folder on your PC; the audio and screenshots are deleted after 30 days unless you
change that.

## Deleting everything

- **Unpair a device** in Orbit to cut it off at once: its token stops working.
- **Windows:** `Orbit.exe uninstall --purge` removes Orbit and its data folder.
- **Linux:** `orbit uninstall --purge`, then remove the package.
- **Mac:** delete Orbit and `~/Library/Application Support/Orbit`.
- **Android and iPhone:** uninstall the app; the system deletes its data.
- Files sent to you (`Downloads/Orbit`), screenshots saved on a phone (`Pictures/Orbit`) and your Orbit Notes
  folder (with any meeting recordings) are ordinary folders. They stay until you delete them.

We hold none of your data, so there is nothing to ask us to delete.

## Children

Orbit isn't made for children. It sends us nothing about anyone, children included.

## Changes to this page

When Orbit changes what it sends or keeps, we update this page and the date at the top. Every earlier version is in
the repository's history.
