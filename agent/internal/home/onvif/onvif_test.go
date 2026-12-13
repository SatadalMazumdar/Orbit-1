// SPDX-License-Identifier: GPL-3.0-or-later

package onvif

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func soap(body string) string {
	return `<?xml version="1.0"?><s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body>` + body + `</s:Body></s:Envelope>`
}

var (
	reNonce   = regexp.MustCompile(`<wsse:Nonce[^>]*>([^<]+)<`)
	reCreated = regexp.MustCompile(`<wsu:Created>([^<]+)<`)
	reDigest  = regexp.MustCompile(`#PasswordDigest">([^<]+)<`)
)

// fakeCamera answers the requests Home sends, checking the digest of the password "secret".
func fakeCamera(t *testing.T, motion *bool) *httptest.Server {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		req := string(b)
		if !strings.Contains(req, "GetSystemDateAndTime") {
			n, c, d := reNonce.FindStringSubmatch(req), reCreated.FindStringSubmatch(req), reDigest.FindStringSubmatch(req)
			ok := n != nil && c != nil && d != nil
			if ok {
				raw, _ := base64.StdEncoding.DecodeString(n[1])
				h := sha1.New()
				h.Write(raw)
				h.Write([]byte(c[1] + "secret"))
				ok = base64.StdEncoding.EncodeToString(h.Sum(nil)) == d[1]
			}
			if !ok {
				w.WriteHeader(400)
				io.WriteString(w, soap(`<s:Fault><s:Code><s:Value>s:Sender</s:Value><s:Subcode><s:Value>ter:NotAuthorized</s:Value></s:Subcode></s:Code><s:Reason><s:Text>Sender not Authorized</s:Text></s:Reason></s:Fault>`))
				return
			}
		}
		other := "http://10.9.9.9" // a camera naming another host: Orbit must stay on the configured one
		switch {
		case strings.Contains(req, "GetSystemDateAndTime"):
			now := time.Now().UTC().Add(time.Hour)
			io.WriteString(w, soap(`<tds:GetSystemDateAndTimeResponse xmlns:tds="x"><tds:SystemDateAndTime><tt:UTCDateTime xmlns:tt="y"><tt:Time><tt:Hour>`+
				itoa2(now.Hour())+`</tt:Hour><tt:Minute>`+itoa2(now.Minute())+`</tt:Minute><tt:Second>0</tt:Second></tt:Time><tt:Date><tt:Year>`+
				itoa2(now.Year())+`</tt:Year><tt:Month>`+itoa2(int(now.Month()))+`</tt:Month><tt:Day>`+itoa2(now.Day())+`</tt:Day></tt:Date></tt:UTCDateTime></tds:SystemDateAndTime></tds:GetSystemDateAndTimeResponse>`))
		case strings.Contains(req, "GetDeviceInformation"):
			io.WriteString(w, soap(`<r><Manufacturer>CPPLUS</Manufacturer><Model>Cam</Model></r>`))
		case strings.Contains(req, "GetServices"):
			io.WriteString(w, soap(`<r><Service><Namespace>http://www.onvif.org/ver10/media/wsdl</Namespace><XAddr>`+other+`/onvif/media_service</XAddr></Service>`+
				`<Service><Namespace>http://www.onvif.org/ver10/events/wsdl</Namespace><XAddr>`+other+`/onvif/event_service</XAddr></Service></r>`))
		case strings.Contains(req, "GetProfiles"):
			io.WriteString(w, soap(`<r><Profiles token="P1"><Name>main</Name><VideoEncoderConfiguration><Encoding>H264</Encoding><Resolution><Width>640</Width><Height>360</Height></Resolution></VideoEncoderConfiguration><PTZConfiguration/></Profiles></r>`))
		case strings.Contains(req, "GetStreamUri"):
			io.WriteString(w, soap(`<r><MediaUri><Uri>rtsp://user:pw@10.9.9.9:5543/live/channel1</Uri></MediaUri></r>`))
		case strings.Contains(req, "CreatePullPointSubscription"):
			io.WriteString(w, soap(`<r><SubscriptionReference><Address>`+other+`/onvif/sub/1</Address></SubscriptionReference></r>`))
		case strings.Contains(req, "PullMessages"):
			if r.URL.Path != "/onvif/sub/1" || !strings.Contains(req, "PullMessagesRequest") {
				w.WriteHeader(400)
				return
			}
			v := "false"
			if *motion {
				v = "true"
			}
			io.WriteString(w, soap(`<r><wsnt:NotificationMessage xmlns:wsnt="n"><wsnt:Topic>tns1:VideoSource/MotionAlarm</wsnt:Topic><wsnt:Message><tt:Message xmlns:tt="t" UtcTime="2026-12-13T10:00:00Z"><tt:Source/><tt:Data><tt:SimpleItem Name="State" Value="`+v+`"/></tt:Data></tt:Message></wsnt:Message></wsnt:NotificationMessage></r>`))
		default:
			io.WriteString(w, soap(`<r/>`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func itoa2(n int) string { return strconv.Itoa(n) }

func TestFakeCamera(t *testing.T) {
	motion := true
	srv := fakeCamera(t, &motion)
	host := strings.TrimPrefix(srv.URL, "http://")
	c, err := New(host, "admin", "secret")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	info, err := c.Info(ctx)
	if err != nil || info.Manufacturer != "CPPLUS" {
		t.Fatalf("info %+v %v", info, err)
	}
	if c.offset < 50*time.Minute { // the camera's clock is an hour ahead
		t.Errorf("offset %v", c.offset)
	}
	profs, err := c.Profiles(ctx)
	if err != nil || len(profs) != 1 || profs[0].Token != "P1" || !profs[0].HasPTZ || profs[0].Width != 640 {
		t.Fatalf("profiles %+v %v", profs, err)
	}
	uri, err := c.StreamURI(ctx, "P1")
	if err != nil || strings.Contains(uri, "pw") || !strings.HasPrefix(uri, "rtsp://127.0.0.1:5543/") {
		t.Errorf("stream %q %v", uri, err)
	}
	// the subscription address is pinned to the configured host and port
	sub, err := c.Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sub.addr, srv.URL) || !strings.HasSuffix(sub.addr, "/onvif/sub/1") {
		t.Fatalf("subscription %q", sub.addr)
	}
	evs, err := sub.Pull(ctx, time.Second)
	if err != nil || len(evs) != 1 || evs[0].Motion == nil || !*evs[0].Motion {
		t.Fatalf("events %+v %v", evs, err)
	}
	bad, _ := New(host, "admin", "wrong")
	if _, err := bad.Info(ctx); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("wrong password: %v", err)
	}
}

func TestDigestAuth(t *testing.T) {
	h := `Digest realm="cam", nonce="abc\"d", qop="auth", opaque="o1"`
	p := ParseChallenge(h)
	if p["realm"] != "cam" || p["nonce"] != `abc"d` || p["qop"] != "auth" || p["opaque"] != "o1" {
		t.Fatalf("parsed %v", p)
	}
	a := DigestAuth(`Digest realm="r", nonce="n"`, "u", "p", "DESCRIBE", "rtsp://h/x")
	// RFC 2617 without qop: MD5(MD5(u:r:p):n:MD5(DESCRIBE:rtsp://h/x))
	if !strings.Contains(a, `response="`) || !strings.Contains(a, `uri="rtsp://h/x"`) {
		t.Errorf("auth %s", a)
	}
}

func TestDeviceURL(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.1.43:8000":         "http://192.168.1.43:8000/onvif/device_service",
		"192.168.1.43":              "http://192.168.1.43/onvif/device_service",
		"http://u:p@cam:80/x?q=1#f": "http://cam:80/x",
	} {
		if got, err := DeviceURL(in); err != nil || got != want {
			t.Errorf("%s: %s %v", in, got, err)
		}
	}
	for _, in := range []string{"", "ftp://x", "http://"} {
		if _, err := DeviceURL(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestProbeMatches(t *testing.T) {
	b := []byte(`<e:Envelope xmlns:e="s"><e:Body><d:ProbeMatches xmlns:d="d"><d:ProbeMatch><d:XAddrs>http://192.168.1.43:8000/onvif/device_service http://[fe80::1]/x</d:XAddrs>` +
		`<d:Scopes>onvif://www.onvif.org/name/CP%20Plus onvif://www.onvif.org/type/video</d:Scopes></d:ProbeMatch>` +
		`<d:ProbeMatch><d:XAddrs>http://8.8.8.8/onvif/device_service</d:XAddrs></d:ProbeMatch></d:ProbeMatches></e:Body></e:Envelope>`)
	got := parseProbeMatches(b)
	if len(got) != 1 || got[0].Host != "192.168.1.43" || got[0].Name != "CP Plus" {
		t.Errorf("%+v", got)
	}
}

func TestTopicPaths(t *testing.T) {
	in := `<tns1:VideoSource xmlns:wstop="w" xmlns:tns1="t"><MotionAlarm wstop:topic="true"/><SignalLoss wstop:topic="true"/></tns1:VideoSource>`
	got := topicPaths([]byte(in))
	if len(got) != 2 || got[0] != "VideoSource/MotionAlarm" {
		t.Errorf("%v", got)
	}
	if !IsMotionTopic("tns1:VideoSource/MotionAlarm") || !IsMotionTopic("tns1:RuleEngine/CellMotionDetector/Motion") || IsMotionTopic("tns1:VideoSource/SignalLoss") {
		t.Error("motion topics")
	}
}
