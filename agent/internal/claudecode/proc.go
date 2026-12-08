// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows || darwin

package claudecode

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// One Claude Code process: what Windows and macOS share. Starting it, so that everything it starts ends with it, is
// each system's own (proc_windows.go: a job object; proc_darwin.go: a process group), as is finding it.

// Timeouts of one answer (variables for tests).
var (
	FirstWait = 60 * time.Second // no answer started by then: it ends with an error
	RunMax    = 3 * time.Minute  // an answer still going then is stopped
)

const (
	maxLine   = 8 << 20 // a longer line of output (a huge file's contents read by a tool) is skipped
	closeWait = 3 * time.Second
)

// Version is what `claude --version` says ("2.1.326 (Claude Code)").
func Version(exe string) (string, error) {
	cmd := exec.Command(exe, "--version")
	var out bytes.Buffer
	cmd.Stdout = &out
	g, err := start(cmd)
	if err != nil {
		return "", err
	}
	defer g.end() // kills anything left
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(20 * time.Second):
		g.end()
		<-done
		return "", errors.New("Claude Code didn't say its version")
	}
	if err != nil {
		return "", err
	}
	v, _, _ := strings.Cut(strings.TrimSpace(out.String()), "\n")
	return strings.TrimSpace(v), nil
}

// group is a started process with everything it starts: end kills them all and lets go of the group (once; later
// calls do nothing).
type group interface{ end() }

// Proc is one Claude Code process: one conversation. Ask asks one question at a time; Close ends it and
// everything it started.
type Proc struct {
	cmd   *exec.Cmd
	grp   group
	stdin io.WriteCloser
	lines chan Line
	quit  chan struct{} // closed by Close: nobody reads lines any more
	done  chan struct{} // closed once the process is gone
	stder *tailWriter

	mu      sync.Mutex
	busy    bool
	session string
	closed  bool
}

// Start starts Claude Code for a conversation. It gets ready by itself (hooks, settings: a few seconds) and then
// waits for a question.
func Start(o Options) (*Proc, error) {
	if o.Exe == "" {
		return nil, ErrNotFound
	}
	args, err := Args(o)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(o.Exe, args...)
	cmd.Dir = o.Dir
	p := &Proc{cmd: cmd, lines: make(chan Line, 256), quit: make(chan struct{}), done: make(chan struct{}), stder: &tailWriter{}}
	if p.stdin, err = cmd.StdinPipe(); err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = p.stder
	if p.grp, err = start(cmd); err != nil {
		return nil, err
	}
	go p.read(out)
	return p, nil
}

// read turns standard output into lines until it ends, then waits for the process.
func (p *Proc) read(out io.Reader) {
	r := bufio.NewReaderSize(out, 64<<10)
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if len(buf)+len(chunk) <= maxLine {
			buf = append(buf, chunk...)
		} else {
			buf = buf[:0:0] // too long: skipped, the rest of it too
			if err == bufio.ErrBufferFull {
				for err == bufio.ErrBufferFull {
					_, err = r.ReadSlice('\n')
				}
				continue
			}
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if line := bytes.TrimSpace(buf); len(line) > 0 {
			if l, perr := Parse(line); perr == nil && l.Kind != Other {
				select {
				case p.lines <- l:
				case <-p.quit: // closing: read on to the end, keep nothing
				}
			}
		}
		buf = buf[:0]
		if err != nil {
			break
		}
	}
	p.cmd.Wait()
	close(p.lines)
	close(p.done)
}

// Alive reports whether the process still runs.
func (p *Proc) Alive() bool {
	select {
	case <-p.done:
		return false
	default:
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.closed
}

// SessionID is the conversation's id once Claude Code said it ("" before).
func (p *Proc) SessionID() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.session
}

// Ask asks a question and gives on what comes back (Text, Tool, Message lines) until the answer is complete. It
// ends the process when ctx ends, when no answer starts within FirstWait or when it runs past RunMax: the
// conversation is over then, and the next question needs a new Proc.
func (p *Proc) Ask(ctx context.Context, question string, on func(Line)) (ResultInfo, error) {
	p.mu.Lock()
	if p.busy || p.closed {
		p.mu.Unlock()
		return ResultInfo{}, errors.New("Claude is busy")
	}
	p.busy = true
	p.mu.Unlock()
	defer func() { p.mu.Lock(); p.busy = false; p.mu.Unlock() }()
drain: // what came between two answers (status lines)
	for {
		select {
		case _, ok := <-p.lines:
			if !ok {
				return ResultInfo{}, p.stopped()
			}
		default:
			break drain
		}
	}
	if _, err := p.stdin.Write(UserLine(question)); err != nil {
		return ResultInfo{}, p.stopped()
	}
	first := time.NewTimer(FirstWait)
	defer first.Stop()
	total := time.NewTimer(RunMax)
	defer total.Stop()
	for {
		select {
		case <-ctx.Done():
			p.Close()
			return ResultInfo{}, ctx.Err()
		case <-first.C:
			p.Close()
			return ResultInfo{}, errors.New("Claude didn't answer in time")
		case <-total.C:
			p.Close()
			return ResultInfo{}, errors.New("Claude took too long")
		case l, ok := <-p.lines:
			if !ok {
				return ResultInfo{}, p.stopped()
			}
			switch l.Kind {
			case Init:
				if ValidSession(l.SessionID) {
					p.mu.Lock()
					p.session = l.SessionID
					p.mu.Unlock()
				}
				continue
			case Result:
				return l.Result, nil
			}
			first.Stop()
			if on != nil {
				on(l)
			}
		}
	}
}

// stopped is the error for a process that went away: its last words on standard error, if any.
func (p *Proc) stopped() error {
	p.Close()
	if t := p.stder.last(); t != "" {
		return errors.New("Claude Code stopped: " + t)
	}
	return errors.New("Claude Code stopped")
}

// Close ends the process and everything it started (its group), and waits a moment for it to be gone.
func (p *Proc) Close() {
	p.mu.Lock()
	first := !p.closed
	p.closed = true
	p.mu.Unlock()
	if first {
		close(p.quit)
		p.stdin.Close()
		p.grp.end()
	}
	select {
	case <-p.done:
	case <-time.After(closeWait):
	}
}

// tailWriter keeps the last few hundred bytes written to it (standard error, for an error message).
type tailWriter struct {
	mu sync.Mutex
	b  []byte
}

func (w *tailWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.b = append(w.b, b...)
	if len(w.b) > 512 {
		w.b = append(w.b[:0:0], w.b[len(w.b)-512:]...)
	}
	return len(b), nil
}

// last is the last non-empty line written, shortened.
func (w *tailWriter) last() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(w.b)), "\n")
	t := strings.TrimSpace(lines[len(lines)-1])
	if r := []rune(t); len(r) > 120 {
		t = string(r[:119]) + "…"
	}
	return t
}
