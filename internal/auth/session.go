package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/http"
	"sync"
	"time"
)

// cookieName is the session cookie, see Sessions.cookieName.
const cookieName = "vitrine_session"

const (
	sessionIdle   = 2 * time.Hour
	sessionMax    = 24 * time.Hour
	maxSessions   = 10000
	sessionIDSize = 32
)

type session struct {
	created           time.Time
	lastSeen          time.Time
	credentialVersion uint64
}

// Sessions keeps the admin sessions in memory; a restart logs admins out.
// Only logged in admins have a session.
type Sessions struct {
	basePath string

	mu  sync.Mutex
	ids map[string]*session
	now func() time.Time
}

// NewSessions creates an empty session store for the server at a base path
// ("" for the root).
func NewSessions(basePath string) *Sessions {
	return &Sessions{basePath: basePath, ids: map[string]*session{}, now: time.Now}
}

// cookieName returns the name of the cookie for the server that the browser
// sees. Browsers send a cookie to all ports of a host, so with one name for all
// a login to one instance would end the session of another one there.
func (s *Sessions) cookieName(r *http.Request) string {
	_, port, _ := net.SplitHostPort(r.Host) // "" for the default port
	if port == "" && s.basePath == "" {
		return cookieName
	}
	sum := sha256.Sum256([]byte(port + " " + s.basePath))
	return cookieName + "_" + hex.EncodeToString(sum[:4])
}

// IsAdmin reports whether the request carries a valid admin session.
func (s *Sessions) IsAdmin(r *http.Request, credentialVersion uint64) bool {
	c, err := r.Cookie(s.cookieName(r))
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.ids[c.Value]
	if !ok || sess.credentialVersion != credentialVersion {
		return false
	}
	now := s.now()
	if now.Sub(sess.lastSeen) > sessionIdle || now.Sub(sess.created) > sessionMax {
		delete(s.ids, c.Value)
		return false
	}
	sess.lastSeen = now
	return true
}

// Login drops the current session and starts a new one (a new id on
// every privilege change prevents session fixation).
func (s *Sessions) Login(w http.ResponseWriter, r *http.Request, secure bool, credentialVersion uint64) error {
	s.Drop(r)
	b := make([]byte, sessionIDSize)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	id := base64.RawURLEncoding.EncodeToString(b)
	now := s.now()

	s.mu.Lock()
	s.prune(now)
	s.ids[id] = &session{created: now, lastSeen: now, credentialVersion: credentialVersion}
	s.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(r), Value: id, Path: "/",
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// Logout ends the session and clears the cookie.
func (s *Sessions) Logout(w http.ResponseWriter, r *http.Request, secure bool) {
	s.Drop(r)
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(r), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
	})
}

// Drop ends the session of the request server side, without touching the
// cookie.
func (s *Sessions) Drop(r *http.Request) {
	if c, err := r.Cookie(s.cookieName(r)); err == nil {
		s.mu.Lock()
		delete(s.ids, c.Value)
		s.mu.Unlock()
	}
}

// prune removes expired sessions and, if still too many, the oldest.
func (s *Sessions) prune(now time.Time) {
	if len(s.ids) < maxSessions {
		return
	}
	var oldestID string
	var oldest time.Time
	for id, sess := range s.ids {
		if now.Sub(sess.lastSeen) > sessionIdle || now.Sub(sess.created) > sessionMax {
			delete(s.ids, id)
			continue
		}
		if oldestID == "" || sess.lastSeen.Before(oldest) {
			oldestID, oldest = id, sess.lastSeen
		}
	}
	if len(s.ids) >= maxSessions {
		delete(s.ids, oldestID)
	}
}
