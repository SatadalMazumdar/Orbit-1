import { useEffect, useState } from 'react'

// Status follows what the agent ships today: "live" is in Orbit now, "soon" is on the roadmap.
const features = [
  ['voice', 'Answer by voice', 'Orbit reads the question aloud. You answer out loud, your PC writes it down, and the agent gets the text.', 'live'],
  ['context', 'Just enough to decide', 'Project folder, branch, a one-line summary and the exact command. No chat, no diff, and never the full path.', 'live'],
  ['buttons', 'Answer any way you like', 'Tap a quick answer, decline, type a reply, or say it out loud and check the words before they go.', 'live'],
  ['handback', 'Hand back to your agent app', 'Calls already say when an agent runs in T3 Code. Next: one tap opens that exact thread on your PC. Orbit delivers the question; your agent app keeps the conversation.', 'soon'],
  ['wake', 'Answer late, it still lands', 'Missed the call? Answer later from your phone. Claude Code wakes up with your answer, even after it went idle.', 'live'],
  ['queue', 'One ring, not three', 'When several agents need you, Orbit rings once, shows how many are waiting, and rings the next as soon as you answer.', 'live'],
  ['fallback', 'A safe default if you miss it', 'The agent says what it will do if you don\'t answer: skip the migration, park the task. The call shows it; when time runs out, the agent goes ahead with it.', 'live'],
  ['presence', 'Agents know when you step away', 'Orbit tells Claude Code, Codex, Gemini CLI and Cursor the moment you leave the desk and when you\'re back, so they save questions for one call. Other agents hear it with their next Orbit answer.', 'live'],
  ['ladder', 'You choose how far it goes', 'The island first, then a notification, then a ring. Set it per agent and per level of urgency. Out of the box everything may ring, as today.', 'live'],
]

const glyph = {
  voice: <><rect x="9" y="3" width="6" height="11" rx="3" /><path d="M5 11a7 7 0 0 0 14 0M12 18v3" /></>,
  context: <><path d="M6 3h9l4 4v14H6z" /><path d="M9 11h7M9 15h5" /></>,
  buttons: <><rect x="6" y="2" width="12" height="20" rx="3" /><path d="M9 16h6" /></>,
  handback: <><path d="M14 4h6v6M20 4l-9 9" /><path d="M18 14v6H4V6h6" /></>,
  queue: <><rect x="4" y="4" width="16" height="4" rx="1.5" /><rect x="4" y="10" width="16" height="4" rx="1.5" /><rect x="4" y="16" width="16" height="4" rx="1.5" /></>,
  fallback: <><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></>,
  presence: <><circle cx="12" cy="8" r="4" /><path d="M4 21a8 8 0 0 1 16 0" /></>,
  ladder: <><path d="M7 3v18M17 3v18M7 8h10M7 13h10M7 18h10" /></>,
  wake: <><path d="M12 3v3M5.6 5.6l2.1 2.1M3 12h3M18.4 5.6l-2.1 2.1M21 12h-3" /><circle cx="12" cy="15" r="5" /></>,
}

const queue = [
  { agent: 'Claude Code', where: 'api · feat/billing', summary: 'Migration adds a column to invoices', cmd: 'npm run db:migrate', fallback: 'Skips the migration and keeps testing' },
  { agent: 'Codex', where: 'web · fix/login', summary: 'Tests pass; wants to push the branch', cmd: 'git push origin fix/login', fallback: 'Leaves the branch unpushed' },
  { agent: 'Cursor', where: 'mobile · main', summary: 'Wants to bump React Native to 0.76', cmd: 'npm i react-native@0.76', fallback: 'Parks the upgrade for later' },
]

const steps = [
  ['Island', 'At your PC'],
  ['Notification', 'Phone in reach'],
  ['Ring', 'Your phones, like a call'],
]
const levels = { Low: 1, Normal: 2, Urgent: 3 }

const heard = ['Yes, but back up the table first', 'No, push it tomorrow morning', 'Only if all tests pass']

