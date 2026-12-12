// SPDX-License-Identifier: GPL-3.0-or-later

package screenhelper

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// The shared test vector: the same values are in the phone's test (android/shared/.../AdminProofTest.kt), so both
// sides are proven to compute the same key and proof. It uses 1000 iterations to keep tests fast; real records use
// PasswordIter (600000).
const (
	vecPassword = "orbit admin password"
	vecSalt     = "AAECAwQFBgcICQoLDA0ODw==" // bytes 0..15
	vecIter     = 1000
	vecNonce    = "ICEiIyQlJicoKSorLC0uLzAxMjM0NTY3ODk6Ozw9Pj8=" // bytes 32..63
	vecKeyHex   = "c0a72925968f91f52e60ca67901730693c8f82655e41560f64c548942fea908f"
	vecProof    = "etoM65kBVvCwKIWMawOs42qdXKhtTEmdIVwxSG9zlqM="
	vecUser     = "S-1-5-21-1-2-3-1001"
)

func b64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func vecKeyOf(t *testing.T) []byte {
	t.Helper()
	k, _ := hex.DecodeString(vecKeyHex)
	return k
}

func vecRecord(t *testing.T) PasswordRecord {
	return PasswordRecord{V: 1, Salt: b64(t, vecSalt), Iter: vecIter, Key: vecKeyOf(t), User: vecUser}
}

// memStore is a PasswordStore in memory (saves counted).
type memStore struct {
	mu    sync.Mutex
	rec   *PasswordRecord
	tries TryState
	saves int
}

func (m *memStore) Record() (PasswordRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rec == nil {
		return PasswordRecord{}, ErrNoPassword
	}
	return *m.rec, nil
}
func (m *memStore) Tries() TryState { m.mu.Lock(); defer m.mu.Unlock(); return m.tries }
func (m *memStore) SaveTries(t TryState) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tries = t
	m.saves++
	return nil
}

func testGate(t *testing.T) *Gate {
	r := vecRecord(t)
	return &Gate{Store: &memStore{rec: &r}, User: vecUser}
}

// vecKey derives the vector's key (and checks it against the vector).
func vecKey(t *testing.T) []byte {
	t.Helper()
	k, err := DeriveKey(vecPassword, b64(t, vecSalt), vecIter)
	if err != nil || !bytes.Equal(k, vecKeyOf(t)) {
		t.Fatalf("key %x (%v), want %s", k, err, vecKeyHex)
	}
	return k
}

// login proves the vector's password on cl.
func login(t *testing.T, cl *Client) {
	t.Helper()
	ch, err := cl.Challenge()
	if err != nil {
		t.Fatal(err)
	}
	if err := cl.Auth(Proof(vecKey(t), ch.Nonce)); err != nil {
		t.Fatal(err)
	}
}

func TestProofVector(t *testing.T) {
	key := vecKey(t)
	if got := base64.StdEncoding.EncodeToString(Proof(key, b64(t, vecNonce))); got != vecProof {
		t.Fatalf("proof %s, want %s", got, vecProof)
	}
}

func TestPasswordRecord(t *testing.T) {
	if CheckPassword("1234567") == "" || CheckPassword("12345678") != "" || CheckPassword("äöüßéèêë") != "" {
		t.Fatal("minimum length")
	}
	if _, err := NewPasswordRecord("short", vecUser); err == nil {
		t.Fatal("a short password was accepted")
	}
	dir := t.TempDir()
	st := DirStore{Dir: dir}
	if _, err := st.Record(); !errors.Is(err, ErrNoPassword) {
		t.Fatalf("no record: %v", err)
	}
	if err := st.SaveTries(TryState{Fails: 3}); err != nil {
		t.Fatal(err)
	}
	r := vecRecord(t)
	if err := st.WriteRecord(r); err != nil {
		t.Fatal(err)
	}
	got, err := st.Record()
	if err != nil || !bytes.Equal(got.Key, r.Key) || !bytes.Equal(got.Salt, r.Salt) || got.Iter != vecIter || got.User != vecUser {
		t.Fatalf("read back %+v %v", got, err)
	}
	if st.Tries() != (TryState{}) {
		t.Fatal("a new password kept the old try count")
	}
	// the file is the documented shape
	b, _ := os.ReadFile(filepath.Join(dir, recordFile))
	want := `{"v":1,"salt":"` + vecSalt + `","iter":1000,"key":"` + base64.StdEncoding.EncodeToString(vecKeyOf(t)) + `","user":"` + vecUser + `"}`
	if string(b) != want {
		t.Fatalf("record file\n%s\nwant\n%s", b, want)
	}
	for _, bad := range []string{`{}`, `{"v":2,"salt":"` + vecSalt + `","iter":1,"key":"` + base64.StdEncoding.EncodeToString(vecKeyOf(t)) + `"}`,
		`{"v":1,"salt":"AAE=","iter":1,"key":"` + base64.StdEncoding.EncodeToString(vecKeyOf(t)) + `"}`, `{"v":1,"salt":"` + vecSalt + `","iter":0,"key":"AAE="}`, `nope`} {
		if _, err := ParseRecord([]byte(bad)); err == nil {
			t.Fatalf("parsed %s", bad)
		}
	}
	if testing.Short() {
		return
	}
	nr, err := NewPasswordRecord(vecPassword, vecUser)
	if err != nil || nr.Iter != PasswordIter || len(nr.Salt) != 16 || len(nr.Key) != 32 {
		t.Fatalf("new record %+v %v", nr, err)
	}
	if k, _ := DeriveKey(vecPassword, nr.Salt, nr.Iter); !bytes.Equal(k, nr.Key) {
		t.Fatal("the new record's key isn't the password's")
	}
}

