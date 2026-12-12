// SPDX-License-Identifier: GPL-3.0-or-later

package screenhelper

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"
)

// The admin password (PROTOCOL 48.4). Set once on this PC by an elevated Orbit, which stores only a PBKDF2 key in a
// folder only SYSTEM and administrators can read. Each time admin mode is used, the helper sends a fresh nonce and
// the viewing device proves it knows the password with HMAC(key, "orbit-admin-v1" || nonce). The normal Orbit in
// between only relays: it never sees the password or the key, and a proof is good for one nonce only.

const (
	// PasswordIter is PBKDF2's iteration count for new records.
	PasswordIter = 600000
	// MinPasswordLen is the shortest password accepted, in characters.
	MinPasswordLen = 8

	proofLabel   = "orbit-admin-v1"
	nonceTTL     = 2 * time.Minute // a challenge's nonce is good this long, on its connection only
	maxTries     = 5               // wrong answers in a row before challenges are refused for a while
	firstLockout = 5 * time.Minute // doubled for each lockout in a row, up to maxLockout
	maxLockout   = time.Hour

	recordFile = "admin-password.json"
	triesFile  = "admin-password-tries.json"
)

var (
	// ErrNoPassword: no admin password is set on this PC (the helper refuses every session).
	ErrNoPassword = errors.New("no admin password is set on this PC")
	// ErrChallengeExpired: auth came without a challenge, or after its nonce expired.
	ErrChallengeExpired = errors.New("the admin password prompt expired")
	// ErrNotAuthorised: an operation came before a right auth on its connection.
	ErrNotAuthorised = errors.New("admin password needed")
)

// LockedError: too many wrong passwords; challenges are refused for Wait.
type LockedError struct{ Wait time.Duration }

func (e *LockedError) Error() string {
	return fmt.Sprintf("too many wrong admin passwords: try again in %d minutes", WaitMinutes(e.Wait))
}

// WaitMinutes is d in whole minutes, rounded up (at least 1).
func WaitMinutes(d time.Duration) int { return max(1, int((d+time.Minute-1)/time.Minute)) }

// WrongPasswordError: the proof was wrong; TriesLeft more before the lockout.
type WrongPasswordError struct{ TriesLeft int }

func (e *WrongPasswordError) Error() string {
	return fmt.Sprintf("wrong admin password (%d tries left)", e.TriesLeft)
}

// PasswordRecord is admin-password.json. Salt and Key travel as base64 (encoding/json's []byte).
type PasswordRecord struct {
	V    int    `json:"v"`
	Salt []byte `json:"salt"`
	Iter int    `json:"iter"`
	Key  []byte `json:"key"`
	User string `json:"user"` // the SID of the user who set it up
}

// DeriveKey is PBKDF2-HMAC-SHA256(password, salt, iter, 32). The password is expected in Unicode NFC (the elevated
// prompt and the phone both normalise it).
func DeriveKey(password string, salt []byte, iter int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, iter, 32)
}

// Proof is HMAC-SHA256(key, "orbit-admin-v1" || nonce): what the viewing device sends for a challenge.
func Proof(key, nonce []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(proofLabel))
	m.Write(nonce)
	return m.Sum(nil)
}

// CheckPassword says what's wrong with a new password ("" = fine).
func CheckPassword(pw string) string {
	if utf8.RuneCountInString(pw) < MinPasswordLen {
		return fmt.Sprintf("Use at least %d characters.", MinPasswordLen)
	}
	return ""
}

// NewPasswordRecord derives a record for pw (already NFC) for the user with that SID.
func NewPasswordRecord(pw, user string) (PasswordRecord, error) {
	if msg := CheckPassword(pw); msg != "" {
		return PasswordRecord{}, errors.New(msg)
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := DeriveKey(pw, salt, PasswordIter)
	if err != nil {
		return PasswordRecord{}, err
	}
	return PasswordRecord{V: 1, Salt: salt, Iter: PasswordIter, Key: key, User: user}, nil
}

// ParseRecord reads admin-password.json.
func ParseRecord(b []byte) (PasswordRecord, error) {
	var r PasswordRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("admin password record: %w", err)
	}
	if r.V != 1 || len(r.Salt) < 16 || len(r.Key) != 32 || r.Iter < 1 || r.Iter > 10_000_000 {
		return r, errors.New("admin password record: not a version 1 record")
	}
	return r, nil
}

// TryState is admin-password-tries.json: wrong answers in a row, lockouts in a row, and the end of the current one.
type TryState struct {
	Fails int       `json:"fails"`
	Locks int       `json:"locks"`
	Until time.Time `json:"until,omitzero"`
}

