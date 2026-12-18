import { useEffect, useState } from 'react'
import Digest from './Digest.jsx'
import { GH, icons, jobs, stories, todo, parts, facts, steps, platforms, mcpCmds, works, never } from './data.jsx'

export const Logo = ({ size = 30 }) => (
  <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden="true">
    <path fill="#fafafa" d="M14.5 0h35A14.5 14.5 0 0 1 64 14.5v35A14.5 14.5 0 0 1 49.5 64h-35A14.5 14.5 0 0 1 0 49.5v-35A14.5 14.5 0 0 1 14.5 0Z" />
    <path fill="#09090b" d="M50.848 30.348A19.8 19.8 0 1 1 33.652 13.152A7.4 7.4 0 0 0 32.288 19.846A13 13 0 1 0 44.154 31.712A7.4 7.4 0 0 0 50.848 30.348Z" />
    <path fill="#059669" d="M49.585 21.203A4.8 4.8 0 0 1 42.797 27.992L36.008 21.203A4.8 4.8 0 0 1 42.797 14.415L49.585 21.203Z" />
  </svg>
)

const Ico = ({ name }) => <div className="ico"><svg viewBox="0 0 24 24">{icons[name]}</svg></div>

function Card({ icon, title, meta, children }) {
  return (
    <div className="card">
      <div className="row"><Ico name={icon} /><div style={{ flex: 1 }}><b style={{ fontWeight: 600 }}>{title}</b><div className="meta">{meta}</div>{children}</div></div>
    </div>
  )
}

export function Nav() {
  return (
    <nav>
      <a className="brand" href="/" aria-label="Orbit home"><Logo />Orbit</a>
      <div className="links">
        <a href="/#features">Features</a><a href="/agents">AI agents</a><a href="/#ecosystem">Ecosystem</a><a href="/#privacy">Privacy</a>
      </div>
      <a className="btn pri" href="/#download">Download</a>
    </nav>
  )
}

