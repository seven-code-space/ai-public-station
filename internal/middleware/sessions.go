package middleware

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const SessionCookie = `ai_public_station_session`

type Session struct {
	Username string `json:"username"`
	CSRF     string `json:"csrf"`
	Expires  int64  `json:"expires"`
}

type Sessions struct {
	Secret []byte
	Secure bool
}

func NewSessions(secret string, secure bool) *Sessions {
	return &Sessions{Secret: []byte(secret), Secure: secure}
}

func (s *Sessions) Issue(writer http.ResponseWriter, username string) (Session, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return Session{}, err
	}
	session := Session{Username: username, CSRF: base64.RawURLEncoding.EncodeToString(random[:]), Expires: time.Now().Add(12 * time.Hour).Unix()}
	value, err := json.Marshal(session)
	if err != nil {
		return Session{}, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(value)
	signature := s.sign(encoded)
	http.SetCookie(writer, &http.Cookie{Name: SessionCookie, Value: encoded + `.` + signature, Path: `/`, HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteLaxMode, MaxAge: 12 * 60 * 60})
	return session, nil
}

func (s *Sessions) Read(request *http.Request) (Session, bool) {
	cookie, err := request.Cookie(SessionCookie)
	if err != nil {
		return Session{}, false
	}
	encoded, signature, ok := strings.Cut(cookie.Value, `.`)
	if !ok || !hmac.Equal([]byte(signature), []byte(s.sign(encoded))) {
		return Session{}, false
	}
	value, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return Session{}, false
	}
	var session Session
	if err := json.Unmarshal(value, &session); err != nil || session.Username == `` || session.CSRF == `` || session.Expires < time.Now().Unix() {
		return Session{}, false
	}
	return session, true
}

func (s *Sessions) Clear(writer http.ResponseWriter) {
	http.SetCookie(writer, &http.Cookie{Name: SessionCookie, Value: ``, Path: `/`, HttpOnly: true, Secure: s.Secure, SameSite: http.SameSiteLaxMode, MaxAge: -1})
}

func (s *Sessions) RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		session, ok := s.Read(c.Request)
		if !ok {
			if c.Request.Method == http.MethodGet {
				c.Redirect(http.StatusSeeOther, `/admin/login`)
				c.Abort()
			} else {
				c.AbortWithStatus(http.StatusUnauthorized)
			}
			return
		}
		c.Set(`admin_session`, session)
		c.Next()
	}
}

func (s *Sessions) RequireCSRF() gin.HandlerFunc {
	return func(c *gin.Context) {
		session, ok := s.Read(c.Request)
		if !ok || c.PostForm(`csrf_token`) == `` || !hmac.Equal([]byte(c.PostForm(`csrf_token`)), []byte(session.CSRF)) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	}
}

func CurrentSession(c *gin.Context) Session {
	value, _ := c.Get(`admin_session`)
	session, _ := value.(Session)
	return session
}

func (s *Sessions) sign(value string) string {
	mac := hmac.New(sha256.New, s.Secret)
	_, _ = mac.Write([]byte(value))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
