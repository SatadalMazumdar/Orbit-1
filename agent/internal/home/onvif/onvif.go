// SPDX-License-Identifier: GPL-3.0-or-later

// Package onvif is the small part of ONVIF that Home needs from a network camera: who it is, its media profiles and
// their RTSP addresses, a snapshot address, pan and tilt, and its motion events (a PullPoint subscription). Requests
// are SOAP 1.2 over HTTP with a WS-Security UsernameToken (PasswordDigest = Base64(SHA-1(nonce + created +
// password))). The camera's clock may be off: the digest uses the camera's time, read once with
// GetSystemDateAndTime (which needs no password).
//
// Every address the camera hands back (service addresses, the subscription address) is pinned to the host the
// user configured: a camera can't send Orbit's requests anywhere else.
package onvif

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Namespaces of the services used.
const (
	nsDevice = "http://www.onvif.org/ver10/device/wsdl"
	nsMedia  = "http://www.onvif.org/ver10/media/wsdl"
	nsPTZ    = "http://www.onvif.org/ver20/ptz/wsdl"
	nsEvents = "http://www.onvif.org/ver10/events/wsdl"
)

// Client talks to one camera.
type Client struct {
	Device   string // the device service, http://host[:port]/onvif/device_service
	User     string
	Password string
	HTTP     *http.Client

	mu       sync.Mutex
	host     string // the configured host (no port): every address is pinned to it
	offset   time.Duration
	clocked  bool
	services map[string]string // namespace → address
}

// New makes a client for the device service at addr: a host, host:port or a whole http:// address.
func New(addr, user, pass string) (*Client, error) {
	u, err := DeviceURL(addr)
	if err != nil {
		return nil, err
	}
	pu, _ := url.Parse(u)
	return &Client{Device: u, User: user, Password: pass, host: pu.Hostname(),
		HTTP: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}}, nil
}

// DeviceURL turns what the user typed into the device service address (port 80 unless given).
func DeviceURL(addr string) (string, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", errors.New("the camera's address is missing")
	}
	if !strings.Contains(addr, "://") {
		addr = "http://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" {
		return "", errors.New("the camera's address isn't valid")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/onvif/device_service"
	}
	u.RawQuery, u.Fragment, u.User = "", "", nil
	return u.String(), nil
}

// pin keeps the path and port of addr but puts the configured host in (a camera behind NAT, or one naming another
// host, can't redirect Orbit).
func (c *Client) pin(addr string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(addr))
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("the camera sent an address that isn't valid")
	}
	port := u.Port()
	if port == "" {
		dev, _ := url.Parse(c.Device)
		port = dev.Port()
	}
	u.Host = c.host
	if port != "" {
		u.Host = net.JoinHostPort(c.host, port)
	}
	u.User = nil
	return u.String(), nil
}

// ---- SOAP ----

// Fault is a SOAP fault from the camera.
type Fault struct{ Reason, Code string }

func (f Fault) Error() string {
	if strings.Contains(strings.ToLower(f.Code+f.Reason), "notauthorized") || strings.Contains(strings.ToLower(f.Reason), "not authorized") ||
		strings.Contains(strings.ToLower(f.Reason), "authority failure") {
		return "the camera refused the user name or password"
	}
	return "the camera answered with an error: " + strings.TrimSpace(f.Reason)
}

// ErrAuth: the camera refused the user name or password.
var ErrAuth = errors.New("the camera refused the user name or password")

func (c *Client) security() string {
	if c.User == "" {
		return ""
	}
	nonce := make([]byte, 16)
	rand.Read(nonce)
	c.mu.Lock()
	created := time.Now().Add(c.offset).UTC().Format("2006-01-02T15:04:05.000Z")
	c.mu.Unlock()
	h := sha1.New()
	h.Write(nonce)
	h.Write([]byte(created))
	h.Write([]byte(c.Password))
	digest := base64.StdEncoding.EncodeToString(h.Sum(nil))
	return `<wsse:Security s:mustUnderstand="1" xmlns:wsse="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd" xmlns:wsu="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd">` +
		`<wsse:UsernameToken><wsse:Username>` + esc(c.User) + `</wsse:Username>` +
		`<wsse:Password Type="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordDigest">` + digest + `</wsse:Password>` +
		`<wsse:Nonce EncodingType="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary">` + base64.StdEncoding.EncodeToString(nonce) + `</wsse:Nonce>` +
		`<wsu:Created>` + created + `</wsu:Created></wsse:UsernameToken></wsse:Security>`
}

