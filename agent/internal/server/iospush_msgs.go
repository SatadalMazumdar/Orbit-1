// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"strings"
	"time"

	"orbit/internal/model"
	"orbit/internal/pushrelay"
)

// What this PC sends one iPhone itself (a link, a text, a file, find my phone) also goes to it as a push while
// Labs → iPhone push is on, so the iPhone shows it with Orbit closed (docs/PROTOCOL.md 44.6). The message still
// waits in the phone's inbox, which the app reads when it opens. Broadcasts and messages relayed from other
// devices are never pushed.

const pushMsgTTL = 30 * time.Minute // a ring or a link later than that is no use

// msgPush pushes m when this PC sent it to one iPhone with a push target.
func (s *Server) msgPush(m model.Msg) {
	if m.From != s.cfg.ID() || m.To == "" || m.To == model.MsgToAll {
		return
	}
	pm, ok := pushMsgOf(m)
	if !ok {
		return
	}
	targets := s.pushTargets()
	for i := range targets {
		if targets[i].ID != m.To {
			continue
		}
		cfg, now := s.cfg.Get(), s.now()
		pm.V, pm.ID, pm.PC, pm.PCName, pm.Sent = 1, m.ID, cfg.ID, cfg.Name, now.Unix()
		pm.Expires = now.Add(pushMsgTTL).Unix()
		pt, err := pm.Marshal()
		if err != nil {
			logf("push: %v", err)
			return
		}
		s.pushTo(targets[i:i+1], pm.Kind, pushrelay.KindAlert, pt, m.ID, int(pushMsgTTL/time.Second))
		return
	}
}

// pushMsgOf is the push for a message type the iPhone shows (kind ring, link, text or file); false for the rest.
func pushMsgOf(m model.Msg) (pushrelay.Message, bool) {
	switch m.Type {
	case model.MsgRing:
		var b model.RingBody
		if len(m.Body) > 0 && (json.Unmarshal(m.Body, &b) != nil || b.Target != "") { // headphones, not the phone
			return pushrelay.Message{}, false
		}
		return pushrelay.Message{Kind: "ring", Title: "Find my phone"}, true
	case model.MsgShare:
		var b model.ShareBody
		if json.Unmarshal(m.Body, &b) != nil {
			return pushrelay.Message{}, false
		}
		switch {
		case b.Kind == "url" && strings.TrimSpace(b.URL) != "":
			return pushrelay.Message{Kind: "link", Body: b.URL}, true
		case b.Kind == "text" && strings.TrimSpace(b.Text) != "":
			return pushrelay.Message{Kind: "text", Body: b.Text}, true
		case b.Kind == "file" && b.Name != "" && b.Folder == "": // not each file of a folder send (the relay's rate limit)
			return pushrelay.Message{Kind: "file", Body: b.Name}, true
		}
	}
	return pushrelay.Message{}, false
}
