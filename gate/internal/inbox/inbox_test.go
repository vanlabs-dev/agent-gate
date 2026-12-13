package inbox

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vanlabs-dev/agent-gate/gate/internal/approval"
	"github.com/vanlabs-dev/agent-gate/gate/internal/policy"
)

// memSessions is a Sessions in memory, keyed by cookie value.
type memSessions struct {
	mu sync.Mutex
	m  map[string]Session
}

func (s *memSessions) CreateSession(_ context.Context, sess Session, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[sess.ID] = sess
	return nil
}

func (s *memSessions) Session(_ context.Context, id string, now time.Time) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[id]
	if !ok || !now.Before(sess.Expires) {
		return Session{}, ErrNoSession
	}
	return sess, nil
}

func (s *memSessions) RotateSession(_ context.Context, old string, sess Session, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o, ok := s.m[old]; !ok || !now.Before(o.Expires) {
		return ErrNoSession
	}
	delete(s.m, old)
	s.m[sess.ID] = sess
	return nil
}

func (s *memSessions) DeleteSession(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, id)
	return nil
}

type fixture struct {
	srv      *Server
	h        http.Handler
	gate     *approval.Gate
	sessions *memSessions
	issuer   *testIssuer
	now      time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	p, err := policy.Load(context.Background(), "../../deploy/policy")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{sessions: &memSessions{m: map[string]Session{}}, now: time.Now()}
	clock := func() time.Time { return f.now }
	f.gate = &approval.Gate{Policy: p, Approvers: p, Store: approval.NewMemoryStore(), Now: clock}
	f.issuer = newTestIssuer(t)
	f.srv = &Server{Gate: f.gate, Sessions: f.sessions, Auth: f.issuer.client(t), Now: clock}
	f.h = f.srv.Handler()
	return f
}

var (
	humanClaims    = map[string]any{"sub": "u-human", "email": "human@agent-gate.test", "email_verified": true}
	outsiderClaims = map[string]any{"sub": "u-out", "email": "outsider@agent-gate.test", "email_verified": true}
)

// signIn stores a signed-in session and returns it.
func (f *fixture) signIn(id string, claims map[string]any) Session {
	s := Session{ID: randomToken(), CSRF: randomToken(), Approver: id, Claims: claims, Created: f.now, Expires: f.now.Add(time.Hour)}
	f.sessions.m[s.ID] = s
	return s
}

// held makes a call by agent that needs approval and returns its ref.
func (f *fixture) held(t *testing.T, agent, args string) string {
	t.Helper()
	v, err := f.gate.Check(context.Background(), approval.Call{Tenant: "local", Agent: agent, Target: "stub-mcp",
		Tool: "delete_thing", Arguments: json.RawMessage(args), Claims: map[string]any{"sub": agent}})
	if err != nil || v.Ref == "" {
		t.Fatalf("held: %+v %v", v, err)
	}
	return v.Ref
}