func esc(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// call posts one SOAP request to addr and decodes the body's first element into out (nil = ignore). action, when
// set, adds WS-Addressing Action and To headers (the event service wants them).
func (c *Client) call(ctx context.Context, addr, action, body string, auth bool, out any) error {
	head := ""
	if auth {
		head = c.security()
	}
	if action != "" {
		head += `<wsa:Action xmlns:wsa="http://www.w3.org/2005/08/addressing">` + esc(action) + `</wsa:Action>` +
			`<wsa:To xmlns:wsa="http://www.w3.org/2005/08/addressing">` + esc(addr) + `</wsa:To>`
	}
	env := `<?xml version="1.0" encoding="UTF-8"?><s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope">` +
		`<s:Header>` + head + `</s:Header><s:Body>` + body + `</s:Body></s:Envelope>`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, addr, strings.NewReader(env))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", `application/soap+xml; charset=utf-8`)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("can't reach the camera: %s", shortErr(err))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return fmt.Errorf("the camera's answer broke off")
	}
	var envOut struct {
		Body struct {
			Inner []byte `xml:",innerxml"`
			Fault *struct {
				Code struct {
					Value   string `xml:"Value"`
					Subcode struct {
						Value string `xml:"Value"`
					} `xml:"Subcode"`
				} `xml:"Code"`
				Reason struct {
					Text string `xml:"Text"`
				} `xml:"Reason"`
			} `xml:"Fault"`
		} `xml:"Body"`
	}
	if err := xml.Unmarshal(data, &envOut); err != nil {
		if resp.StatusCode == http.StatusUnauthorized {
			return ErrAuth
		}
		return fmt.Errorf("the camera answered %d with something that isn't ONVIF", resp.StatusCode)
	}
	if f := envOut.Body.Fault; f != nil {
		return Fault{Reason: f.Reason.Text, Code: f.Code.Value + " " + f.Code.Subcode.Value}
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrAuth
	}
	if out == nil {
		return nil
	}
	if err := xml.Unmarshal(envOut.Body.Inner, out); err != nil {
		return fmt.Errorf("the camera's answer can't be read: %v", err)
	}
	return nil
}

func shortErr(err error) string {
	var op *net.OpError
	if errors.As(err, &op) && op.Err != nil {
		return op.Err.Error()
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		return ue.Err.Error()
	}
	return err.Error()
}

// syncClock reads the camera's clock once so the digest's Created is in its time.
func (c *Client) syncClock(ctx context.Context) {
	c.mu.Lock()
	done := c.clocked
	c.mu.Unlock()
	if done {
		return
	}
	var r struct {
		Info struct {
			UTC struct {
				Time struct {
					Hour   int `xml:"Hour"`
					Minute int `xml:"Minute"`
					Second int `xml:"Second"`
				} `xml:"Time"`
				Date struct {
					Year  int `xml:"Year"`
					Month int `xml:"Month"`
					Day   int `xml:"Day"`
				} `xml:"Date"`
			} `xml:"UTCDateTime"`
		} `xml:"SystemDateAndTime"`
	}
	err := c.call(ctx, c.Device, "", `<GetSystemDateAndTime xmlns="`+nsDevice+`"/>`, false, &r)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clocked = true
	u := r.Info.UTC
	if err != nil || u.Date.Year < 2000 {
		return
	}
	cam := time.Date(u.Date.Year, time.Month(u.Date.Month), u.Date.Day, u.Time.Hour, u.Time.Minute, u.Time.Second, 0, time.UTC)
	if d := time.Until(cam); d > 5*time.Second || d < -5*time.Second {
		c.offset = d
	}
}

// ---- device ----

// Info is GetDeviceInformation.
type Info struct {
	Manufacturer string `xml:"Manufacturer" json:"manufacturer"`
	Model        string `xml:"Model" json:"model"`
	Firmware     string `xml:"FirmwareVersion" json:"firmware"`
	Serial       string `xml:"SerialNumber" json:"serial"`
}

// Info asks who the camera is (and checks the password).
func (c *Client) Info(ctx context.Context) (Info, error) {
	c.syncClock(ctx)
	var r Info
	err := c.call(ctx, c.Device, "", `<GetDeviceInformation xmlns="`+nsDevice+`"/>`, true, &r)
	return r, err
}

