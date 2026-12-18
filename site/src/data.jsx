export const GH = 'https://github.com/pyANSH/Orbit'

export const icons = {
  bell: <><path d="M6 16V11a6 6 0 0 1 12 0v5l2 2H4z" /><path d="M10 20a2 2 0 0 0 4 0" /></>,
  call: <path d="M5 4h4l2 5-2.5 1.5a11 11 0 0 0 5 5L15 13l5 2v4a2 2 0 0 1-2 2A16 16 0 0 1 3 6a2 2 0 0 1 2-2" />,
  clip: <><rect x="8" y="3" width="8" height="4" rx="1" /><path d="M8 5H6v16h12V5h-2" /></>,
  file: <><path d="M14 3H6v18h12V7z" /><path d="M14 3v4h4" /></>,
  scr: <><rect x="3" y="4" width="18" height="12" rx="2" /><path d="M8 20h8M12 16v4" /></>,
  mouse: <><rect x="7" y="3" width="10" height="18" rx="5" /><path d="M12 7v3" /></>,
  note: <><path d="M5 3h10l4 4v14H5z" /><path d="M9 11h6M9 15h4" /></>,
  bot: <><rect x="5" y="8" width="14" height="11" rx="3" /><path d="M12 4v4M9 13h0M15 13h0" /></>,
  sms: <path d="M4 5h16v11H8l-4 4z" />,
  pin: <><path d="M12 21s-7-6.2-7-11a7 7 0 0 1 14 0c0 4.8-7 11-7 11z" /><circle cx="12" cy="10" r="2.5" /></>,
  pulse: <path d="M3 13h4l3 6 4-14 3 8h4" />,
  devices: <><rect x="2" y="4" width="13" height="10" rx="1.5" /><rect x="17" y="7" width="5" height="10" rx="1" /><path d="M6 18h5" /></>,
}

export const jobs = [
  ['bell', 'Notifications', "Your phone's alerts on your PC. Reply and clear them there."],
  ['call', 'Calls and texts', "Answer calls and send SMS from the keyboard you're at."],
  ['clip', 'Clipboard', 'Text and images, copied on one device, pasted on another.'],
  ['file', 'Files and folders', 'Up to 8 GB, resumable, waits for offline devices.'],
  ['scr', 'Screen sharing', 'See and use any PC or your phone from another device.'],
  ['mouse', 'Mouse and keyboard', 'Slide the cursor across to your laptop or phone.'],
  ['note', 'Notes', 'A synced Markdown vault, Obsidian compatible.'],
  ['bot', 'Agent approvals', 'Answer AI agents on the island or your phone.'],
]

export const stories = [
  {
    tag: 'Phone and PC',
    title: 'Use your phone without picking it up.',
    lede: "Answer calls, reply to texts and clear notifications from your PC. See your photos and your phone's screen when you allow it. Coming from Phone Link or KDE Connect? Calls and notifications that keep working, no Microsoft account, and you pair once.",
    ticks: [
      ['Lost it in the sofa?', 'Ring it from any PC and see where it was last.'],
      ['Left your earbuds at the café?', 'Every device tells you where they were.'],
      ['Widgets, Quick Settings tiles', 'and a share target on Android.'],
    ],
    vis: 'phone',
  },
  {
    tag: 'Between devices',
    title: 'Copy here. Paste there.',
    lede: 'Clipboard text and images, links, files and folders move both ways. With your laptop beside you, push the mouse off the edge of the screen and it carries on there, keyboard and copy-paste included.',
    ticks: [
      ['Files up to 8 GB.', "A transfer resumes after a drop and waits for a device that's offline."],
      ['Shared mouse and keyboard', 'on Windows, Mac and Linux.'],
      ['Reach your PC from the sofa:', 'wake, lock, sleep, control music, or see and use its screen.'],
    ],
    vis: 'move',
  },
  {
    tag: 'Notes, voice and meetings',
    title: 'A second brain your agents can read.',
    lede: 'Orbit Notes is a Markdown vault, compatible with Obsidian, synced between your PCs with an offline copy on your phone. Agents search, read and write it, and can hand you a checklist to tick off anywhere.',
    ticks: [
      ['Say “Orbit, pause”', 'or ask Claude a question and hear the answer (Windows, Mac).'],
      ['In a call, Orbit follows the meeting', 'and suggests what to say. With recording on, it writes the notes for you.'],
      ['All of it stays off', 'until you turn it on. Speech becomes text on your own PC.'],
    ],
    vis: 'notes',
  },
]