func (f *fixture) do(method, path string, sess *Session, form url.Values) *httptest.ResponseRecorder {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	r := httptest.NewRequest(method, path, body)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if sess != nil {
		r.AddCookie(&http.Cookie{Name: CookieName, Value: sess.ID})
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

func (f *fixture) decide(ref, action string, sess *Session, csrf string) *httptest.ResponseRecorder {
	form := url.Values{"action": {action}}
	if csrf != "" {
		form.Set("csrf", csrf)
	}
	return f.do(http.MethodPost, "/requests/"+ref+"/decision", sess, form)
}

func (f *fixture) status(t *testing.T, ref string) approval.Status {
	t.Helper()
	r, err := f.gate.Get(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	return r.Status
}

func TestNoSession(t *testing.T) {
	f := newFixture(t)
	ref := f.held(t, "agent-a", `{"id":"x"}`)
	for _, path := range []string{"/", "/requests/" + ref} {
		if w := f.do(http.MethodGet, path, nil, nil); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/login" {
			t.Errorf("GET %s: %d %q", path, w.Code, w.Header().Get("Location"))
		}
	}
	// A pre-sign-in session is no session.
	pre := Session{ID: randomToken(), CSRF: "c", State: "s", Created: f.now, Expires: f.now.Add(time.Minute)}
	f.sessions.m[pre.ID] = pre
	if w := f.do(http.MethodGet, "/", &pre, nil); w.Code != http.StatusSeeOther {
		t.Errorf("pre-sign-in session: %d", w.Code)
	}
	if w := f.decide(ref, "approve", nil, "x"); w.Code != http.StatusForbidden {
		t.Errorf("POST with no session: %d", w.Code)
	}
	if w := f.decide(ref, "approve", &pre, "c"); w.Code != http.StatusForbidden {
		t.Errorf("POST with a pre-sign-in session: %d", w.Code)
	}
	if f.status(t, ref) != approval.Pending {
		t.Fatal("request changed")
	}
}

func TestCSRF(t *testing.T) {
	f := newFixture(t)
	ref := f.held(t, "agent-a", `{"id":"x"}`)
	h := f.signIn("u-human", humanClaims)
	other := f.signIn("u-other", humanClaims)
	if w := f.decide(ref, "approve", &h, ""); w.Code != http.StatusForbidden {
		t.Errorf("no token: %d", w.Code)
	}
	if w := f.decide(ref, "approve", &h, other.CSRF); w.Code != http.StatusForbidden {
		t.Errorf("token of another session: %d", w.Code)
	}
	if w := f.do(http.MethodPost, "/logout", &h, url.Values{"csrf": {other.CSRF}}); w.Code != http.StatusForbidden {
		t.Errorf("logout with a wrong token: %d", w.Code)
	}
	if f.status(t, ref) != approval.Pending {
		t.Fatal("request changed")
	}
}

func TestApproveAndReject(t *testing.T) {
	f := newFixture(t)
	h := f.signIn("u-human", humanClaims)
	ref := f.held(t, "agent-a", `{"id":"x"}`)
	w := f.decide(ref, "approve", &h, h.CSRF)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/requests/"+ref {
		t.Fatalf("approve: %d %q", w.Code, w.Header().Get("Location"))
	}
	if page := f.do(http.MethodGet, "/requests/"+ref, &h, nil).Body.String(); !strings.Contains(page, `data-status="approved"`) || strings.Contains(page, "<form method=\"post\" action=\"/requests/") {
		t.Fatalf("page after approval: %s", page)
	}
	if w := f.decide(ref, "reject", &h, h.CSRF); w.Code != http.StatusConflict {
		t.Fatalf("second decision: %d", w.Code)
	}
	ref2 := f.held(t, "agent-a", `{"id":"y"}`)
	if w := f.decide(ref2, "reject", &h, h.CSRF); w.Code != http.StatusSeeOther || f.status(t, ref2) != approval.Rejected {
		t.Fatalf("reject: %d %s", w.Code, f.status(t, ref2))
	}
	if w := f.decide(ref2, "maybe", &h, h.CSRF); w.Code != http.StatusBadRequest {
		t.Fatalf("bad action: %d", w.Code)
	}
}

func TestErrorStatuses(t *testing.T) {
	f := newFixture(t)
	h := f.signIn("u-human", humanClaims)
	out := f.signIn("u-out", outsiderClaims)
	self := f.signIn("agent-a", humanClaims)
	ref := f.held(t, "agent-a", `{"id":"x"}`)
	for _, tc := range []struct {
		name string
		ref  string
		sess Session
		want int
	}{
		{"unknown", "apr_unknown", h, http.StatusNotFound},
		{"requester", ref, self, http.StatusForbidden},
		{"not allowed", ref, out, http.StatusForbidden},
	} {
		w := f.decide(tc.ref, "approve", &tc.sess, tc.sess.CSRF)
		if w.Code != tc.want || !strings.Contains(w.Body.String(), `id="reason"`) {
			t.Errorf("%s: %d, want %d: %s", tc.name, w.Code, tc.want, w.Body.String())
		}
	}
	if !strings.Contains(f.decide(ref, "approve", &out, out.CSRF).Body.String(), "not a listed approver") {
		t.Error("policy reason not on the error page")
	}
	f.now = f.now.Add(2 * time.Hour)
	h = f.signIn("u-human", humanClaims)
	if w := f.decide(ref, "approve", &h, h.CSRF); w.Code != http.StatusConflict || f.status(t, ref) != approval.Pending {
		t.Errorf("expired: %d", w.Code)
	}
}

func TestList(t *testing.T) {
	f := newFixture(t)
	a := f.held(t, "agent-a", `{"id":"x"}`)
	own := f.held(t, "u-human", `{"id":"y"}`)
	h := f.signIn("u-human", humanClaims)
	body := f.do(http.MethodGet, "/", &h, nil).Body.String()
	if !strings.Contains(body, a) || strings.Contains(body, own) {
		t.Fatalf("human list: %s", body)
	}
	out := f.signIn("u-out", outsiderClaims)
	if body := f.do(http.MethodGet, "/", &out, nil).Body.String(); strings.Contains(body, a) || !strings.Contains(body, "No pending request") {
		t.Fatalf("outsider list: %s", body)
	}
}

func TestRequestPage(t *testing.T) {
	f := newFixture(t)
	args := `{"id":"x","note":"<script>alert(1)</script>","long":"` + strings.Repeat("z", 5000) + `"}`
	ref := f.held(t, "agent-a", args)
	h := f.signIn("u-human", humanClaims)
	w := f.do(http.MethodGet, "/requests/"+ref, &h, nil)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, `value="approve"`) || !strings.Contains(body, `value="reject"`) {
		t.Fatalf("page: %d %s", w.Code, body)
	}
	if !strings.Contains(body, strings.Repeat("z", 5000)) || !strings.Contains(body, "&#34;id&#34;: &#34;x&#34;") {
		t.Fatal("arguments are not complete and indented")
	}
	if strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatal("markup in an argument is not escaped")
	}
	r, _ := f.gate.Get(context.Background(), ref)
	for _, want := range []string{r.CallDigest, r.Tenant, r.Agent, r.Target, r.Tool, "pending"} {
		if !strings.Contains(body, want) {
			t.Errorf("page has no %q", want)
		}
	}

	out := f.signIn("u-out", outsiderClaims)
	if w := f.do(http.MethodGet, "/requests/"+ref, &out, nil); w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "alert") {
		t.Fatalf("outsider: %d %s", w.Code, w.Body.String())
	}
	if w := f.do(http.MethodGet, "/requests/apr_unknown", &h, nil); w.Code != http.StatusNotFound {
		t.Fatalf("unknown: %d", w.Code)
	}
	// The caller sees the page with no forms, even when policy refuses it.
	caller := f.signIn("agent-a", outsiderClaims)
	w = f.do(http.MethodGet, "/requests/"+ref, &caller, nil)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), `value="approve"`) {
		t.Fatalf("caller: %d %s", w.Code, w.Body.String())
	}
	// No forms after expiry.
	f.now = f.now.Add(2 * time.Hour)
	h = f.signIn("u-human", humanClaims)
	if strings.Contains(f.do(http.MethodGet, "/requests/"+ref, &h, nil).Body.String(), `value="approve"`) {
		t.Fatal("forms on an expired request")
	}
}