function HeroArt({ away }) {
  const t = { fontFamily: 'Geist,system-ui' }
  return (
    <svg viewBox="0 0 640 500" role="img" aria-label={away ? 'You walked away: the island hands the question to your phone, which rings' : "You're at your desk: the agent's question shows on the island at the top of the screen"} className={away ? 'away' : 'desk'}>
      <defs>
        <linearGradient id="scr" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stopColor="#1f2937" /><stop offset="1" stopColor="#0b1020" /></linearGradient>
        <linearGradient id="glow" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stopColor="#34d399" stopOpacity=".35" /><stop offset="1" stopColor="#34d399" stopOpacity="0" /></linearGradient>
        <radialGradient id="halo" cx=".5" cy=".5" r=".5"><stop offset="0" stopColor="#34d399" stopOpacity=".18" /><stop offset="1" stopColor="#34d399" stopOpacity="0" /></radialGradient>
        <linearGradient id="ph" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stopColor="#27272a" /><stop offset="1" stopColor="#131316" /></linearGradient>
      </defs>
      <circle cx="310" cy="250" r="240" fill="url(#halo)" />
      <g className="orb">
        <ellipse cx="310" cy="250" rx="290" ry="200" fill="none" stroke="#27272a" strokeWidth="1.5" strokeDasharray="2 8" />
        <circle cx="600" cy="250" r="6" fill="#34d399" /><circle cx="20" cy="250" r="4" fill="#52525b" /><circle cx="310" cy="50" r="4" fill="#a1a1aa" />
      </g>
      <ellipse cx="310" cy="250" rx="220" ry="150" fill="none" stroke="#27272a" strokeWidth="1" />
      {/* the desk: monitor, and the person's chair, empty once they walk away */}
      <ellipse cx="250" cy="430" rx="200" ry="16" fill="#000" opacity=".45" />
      <rect x="225" y="360" width="50" height="62" fill="#27272a" />
      <rect x="180" y="416" width="140" height="12" rx="6" fill="#3f3f46" />
      <rect x="60" y="110" width="380" height="256" rx="16" fill="#3f3f46" />
      <rect x="66" y="116" width="368" height="244" rx="11" fill="url(#scr)" />
      <g fill="#334155">
        {[[90, 196, 140], [90, 214, 210], [108, 232, 170], [90, 268, 190], [90, 286, 90], [108, 304, 230], [90, 322, 150]].map(([x, y, w]) => <rect key={y} x={x} y={y} width={w} height="7" rx="3.5" />)}
        <rect x="108" y="250" width="120" height="7" rx="3.5" fill="#34d399" opacity=".5" />
      </g>
      {/* the island: the question at the desk, a handed-off note when away */}
      <rect x="130" y="126" width="240" height="58" rx="29" fill="#09090b" />
      <g className="isl-q">
        <circle cx="160" cy="155" r="13" fill="#1c1c20" />
        <path d="M154 155l4 4 8-8" stroke="#34d399" strokeWidth="2.4" fill="none" strokeLinecap="round" strokeLinejoin="round" />
        <text x="182" y="150" fill="#fafafa" {...t} fontSize="13" fontWeight="600">Claude Code asks</text>
        <text x="182" y="168" fill="#a1a1aa" {...t} fontSize="12">Run the migration now?</text>
        <rect x="318" y="143" width="40" height="24" rx="12" fill="#fafafa" />
        <text x="338" y="159" fill="#09090b" {...t} fontSize="11" fontWeight="600" textAnchor="middle">Allow</text>
      </g>
      <g className="isl-away">
        <circle cx="160" cy="155" r="13" fill="#1c1c20" />
        <path d="M155 150h10v10" stroke="#a1a1aa" strokeWidth="2" fill="none" strokeLinecap="round" /><path d="M165 150l-10 10" stroke="#a1a1aa" strokeWidth="2" strokeLinecap="round" />
        <text x="182" y="150" fill="#fafafa" {...t} fontSize="13" fontWeight="600">You stepped away</text>
        <text x="182" y="168" fill="#a1a1aa" {...t} fontSize="12">Ringing your phone…</text>
      </g>
      <g className="hand">
        <path d="M370 155 C 450 150, 470 210, 500 236" fill="none" stroke="#34d399" strokeWidth="2" strokeDasharray="4 6" className="dash" />
        <circle cx="500" cy="236" r="5" fill="#34d399" />
        <circle cx="500" cy="236" r="5" fill="#34d399" className="pulse" />
      </g>
      {/* the phone: idle at the desk, ringing when away */}
      <ellipse cx="516" cy="440" rx="60" ry="9" fill="#000" opacity=".45" />
      <g className="ring">
        <rect x="456" y="226" width="120" height="210" rx="22" fill="url(#ph)" stroke="#3f3f46" strokeWidth="2" />
        <rect x="464" y="234" width="104" height="194" rx="16" fill="#09090b" />
        <rect x="502" y="242" width="28" height="7" rx="3.5" fill="#1c1c20" />
        <g className="ph-idle">
          <text x="516" y="300" fill="#fafafa" {...t} fontSize="28" fontWeight="300" textAnchor="middle">9:41</text>
          <text x="516" y="320" fill="#71717a" {...t} fontSize="9.5" textAnchor="middle">Nothing needs you</text>
        </g>
        <g className="ph-call">
          <rect x="464" y="234" width="104" height="100" rx="16" fill="url(#glow)" />
          <circle cx="516" cy="290" r="22" fill="#131316" stroke="#34d399" strokeWidth="2" />
          <path d="M507 284c0 9 6 15 15 15l3-4-5-3-2 2c-3-1-5-3-6-6l2-2-3-5z" fill="#34d399" />
          <text x="516" y="335" fill="#fafafa" {...t} fontSize="11" fontWeight="600" textAnchor="middle">Claude Code</text>
          <text x="516" y="351" fill="#a1a1aa" {...t} fontSize="9.5" textAnchor="middle">Run the migration now?</text>
          <circle cx="490" cy="396" r="15" fill="#ef4444" />
          <path d="M484 396h12" stroke="#fff" strokeWidth="2.2" strokeLinecap="round" />
          <circle cx="542" cy="396" r="15" fill="#22c55e" />
          <path d="M536 396l4 4 8-8" stroke="#fff" strokeWidth="2.2" fill="none" strokeLinecap="round" strokeLinejoin="round" />
        </g>
      </g>
      <text x="250" y="470" {...t} fontSize="13" textAnchor="middle" className="lab-desk">At your desk: the island</text>
      <text x="516" y="470" {...t} fontSize="13" textAnchor="middle" className="lab-away">Walked away: your phone</text>
    </svg>
  )
}

