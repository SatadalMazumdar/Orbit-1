// SPDX-License-Identifier: GPL-3.0-or-later

package onvif

// Motion events through a PullPoint subscription (ONVIF Core 9.9): CreatePullPointSubscription on the event service
// gives a subscription address; PullMessages there waits up to Timeout for notifications; Renew keeps it alive;
// Unsubscribe ends it. A notification's topic says what it is (tns1:VideoSource/MotionAlarm,
// tns1:RuleEngine/CellMotionDetector/Motion, …) and a SimpleItem in its Data says the state (State, IsMotion: true or
// false).

import (
	"context"
	"encoding/xml"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Event is one notification the camera sent.
type Event struct {
	Topic  string
	Motion *bool // set for motion topics: true = motion started, false = ended
	At     time.Time
}

// Subscription is a PullPoint subscription.
type Subscription struct {
	c       *Client
	addr    string
	expires time.Time
}

const subTTL = 60 * time.Second

// Subscribe creates a PullPoint subscription.
func (c *Client) Subscribe(ctx context.Context) (*Subscription, error) {
	addr, err := c.service(ctx, nsEvents)
	if err != nil {
		return nil, err
	}
	var r struct {
		Ref struct {
			Address string `xml:"Address"`
		} `xml:"SubscriptionReference"`
		Termination string `xml:"TerminationTime"`
	}
	body := `<CreatePullPointSubscription xmlns="` + nsEvents + `"><InitialTerminationTime>PT60S</InitialTerminationTime></CreatePullPointSubscription>`
	if err := c.call(ctx, addr, nsEvents+"/EventPortType/CreatePullPointSubscriptionRequest", body, true, &r); err != nil {
		return nil, err
	}
	if strings.TrimSpace(r.Ref.Address) == "" {
		return nil, errors.New("the camera gave no subscription address")
	}
	sub, err := c.pin(r.Ref.Address)
	if err != nil {
		return nil, err
	}
	return &Subscription{c: c, addr: sub, expires: time.Now().Add(subTTL)}, nil
}

// Pull waits up to wait for notifications (at most 32 at once), renewing the subscription first when it runs out
// within 20 seconds.
func (s *Subscription) Pull(ctx context.Context, wait time.Duration) ([]Event, error) {
	if time.Until(s.expires) < 20*time.Second {
		if err := s.Renew(ctx); err != nil {
			return nil, err
		}
	}
	var r struct {
		Messages []struct {
			Topic   string `xml:"Topic"`
			Message struct {
				Inner struct {
					UTC  string `xml:"UtcTime,attr"`
					Data struct {
						Items []struct {
							Name  string `xml:"Name,attr"`
							Value string `xml:"Value,attr"`
						} `xml:"SimpleItem"`
					} `xml:"Data"`
				} `xml:"Message"`
			} `xml:"Message"`
		} `xml:"NotificationMessage"`
	}
	secs := int(wait / time.Second)
	body := `<PullMessages xmlns="` + nsEvents + `"><Timeout>PT` + strconv.Itoa(max(secs, 1)) + `S</Timeout><MessageLimit>32</MessageLimit></PullMessages>`
	cctx, cancel := context.WithTimeout(ctx, wait+10*time.Second)
	defer cancel()
	if err := s.c.call(cctx, s.addr, nsEvents+"/PullPointSubscription/PullMessagesRequest", body, true, &r); err != nil {
		return nil, err
	}
	var out []Event
	for _, m := range r.Messages {
		ev := Event{Topic: strings.TrimSpace(m.Topic), At: time.Now()}
		if t, err := time.Parse(time.RFC3339, m.Message.Inner.UTC); err == nil {
			ev.At = t
		}
		if IsMotionTopic(ev.Topic) {
			for _, it := range m.Message.Inner.Data.Items {
				switch strings.ToLower(it.Name) {
				case "state", "ismotion", "motion":
					v := strings.EqualFold(strings.TrimSpace(it.Value), "true") || strings.TrimSpace(it.Value) == "1"
					ev.Motion = &v
				}
			}
		}
		out = append(out, ev)
	}
	return out, nil
}

// IsMotionTopic: a topic that reports motion (the camera's own detector).
func IsMotionTopic(t string) bool {
	t = strings.ToLower(t)
	return strings.Contains(t, "motionalarm") || strings.Contains(t, "motiondetector") || strings.HasSuffix(t, "/motion") ||
		strings.Contains(t, "cellmotion")
}

// Renew extends the subscription by another minute.
func (s *Subscription) Renew(ctx context.Context) error {
	body := `<Renew xmlns="http://docs.oasis-open.org/wsn/b-2"><TerminationTime>PT60S</TerminationTime></Renew>`
	if err := s.c.call(ctx, s.addr, "http://docs.oasis-open.org/wsn/bw-2/SubscriptionManager/RenewRequest", body, true, nil); err != nil {
		return err
	}
	s.expires = time.Now().Add(subTTL)
	return nil
}

// Close ends the subscription (best effort).
func (s *Subscription) Close(ctx context.Context) {
	body := `<Unsubscribe xmlns="http://docs.oasis-open.org/wsn/b-2"/>`
	s.c.call(ctx, s.addr, "http://docs.oasis-open.org/wsn/bw-2/SubscriptionManager/UnsubscribeRequest", body, true, nil)
}

// EventTopics lists the topics the camera can send (GetEventProperties), for the settings page.
func (c *Client) EventTopics(ctx context.Context) ([]string, error) {
	addr, err := c.service(ctx, nsEvents)
	if err != nil {
		return nil, err
	}
	var r struct {
		Set struct {
			Inner []byte `xml:",innerxml"`
		} `xml:"TopicSet"`
	}
	if err := c.call(ctx, addr, nsEvents+"/EventPortType/GetEventPropertiesRequest", `<GetEventProperties xmlns="`+nsEvents+`"/>`, true, &r); err != nil {
		return nil, err
	}
	return topicPaths(r.Set.Inner), nil
}

// topicPaths walks a TopicSet: every element marked wstop:topic="true" is a topic, named by its path.
func topicPaths(inner []byte) []string {
	d := xml.NewDecoder(strings.NewReader(string(inner)))
	var path []string
	var out []string
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			path = append(path, t.Name.Local)
			for _, a := range t.Attr {
				if a.Name.Local == "topic" && a.Value == "true" {
					out = append(out, strings.Join(path, "/"))
				}
			}
		case xml.EndElement:
			if len(path) > 0 {
				path = path[:len(path)-1]
			}
		}
	}
	return out
}