func TestHeaders(t *testing.T) {
	f := newFixture(t)
	h := f.signIn("u-human", humanClaims)
	want := map[string]string{
		"Content-Security-Policy": "default-src 'none'; style-src '" + styleHash(style) + "'; font-src 'self'; form-action 'self'; frame-ancestors 'none'",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
		"Cache-Control":           "no-store",
	}
	for _, path := range []string{"/", "/requests/apr_unknown", "/login", "/callback", "/healthz", "/nope", "/test/requests/x/approve"} {
		w := f.do(http.MethodGet, path, &h, nil)
		for k, v := range want {
			if got := w.Header().Get(k); got != v {
				t.Errorf("%s: %s = %q", path, k, got)
			}
		}
	}
	if w := f.do(http.MethodPost, "/logout", &h, url.Values{"csrf": {h.CSRF}}); w.Header().Get("Cache-Control") != "no-store" {
		t.Error("no headers on logout")
	}
}

// The style element must hold exactly the hashed stylesheet, or the browser
// drops it.
func TestStyleMatchesHash(t *testing.T) {
	f := newFixture(t)
	w := f.do(http.MethodPost, "/logout", nil, url.Values{})
	body := w.Body.String()
	_, rest, ok := strings.Cut(body, "<style>")
	css, _, ok2 := strings.Cut(rest, "</style>")
	if !ok || !ok2 {
		t.Fatalf("no style element: %s", body)
	}
	if want := "'" + styleHash(css) + "'"; !strings.Contains(w.Header().Get("Content-Security-Policy"), want) {
		t.Fatalf("policy %q lacks %s", w.Header().Get("Content-Security-Policy"), want)
	}
	if strings.Contains(w.Header().Get("Content-Security-Policy"), "unsafe-inline") {
		t.Fatal("unsafe-inline in the policy")
	}
}

