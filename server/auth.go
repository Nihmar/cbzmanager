package main

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookie = "cbzmanager"
	sessionLife   = 30 * 24 * time.Hour
)

// Auth guards the server with one password. Sessions are signed cookies, so
// they survive a restart; changing the password ends all of them.
type Auth struct {
	salt, hash []byte
	failDelay  time.Duration
	attempts   sync.Mutex
	mu         sync.RWMutex // guards hash and known
	known      []byte       // the password an app sent last, see basic
}

func derive(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, 600_000, 32)
}

// newAuth uses the given password or, when it is empty, the one stored by an
// earlier start. With neither it generates one and returns it.
func newAuth(db *sql.DB, password string) (a *Auth, generated string, err error) {
	a = &Auth{failDelay: time.Second}
	if _, err = db.Exec(`INSERT OR IGNORE INTO meta VALUES ('salt', ?)`, rand.Text()); err != nil {
		return nil, "", err
	}
	if err = db.QueryRow(`SELECT CAST(value AS BLOB) FROM meta WHERE key = 'salt'`).Scan(&a.salt); err != nil {
		return nil, "", err
	}
	if password == "" {
		err = db.QueryRow(`SELECT CAST(value AS BLOB) FROM meta WHERE key = 'password'`).Scan(&a.hash)
		if !errors.Is(err, sql.ErrNoRows) {
			return a, "", err
		}
		generated = strings.ToLower(rand.Text()[:16])
		password = generated
	}
	return a, generated, a.set(db, password)
}

func (a *Auth) set(db *sql.DB, password string) error {
	h, err := derive(password, a.salt)
	if err != nil {
		return err
	}
	if _, err = db.Exec(`INSERT OR REPLACE INTO meta VALUES ('password', ?)`, h); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hash = h
	return nil
}

func (a *Auth) key() []byte {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.hash
}

func (a *Auth) check(password string) bool {
	// One attempt at a time, and a wrong one costs a second: guessing over the
	// network stays hopeless without locking anybody out.
	a.attempts.Lock()
	defer a.attempts.Unlock()
	h, err := derive(password, a.salt)
	if err == nil && subtle.ConstantTimeCompare(h, a.key()) == 1 {
		return true
	}
	time.Sleep(a.failDelay)
	return false
}

// basic checks the password sent along with a request, with any user name. Apps
// send it every time and check takes a while on purpose, so a right one is
// remembered, hashed with the key: a new password makes it useless.
func (a *Auth) basic(r *http.Request) bool {
	_, password, ok := r.BasicAuth()
	if !ok {
		return false
	}
	m := hmac.New(sha256.New, a.key())
	m.Write([]byte("basic " + password))
	sum := m.Sum(nil)
	a.mu.RLock()
	known := hmac.Equal(sum, a.known)
	a.mu.RUnlock()
	if known {
		return true
	}
	if !a.check(password) {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.known = sum
	return true
}

func (a *Auth) sign(expires string) string {
	m := hmac.New(sha256.New, a.key())
	m.Write([]byte("session " + expires))
	return expires + "." + hex.EncodeToString(m.Sum(nil))
}

func (a *Auth) valid(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	expires, _, _ := strings.Cut(c.Value, ".")
	t, err := strconv.ParseInt(expires, 10, 64)
	return err == nil && time.Now().Unix() < t && hmac.Equal([]byte(c.Value), []byte(a.sign(expires)))
}

func (a *Auth) setCookie(w http.ResponseWriter, life time.Duration) {
	c := &http.Cookie{Name: sessionCookie, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1}
	if life > 0 {
		c.Value = a.sign(strconv.FormatInt(time.Now().Add(life).Unix(), 10))
		c.MaxAge = int(life.Seconds())
	}
	http.SetCookie(w, c)
}
