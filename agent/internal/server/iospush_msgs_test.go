// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"orbit/internal/model"
	"orbit/internal/pushrelay"
)

// What this PC sends one iPhone (a link, a text, a file, find my phone) is pushed to it too; broadcasts, rings for
// headphones, folder files and messages from other devices are not.
func TestIOSPushMessages(t *testing.T) {
	oldHTTP := pushLocalHTTP
	pushLocalHTTP = true
	t.Cleanup(func() { pushLocalHTTP = oldHTTP })
	e := vaultEnv(t, nil)
	ptok := e.pair(t, "iph", "phone", "100.64.1.9")
	pair, _ := pushrelay.NewPairKey()
	box, _ := pushrelay.NewBoxKey()
	relay := newFakeRelay(t, pair.Public().(ed25519.PublicKey))
	b64 := base64.RawURLEncoding.EncodeToString
	reg := `{"relay":"` + relay.srv.URL + `","key":"` + b64(pair.Seed()) + `","box":"` + b64(box.PublicKey().Bytes()) + `"}`
	link := func() {
		e.srv.send(e.srv.newMsg(model.MsgShare, "iph", model.ShareBody{Kind: "url", URL: "https://example.com/a"}))
	}

	// Labs switch off: no target, nothing pushed
	link()
	relay.none(t)
	if w := e.req("PUT", "/api/config", local, testKey, `{"labs":{"iosPush":true}}`); w.Code != 200 {
		t.Fatalf("labs: %d", w.Code)
	}
	if w := e.req("PUT", "/api/push", "100.64.1.9:5000", ptok, reg); w.Code != 200 {
		t.Fatalf("register: %d %s", w.Code, w.Body)
	}
	to := pushrelay.ToOfSeed(pair.Seed())
	open := func() pushrelay.Message {
		t.Helper()
		p := relay.wait(t)
		if p.Kind != "alert" || p.TTL != int(pushMsgTTL/time.Second) {
			t.Fatalf("push: %+v", p)
		}
		pt, err := pushrelay.Open(box, "alert", to, p.Box)
		if err != nil {
			t.Fatal(err)
		}
		var m pushrelay.Message
		json.Unmarshal(pt, &m)
		if m.V != 1 || m.PC != "self1" || m.PCName != "Desk" || m.Expires <= m.Sent {
			t.Fatalf("message: %+v", m)
		}
		return m
	}
	link()
	if m := open(); m.Kind != "link" || m.Body != "https://example.com/a" {
		t.Fatalf("link: %+v", m)
	}
	e.srv.send(e.srv.newMsg(model.MsgShare, "iph", model.ShareBody{Kind: "text", Text: "milk, eggs"}))
	if m := open(); m.Kind != "text" || m.Body != "milk, eggs" {
		t.Fatalf("text: %+v", m)
	}
	e.srv.send(e.srv.newMsg(model.MsgShare, "iph", model.ShareBody{Kind: "file", Name: "a.pdf", Size: 3, FileID: "f1"}))
	if m := open(); m.Kind != "file" || m.Body != "a.pdf" {
		t.Fatalf("file: %+v", m)
	}
	e.srv.send(e.srv.newMsg(model.MsgRing, "iph", model.RingBody{}))
	if m := open(); m.Kind != "ring" {
		t.Fatalf("ring: %+v", m)
	}
	for _, m := range []model.Msg{
		e.srv.newMsg(model.MsgShare, model.MsgToAll, model.ShareBody{Kind: "url", URL: "https://example.com"}),
		e.srv.newMsg(model.MsgRing, "iph", model.RingBody{Target: "buds"}),
		e.srv.newMsg(model.MsgShare, "iph", model.ShareBody{Kind: "file", Name: "b.txt", Folder: "docs", Rel: "docs/b.txt"}),
		e.srv.newMsg(model.MsgClipboard, "iph", model.ClipboardBody{Text: "x"}),
	} {
		e.srv.send(m)
	}
	other := e.srv.newMsg(model.MsgShare, "iph", model.ShareBody{Kind: "url", URL: "https://example.com"})
	other.From = "someone"
	e.srv.deliver(other, true)
	relay.none(t)
}
