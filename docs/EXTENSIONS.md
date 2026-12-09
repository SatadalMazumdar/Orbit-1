# Orbit extensions

An extension is any program on your PC that asks Orbit for a few permissions. Once you allow it, it can show cards
on the island, send notifications, add commands to the launcher and the palette, and hear what you click. Orbit
never starts it: you run it yourself, Orbit only answers it. Everything goes over loopback on the same PC, with plain
HTTP and JSON, so any language works and no library is needed.

## Quick start (5 minutes)

You need Orbit running on this PC, and `curl`. Orbit listens on `http://127.0.0.1:17800` unless you changed the port
(the real address is in `endpoint.json`, see "Finding Orbit" below).

**1. Ask to connect.** Send your manifest. The `X-Orbit-Extension: 1` header is required.

```sh
curl -s http://127.0.0.1:17800/api/x/v1/connect -H 'X-Orbit-Extension: 1' \
  -d '{"id":"dev.hello","name":"Hello","permissions":["notify","island","commands"]}'
# {"expiresIn":300,"poll":"…","request":"3f9c…"}
```

**2. Allow it.** The island shows “Hello wants to connect to Orbit”. Click **Review**, or open Settings → Extensions,
and click **Allow**. You have 5 minutes.

**3. Collect your token, once.**

```sh
curl -s http://127.0.0.1:17800/api/x/v1/connect/3f9c… -H 'Authorization: Bearer <poll>'
# {"id":"dev.hello","state":"allowed","token":"orbx_…"}
TOKEN=orbx_…
```

Before you click Allow, this answers `{"state":"pending"}` (202). Keep the token: Orbit only stores a hash of it.

**4. Show a card with a progress bar and a button.**

```sh
curl -s -X PUT http://127.0.0.1:17800/api/x/v1/island/build -H "Authorization: Bearer $TOKEN" \
  -d '{"title":"Building","text":"step 3 of 10","progress":0.3,"sticky":true,
       "buttons":[{"id":"stop","label":"Stop","primary":true}]}'
```

The island shows “Hello: Building” with the bar. Send the same card again with a new `progress` to move the bar: it
updates in place, without flashing or announcing itself again.

**5. Hear the click.** Open the event stream in another terminal and click **Stop** on the card:

```sh
curl -sN http://127.0.0.1:17800/api/x/v1/events -H "Authorization: Bearer $TOKEN"
# event: hello
# data: {"enabled":true,"id":"dev.hello","permissions":["notify","island","commands"]}
#
# event: action
# data: {"button":"stop","card":"build","source":"island"}
```

That's it. Remove the card with `curl -X DELETE …/api/x/v1/island/build`, and the extension itself from Settings →
Extensions.

### The same in Python (no packages)

```python
import json, time, urllib.request as rq

ORBIT = "http://127.0.0.1:17800/api/x/v1"

def call(method, path, body=None, token=None, extra=None):
    h = {"Content-Type": "application/json", **(extra or {})}
    if token: h["Authorization"] = "Bearer " + token
    data = json.dumps(body).encode() if body is not None else None
    try:
        with rq.urlopen(rq.Request(ORBIT + path, data, h, method=method)) as r: return json.load(r)
    except rq.HTTPError as e: return json.load(e)

ask = call("POST", "/connect", {"id": "dev.hello", "name": "Hello", "permissions": ["island"]},
           extra={"X-Orbit-Extension": "1"})
print("Allow “Hello” in Orbit…")
while (got := call("GET", "/connect/" + ask["request"], token=ask["poll"]))["state"] == "pending":
    time.sleep(1.5)
token = got["token"]  # save it; denied or expired → no "token"

call("PUT", "/island/build", {"title": "Building", "progress": 0.3, "sticky": True,
     "buttons": [{"id": "stop", "label": "Stop"}]}, token)

events = rq.urlopen(rq.Request(ORBIT + "/events", headers={"Authorization": "Bearer " + token}))
kind = None
for line in events:
    line = line.decode().strip()
    if line.startswith("event: "): kind = line[7:]
    elif line.startswith("data: ") and kind == "action": print("clicked", json.loads(line[6:]))
```

### The same in Node (no packages, Node 18 or later)