// Services reads the service addresses (pinned) by namespace.
func (c *Client) Services(ctx context.Context) (map[string]string, error) {
	c.mu.Lock()
	if c.services != nil {
		s := c.services
		c.mu.Unlock()
		return s, nil
	}
	c.mu.Unlock()
	c.syncClock(ctx)
	var r struct {
		Service []struct {
			Namespace string `xml:"Namespace"`
			XAddr     string `xml:"XAddr"`
		} `xml:"Service"`
	}
	err := c.call(ctx, c.Device, "", `<GetServices xmlns="`+nsDevice+`"><IncludeCapability>false</IncludeCapability></GetServices>`, true, &r)
	out := map[string]string{}
	if err == nil {
		for _, s := range r.Service {
			if a, err := c.pin(s.XAddr); err == nil {
				out[strings.TrimSpace(s.Namespace)] = a
			}
		}
	} else {
		var f Fault
		if errors.Is(err, ErrAuth) || errors.As(err, &f) && strings.Contains(f.Error(), "refused") {
			return nil, err
		}
	}
	// cameras that don't know GetServices: the usual addresses next to the device service
	base := strings.TrimSuffix(c.Device, "device_service")
	for ns, p := range map[string]string{nsMedia: "media_service", nsPTZ: "ptz_service", nsEvents: "event_service"} {
		if out[ns] == "" && strings.HasSuffix(c.Device, "device_service") {
			out[ns] = base + p
		}
	}
	c.mu.Lock()
	c.services = out
	c.mu.Unlock()
	return out, nil
}

func (c *Client) service(ctx context.Context, ns string) (string, error) {
	s, err := c.Services(ctx)
	if err != nil {
		return "", err
	}
	if a := s[ns]; a != "" {
		return a, nil
	}
	return "", errors.New("the camera has no " + map[string]string{nsMedia: "media", nsPTZ: "pan and tilt", nsEvents: "events"}[ns] + " service")
}

// HasPTZ reports whether the camera lists a PTZ service.
func (c *Client) HasPTZ(ctx context.Context) bool {
	s, err := c.Services(ctx)
	if err != nil {
		return false
	}
	_, ok := s[nsPTZ]
	return ok
}

// ---- media ----

// Profile is one media profile.
type Profile struct {
	Token  string `json:"token"`
	Name   string `json:"name"`
	Codec  string `json:"codec"` // H264 | H265 | JPEG | …
	Width  int    `json:"width"`
	Height int    `json:"height"`
	FPS    int    `json:"fps"`
	HasPTZ bool   `json:"ptz"`
}

// Profiles lists the media profiles (ver10 media service).
func (c *Client) Profiles(ctx context.Context) ([]Profile, error) {
	addr, err := c.service(ctx, nsMedia)
	if err != nil {
		return nil, err
	}
	var r struct {
		Profiles []struct {
			Token string `xml:"token,attr"`
			Name  string `xml:"Name"`
			Video struct {
				Encoding   string `xml:"Encoding"`
				Resolution struct {
					Width  int `xml:"Width"`
					Height int `xml:"Height"`
				} `xml:"Resolution"`
				Rate struct {
					FPS int `xml:"FrameRateLimit"`
				} `xml:"RateControl"`
			} `xml:"VideoEncoderConfiguration"`
			PTZ *struct{} `xml:"PTZConfiguration"`
		} `xml:"Profiles"`
	}
	if err := c.call(ctx, addr, "", `<GetProfiles xmlns="`+nsMedia+`"/>`, true, &r); err != nil {
		return nil, err
	}
	var out []Profile
	for _, p := range r.Profiles {
		if p.Token == "" {
			continue
		}
		out = append(out, Profile{Token: p.Token, Name: p.Name, Codec: strings.ToUpper(p.Video.Encoding),
			Width: p.Video.Resolution.Width, Height: p.Video.Resolution.Height, FPS: p.Video.Rate.FPS, HasPTZ: p.PTZ != nil})
	}
	if len(out) == 0 {
		return nil, errors.New("the camera lists no video profiles")
	}
	return out, nil
}

