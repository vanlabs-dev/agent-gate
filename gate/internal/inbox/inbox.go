// Package inbox is the web inbox of the gate: a human signs in with OIDC, sees
// the pending requests that the approver policy lets them decide, and approves
// or rejects them. Pages are server-rendered with html/template and need no
// JavaScript.
package inbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/vanlabs-dev/agent-gate/gate/internal/approval"
)

// CookieName is the session cookie. The __Host- prefix needs Secure, Path=/
// and no Domain.
const CookieName = "__Host-agent-gate"

// DefaultLifetime is the session lifetime after sign-in.
const DefaultLifetime = 8 * time.Hour

// preLifetime is the lifetime of a session before sign-in.
const preLifetime = 10 * time.Minute

//go:embed templates/*.html
var templateFS embed.FS

// style is the one stylesheet of the inbox, inline in each page. The
// Content-Security-Policy allows it by its hash and allows no other style.
//
//go:embed style.css
var style string

// staticFS holds the fonts of the stylesheet, served from /static/.
//
//go:embed static/*.woff2
var staticFS embed.FS

var templates = template.Must(template.New("").
	Funcs(template.FuncMap{
		"style": func() template.CSS { return template.CSS(style) },
		"page": func(title string, refresh int) map[string]any {
			return map[string]any{"Title": title, "Refresh": refresh}
		},
	}).
	ParseFS(templateFS, "templates/*.html"))

// csp is the Content-Security-Policy of every response.
var csp = "default-src 'none'; style-src '" + styleHash(style) + "'; font-src 'self'; form-action 'self'; frame-ancestors 'none'"

func styleHash(css string) string {
	sum := sha256.Sum256([]byte(css))
	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
}

// Server serves the inbox.
type Server struct {
	Gate     *approval.Gate
	Sessions Sessions
	Auth     Authenticator
	// Lifetime defaults to DefaultLifetime.
	Lifetime time.Duration
	// Now defaults to time.Now.
	Now func() time.Time
	// Logger defaults to slog.Default().
	Logger *slog.Logger
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Server) lifetime() time.Duration {
	if s.Lifetime > 0 {
		return s.Lifetime
	}
	return DefaultLifetime
}

func (s *Server) logger() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

// Handler returns the inbox routes. Every other path returns 404.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.signedIn(s.list))
	mux.HandleFunc("GET /requests/{ref}", s.signedIn(s.request))
	mux.HandleFunc("POST /requests/{ref}/decision", s.form(s.decision))
	mux.HandleFunc("GET /login", s.login)
	mux.HandleFunc("GET /callback", s.callback)
	mux.HandleFunc("POST /logout", s.form(s.logout))
	mux.HandleFunc("GET /static/{file}", fonts)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	return headers(mux)
}

// headers sets the protective headers on every response.
func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// fonts serves the embedded fonts. They are public and never change within a
// build, so they may be cached, unlike the pages.
func fonts(w http.ResponseWriter, r *http.Request) {
	b, err := staticFS.ReadFile("static/" + r.PathValue("file"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "font/woff2")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(b)
}

// session returns the signed-in session of the request, or ErrNoSession.
func (s *Server) session(r *http.Request) (Session, error) {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return Session{}, ErrNoSession
	}
	sess, err := s.Sessions.Session(r.Context(), c.Value, s.now())
	if err != nil {
		return Session{}, err
	}
	if sess.Approver == "" {
		return Session{}, ErrNoSession
	}
	return sess, nil
}

type handler func(w http.ResponseWriter, r *http.Request, sess Session)

// signedIn needs a session. A GET with none redirects to sign-in.
func (s *Server) signedIn(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.session(r)
		switch {
		case errors.Is(err, ErrNoSession):
			http.Redirect(w, r, "/login", http.StatusSeeOther)
		case err != nil:
			s.fail(w, r, http.StatusInternalServerError, "session lookup failed", err)
		default:
			h(w, r, sess)
		}
	}
}

// form needs a session and its CSRF token. A POST never redirects to sign-in.
func (s *Server) form(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.session(r)
		switch {
		case errors.Is(err, ErrNoSession):
			s.fail(w, r, http.StatusForbidden, "no session", nil)
			return
		case err != nil:
			s.fail(w, r, http.StatusInternalServerError, "session lookup failed", err)
			return
		}
		token := r.PostFormValue("csrf")
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(sess.CSRF)) != 1 {
			s.fail(w, r, http.StatusForbidden, "missing or wrong CSRF token", nil)
			return
		}
		h(w, r, sess)
	}
}

// shown is the name of the signed-in human on each page: the email claim when
// there is one, else the approver id. Decisions always use the id.
func shown(sess Session) string {
	if e, ok := sess.Claims["email"].(string); ok && e != "" {
		return e
	}
	return sess.Approver
}

func approverOf(sess Session) approval.Approver {
	return approval.Approver{ID: sess.Approver, Claims: sess.Claims}
}

// mayDecide reports whether the approver policy allows a to decide r and a is
// not its caller.
func (s *Server) mayDecide(ctx context.Context, a approval.Approver, r approval.Request) bool {
	return r.Agent != a.ID && s.Gate.Authorize(ctx, a, r) == nil
}