```js
const ORBIT = "http://127.0.0.1:17800/api/x/v1";

async function call(method, path, body, token, extra = {}) {
  const headers = { "Content-Type": "application/json", ...extra };
  if (token) headers.Authorization = "Bearer " + token;
  const r = await fetch(ORBIT + path, { method, headers, body: body && JSON.stringify(body) });
  return r.json();
}

const ask = await call("POST", "/connect", { id: "dev.hello", name: "Hello", permissions: ["island"] },
  null, { "X-Orbit-Extension": "1" });
console.log("Allow “Hello” in Orbit…");
let got;
while ((got = await call("GET", "/connect/" + ask.request, null, ask.poll)).state === "pending")
  await new Promise((ok) => setTimeout(ok, 1500));
const token = got.token; // save it; denied or expired → no token

await call("PUT", "/island/build", { title: "Building", progress: 0.3, sticky: true,
  buttons: [{ id: "stop", label: "Stop" }] }, token);

const events = await fetch(ORBIT + "/events", { headers: { Authorization: "Bearer " + token } });
let kind, rest = "";
for await (const chunk of events.body) {
  const lines = (rest + Buffer.from(chunk).toString()).split("\n");
  rest = lines.pop();
  for (const line of lines) {
    if (line.startsWith("event: ")) kind = line.slice(7);
    else if (line.startsWith("data: ") && kind === "action") console.log("clicked", JSON.parse(line.slice(6)));
  }
}
```

Save it as `hello.mjs` and run `node hello.mjs`.

A fuller client in Go, with a running progress card, a Stop button and two commands, is `agent/cmd/orbit-ext-demo`
(`go run ./cmd/orbit-ext-demo` from `agent/`). It is a sample: it is not part of Orbit's release.

## Reference

### 1. Finding Orbit

Orbit listens on `http://127.0.0.1:17800` by default. While it runs it writes `<ConfigDir>/endpoint.json`:
`{"url":"http://127.0.0.1:<port>","version":"…","pid":n}`, and removes it when it stops. `ConfigDir` is
`%APPDATA%\Orbit` on Windows, `~/Library/Application Support/Orbit` on macOS and `~/.config/orbit` on Linux. A
client that sends a token should check that `pid` still runs: a file left by a crash may name a port someone else
uses by now.

### 2. Manifest

```json
{
  "id": "dev.example.builds",
  "name": "Build watcher",
  "version": "1.2.0",
  "description": "Shows the progress of your builds.",
  "author": "Alex",
  "homepage": "https://example.com/build-watcher",
  "icon": "hammer",
  "permissions": ["notify", "island", "commands"],
  "open": "http://127.0.0.1:4100"
}
```

- `id`: 3–64 characters, `[a-z0-9][a-z0-9.-]*`, unique. Reserved and refused (400): anything starting `orbit.`,
  `orbit-mcp`, and ids shaped like Orbit's remote agent ids (`ra-` and 12 hex digits).
- `name` 1–40, `version` ≤ 32, `description` ≤ 200, `author` ≤ 60 characters. Display only, cleaned of control and
  formatting characters, cut to length.
- `homepage`: an `https://` link, opened from Settings. Optional.
- `icon`: a dashboard icon name (the island draws it too), or a `data:image/png;base64,…` or
  `data:image/svg+xml;base64,…` image up to 64 KB (the dashboard only; the island uses `puzzle`). Default `puzzle`.
- `permissions`: what it asks for (3). Names this Orbit doesn't know are ignored, so a newer extension still
  connects to an older Orbit.
- `open`: a link to the extension's own page, `http://127.0.0.1:<port>/…`, `http://localhost:<port>/…` or
  `https://…`. Settings shows **Open**, and a notification can open it. This is the only thing Orbit ever opens for
  an extension. Optional.
- `run` is refused (400): Orbit starts no extension programs (see "Not back").

### 3. Permissions

| Name | Grants |
|---|---|
| `notify` | `POST /notify`: a system notification and an entry in Orbit's notification list. |
| `broadcast` | With `notify`: `"devices":"all"` also sends it to every paired PC and phone. |
| `island` | `PUT` and `DELETE /island/{card}`: up to 3 cards on this PC's island. |
| `commands` | `PUT /commands`: entries in the launcher and the palette. |
| `devices` | `GET /devices`: your devices' names, kinds, online state and battery. Read only. |

You choose which ones to grant when you allow the request, and can switch each off later in Settings →
Extensions. A call without its permission gets 403 `{"error":"permission \"island\" not granted"}`. A switched-off
extension gets 403 `{"error":"extension disabled"}` on everything except `GET /me` and `GET /events`.

### 4. Connect flow

1. `POST /api/x/v1/connect`, the manifest as the body, header `X-Orbit-Extension: 1`, no `Origin` header.
   → 202 `{"request":"<16 hex>","poll":"<secret>","expiresIn":300}`. 10 requests a minute at most. At most 4
   requests wait at a time (a 5th drops the oldest); the same `id` asking again replaces its earlier request.
2. Orbit shows a sticky island card “<name> wants to connect to Orbit” with **Review** (opens Settings →
   Extensions) and **Deny**, and lists the request at the top of Settings → Extensions with the asked permissions as
   switches, **Allow** and **Deny**.
3. Poll `GET /api/x/v1/connect/{request}` with `Authorization: Bearer <poll>` every 1–2 seconds:
   202 `{"state":"pending"}`; 200 `{"state":"allowed","id":"…","token":"orbx_…"}` exactly once, then 404;
   403 `{"state":"denied"}`; 404 when unknown or expired (after 5 minutes).
