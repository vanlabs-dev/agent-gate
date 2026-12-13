//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// The cluster host names of the issuer and the inbox. The test dials them
// through the port-forwards, so the redirect chain uses the real issuer and
// redirect URLs.
const (
	dexHost   = "dex.agent-gate-e2e.svc.cluster.local:5556"
	inboxHost = "agent-gate.agent-gate-e2e.svc.cluster.local:8081"
	inboxURL  = "http://" + inboxHost
)

// hostMap maps a cluster host to its local forwarded address. TestMain sets it.
var hostMap map[string]string

var dialer net.Dialer

func dialMapped(ctx context.Context, network, addr string) (net.Conn, error) {
	if local, ok := hostMap[addr]; ok {
		addr = local
	}
	return dialer.DialContext(ctx, network, addr)
}

// jar keeps cookies by host and name. Unlike net/http/cookiejar it sends
// Secure cookies over http: the gate always sets Secure, and on kind the inbox
// has no TLS. It ignores SameSite, so a unit test in internal/inbox checks
// the cookie attributes.
type jar struct {
	mu sync.Mutex
	m  map[string]map[string]*http.Cookie
}

func (j *jar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.m == nil {
		j.m = map[string]map[string]*http.Cookie{}
	}
	if j.m[u.Host] == nil {
		j.m[u.Host] = map[string]*http.Cookie{}
	}
	for _, c := range cookies {
		if c.MaxAge < 0 || c.Value == "" {
			delete(j.m[u.Host], c.Name)
			continue
		}
		j.m[u.Host][c.Name] = c
	}
}

func (j *jar) Cookies(u *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []*http.Cookie
	for _, c := range j.m[u.Host] {
		out = append(out, &http.Cookie{Name: c.Name, Value: c.Value})
	}
	return out
}

// browser is one inbox user agent with its own cookies.
type browser struct {
	client *http.Client
	email  string
	csrf   string
}

// newBrowser returns a user agent with no session.
func newBrowser() *browser {
	return &browser{client: &http.Client{
		Jar:       &jar{},
		Transport: &http.Transport{DialContext: dialMapped},
	}}
}

var (
	formAction = regexp.MustCompile(`<form[^>]*action="([^"]+)"`)
	csrfField  = regexp.MustCompile(`name="csrf" value="([^"]+)"`)
	statusDD   = regexp.MustCompile(`id="status" data-status="(\w+)"`)
)

func read(resp *http.Response) (string, error) {
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

// signIn opens the inbox, follows the redirects to the Dex login form, posts
// it, and follows the redirects through /callback to the pending list.
func signIn(email string) (*browser, error) {
	b := newBrowser()
	b.email = email
	resp, err := b.client.Get(inboxURL + "/")
	if err != nil {
		return nil, err
	}
	page, err := read(resp)
	if err != nil {
		return nil, err
	}
	m := formAction.FindStringSubmatch(page)
	if resp.Request.URL.Host != dexHost || m == nil {
		return nil, fmt.Errorf("sign-in %s: want the Dex login form, got %s %d: %s", email, resp.Request.URL, resp.StatusCode, page)
	}
	action, err := resp.Request.URL.Parse(html.UnescapeString(m[1]))
	if err != nil {
		return nil, err
	}
	resp, err = b.client.PostForm(action.String(), url.Values{"login": {email}, "password": {"password"}})
	if err != nil {
		return nil, err
	}
	if page, err = read(resp); err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK || resp.Request.URL.String() != inboxURL+"/" || !strings.Contains(page, "Pending requests") {
		return nil, fmt.Errorf("sign-in %s: ended at %s %d: %s", email, resp.Request.URL, resp.StatusCode, page)
	}
	c := csrfField.FindStringSubmatch(page)
	if c == nil {
		return nil, fmt.Errorf("sign-in %s: no CSRF token on the list", email)
	}
	b.csrf = c[1]
	return b, nil
}

// get opens an inbox path and returns the status code and the page.
func (b *browser) get(t *testing.T, path string) (int, string) {
	t.Helper()
	resp, err := b.client.Get(inboxURL + path)
	if err != nil {
		t.Fatal(err)
	}
	page, err := read(resp)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, page
}

// decide posts the decision form of ref with csrf ("" for none). It returns
// the final status code and, on success, the status on the request page.
func (b *browser) decide(t *testing.T, ref, action, csrf string) (int, string) {
	t.Helper()
	form := url.Values{"action": {action}}
	if csrf != "" {
		form.Set("csrf", csrf)
	}
	resp, err := b.client.PostForm(inboxURL+"/requests/"+ref+"/decision", form)
	if err != nil {
		t.Fatal(err)
	}
	page, err := read(resp)
	if err != nil {
		t.Fatal(err)
	}
	status := ""
	if m := statusDD.FindStringSubmatch(page); m != nil {
		status = m[1]
	}
	return resp.StatusCode, status
}

// requestStatus returns the status on the request page of ref.
func (b *browser) requestStatus(t *testing.T, ref string) string {
	t.Helper()
	code, page := b.get(t, "/requests/"+ref)
	m := statusDD.FindStringSubmatch(page)
	if code != http.StatusOK || m == nil {
		t.Fatalf("request page %s: %d: %s", ref, code, page)
	}
	return m[1]
}