type listItem struct {
	Ref, Tool, Target, Agent string
	// Summary is the arguments on one line.
	Summary        string
	Asked, Expires string
}

// agentName is the label of the caller: its display name, else its id.
func agentName(r approval.Request) string {
	if r.AgentName != "" {
		return r.AgentName
	}
	return r.Agent
}

type arg struct{ Key, Value string }

// args returns the top-level arguments in key order, each value as compact
// JSON, with a string shown without its quotes. Arguments that are not an
// object return nil; the page still shows the canonical JSON.
func args(canonical []byte) []arg {
	var m map[string]json.RawMessage
	if json.Unmarshal(canonical, &m) != nil {
		return nil
	}
	out := make([]arg, 0, len(m))
	for k, v := range m {
		var s string
		if json.Unmarshal(v, &s) == nil {
			out = append(out, arg{k, s})
			continue
		}
		var b bytes.Buffer
		if json.Compact(&b, v) != nil {
			b.Reset()
			b.Write(v)
		}
		out = append(out, arg{k, b.String()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func summary(a []arg) string {
	parts := make([]string, len(a))
	for i, x := range a {
		parts[i] = x.Key + " " + x.Value
	}
	return strings.Join(parts, " · ")
}

// ago and until say a time relative to now in words.
func ago(now, t time.Time) string {
	d := now.Sub(t)
	if d < time.Minute {
		return "just now"
	}
	return words(d) + " ago"
}

func until(now, t time.Time) string {
	d := t.Sub(now)
	if d <= 0 {
		return "now"
	}
	if d < time.Minute {
		return "in under a minute"
	}
	return "in " + words(d)
}

func words(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%d min", int(d.Minutes()))
	}
	return fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
}

// step is one line of a request's history.
type step struct {
	What, Who, When string
	// Done is false for a step that has not happened yet.
	Done bool
}

// history returns what happened to a decided or expired request, in order.
func history(r approval.Request, agent, decidedBy string, now time.Time) []step {
	out := []step{{"Asked", agent, ago(now, r.CreatedAt), true}}
	switch r.Status {
	case approval.Approved, approval.Used:
		out = append(out, step{"Approved", decidedBy, ago(now, r.DecidedAt), true})
		if r.Status == approval.Used {
			out = append(out, step{"Used", agent + " ran the call once", ago(now, r.UsedAt), true})
		} else {
			out = append(out, step{"Not used yet", "the agent runs it on its next retry", "", false})
		}
	case approval.Rejected:
		out = append(out, step{"Rejected", decidedBy, ago(now, r.DecidedAt), true})
	case approval.Pending:
		out = append(out, step{"Expired", "nobody decided in time", ago(now, r.ExpiresAt), true})
	}
	return out
}

// status returns the class and the label of a request's state at now.
func status(r approval.Request, now time.Time) (string, string) {
	switch {
	case r.Status == approval.Pending && !now.Before(r.ExpiresAt):
		return "expired", "Expired"
	case r.Status == approval.Pending:
		return "pending", "Waiting for a decision"
	case r.Status == approval.Approved:
		return "approved", "Approved"
	case r.Status == approval.Used:
		return "used", "Approved and used"
	case r.Status == approval.Rejected:
		return "rejected", "Rejected"
	}
	return "", string(r.Status)
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, sess Session) {
	pending, err := s.Gate.Pending(r.Context())
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "cannot read requests", err)
		return
	}
	a := approverOf(sess)
	now := s.now()
	items := []listItem{}
	for _, p := range pending {
		if s.mayDecide(r.Context(), a, p) {
			items = append(items, listItem{
				Ref: p.Ref, Tool: p.Tool, Target: p.Target, Agent: agentName(p),
				Summary: summary(args(p.Arguments)), Asked: ago(now, p.CreatedAt), Expires: until(now, p.ExpiresAt),
			})
		}
	}
	s.render(w, http.StatusOK, "list.html", map[string]any{"Approver": shown(sess), "CSRF": sess.CSRF, "Items": items})
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02 15:04:05 UTC") }

func (s *Server) request(w http.ResponseWriter, r *http.Request, sess Session) {
	req, err := s.Gate.Get(r.Context(), r.PathValue("ref"))
	switch {
	case errors.Is(err, approval.ErrNotFound):
		s.fail(w, r, http.StatusNotFound, "unknown request", nil)
		return
	case err != nil:
		s.fail(w, r, http.StatusInternalServerError, "cannot read the request", err)
		return
	}
	a := approverOf(sess)
	caller := req.Agent == a.ID
	if !caller && s.Gate.Authorize(r.Context(), a, req) != nil {
		// The same answer as an unknown reference: a ref alone shows nothing.
		s.fail(w, r, http.StatusNotFound, "unknown request", nil)
		return
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, req.Arguments, "", "  "); err != nil {
		indented.Reset()
		indented.Write(req.Arguments)
	}
	now := s.now()
	open := req.Status == approval.Pending && now.Before(req.ExpiresAt)
	class, text := status(req, now)
	decidedBy := req.Approver
	if decidedBy != "" && decidedBy == sess.Approver {
		decidedBy = shown(sess) + " (you)"
	}
	s.render(w, http.StatusOK, "request.html", map[string]any{
		"Approver": shown(sess), "CSRF": sess.CSRF, "R": req, "Arguments": indented.String(),
		"Agent": agentName(req), "Args": args(req.Arguments),
		"StatusClass": class, "StatusText": text,
		"Created": stamp(req.CreatedAt), "Expires": stamp(req.ExpiresAt), "ExpiresIn": until(now, req.ExpiresAt),
		"History": history(req, agentName(req), decidedBy, now),
		"Forms":   open && !caller, "Caller": caller,
	})
}

func (s *Server) decision(w http.ResponseWriter, r *http.Request, sess Session) {
	var approve bool
	switch r.PostFormValue("action") {
	case "approve":
		approve = true
	case "reject":
	default:
		s.fail(w, r, http.StatusBadRequest, "action must be approve or reject", nil)
		return
	}
	ref := r.PathValue("ref")
	_, err := s.Gate.Decide(r.Context(), ref, approverOf(sess), approve)
	var na *approval.NotAllowedError
	switch {
	case err == nil:
		http.Redirect(w, r, "/requests/"+ref, http.StatusSeeOther)
	case errors.Is(err, approval.ErrNotFound):
		s.fail(w, r, http.StatusNotFound, err.Error(), nil)
	case errors.Is(err, approval.ErrSelfApproval), errors.As(err, &na):
		s.fail(w, r, http.StatusForbidden, err.Error(), nil)
	case errors.Is(err, approval.ErrNotPending), errors.Is(err, approval.ErrExpired):
		s.fail(w, r, http.StatusConflict, err.Error(), nil)
	default:
		s.fail(w, r, http.StatusInternalServerError, "the decision failed", err)
	}
}

func (s *Server) setCookie(w http.ResponseWriter, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: value, Path: "/", Expires: expires,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	sess := Session{
		ID: randomToken(), CSRF: randomToken(),
		State: randomToken(), Nonce: randomToken(), Verifier: randomToken(),
		Created: now, Expires: now.Add(preLifetime),
	}
	if err := s.Sessions.CreateSession(r.Context(), sess, now); err != nil {
		s.fail(w, r, http.StatusInternalServerError, "cannot start sign-in", err)
		return
	}
	s.setCookie(w, sess.ID, sess.Expires)
	http.Redirect(w, r, s.Auth.AuthURL(sess.State, sess.Nonce, sess.Verifier), http.StatusFound)
}

func (s *Server) callback(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(CookieName)
	if err != nil {
		s.fail(w, r, http.StatusBadRequest, "sign-in was not started in this browser", nil)
		return
	}
	now := s.now()
	pre, err := s.Sessions.Session(r.Context(), c.Value, now)
	if err != nil || pre.State == "" {
		s.fail(w, r, http.StatusBadRequest, "sign-in was not started in this browser", nil)
		return
	}
	q := r.URL.Query()
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(pre.State)) != 1 {
		s.fail(w, r, http.StatusBadRequest, "wrong sign-in state", nil)
		return
	}
	if e := q.Get("error"); e != "" {
		s.fail(w, r, http.StatusBadRequest, "the issuer refused sign-in: "+e, nil)
		return
	}
	a, err := s.Auth.Exchange(r.Context(), q.Get("code"), pre.Verifier, pre.Nonce)
	if err != nil {
		s.fail(w, r, http.StatusBadRequest, "sign-in failed", err)
		return
	}
	sess := Session{
		ID: randomToken(), CSRF: randomToken(), Approver: a.ID, Claims: a.Claims,
		Created: now, Expires: now.Add(s.lifetime()),
	}
	// A new id at sign-in blocks session fixation.
	if err := s.Sessions.RotateSession(r.Context(), pre.ID, sess, now); err != nil {
		s.fail(w, r, http.StatusBadRequest, "sign-in was not started in this browser", err)
		return
	}
	s.logger().InfoContext(r.Context(), "inbox sign-in", "approver", a.ID)
	s.setCookie(w, sess.ID, sess.Expires)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, sess Session) {
	if err := s.Sessions.DeleteSession(r.Context(), sess.ID); err != nil {
		s.fail(w, r, http.StatusInternalServerError, "cannot sign out", err)
		return
	}
	s.setCookie(w, "", time.Unix(1, 0))
	s.render(w, http.StatusOK, "signedout.html", nil)
}

// fail renders an error page. err, when set, goes to the log only.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, status int, reason string, err error) {
	if err != nil {
		s.logger().WarnContext(r.Context(), "inbox", "path", r.URL.Path, "status", status, "reason", reason, "err", err)
	}
	s.render(w, status, "error.html", map[string]any{"Status": status, "Text": http.StatusText(status), "Reason": reason})
}

func (s *Server) render(w http.ResponseWriter, status int, name string, data any) {
	var b bytes.Buffer
	if err := templates.ExecuteTemplate(&b, name, data); err != nil {
		s.logger().Error("inbox template", "name", name, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(b.Bytes())
}
