import AgentCall from './AgentCall.jsx'
import { Nav, Final, Footer, WorksWith, AgentPromise, Install, Parts } from './App.jsx'

export default function AgentsPage() {
  return (
    <>
      <div className="top">
        <Nav />
        <header className="ahero">
          <span className="pill"><span className="dot" />Orbit for AI agents</span>
          <h1>Stop babysitting your agents.</h1>
          <p className="lede">Your agents keep running in T3 Code, Claude Code, Codex or Cursor. When one needs you, Orbit finds you: the island at your desk, your phone when you've walked away. It replaces the DIY stack of ntfy, curl and hand-written hook scripts, works with any MCP agent, and needs no account and no cloud relay, unlike Remote Control. Your PC and phone talk directly.</p>
          <WorksWith />
        </header>
      </div>
      <AgentCall />
      <section className="band eco" id="build">
        <div className="wrap">
          <h2>Built to fit into your agent setup.</h2>
          <AgentPromise />
          <div className="ecogrid">
            <Parts />
            <Install />
          </div>
        </div>
      </section>
      <Final />
      <Footer />
    </>
  )
}