function Hero() {
  const [away, setAway] = useState(false)
  const [auto, setAuto] = useState(true)
  useEffect(() => {
    if (!auto || matchMedia('(prefers-reduced-motion: reduce)').matches) return
    const id = setInterval(() => setAway(a => !a), 3500)
    return () => clearInterval(id)
  }, [auto])
  const flip = () => { setAuto(false); setAway(!away) }
  return (
    <header className="hero" id="top">
      <div>
        <a className="pill" href={`${GH}/blob/main/CHANGELOG.md`}><span className="dot" />Orbit 5.1.5 is out</a>
        <h1>Every device you own, in one orbit.</h1>
        <p className="lede">Calls, texts, files, clipboard, screens, notes and your AI agents, all in one app. Your PCs and phones talk to each other directly. No account, no cloud, no tracking.</p>
        <div className="cta">
          <a className="btn pri" href="#download">Get Orbit, it's free</a>
          <a className="btn sec" href={GH}>Star on GitHub</a>
        </div>
        <div className="plats">
          {['Windows', 'Android', 'Ubuntu', 'macOS'].map(p => <span key={p}><span className="dot" />{p}</span>)}
          <span><span className="dot" style={{ background: '#a1a1aa' }} />iPhone (beta)</span>
        </div>
      </div>
      <div className="art">
        <HeroArt away={away} />
        <div className="walk">
          <button type="button" role="switch" aria-checked={away} className={`toggle${away ? ' on' : ''}`} onClick={flip}>
            <span />{away ? 'Come back to the desk' : 'Walk away'}
          </button>
          <p>Orbit knows where you are, so the question follows you.</p>
        </div>
      </div>
    </header>
  )
}

function Jobs() {
  return (
    <section className="band six" id="features">
      <div className="wrap">
        <div className="sixhead"><div>
          <h2>One app instead of six.</h2>
          <p className="lede" style={{ marginTop: 14 }}>Stop juggling a phone mirror, a file sender, a clipboard sync, a remote desktop and a notes app. Orbit is all of them, with one set of permissions per device.</p>
        </div></div>
        <div className="jobs">
          {jobs.map(([i, t, d]) => <div className="job" key={t}><svg viewBox="0 0 24 24" aria-hidden="true">{icons[i]}</svg><b>{t}</b><span>{d}</span></div>)}
        </div>
      </div>
    </section>
  )
}

function PhoneVis() {
  return (
    <div className="stack">
      <Card icon="sms" title={<>Maya <span className="meta">· SMS · now</span></>} meta="Dinner at 8? I booked the usual place">
        <div className="chips"><span className="chip on">Reply from PC</span><span className="chip">Mark read</span></div>
      </Card>
      <Card icon="call" title="Incoming call" meta="Answer on your PC's speakers" />
      <Card icon="pin" title="Earbuds left behind" meta="Last seen 4 minutes ago" />
      <p className="meta" style={{ textAlign: 'center' }}>Sample notifications</p>
    </div>
  )
}

function MoveVis() {
  return (
    <div className="stack">
      <Card icon="file" title="holiday-footage.mp4" meta="Desk PC to Pixel · 3.2 of 5.1 GB · resumed"><div className="bar"><i style={{ width: '63%' }} /></div></Card>
      <Card icon="clip" title="Copied on your phone" meta="Ready to paste on Desk PC" />
      <Card icon="devices" title="Mouse moved to Laptop" meta="Keyboard and clipboard follow" />
      <p className="meta" style={{ textAlign: 'center' }}>Sample transfers</p>
    </div>
  )
}

function NotesVis() {
  const [items, setItems] = useState(todo)
  const flip = i => setItems(items.map((it, j) => (j === i ? [it[0], !it[1]] : it)))
  return (
    <div className="card" style={{ maxWidth: 420 }}>
      <div className="meta">Notes / Projects / launch.md</div>
      <h3 style={{ margin: '10px 0 12px' }}>Launch checklist</h3>
      <div style={{ display: 'grid', gap: 6 }}>
        {items.map(([t, d], i) => (
          <label className={`todo${d ? ' done' : ''}`} key={t}>
            <input type="checkbox" checked={d} onChange={() => flip(i)} /><span>{t}</span>
          </label>
        ))}
      </div>
      <p className="meta" style={{ marginTop: 14 }}>Written by Claude Code · synced to 3 devices · sample note</p>
    </div>
  )
}