4. Allowed: the extension is saved, switched on, with the permissions you left on. An `id` that was already there
   keeps its switches and gets the new manifest and a new token; the old token stops working.

**Add manually**: Settings → Extensions → Add manually takes a pasted manifest, saves it with every asked permission
and shows its token once, to paste into the program. Use it for a program that can't show you a connect request.

### 5. API (`/api/x/v1`)

Every call: from this PC (loopback) only, `Authorization: Bearer orbx_…`, JSON bodies up to 64 KB, no `Origin`
header. A wrong token gets 401 after Orbit's usual failure delay.

| Method | Path | Body → answer |
|---|---|---|
| GET | `/me` | → `{id, name, version, kind:"service", enabled, permissions:[granted…], orbit:{version, device, name}}` |
| POST | `/notify` | `{title, body?, id?, open?, devices?, agent?}` → `{"ok":true}`. `title` ≤ 80, `body` ≤ 300. `id` (1–64 of `A–Z a–z 0–9 _ . : -`): the same `id` replaces the earlier entry. `open`: `"list"` (default, the click opens Orbit's notification list) or `"link"` (opens the manifest's `open`). `devices`: `"here"` (default) or `"all"` (needs `broadcast`). 10 a minute. |
| PUT | `/island/{card}` | `{title, text?, icon?, accent?, progress?, ttl?, ends?, sticky?, buttons?, agent?}` → `{"ok":true}`. 30 a minute. Below. |
| DELETE | `/island/{card}` | → `{"ok":true}` |
| PUT | `/commands` | `[{id, title, hint?, icon?, keywords?}]`, at most 50 → `{"ok":true}`. Replaces the whole list. 60 a minute. Below. |
| GET | `/devices` | → `[{id, name, kind, online, battery?:{level, charging}}]` |
| GET | `/events` | Server-sent events, below. One stream per extension; a new one ends the old. |

More than the rate allows gets 429. A field out of range gets 400 with the reason in `error`.

**Island cards.** `card`: 1–40 of `A–Z a–z 0–9 _ -`; Orbit names it `x:<id>:<card>` inside. Cards look like Orbit's
own in every island layout, and their title starts with the extension's name (“Build watcher: Deploying”) unless it
already does.

- `title` ≤ 60 (required), `text` ≤ 120.
- `icon`: a dashboard icon name, else the manifest's icon, else `puzzle`.
- `accent`: `""`, `"live"`, `"warn"` or `"bad"`.
- `progress`: 0–1, drawn as a thin bar under the text. 0 shows an empty bar; leave it out for no bar.
- `ttl`: seconds on screen, 5–86400, default 600. `sticky: true` keeps it until you delete it or it is dismissed.
- `ends`: an RFC 3339 time; the card counts down to it.
- `buttons`: up to 3 `{id, label, primary?}`, `id` 1–32 of `A–Z a–z 0–9 _ -`, `label` ≤ 24. A click only sends an
  `action` event; Orbit does nothing else.
- The same `card` again updates it in place. The island only announces a card again when its title changes.
- At most 3 cards per extension; a 4th replaces the oldest.

**Commands.** `id` 1–64 of `A–Z a–z 0–9 _ . : -`, `title` ≤ 60, `hint` ≤ 80, `icon` a dashboard icon name,
`keywords` up to 16 of ≤ 40 characters (searched, not shown). They show in the launcher and the palette as the title,
with the extension's name beside it, and running one sends an `action` event. They live in memory while the event
stream is open: send them again after you connect (on `hello`).

**Quiet.** In your quiet hours for AI agents, during a pause, in gaming mode, or when the extension is muted (by its
name, or by the name it sends as `agent`, the agent behind it), `/notify` only adds the entry to the list and
`/island/{card}` shows nothing. Nothing goes to other devices. The answer is still 200 and says so:
`{"ok":true,"quiet":true,"until":"<RFC 3339>"}` (`until` is left out for a muted extension). Don't retry: the person
sees the list when the quiet time ends. Do Not Disturb and privacy mode hold back the system notification as they do
for Orbit's own.

**Events** (`GET /events`, `text/event-stream`, a `: keep-alive` comment every 20 seconds):

```
event: hello        data: {"id":"dev.hello","enabled":true,"permissions":["notify","island"]}
event: enabled      data: {"enabled":false}         switched in Settings; the stream stays open
event: permissions  data: {"permissions":["notify"]}
event: action       data: {"source":"island","card":"build","button":"stop"}
event: action       data: {"source":"island","card":"build","button":""}         dismissed
event: action       data: {"source":"command","command":"new-task"}
event: action       data: {"source":"notification","notification":"n1"}
event: removed      data: {}                         removed in Settings; the stream ends, the token is dead
```

