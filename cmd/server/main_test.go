package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ai-public-station/internal/db"
	"ai-public-station/internal/handler"
	"ai-public-station/internal/middleware"
	"ai-public-station/internal/service"
	"github.com/gin-gonic/gin"
)

func TestUnknownRoutesRedirectHome(t *testing.T) {
	gin.SetMode(gin.TestMode)
	database, err := db.Open(`:memory:`)
	if err != nil {
		t.Fatalf(`open db: %v`, err)
	}
	defer database.Close()
	if err := db.SeedIfEmpty(context.Background(), database, `https://example.test`); err != nil {
		t.Fatalf(`seed db: %v`, err)
	}
	tmpl, err := handler.NewTemplate()
	if err != nil {
		t.Fatalf(`load templates: %v`, err)
	}
	store := &service.Store{DB: database, HashSalt: `test-salt`}
	sessions := middleware.NewSessions(`0123456789abcdef0123456789abcdef`, false)
	router, err := newRouter(
		&handler.PublicHandler{Store: store, Templates: tmpl},
		&handler.AdminHandler{Store: store, Templates: tmpl, Sessions: sessions, DBPath: `:memory:`},
		sessions,
	)
	if err != nil {
		t.Fatalf(`create router: %v`, err)
	}

	notFound := httptest.NewRecorder()
	router.ServeHTTP(notFound, httptest.NewRequest(http.MethodGet, `/admin11`, nil))
	if notFound.Code != http.StatusFound || notFound.Header().Get(`Location`) != `/` {
		t.Fatalf(`404 redirect = (%d, %q), want (302, "/")`, notFound.Code, notFound.Header().Get(`Location`))
	}

	home := httptest.NewRecorder()
	router.ServeHTTP(home, httptest.NewRequest(http.MethodGet, `/`, nil))
	if home.Code != http.StatusOK || !strings.Contains(home.Body.String(), `id="stickyBar"`) || !strings.Contains(home.Body.String(), `id="backToTop"`) {
		t.Fatalf(`home page missing expected sticky/back-to-top elements, status=%d`, home.Code)
	}
}