const visuals = { phone: PhoneVis, move: MoveVis, notes: NotesVis }

function Stories() {
  return (
    <section className="band">
      <div className="wrap">
        {stories.map(s => {
          const Vis = visuals[s.vis]
          return (
            <article className="story" id={s.id} key={s.title}>
              <div>
                <span className="tag"><span className="dot" />{s.tag}</span>
                <h2>{s.title}</h2>
                <p className="lede">{s.lede}</p>
                <ul className="ticks">{s.ticks.map(([b, r]) => <li key={b}><span><b>{b}</b> {r}</span></li>)}</ul>
              </div>
              <div className="vis"><Vis /></div>
            </article>
          )
        })}
      </div>
    </section>
  )
}

export function WorksWith() {
  return (
    <div className="works" aria-label="Works with">
      <span className="wlabel">Works with</span>
      {works.map(([n, how, soon]) => <span key={n} className={`wchip${soon ? ' soon' : ''}`}><b>{n}</b><small>{how}</small></span>)}
    </div>
  )
}

export function AgentPromise() {
  return (
    <div className="promise">
      <div>
        <h3>Our promise to every agent app</h3>
        <p>Orbit doesn't replace your agent app. It's the bridge between it and you: it delivers the question and gets you back to your agent.</p>
      </div>
      <ul>{never.map(n => <li key={n}><span aria-hidden="true">×</span>Orbit will never be {n.toLowerCase()}</li>)}</ul>
    </div>
  )
}

export function Install() {
  const [os, setOs] = useState('Linux')
  const [copied, setCopied] = useState('')
  const copy = async () => {
    try { await navigator.clipboard.writeText(mcpCmds[os]); setCopied('Copied') } catch { setCopied('Select and copy') }
    setTimeout(() => setCopied(''), 1800)
  }
  return (
    <div>
      <h3>Plug in any agent in one line</h3>
      <p style={{ color: '#a1a1aa', marginTop: 8 }}>Orbit ships its own MCP server. The first time an agent connects, you allow it once, and you can revoke it anytime.</p>
      <div className="term">
        <header>
          <div className="tabs" role="tablist">
            {Object.keys(mcpCmds).map(k => <button key={k} type="button" role="tab" aria-selected={os === k} className={os === k ? 'on' : ''} onClick={() => setOs(k)}>{k}</button>)}
          </div>
          <button type="button" onClick={copy}>{copied || 'Copy'}</button>
        </header>
        <pre><em>claude mcp add</em>{mcpCmds[os].slice('claude mcp add'.length)}</pre>
      </div>
      <p style={{ color: '#a1a1aa', marginTop: 16, fontSize: 14 }}>Agent on a server, a VM or a Raspberry Pi? Pair it over Tailscale with <code>orbit agent-pair</code> and it reaches you through your desk PC.</p>
    </div>
  )
}

export function Parts() {
  return <div className="parts">{parts.map(([t, d]) => <div className="part" key={t}><b>{t}</b><span>{d}</span></div>)}</div>
}

function Ecosystem() {
  return (
    <section className="band eco" id="ecosystem">
      <div className="wrap">
        <h2>Not just an app. A platform you build on.</h2>
        <p className="lede" style={{ marginTop: 16 }}>Orbit gives every device you own a shared nervous system. Your agents, scripts and tools plug into it, so whatever you build can reach you on any screen.</p>
        <WorksWith />
        <div className="ecogrid">
          <Parts />
          <div>
            <h3>For developers</h3>
            <p style={{ color: '#a1a1aa', marginTop: 8 }}>The MCP server, hooks for five agents, a one-line command for any script, and what Orbit promises agent apps.</p>
            <a className="btn pri" style={{ marginTop: 20 }} href="/agents">Orbit for AI agents</a>
          </div>
        </div>
      </div>
    </section>
  )
}