Switching an extension off, or removing it, takes its cards and commands away at once.

### 6. Dashboard API (`/api/extensions`)

For Orbit's own dashboard on this PC; an extension token doesn't work here.

| Method | Path | Body → answer |
|---|---|---|
| GET | `/api/extensions` | → `{"extensions":[Ext…],"pending":[{request, manifest, at}]}` |
| POST | `/api/extensions/pending/{request}` | `{allow, permissions?}` → `{"ok":true}`, 404 when gone |
| POST | `/api/extensions/add` | `{manifest}` → `{extension, token}`: Add manually |
| PATCH | `/api/extensions/{id}` | `{enabled?, permissions?}` → `Ext` |
| POST | `/api/extensions/{id}/token` | → `{"token"}`, the old one stops working |
| POST | `/api/extensions/{id}/action` | `{source:"command", command}` → `{"ok":true}`; 409 when not connected |
| DELETE | `/api/extensions/{id}` | → `{"ok":true}`; sends `removed` |

`Ext` is `{id, name, version, description, author, homepage?, icon, open?, kind, enabled, asked, permissions,
state, connectedAt?, commands?, cards, addedAt}`; `state` is `connected`, `idle` (on, no event stream) or `off`. The
dashboard's own stream gets an `extensions` event with the same object as `GET /api/extensions` when anything
changes (at most every 250 ms), and `hello.extensions`.

Config: `extensions` in config.json, `[{id, kind, enabled, manifest, permissions, token, addedAt}]`, `token` being
the SHA-256 of the real one. It never goes to the dashboard or to other devices. At most 32 extensions.

### 7. Next to Orbit MCP

Orbit MCP (`orbit mcp`, docs/PROTOCOL.md) uses the same `/api/x/v1` paths for its own connect flow and tokens. The
connect body decides who is asking: a body with an `id` other than `orbit-mcp` is an extension, any other body
(Orbit MCP sends `{name, version}`) is Orbit MCP. Tokens are
told apart by looking them up, so each side keeps its own checks and permissions. An Orbit MCP token can't do what
only extensions may, and an extension token can't do what only Orbit MCP may. A config written by 4.7 or earlier
that listed Orbit MCP as an extension still moves it to its own place.

### 8. Where it shows

- **Settings → Extensions**: waiting requests (with **Allow** and **Deny**), each extension with its icon, name,
  version, state and an on/off switch, and its page: description, author, permissions as switches, its commands,
  **Open**, **Homepage**, **New token** and **Remove**. Below them, **Add manually** and a link to this guide.
- **Island**: cards as Orbit's own, in every layout, titled with the extension's name.
- **Launcher and palette** (Ctrl K, and the quick launcher): each command, with the extension's name under it.
- **Notifications**: the list groups them under the extension's name and icon; the system notification goes the
  same way as Orbit's own.
- **Other devices**: only a notification sent with `"devices":"all"`, as Orbit's alert titled
  “<name>: <title>”.

### 9. Voice

Extension commands are ready for voice: each one gets the phrases “<title>”, “<title> in <name>” and “<name>
<title>”, and running it by voice sends the same `action` event (`agent/internal/server/extensions.go`,
`xtVoiceTargets`, tested in `TestExtensionEventsAndActions`). They are not yet in the list voice searches: that list
is built in `server/voice_open.go`, which this change leaves alone.

### 10. Safety

- Loopback only. Tailscale, the home network and browsers (any `Origin` or `Sec-Fetch-Site: cross-site` header) get
  403 on every route.
- On Windows and macOS the connecting program must belong to the same OS user as Orbit.
- `X-Orbit-Extension: 1` is required to connect. A web page can't add it without a preflight Orbit never allows.
- Nothing is granted until you allow it. At most 4 requests wait at a time, and each expires after 5 minutes.
- Orbit stores only the SHA-256 of each token and compares in constant time.
- Bodies over 64 KB are refused. Every string is cleaned of control and formatting characters and cut to length.
- A button only sends an event. Orbit opens nothing for an extension except the manifest's `open` link, and only
  when it is `http://127.0.0.1`, `http://localhost` or `https://`.
- Switching an extension off or removing it takes its cards and commands away at once.
- Cards never leave this PC. The only thing an extension can send to other devices is a notification with
  `"devices":"all"`, and only with `broadcast`.

## Not back

Orbit 4.8 removed extensions; these parts of the 4.7 design stay out.

- **The `process` kind** (a manifest with `run`): Orbit running other people's programs was the biggest risk and the
  most code; run your program yourself and connect.
- **The Home panel**: it took room on Home for every extension, and cards and commands cover what it was used for.
- **The `notes` and `notes_write` permissions**: your notes are the most private thing Orbit holds; use Orbit MCP
  for them, where every tool call is visible.