func TestShownName(t *testing.T) {
	f := newFixture(t)
	h := f.signIn("u-human", humanClaims)
	if body := f.do(http.MethodGet, "/", &h, nil).Body.String(); !strings.Contains(body, "Signed in as human@agent-gate.test.") {
		t.Fatalf("email not shown: %s", body)
	}
	n := f.signIn("u-noemail", map[string]any{"sub": "u-noemail"})
	if body := f.do(http.MethodGet, "/", &n, nil).Body.String(); !strings.Contains(body, "Signed in as u-noemail.") {
		t.Fatalf("id not shown: %s", body)
	}
}

func TestTestRoute(t *testing.T) {
	f := newFixture(t)
	ref := f.held(t, "agent-a", `{"id":"x"}`)
	if w := f.do(http.MethodPost, "/test/requests/"+ref+"/approve", nil, url.Values{}); w.Code != http.StatusNotFound {
		t.Fatalf("test route: %d", w.Code)
	}
	if f.status(t, ref) != approval.Pending {
		t.Fatal("request changed")
	}
}

func cookieOf(t *testing.T, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == CookieName {
			return c
		}
	}
	t.Fatalf("no %s cookie", CookieName)
	return nil
}

func TestSignInFlow(t *testing.T) {
	f := newFixture(t)
	w := f.do(http.MethodGet, "/login", nil, nil)
	if w.Code != http.StatusFound || !strings.HasPrefix(w.Header().Get("Location"), f.issuer.URL+"/auth?") ||
		!strings.Contains(w.Header().Get("Location"), "code_challenge_method=S256") {
		t.Fatalf("login: %d %q", w.Code, w.Header().Get("Location"))
	}
	pre := cookieOf(t, w)
	for name, ok := range map[string]bool{"HttpOnly": pre.HttpOnly, "Secure": pre.Secure, "SameSite=Lax": pre.SameSite == http.SameSiteLaxMode,
		"Path=/": pre.Path == "/", "no Domain": pre.Domain == ""} {
		if !ok {
			t.Errorf("pre-sign-in cookie: not %s", name)
		}
	}
	code, state := f.issuer.authorize(t, w.Header().Get("Location"))

	callback := func(c *http.Cookie, state string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/callback?"+url.Values{"code": {code}, "state": {state}}.Encode(), nil)
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, r)
		return w
	}
	if w := callback(pre, "wrong"); w.Code != http.StatusBadRequest || len(w.Result().Cookies()) != 0 {
		t.Fatalf("wrong state: %d %v", w.Code, w.Result().Cookies())
	}
	if w := callback(nil, state); w.Code != http.StatusBadRequest {
		t.Fatalf("no cookie: %d", w.Code)
	}
	w = callback(pre, state)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
		t.Fatalf("callback: %d %s", w.Code, w.Body.String())
	}
	c := cookieOf(t, w)
	if c.Value == pre.Value || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" {
		t.Fatalf("session cookie %+v", c)
	}
	if d := c.Expires.Sub(f.now); d < DefaultLifetime-time.Second || d > DefaultLifetime {
		t.Errorf("cookie lifetime %s", d)
	}
	sess := Session{ID: c.Value}
	if w := f.do(http.MethodGet, "/", &sess, nil); w.Code != http.StatusOK {
		t.Fatalf("list after sign-in: %d", w.Code)
	}
	// The pre-sign-in id is gone: no replay of the callback.
	if w := callback(pre, state); w.Code != http.StatusBadRequest {
		t.Fatalf("callback replay: %d", w.Code)
	}

	// Sign-out ends the session.
	full := f.sessions.m[c.Value]
	if w := f.do(http.MethodPost, "/logout", &full, url.Values{"csrf": {full.CSRF}}); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Signed out") {
		t.Fatalf("logout: %d", w.Code)
	}
	if w := f.do(http.MethodGet, "/", &sess, nil); w.Code != http.StatusSeeOther {
		t.Fatalf("after logout: %d", w.Code)
	}
}