function AgentTeaser() {
  const points = [
    ['At your desk', 'The question shows on the island at the top of your screen.'],
    ['Walked away', 'Your phone rings with it, through Do Not Disturb if you allow.'],
    ['Any agent', 'Claude Code, Codex, Cursor, Gemini CLI and OpenCode, through MCP and hooks.'],
  ]
  return (
    <section className="band teaser" id="agents">
      <div className="wrap tgrid">
        <div>
          <span className="tag"><span className="dot" />For people who run AI agents</span>
          <h2>Your agent asks. Orbit finds you.</h2>
          <p className="lede">A coding agent can run for an hour, then stop on one question. Orbit measures where you are and gets the question to you, so the work doesn't wait.</p>
          <a className="btn" style={{ background: 'var(--acc)', color: 'var(--acct)', marginTop: 24 }} href="/agents">See how agents reach you</a>
        </div>
        <ul className="tpoints">{points.map(([b, d]) => <li key={b}><b>{b}</b><span>{d}</span></li>)}</ul>
      </div>
      <p className="wrap bridge">Orbit doesn't replace your agent app. It's the bridge between it and you.</p>
    </section>
  )
}

function Privacy() {
  return (
    <section className="band" id="privacy">
      <div className="wrap">
        <h2>Private by design, not by promise.</h2>
        <p className="lede" style={{ marginTop: 16 }}>There is no Orbit server to sign in to, trust or be breached. Your devices reach each other over your home Wi-Fi or your own Tailscale network.</p>
        <div className="facts">{facts.map(([b, p], i) => <div className="fact" key={i}><big>{b}</big><p>{p}</p></div>)}</div>
      </div>
    </section>
  )
}

function Download() {
  return (
    <section className="band" style={{ background: 'var(--surf)', borderBlock: '1px solid var(--line)' }} id="download">
      <div className="wrap">
        <h2>Up and running in three steps.</h2>
        <div className="steps">{steps.map(([h, p]) => <div className="step" key={h}><h3>{h}</h3><p>{p}</p></div>)}</div>
        <div className="cta" style={{ marginTop: 32 }}>
          <a className="btn" style={{ background: 'var(--acc)', color: 'var(--acct)' }} href={`${GH}/releases`}>Download from GitHub Releases</a>
          <a className="btn" style={{ border: '1px solid var(--line)' }} href={`${GH}/blob/main/docs/FEATURES.md`}>See every feature</a>
        </div>
        <h3 style={{ marginTop: 64 }}>Where it runs</h3>
        <div className="plat">
          {platforms.map(([n, d, s, w]) => (
            <div className="pl" key={n}><b>{n}</b><span>{d}<div className="lv"><i style={{ width: `${w}%` }} /></div></span><em>{s}</em></div>
          ))}
        </div>
      </div>
    </section>
  )
}

export function Final() {
  return (
    <section className="band final">
      <div className="wrap">
        <h2>Bring your devices into orbit.</h2>
        <p>Free forever, open source, and yours. Join the people building the next pieces with us.</p>
        <div className="cta">
          <a className="btn pri" href={`${GH}/releases`}>Download Orbit</a>
          <a className="btn sec" href={`${GH}/blob/main/CONTRIBUTING.md`}>Contribute</a>
        </div>
      </div>
    </section>
  )
}

export function Footer() {
  const links = [['GitHub', ''], ['Privacy', '/blob/main/PRIVACY.md'], ['Security', '/blob/main/SECURITY.md'], ['Comparison', '/blob/main/docs/COMPARISON.md'], ['Changelog', '/blob/main/CHANGELOG.md']]
  return (
    <footer className="band" style={{ paddingBlock: 32 }}>
      <div className="wrap">
        <span className="brand"><Logo size={22} />Orbit</span>
        {links.map(([t, p]) => <a key={t} href={GH + p}>{t}</a>)}
        <span>GPL-3.0-or-later</span>
      </div>
    </footer>
  )
}

export default function App() {
  return (
    <>
      <div className="top"><Nav /><Hero /></div>
      <Jobs />
      <AgentTeaser />
      <Digest />
      <Stories />
      <Ecosystem />
      <Privacy />
      <Download />
      <Final />
      <Footer />
    </>
  )
}