// PasswordStore holds the record and the try count (the helper: a folder only SYSTEM and administrators can read).
type PasswordStore interface {
	Record() (PasswordRecord, error) // ErrNoPassword when none is set
	Tries() TryState
	SaveTries(TryState) error
}

// DirStore keeps the record and the try count as files in Dir.
type DirStore struct{ Dir string }

func (d DirStore) Record() (PasswordRecord, error) {
	b, err := os.ReadFile(filepath.Join(d.Dir, recordFile))
	if errors.Is(err, fs.ErrNotExist) {
		return PasswordRecord{}, ErrNoPassword
	}
	if err != nil {
		return PasswordRecord{}, err
	}
	return ParseRecord(b)
}

func (d DirStore) Tries() TryState {
	var t TryState
	if b, err := os.ReadFile(filepath.Join(d.Dir, triesFile)); err == nil {
		json.Unmarshal(b, &t)
	}
	return t
}

func (d DirStore) SaveTries(t TryState) error {
	b, _ := json.Marshal(t)
	return writeAtomic(filepath.Join(d.Dir, triesFile), b)
}

// WriteRecord stores r and clears the try count (the elevated step; the folder's access is set by the caller).
func (d DirStore) WriteRecord(r PasswordRecord) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(d.Dir, recordFile), b); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(d.Dir, triesFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Gate checks admin passwords for the helper's connections (one per helper process, shared by its connections).
type Gate struct {
	Store PasswordStore
	User  string           // the SID of the user signed in on this desktop; a record set up by another is refused
	Now   func() time.Time // nil = time.Now

	mu     sync.Mutex
	tries  TryState // the count, kept here too so a store that can't save doesn't reset it
	loaded bool
}

// state is the try count (read from the store once). Caller holds mu.
func (g *Gate) state() TryState {
	if !g.loaded {
		g.tries, g.loaded = g.Store.Tries(), true
	}
	return g.tries
}

// setState keeps t and saves it. Caller holds mu.
func (g *Gate) setState(t TryState) {
	g.tries = t
	g.Store.SaveTries(t)
}

func (g *Gate) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// Challenge is the helper's answer to `challenge`.
type Challenge struct {
	Salt  []byte `json:"salt"`
	Iter  int    `json:"iter"`
	Nonce []byte `json:"nonce"`
}

// connAuth is one connection's state: its open challenge, and whether it is authorised.
type connAuth struct {
	rec        PasswordRecord
	nonce      []byte
	at         time.Time
	authorised bool
}

func (g *Gate) record() (PasswordRecord, error) {
	r, err := g.Store.Record()
	if err != nil {
		return r, err
	}
	if g.User != "" && r.User != "" && r.User != g.User {
		return r, ErrNoPassword // set up by another user: this one has none
	}
	return r, nil
}

// challenge opens a challenge on c: ErrNoPassword, *LockedError, or the salt, iterations and a fresh nonce.
func (g *Gate) challenge(c *connAuth) (Challenge, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	rec, err := g.record()
	if err != nil {
		return Challenge{}, err
	}
	now := g.now()
	if t := g.state(); now.Before(t.Until) {
		return Challenge{}, &LockedError{Wait: t.Until.Sub(now)}
	}
	nonce := make([]byte, 32)
	rand.Read(nonce)
	c.rec, c.nonce, c.at = rec, nonce, now
	return Challenge{Salt: rec.Salt, Iter: rec.Iter, Nonce: nonce}, nil
}

// auth checks proof against c's challenge (used up either way). Wrong answers are counted across connections and
// restarts; the fifth in a row locks challenges out.
func (g *Gate) auth(c *connAuth, proof []byte) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	nonce, rec, at := c.nonce, c.rec, c.at
	c.nonce = nil
	now := g.now()
	if nonce == nil || now.Sub(at) > nonceTTL || now.Before(at) {
		return ErrChallengeExpired
	}
	t := g.state()
	if now.Before(t.Until) { // another connection locked it meanwhile
		return &LockedError{Wait: t.Until.Sub(now)}
	}
	if hmac.Equal(proof, Proof(rec.Key, nonce)) {
		c.authorised = true
		if t != (TryState{}) {
			g.setState(TryState{})
		}
		return nil
	}
	t.Fails++
	if t.Fails < maxTries {
		g.setState(t)
		return &WrongPasswordError{TriesLeft: maxTries - t.Fails}
	}
	lock := firstLockout << min(t.Locks, 4) // 5, 10, 20, 40 minutes, then the hour
	lock = min(lock, maxLockout)
	g.setState(TryState{Locks: t.Locks + 1, Until: now.Add(lock)})
	return &LockedError{Wait: lock}
}