function Phone() {
  const [i, setI] = useState(0)
  const [answers, setAnswers] = useState([])
  const [mode, setMode] = useState('ring') // ring | listen | heard | type
  const [text, setText] = useState('')
  const done = i >= queue.length
  const q = queue[Math.min(i, queue.length - 1)]

  const answer = (a, kind = 'answer') => {
    setAnswers([...answers, [q.agent, a, kind]])
    setMode('ring'); setText(''); setI(i + 1)
  }
  const reset = () => { setI(0); setAnswers([]); setMode('ring'); setText('') }

  useEffect(() => {
    if (mode !== 'listen') return
    const t = setTimeout(() => { setText(heard[i % heard.length]); setMode('heard') }, 1800)
    return () => clearTimeout(t)
  }, [mode, i])

  const send = e => { e.preventDefault(); if (text.trim()) answer(`“${text.trim()}”`) }

  if (done) {
    return (
      <div className="phone" aria-label="Orbit call: all agents answered">
        <div className="notch" />
        <div className="callscr donescr">
          <div className="who"><div className="avatar ok"><svg viewBox="0 0 24 24"><path d="M5 12l4 4 10-10" /></svg></div><b>All agents answered</b><span>Back to your day</span></div>
          <ul className="log">{answers.map(([a, r, k]) => <li key={a} className={k}><b>{a}</b><span>{r}</span></li>)}</ul>
          <button type="button" className="replay" onClick={reset}>Play the call again</button>
        </div>
      </div>
    )
  }

  return (
    <div className="phone" aria-label="An Orbit call from three waiting agents, answered one after another">
      <div className="notch" />
      <div className="callscr">
        <div className="scroll-area">
          <div className="callhead">
            <span className="live"><span className="dot" />Orbit call</span>
            <span className="qcount">{queue.length - i - 1 > 0 ? `${queue.length - i - 1} more waiting` : 'Last one'}</span>
          </div>
          <div className="who">
            <div className="avatar"><svg viewBox="0 0 24 24"><rect x="5" y="8" width="14" height="11" rx="3" /><path d="M12 4v4M9 13h0M15 13h0" /></svg></div>
            <b>{q.agent} needs you</b>
            <span>{q.where}</span>
          </div>
          <div className="ctx">
            <p>{q.summary}</p>
            <code>{q.cmd}</code>
            <small>If you don't answer in 10 min: {q.fallback.toLowerCase()}</small>
          </div>
          <div className="opts" role="group" aria-label="Quick answers">
            {['Allow once', 'Allow for this session', 'Ask me at my desk'].map(o => <button key={o} type="button" onClick={() => answer(o)}>{o}</button>)}
          </div>
          <a className="open" href="#build">Open in T3 Code</a>
        </div>

        <div className="dock">
          {mode === 'listen' && (
            <div className="listen" role="status">
              <div className="wave">{Array.from({ length: 14 }, (_, k) => <i key={k} style={{ animationDelay: `${k * 70}ms` }} />)}</div>
              <span>Listening… speak your answer</span>
              <button type="button" className="ghost" onClick={() => setMode('ring')}>Cancel</button>
            </div>
          )}
          {(mode === 'heard' || mode === 'type') && (
            <form className="reply" onSubmit={send}>
              {mode === 'heard' && <small>Your PC heard this. Fix it if needed:</small>}
              <div className="replyrow">
                <input id="call-reply" aria-label="Your answer" placeholder="Type your answer…" value={text} autoFocus onChange={e => setText(e.target.value)} />
                <button type="submit" className="sendb" disabled={!text.trim()} aria-label="Send answer">
                  <svg viewBox="0 0 24 24"><path d="M4 12l16-8-6 16-2-7z" /></svg>
                </button>
              </div>
              <button type="button" className="ghost" onClick={() => { setMode('ring'); setText('') }}>Back</button>
            </form>
          )}
          {mode === 'ring' && (
            <div className="callbar">
              <button type="button" className="round decline" onClick={() => answer('Declined', 'declined')}>
                <span><svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6L6 18" /></svg></span>Decline
              </button>
              <button type="button" className="round" onClick={() => setMode('type')}>
                <span><svg viewBox="0 0 24 24"><rect x="3" y="6" width="18" height="12" rx="2" /><path d="M7 10h0M11 10h0M15 10h0M8 14h8" /></svg></span>Type
              </button>
              <button type="button" className="round" onClick={() => setMode('listen')}>
                <span><svg viewBox="0 0 24 24"><rect x="9" y="3" width="6" height="11" rx="3" /><path d="M5 11a7 7 0 0 0 14 0M12 18v3" /></svg></span>Speak
              </button>
              <button type="button" className="round accept" onClick={() => answer('Allowed')}>
                <span><svg viewBox="0 0 24 24"><path d="M5 12l4 4 10-10" /></svg></span>Allow
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  )
}

function Ladder() {
  const [lvl, setLvl] = useState('Normal')
  const n = levels[lvl]
  return (
    <div className="panel">
      <div className="phead">
        <h3>Escalation ladder</h3>
        <div className="seg" role="radiogroup" aria-label="Urgency">
          {Object.keys(levels).map(k => <button key={k} type="button" role="radio" aria-checked={lvl === k} className={lvl === k ? 'on' : ''} onClick={() => setLvl(k)}>{k}</button>)}
        </div>
      </div>
      <ol className="ladder">
        {steps.map(([t, d], k) => (
          <li key={t} className={k < n ? 'on' : ''}><b>{t}</b><span>{d}</span></li>
        ))}
      </ol>
      <p className="pnote">{lvl === 'Low' ? 'Low: it waits on the island and in the inbox.' : lvl === 'Normal' ? 'Normal: the island, then a notification on your phone.' : 'Urgent: every step, up to a ring.'} An example: out of the box every level may ring. Quiet hours, gaming mode and meetings still hold it back.</p>
    </div>
  )
}

function PresenceFeed() {
  const [away, setAway] = useState(false)
  const feed = away
    ? [['You left the desk', 'Orbit tells 3 agents'], ['Claude Code', 'Saves its questions for one call'], ['Codex', 'Keeps working on its own']]
    : [['You are at your desk', 'Questions show on the island'], ['Claude Code', 'Asks right away'], ['Codex', 'Asks right away']]
  return (
    <div className="panel">
      <div className="phead">
        <h3>Agents know where you are</h3>
        <button type="button" className={`toggle${away ? ' on' : ''}`} role="switch" aria-checked={away} onClick={() => setAway(!away)}>
          <span />{away ? 'Away' : 'At desk'}
        </button>
      </div>
      <ul className="feed">{feed.map(([a, b]) => <li key={a}><span className="dot" /><b>{a}</b><span>{b}</span></li>)}</ul>
      <p className="pnote">Measured from keyboard and mouse input plus your phone's Wi-Fi and Bluetooth, not guessed from screen lock.</p>
    </div>
  )
}

export default function AgentCall() {
  return (
    <section className="band acall" id="agents">
      <div className="wrap">
        <span className="tag"><span className="dot" />For people who run AI agents</span>
        <h2>Your agent calls. You answer in five seconds.</h2>
        <p className="lede">Your agent keeps working in T3 Code, Claude Code, Codex or Cursor. When it needs you, Orbit finds you, gets you a decision, and hands you back to the agent app. It works with any MCP agent and their hooks.</p>

        <div className="cgrid">
          <Phone />
          <ul className="flist">
            {features.map(([g, t, d, s]) => (
              <li key={t}>
                <div className="fi"><svg viewBox="0 0 24 24">{glyph[g]}</svg></div>
                <div><b>{t}{s === 'soon' && <em>Coming soon</em>}</b><span>{d}</span></div>
              </li>
            ))}
          </ul>
        </div>

        <div className="pgrid">
          <Ladder />
          <PresenceFeed />
        </div>

        <p className="partner">Orbit doesn't replace your agent app. It's the bridge between it and you.</p>
        <p className="sample">Sample agents and questions</p>
      </div>
    </section>
  )
}