export const todo = [
  ['Write release notes', true],
  ['Check SHA256SUMS for every build', true],
  ['Record the demo video', false],
  ['Post the launch thread', false],
]

export const parts = [
  ['MCP server', 'notify, ask, call_me, report, notes and files for any agent.'],
  ['Agent hooks', 'Approve Claude Code steps from the island or phone.'],
  ['Any script', <>One command for cron jobs and builds: <code>orbit notify</code>, <code>orbit done -- make</code>.</>],
  ['Orbit Notes', 'Markdown and databases your tools read and write.'],
  ['Daily digest', 'Routines write reports to Google Drive; Orbit sums them up each morning.'],
  ['Remote agents', 'Servers and VMs reach you through your desk PC.'],
  ['Orbit Launcher', 'An Android home screen with Orbit one swipe away.'],
  ['Open protocol', 'Documented API and GPL source to fork and extend.'],
]

export const facts = [
  [<>0 <small>servers</small></>, 'No account, no cloud relay, no analytics. Nothing sits in the middle of your devices.'],
  ['TLS 1.3', 'Every device pairs with a one-time code and gets its own key, pinned at pairing, and its own token.'],
  ['Allow, Ask, Deny', 'Each feature has its own switch and each device its own permissions. Every remote session is confirmed on the PC.'],
  ['GPL-3.0', <>Free software. Read the code, build it yourself, or check every download against <code>SHA256SUMS</code>.</>],
  ['No self-updates', 'Orbit never updates itself. You choose when a new version arrives.'],
  ['Every change listed', 'Everything Orbit changes on your PC is listed in its transparency doc, with how to undo it.'],
]

export const steps = [
  ['Install on your PC', <>Microsoft Store, <code>Orbit.exe</code>, a <code>.deb</code> for Ubuntu, or the Mac DMG. Setup asks what you want Orbit for and turns on only that.</>],
  ['Install on your phone', 'Google Play or the APK from GitHub. Each permission explains itself before Android asks.'],
  ['Scan to pair', "Open Pair a device on the PC and scan the QR code. The code works for 5 minutes. That's it."],
]

export const platforms = [
  ['Windows 10/11', 'Tray app, dashboard, the island, voice, meetings', 'Full', 100],
  ['Android 8+', 'App, widgets, Quick Settings tiles, share target, agent calls', 'Full', 100],
  ['Ubuntu 22.04/24.04', 'Desktop agent; agent questions as desktop notifications', 'Full', 80],
  ['macOS 14+', 'Desktop agent with the island', 'Limited', 55],
  ['iPhone (iOS 17+)', 'Devices, controls, text and links, agent questions', 'Experimental', 30],
]

export const mcpCmds = {
  Linux: 'claude mcp add --scope user orbit -- /usr/bin/orbit mcp',
  Windows: 'claude mcp add --scope user orbit -- "C:\\Users\\<you>\\AppData\\Local\\Programs\\Orbit\\Orbit.exe" mcp',
  macOS: 'claude mcp add --scope user orbit -- /Applications/Orbit.app/Contents/MacOS/Orbit mcp',
}

export const works = [
  ['Claude Code', 'MCP and hooks'],
  ['Codex', 'MCP and hooks'],
  ['Cursor', 'MCP and hooks'],
  ['Gemini CLI', 'MCP and hooks'],
  ['OpenCode', 'MCP and hooks'],
  ['Claude routines', 'Daily digest'],
  ['ChatGPT tasks', 'Daily digest'],
  ['T3 Code', 'Calls say “in T3 Code”'],
]

export const never = ['A chat window', 'A code reviewer', 'A session manager', 'Another agent']
