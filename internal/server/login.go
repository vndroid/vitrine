package server

import (
	"mime"
	"net/http"
	"strconv"

	"github.com/vndroid/vitrine/internal/auth"
)

func (s *Server) isAdmin(r *http.Request) bool {
	_, version := s.cfg.AdminCredential()
	return s.sessions.IsAdmin(r, version)
}

// requireJSON only accepts JSON requests for state changing actions:
// browsers can't send them cross-site without a CORS preflight, which
// protects against CSRF.
func requireJSON(r *http.Request) error {
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct != "application/json" {
		return fail(errUnsupported, "JSON request required")
	}
	return nil
}

func (s *Server) onLogin(w http.ResponseWriter, r *http.Request, p params) {
	if err := requireJSON(r); err != nil {
		s.apiFail(w, err)
		return
	}
	pass, err := p.str("pass")
	if err != nil {
		s.apiFail(w, err)
		return
	}
	c := s.clientOf(r)
	// like h5fs, a login attempt first ends the current admin session
	s.sessions.Drop(r)

	hash, version := s.cfg.AdminCredential()
	if !auth.LoginEnabled(hash) || len(pass) > auth.MaxPasswordLength {
		writeJSON(w, http.StatusOK, map[string]any{"asAdmin": false})
		return
	}
	client := ClientID(c.addr)
	// Hold the client slot through verification and recording the outcome.
	// Also bound the CPU and memory used by concurrent password checks.
	release, ok := s.loginSlots.Acquire(client, 4, 1)
	if !ok {
		w.Header().Set("Retry-After", "1")
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"asAdmin": false, "err": errBusy, "msg": "login busy, try again later",
		})
		return
	}
	defer release()
	if wait := s.throttle.RetryAfter(client); wait > 0 {
		s.logins.locked.Inc()
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"asAdmin": false, "err": errLocked, "msg": "too many failed logins, try again later",
		})
		return
	}
	if !auth.Verify(hash, pass) {
		s.throttle.Failure(client)
		s.logins.failure.Inc()
		s.log.Warn("failed admin login", "client", client)
		writeJSON(w, http.StatusOK, map[string]any{"asAdmin": false})
		return
	}
	s.throttle.Reset(client)
	// Keep the version used for verification, even if configuration reloads.
	_, currentVersion := s.cfg.AdminCredential()
	if version != currentVersion {
		writeJSON(w, http.StatusOK, map[string]any{"asAdmin": false})
		return
	}
	if err := s.sessions.Login(w, r, c.https, version); err != nil {
		s.apiFail(w, err)
		return
	}
	s.logins.success.Inc()
	writeJSON(w, http.StatusOK, map[string]any{"asAdmin": true})
}

func (s *Server) onLogout(w http.ResponseWriter, r *http.Request) {
	if err := requireJSON(r); err != nil {
		s.apiFail(w, err)
		return
	}
	s.sessions.Logout(w, r, s.clientOf(r).https)
	writeJSON(w, http.StatusOK, map[string]any{"asAdmin": false})
}
