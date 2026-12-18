import { useState } from 'react'

const reports = [
  { need: true, title: 'Inbox triage', who: 'Claude routine', line: '3 invoices need your approval before noon.' },
  { need: true, title: 'Billing refactor', who: 'Claude Code', line: 'Two tests still fail in invoices.' },
  { need: false, title: 'Repo watch', who: 'Claude routine', line: 'CI is green; 2 PRs merged overnight.' },
  { need: false, title: 'Dependency check', who: 'ChatGPT task', line: 'All packages are up to date.' },
]

const flow = [
  ['Your routines run', 'Claude or ChatGPT, on a schedule, while you sleep'],
  ['They write a report', 'One Markdown file into Orbit Vault in Google Drive'],
  ['Orbit reads the folder', 'Every report from the last 24 hours, at 8:00'],
  ['One digest finds you', 'On every device, needs-you first'],
]

const prompt = `When you finish, save a report for Orbit in Google Drive.
Folder: "My Drive/Orbit Vault/Agents/Reports/"
File: "<YYYY-MM-DD HHMM> <routine name>.md", plain text, never a Google Doc.
Front matter: agent, routine, status, needs_you, created.
First line under the title: the result, in one sentence.`

export default function Digest() {
  const [open, setOpen] = useState(true)
  const [copied, setCopied] = useState('')
  const need = reports.filter(r => r.need)
  const done = reports.filter(r => !r.need)
  const copy = async () => {
    try { await navigator.clipboard.writeText(prompt); setCopied('Copied') } catch { setCopied('Select and copy') }
    setTimeout(() => setCopied(''), 1800)
  }
  return (
    <section className="band digest" id="digest">
      <div className="wrap">
        <div className="dgrid">
          <div>
            <span className="tag"><span className="dot" />New in Orbit</span>
            <h2>Wake up to one digest, not forty notifications.</h2>
            <p className="lede">Your agents and routines work overnight. Every morning Orbit gathers what they reported into one summary, with what needs you on top. It lands on whichever device you reach for first.</p>
            <ol className="flow">
              {flow.map(([t, d]) => <li key={t}><b>{t}</b><span>{d}</span></li>)}
            </ol>
          </div>

          <div className="dcard" aria-label="Sample daily digest">
            <button type="button" className="dhead" aria-expanded={open} onClick={() => setOpen(!open)}>
              <span className="dlogo">O</span>
              <span className="dtitle"><b>Daily digest: 4 reports, 2 need you</b><small>Orbit · 8:00</small></span>
              <span className="chev" aria-hidden="true">{open ? '−' : '+'}</span>
            </button>
            {open && (
              <div className="dbody">
                <h4>Needs you</h4>
                {need.map(r => <div className="drow need" key={r.title}><b>{r.title}</b><span>{r.who}</span><p>{r.line}</p></div>)}
                <h4>Done</h4>
                {done.map(r => <div className="drow" key={r.title}><b>{r.title}</b><span>{r.who}</span><p>{r.line}</p></div>)}
                <small className="dnote">Saved in Orbit Notes as Agents/Digests/2026-12-18.md · sample digest</small>
              </div>
            )}
          </div>
        </div>

        <div className="dprompt">
          <div>
            <h3>Make any routine report to Orbit</h3>
            <p>Add this to the end of a Claude routine or ChatGPT task. The full format and a prompt that builds new routines are in <a href="https://github.com/pyANSH/Orbit/blob/main/docs/ROUTINES.md">docs/ROUTINES.md</a>.</p>
          </div>
          <div className="term light">
            <header><span>Routine prompt</span><button type="button" onClick={copy}>{copied || 'Copy'}</button></header>
            <pre>{prompt}</pre>
          </div>
        </div>
      </div>
    </section>
  )
}
