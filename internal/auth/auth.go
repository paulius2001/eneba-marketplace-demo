package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/argon2"
)

type DB interface {
	Begin(context.Context) (pgx.Tx, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}
type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}
type credentials struct{ Email, Password string }

func (c *credentials) valid() bool {
	c.Email = strings.ToLower(strings.TrimSpace(c.Email))
	a, err := mail.ParseAddress(c.Email)
	if err != nil || a.Address != c.Email || len(c.Email) > 254 || !utf8.ValidString(c.Password) {
		return false
	}
	local, domain, _ := strings.Cut(c.Email, "@")
	if len(local) > 64 || !strings.Contains(domain, ".") || strings.ContainsAny(local, "\" ") {
		return false
	}
	for _, label := range strings.Split(domain, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, ch := range label {
			if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-') {
				return false
			}
		}
	}
	n := utf8.RuneCountInString(c.Password)
	return n >= 15 && n <= 128 && strings.TrimSpace(c.Password) != ""
}

const prefix = "$argon2id$v=19$m=19456,t=2,p=1$"

var encoding = base64.RawStdEncoding

func derive(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)
}
func hash(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	return prefix + encoding.EncodeToString(salt) + "$" + encoding.EncodeToString(derive(password, salt))
}
func matches(password, stored string) bool {
	s, h, ok := strings.Cut(strings.TrimPrefix(stored, prefix), "$")
	salt, e1 := encoding.DecodeString(s)
	want, e2 := encoding.DecodeString(h)
	if !strings.HasPrefix(stored, prefix) || !ok || e1 != nil || e2 != nil || len(salt) != 16 || len(want) != 32 {
		return false
	}
	return subtle.ConstantTimeCompare(derive(password, salt), want) == 1
}

type limiter struct {
	mu       sync.Mutex
	reset    time.Time
	attempts map[string]int
}

func (l *limiter) allow(addr, email string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.reset) {
		l.attempts = make(map[string]int)
		l.reset = now.Add(time.Minute)
	}
	ip, _, _ := net.SplitHostPort(addr)
	if len(l.attempts) >= 10000 || l.attempts[ip] >= 30 || l.attempts[email] >= 8 {
		return false
	}
	l.attempts[ip]++
	l.attempts[email]++
	return true
}

type Service struct {
	db     DB
	secure bool
	limit  limiter
	slots  chan struct{}
}

func New(db DB, secure bool) *Service {
	return &Service{db: db, secure: secure, slots: make(chan struct{}, 2)}
}

const lifetime = 7 * 24 * time.Hour

func (s *Service) cookie(token string) *http.Cookie {
	name := "market_session"
	if s.secure {
		name = "__Host-market_session"
	}
	c := &http.Cookie{Name: name, Value: token, Path: "/", HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode, MaxAge: int(lifetime.Seconds()), Expires: time.Now().Add(lifetime)}
	if token == "" {
		c.MaxAge = -1
		c.Expires = time.Unix(1, 0)
	}
	return c
}
func (s *Service) digest(r *http.Request) []byte {
	c, err := r.Cookie(s.cookie("").Name)
	if err != nil {
		return nil
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(c.Value)
	if err != nil || len(raw) != 32 {
		return nil
	}
	digest := sha256.Sum256(raw)
	return digest[:]
}

// Current is the server-side identity check for protected routes.
func (s *Service) Current(r *http.Request) (User, error) {
	var u User
	key := s.digest(r)
	if key == nil {
		return u, pgx.ErrNoRows
	}
	err := s.db.QueryRow(r.Context(), `SELECT u.id,u.email FROM sessions s JOIN users u ON u.id=s.user_id
 WHERE s.token_hash=$1 AND s.expires_at>now()`, key).Scan(&u.ID, &u.Email)
	return u, err
}

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	reply := func(code int, v any) { w.WriteHeader(code); json.NewEncoder(w).Encode(v) }
	fail := func(code int, message string) { reply(code, map[string]string{"error": message}) }
	unavailable := func() { fail(503, "Account service unavailable. Try again.") }
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	action := strings.TrimPrefix(r.URL.Path, "/api/auth/")
	method := "POST"
	switch action {
	case "session":
		method = "GET"
	case "register", "login", "logout":
	default:
		fail(404, "Unknown account route")
		return
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		fail(405, "Unsupported method")
		return
	}
	if action == "session" {
		u, err := s.Current(r)
		if errors.Is(err, pgx.ErrNoRows) {
			fail(401, "Sign in required")
			return
		}
		if err != nil {
			unavailable()
			return
		}
		reply(200, u)
		return
	}
	if !s.WriteAllowed(r) {
		fail(403, "Request origin rejected")
		return
	}
	if action == "logout" {
		if key := s.digest(r); key != nil {
			if _, err := s.db.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1", key); err != nil {
				unavailable()
				return
			}
		}
		http.SetCookie(w, s.cookie(""))
		reply(200, User{})
		return
	}
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/json" {
		fail(415, "Expected JSON")
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	var c credentials
	if decoder.Decode(&c) != nil || decoder.Decode(new(any)) != io.EOF || !c.valid() {
		fail(400, "Enter a valid email and a password of 15 to 128 characters.")
		return
	}
	if !s.limit.allow(r.RemoteAddr, c.Email, time.Now()) {
		w.Header().Set("Retry-After", "60")
		fail(429, "Too many attempts. Try again in one minute.")
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		fail(429, "Please retry in a few seconds.")
		return
	}
	u := User{Email: c.Email}
	if action == "login" {
		var stored string
		err := s.db.QueryRow(ctx, "SELECT id,password_hash FROM users WHERE email=$1", c.Email).Scan(&u.ID, &stored)
		if errors.Is(err, pgx.ErrNoRows) {
			derive(c.Password, make([]byte, 16))
		} else if err != nil {
			unavailable()
			return
		}
		if err != nil || !matches(c.Password, stored) {
			fail(401, "Incorrect email or password.")
			return
		}
	}

	raw := make([]byte, 32)
	rand.Read(raw)
	digest := sha256.Sum256(raw)
	// The account and first session must commit together. Hash before taking a connection.
	createSession := func(db DB) error {
		_, err := db.Exec(ctx, `WITH removed AS (
 DELETE FROM sessions WHERE expires_at<=now() OR token_hash=$1)
 INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($2,$3,now()+interval '168 hours')`, s.digest(r), digest[:], u.ID)
		return err
	}
	var err error
	if action == "register" {
		stored := hash(c.Password)
		err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `INSERT INTO users(email,password_hash) VALUES($1,$2)
 ON CONFLICT(email) DO NOTHING RETURNING id`, c.Email, stored).Scan(&u.ID); err != nil {
				return err
			}
			return createSession(tx)
		})
		if errors.Is(err, pgx.ErrNoRows) {
			fail(409, "Cannot register this address. Try signing in.")
			return
		}
	} else {
		err = createSession(s.db)
	}
	if err != nil {
		unavailable()
		return
	}
	http.SetCookie(w, s.cookie(base64.RawURLEncoding.EncodeToString(raw)))
	reply(200, u)
}

func (s *Service) WriteAllowed(r *http.Request) bool {
	// No CORS permissions. Cross-origin forms cannot send this header.
	scheme := "http"
	if s.secure || r.TLS != nil {
		scheme = "https"
	}
	origin := r.Header.Get("Origin")
	return !(r.Header.Get("X-Market-Request") != "1" || (origin != "" && origin != scheme+"://"+r.Host) || r.Header.Get("Sec-Fetch-Site") == "cross-site")

}