// Wrong tries: 5 in a row lock challenges out for 5 minutes, then 10, 20, 40 and at most an hour; a right answer
// clears it; the count survives a new helper (another Gate on the same store).
func TestGateLockout(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	r := vecRecord(t)
	st := &memStore{rec: &r}
	newGate := func() *Gate { return &Gate{Store: st, User: vecUser, Now: func() time.Time { return now }} }
	g := newGate()
	wrong := func(g *Gate) error {
		t.Helper()
		var c connAuth
		if _, err := g.challenge(&c); err != nil {
			return err
		}
		return g.auth(&c, []byte("not the proof"))
	}
	right := func(g *Gate) error {
		var c connAuth
		ch, err := g.challenge(&c)
		if err != nil {
			return err
		}
		if err := g.auth(&c, Proof(vecKey(t), ch.Nonce)); err != nil {
			return err
		}
		if !c.authorised {
			t.Fatal("right answer, not authorised")
		}
		return nil
	}
	for i := 1; i <= 4; i++ {
		var we *WrongPasswordError
		if err := wrong(g); !errors.As(err, &we) || we.TriesLeft != 5-i {
			t.Fatalf("try %d: %v", i, err)
		}
	}
	g = newGate() // the helper restarted: the count stays
	var le *LockedError
	if err := wrong(g); !errors.As(err, &le) || le.Wait != 5*time.Minute {
		t.Fatalf("fifth try: %v", err)
	}
	if err := right(g); !errors.As(err, &le) {
		t.Fatalf("challenge while locked: %v", err)
	}
	now = now.Add(5*time.Minute + time.Second)
	waits := []time.Duration{10 * time.Minute, 20 * time.Minute, 40 * time.Minute, time.Hour, time.Hour}
	for _, w := range waits {
		for range 4 {
			wrong(g)
		}
		if err := wrong(newGate()); !errors.As(err, &le) || le.Wait != w {
			t.Fatalf("lockout %v: %v", w, err)
		}
		now = now.Add(w + time.Second)
		g = newGate()
	}
	wrong(g)
	if err := right(g); err != nil {
		t.Fatal(err)
	}
	if st.Tries() != (TryState{}) {
		t.Fatalf("a right answer left %+v", st.Tries())
	}
	if e := (&LockedError{Wait: 61 * time.Second}).Error(); e != "too many wrong admin passwords: try again in 2 minutes" {
		t.Fatal(e)
	}
}

