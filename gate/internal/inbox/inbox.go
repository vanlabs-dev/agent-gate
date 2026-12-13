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
	"html/template"
	"log/slog"
	"net/http"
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

var templates = template.Must(template.New("").
	Funcs(template.FuncMap{"style": func() template.CSS { return template.CSS(style) }}).
	ParseFS(templateFS, "templates/*.html"))

// csp is the Content-Security-Policy of every response.
var csp = "default-src 'none'; style-src '" + styleHash(style) + "'; form-action 'self'; frame-ancestors 'none'"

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
	Created, Expires         string
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, sess Session) {
	pending, err := s.Gate.Pending(r.Context())
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "cannot read requests", err)
		return
	}
	a := approverOf(sess)
	items := []listItem{}
	for _, p := range pending {
		if s.mayDecide(r.Context(), a, p) {
			items = append(items, listItem{p.Ref, p.Tool, p.Target, p.Agent, stamp(p.CreatedAt), stamp(p.ExpiresAt)})
		}
	}
	s.render(w, http.StatusOK, "list.html", map[string]any{"Approver": shown(sess), "CSRF": sess.CSRF, "Items": items})
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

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
	var args bytes.Buffer
	if err := json.Indent(&args, req.Arguments, "", "  "); err != nil {
		args.Reset()
		args.Write(req.Arguments)
	}
	open := req.Status == approval.Pending && s.now().Before(req.ExpiresAt)
	s.render(w, http.StatusOK, "request.html", map[string]any{
		"Approver": shown(sess), "CSRF": sess.CSRF, "R": req, "Arguments": args.String(),
		"Created": stamp(req.CreatedAt), "Expires": stamp(req.ExpiresAt),
		"Forms": open && !caller, "Caller": caller,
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