func TestExpiredSession(t *testing.T) {
	f := newFixture(t)
	h := f.signIn("u-human", humanClaims)
	f.now = f.now.Add(time.Hour)
	if w := f.do(http.MethodGet, "/", &h, nil); w.Code != http.StatusSeeOther {
		t.Fatalf("expired session: %d", w.Code)
	}
}

func TestRequestLabels(t *testing.T) {
	f := newFixture(t)
	v, err := f.gate.Check(context.Background(), approval.Call{Tenant: "local", Agent: "agent-a", AgentName: "Agent A",
		Target: "stub-mcp", Tool: "delete_thing", Arguments: json.RawMessage(`{"id":"x","n":3}`), Claims: map[string]any{"sub": "agent-a"}})
	if err != nil || v.Ref == "" {
		t.Fatalf("held: %+v %v", v, err)
	}
	h := f.signIn("u-human", humanClaims)
	list := f.do(http.MethodGet, "/", &h, nil).Body.String()
	for _, want := range []string{"<b>Agent A</b> wants to call", "id x · n 3", `http-equiv="refresh"`} {
		if !strings.Contains(list, want) {
			t.Errorf("list has no %q", want)
		}
	}
	page := f.do(http.MethodGet, "/requests/"+v.Ref, &h, nil).Body.String()
	for _, want := range []string{"Agent A wants to call delete_thing", "Policy: delete_thing needs approval.",
		"<dt>id</dt><dd>x</dd>", "<dt>n</dt><dd>3</dd>", "agent-a"} {
		if !strings.Contains(page, want) {
			t.Errorf("page has no %q", want)
		}
	}
	if strings.Contains(page, `http-equiv="refresh"`) {
		t.Error("the request page refreshes under the approver")
	}
	f.decide(v.Ref, "approve", &h, h.CSRF)
	page = f.do(http.MethodGet, "/requests/"+v.Ref, &h, nil).Body.String()
	for _, want := range []string{"History", "human@agent-gate.test (you)", "Not used yet"} {
		if !strings.Contains(page, want) {
			t.Errorf("decided page has no %q", want)
		}
	}
}

func TestFonts(t *testing.T) {
	f := newFixture(t)
	w := f.do(http.MethodGet, "/static/geist.woff2", nil, nil)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "font/woff2" || w.Header().Get("Cache-Control") != "public, max-age=86400" {
		t.Fatalf("font: %d %v", w.Code, w.Header())
	}
	for _, path := range []string{"/static/OFL.txt", "/static/nope.woff2"} {
		if w := f.do(http.MethodGet, path, nil, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}