// A nonce is good once, on its connection, for 2 minutes.
func TestGateNonce(t *testing.T) {
	now := time.Now()
	r := vecRecord(t)
	g := &Gate{Store: &memStore{rec: &r}, User: vecUser, Now: func() time.Time { return now }}
	var c, other connAuth
	if err := g.auth(&c, nil); !errors.Is(err, ErrChallengeExpired) {
		t.Fatalf("no challenge: %v", err)
	}
	ch, _ := g.challenge(&c)
	if err := g.auth(&other, Proof(vecKey(t), ch.Nonce)); !errors.Is(err, ErrChallengeExpired) || other.authorised {
		t.Fatalf("another connection's nonce: %v", err)
	}
	now = now.Add(nonceTTL + time.Second)
	if err := g.auth(&c, Proof(vecKey(t), ch.Nonce)); !errors.Is(err, ErrChallengeExpired) || c.authorised {
		t.Fatalf("expired: %v", err)
	}
	ch2, _ := g.challenge(&c)
	if bytes.Equal(ch.Nonce, ch2.Nonce) || len(ch2.Nonce) != 32 {
		t.Fatal("the nonce isn't fresh")
	}
	g.auth(&c, []byte("wrong"))
	if err := g.auth(&c, Proof(vecKey(t), ch2.Nonce)); !errors.Is(err, ErrChallengeExpired) || c.authorised {
		t.Fatalf("a nonce used twice: %v", err)
	}
}

// No record, or one set up by another user: the challenge says there is no password.
func TestGateNoPassword(t *testing.T) {
	var c connAuth
	if _, err := (&Gate{Store: &memStore{}}).challenge(&c); !errors.Is(err, ErrNoPassword) {
		t.Fatalf("no record: %v", err)
	}
	r := vecRecord(t)
	if _, err := (&Gate{Store: &memStore{rec: &r}, User: "S-1-5-21-9-9-9-1002"}).challenge(&c); !errors.Is(err, ErrNoPassword) {
		t.Fatalf("another user's record: %v", err)
	}
}

// Every operation but hello, challenge and auth is refused before a right auth, and the connection closed.
func TestServeRefusesBeforeAuth(t *testing.T) {
	for _, op := range []byte{opMonitors, opOpen, opGrab, opCursor, opInput} {
		b := &fakeBackend{}
		c, h := net.Pipe()
		done := make(chan error, 1)
		go func() { done <- Serve(h, b, testGate(t)); h.Close() }()
		cl, err := NewClient(c)
		if err != nil {
			t.Fatal(err)
		}
		if op == opInput { // a wrong proof first: still refused
			ch, _ := cl.Challenge()
			var we *WrongPasswordError
			if err := cl.Auth(Proof([]byte("another key"), ch.Nonce)); !errors.As(err, &we) || we.TriesLeft != 4 {
				t.Fatalf("wrong proof: %v", err)
			}
		}
		_, err = cl.call(op, []byte(`{"m":{"width":10,"height":10},"events":[{"kind":"click"}]}`))
		if !errors.Is(err, ErrNotAuthorised) || !cl.Broken() {
			t.Fatalf("op %d before auth: %v", op, err)
		}
		if err := <-done; !errors.Is(err, ErrProtocol) {
			t.Fatalf("op %d: serve %v", op, err)
		}
		if len(b.inputs) != 0 {
			t.Fatal("input before auth reached the backend")
		}
		cl.Close()
	}
	// no gate: nothing is served
	if err := Serve(&bytes.Buffer{}, &fakeBackend{}, nil); err == nil {
		t.Fatal("served without a gate")
	}
}

// The client reads every answer of challenge and auth.
func TestClientAuthAnswers(t *testing.T) {
	r := vecRecord(t)
	st := &memStore{rec: &r}
	g := &Gate{Store: st, User: vecUser}
	c, h := net.Pipe()
	go func() { Serve(h, &fakeBackend{}, g); h.Close() }()
	cl, err := NewClient(c)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	if err := cl.Auth([]byte("x")); err == nil || errors.Is(err, ErrGone) || cl.Broken() {
		t.Fatalf("auth without a challenge: %v", err)
	}
	ch, err := cl.Challenge()
	if err != nil || !bytes.Equal(ch.Salt, r.Salt) || ch.Iter != vecIter || len(ch.Nonce) != 32 {
		t.Fatalf("challenge %+v %v", ch, err)
	}
	st.tries = TryState{Fails: 4}
	g.loaded = false
	var le *LockedError
	if err := cl.Auth([]byte("wrong")); !errors.As(err, &le) || le.Wait != 5*time.Minute {
		t.Fatalf("locking try: %v", err)
	}
	if _, err := cl.Challenge(); !errors.As(err, &le) || le.Wait <= 4*time.Minute {
		t.Fatalf("locked challenge: %v", err)
	}
	st.rec = nil
	if _, err := cl.Challenge(); !errors.Is(err, ErrNoPassword) {
		t.Fatalf("no password: %v", err)
	}
	if _, err := cl.Monitors(); !errors.Is(err, ErrNotAuthorised) {
		t.Fatalf("monitors: %v", err)
	}
}