// StreamURI is the profile's RTSP address (RTP over RTSP, unicast), credentials stripped and the host pinned.
func (c *Client) StreamURI(ctx context.Context, token string) (string, error) {
	addr, err := c.service(ctx, nsMedia)
	if err != nil {
		return "", err
	}
	var r struct {
		URI string `xml:"MediaUri>Uri"`
	}
	body := `<GetStreamUri xmlns="` + nsMedia + `"><StreamSetup><Stream xmlns="http://www.onvif.org/ver10/schema">RTP-Unicast</Stream>` +
		`<Transport xmlns="http://www.onvif.org/ver10/schema"><Protocol>RTSP</Protocol></Transport></StreamSetup>` +
		`<ProfileToken>` + esc(token) + `</ProfileToken></GetStreamUri>`
	if err := c.call(ctx, addr, "", body, true, &r); err != nil {
		return "", err
	}
	u, err := url.Parse(strings.TrimSpace(r.URI))
	if err != nil || u.Scheme != "rtsp" {
		return "", errors.New("the camera sent no RTSP address")
	}
	u.User = nil
	port := u.Port()
	u.Host = c.host
	if port != "" {
		u.Host = net.JoinHostPort(c.host, port)
	}
	return u.String(), nil
}

// SnapshotURI is the profile's JPEG snapshot address (pinned), "" when the camera has none.
func (c *Client) SnapshotURI(ctx context.Context, token string) (string, error) {
	addr, err := c.service(ctx, nsMedia)
	if err != nil {
		return "", err
	}
	var r struct {
		URI string `xml:"MediaUri>Uri"`
	}
	if err := c.call(ctx, addr, "", `<GetSnapshotUri xmlns="`+nsMedia+`"><ProfileToken>`+esc(token)+`</ProfileToken></GetSnapshotUri>`, true, &r); err != nil {
		return "", err
	}
	if strings.TrimSpace(r.URI) == "" {
		return "", nil
	}
	return c.pin(r.URI)
}

// Snapshot fetches a JPEG from a snapshot address (HTTP digest or basic auth with the camera's password).
func (c *Client) Snapshot(ctx context.Context, uri string) ([]byte, error) {
	get := func(auth string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)
		if err != nil {
			return nil, err
		}
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		return c.HTTP.Do(req)
	}
	resp, err := get("")
	if err != nil {
		return nil, fmt.Errorf("can't reach the camera: %s", shortErr(err))
	}
	if resp.StatusCode == http.StatusUnauthorized {
		ch := resp.Header.Get("WWW-Authenticate")
		resp.Body.Close()
		u, _ := url.Parse(uri)
		auth := ""
		if strings.HasPrefix(strings.ToLower(ch), "digest") {
			auth = DigestAuth(ch, c.User, c.Password, http.MethodGet, u.RequestURI())
		} else {
			auth = "Basic " + base64.StdEncoding.EncodeToString([]byte(c.User+":"+c.Password))
		}
		if resp, err = get(auth); err != nil {
			return nil, fmt.Errorf("can't reach the camera: %s", shortErr(err))
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusUnauthorized {
			return nil, ErrAuth
		}
		return nil, fmt.Errorf("the camera answered %d to the snapshot", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(b, []byte{0xFF, 0xD8}) {
		return nil, errors.New("the camera's snapshot isn't a JPEG")
	}
	return b, nil
}

// ---- PTZ ----

// Move starts a continuous pan / tilt / zoom (each -1..1); Stop ends it.
func (c *Client) Move(ctx context.Context, token string, pan, tilt, zoom float64) error {
	addr, err := c.service(ctx, nsPTZ)
	if err != nil {
		return err
	}
	clamp := func(v float64) float64 { return max(-1, min(1, v)) }
	vel := fmt.Sprintf(`<PanTilt xmlns="http://www.onvif.org/ver10/schema" x="%.2f" y="%.2f"/>`, clamp(pan), clamp(tilt))
	if zoom != 0 {
		vel += fmt.Sprintf(`<Zoom xmlns="http://www.onvif.org/ver10/schema" x="%.2f"/>`, clamp(zoom))
	}
	body := `<ContinuousMove xmlns="` + nsPTZ + `"><ProfileToken>` + esc(token) + `</ProfileToken><Velocity>` + vel + `</Velocity></ContinuousMove>`
	return c.call(ctx, addr, "", body, true, nil)
}

// Stop ends a continuous move.
func (c *Client) Stop(ctx context.Context, token string) error {
	addr, err := c.service(ctx, nsPTZ)
	if err != nil {
		return err
	}
	body := `<Stop xmlns="` + nsPTZ + `"><ProfileToken>` + esc(token) + `</ProfileToken><PanTilt>true</PanTilt><Zoom>true</Zoom></Stop>`
	return c.call(ctx, addr, "", body, true, nil)
}
