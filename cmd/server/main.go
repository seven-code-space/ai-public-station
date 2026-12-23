package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ai-public-station/internal/config"
	"ai-public-station/internal/db"
	"ai-public-station/internal/handler"
	"ai-public-station/internal/middleware"
	"ai-public-station/internal/service"
	"ai-public-station/web"
	"github.com/gin-gonic/gin"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if cfg.Environment == `production` {
		gin.SetMode(gin.ReleaseMode)
	}

	database, err := db.Open(cfg.DatabasePath)
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.SeedIfEmpty(ctx, database, cfg.SiteURL); err != nil {
		log.Fatal(err)
	}
	if err := db.EnsureAdmin(ctx, database, cfg.AdminUsername, cfg.AdminInitialPassword); err != nil {
		log.Fatal(err)
	}

	tmpl, err := handler.NewTemplate()
	if err != nil {
		log.Fatal(err)
	}
	store := &service.Store{DB: database, HashSalt: cfg.VisitorHashSalt}
	sessions := middleware.NewSessions(cfg.SessionSecret, cfg.SessionSecure)
	public := &handler.PublicHandler{Store: store, Templates: tmpl}
	admin := &handler.AdminHandler{Store: store, Templates: tmpl, Sessions: sessions, DBPath: cfg.DatabasePath}

	router, err := newRouter(public, admin, sessions)
	if err != nil {
		log.Fatal(err)
	}

	server := &http.Server{Addr: cfg.Addr, Handler: router, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, WriteTimeout: 30 * time.Second}
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		log.Printf(`AI公益站 listening on %s`, cfg.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	<-signalCtx.Done()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf(`graceful shutdown failed: %v`, err)
	}
}

func newRouter(public *handler.PublicHandler, admin *handler.AdminHandler, sessions *middleware.Sessions) (*gin.Engine, error) {
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery(), middleware.SecurityHeaders())
	staticFS, err := fs.Sub(web.Files, `static`)
	if err != nil {
		return nil, err
	}
	router.StaticFS(`/static`, http.FS(staticFS))
	router.GET(`/`, public.Home)
	router.GET(`/go/:slug`, public.Go)
	router.GET(`/llms.txt`, public.LLMS)
	router.GET(`/sitemap.xml`, public.Sitemap)
	router.GET(`/robots.txt`, public.Robots)
	router.GET(`/admin/login`, admin.LoginPage)
	router.POST(`/admin/login`, admin.Login)

	adminRoutes := router.Group(`/admin`, sessions.RequireAdmin())
	adminRoutes.GET(``, admin.Dashboard)
	adminRoutes.GET(`/providers`, admin.Providers)
	adminRoutes.GET(`/providers/new`, admin.ProviderEdit)
	adminRoutes.GET(`/providers/:id/edit`, admin.ProviderEdit)
	adminRoutes.GET(`/categories`, admin.Categories)
	adminRoutes.GET(`/categories/new`, admin.CategoryEdit)
	adminRoutes.GET(`/categories/:id/edit`, admin.CategoryEdit)
	adminRoutes.GET(`/faqs`, admin.FAQs)
	adminRoutes.GET(`/faqs/new`, admin.FAQEdit)
	adminRoutes.GET(`/faqs/:id/edit`, admin.FAQEdit)
	adminRoutes.GET(`/settings`, admin.Settings)
	adminWrites := adminRoutes.Group(``, sessions.RequireCSRF())
	adminWrites.POST(`/logout`, admin.Logout)
	adminWrites.POST(`/providers`, admin.ProviderSave)
	adminWrites.POST(`/providers/:id/toggle`, admin.ProviderToggle)
	adminWrites.POST(`/providers/:id/delete`, admin.ProviderDelete)
	adminWrites.POST(`/categories`, admin.CategorySave)
	adminWrites.POST(`/categories/:id/delete`, admin.CategoryDelete)
	adminWrites.POST(`/faqs`, admin.FAQSave)
	adminWrites.POST(`/faqs/:id/delete`, admin.FAQDelete)
	adminWrites.POST(`/settings`, admin.SaveSettings)
	adminWrites.POST(`/password`, admin.ChangePassword)
	adminWrites.POST(`/import`, admin.Import)
	adminRoutes.GET(`/export`, admin.Export)
	adminRoutes.GET(`/backup.db`, admin.BackupDB)

	router.NoRoute(func(c *gin.Context) {
		c.Redirect(http.StatusFound, `/`)
	})
	return router, nil
}
