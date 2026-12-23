package handler

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strings"

	"ai-public-station/internal/model"
	"ai-public-station/internal/service"
	"ai-public-station/web"
	"github.com/gin-gonic/gin"
)

type PublicHandler struct {
	Store     *service.Store
	Templates *template.Template
}

type PublicPage struct {
	Settings       model.Settings
	Categories     []model.Category
	CategoryCounts map[string]int
	Providers      []model.Provider
	FAQs           []model.FAQ
	Language       string
	PopularModels  []string
}

func (h *PublicHandler) Home(c *gin.Context) {
	_ = h.Store.RecordPageView(c, c.Request)
	settings, err := h.Store.GetSettings(c)
	if err != nil {
		c.String(http.StatusInternalServerError, `settings unavailable`)
		return
	}
	categories, err := h.Store.ListCategories(c)
	if err != nil {
		c.String(http.StatusInternalServerError, `categories unavailable`)
		return
	}
	providers, err := h.Store.ListProviders(c, true)
	if err != nil {
		c.String(http.StatusInternalServerError, `providers unavailable`)
		return
	}
	faqs, err := h.Store.ListFAQs(c, true)
	if err != nil {
		c.String(http.StatusInternalServerError, `faqs unavailable`)
		return
	}
	language := c.Query(`lang`)
	if language != `en` {
		language = `zh`
	}
	_, _, popularModels := summarizeProviders(providers)
	categoryCounts := make(map[string]int, len(categories))
	for _, item := range providers {
		for _, slug := range providerCategories(item) {
			categoryCounts[slug]++
		}
	}
	h.render(c, `home.gohtml`, PublicPage{Settings: settings, Categories: categories, CategoryCounts: categoryCounts, Providers: providers, FAQs: faqs, Language: language, PopularModels: popularModels})
}

func summarizeProviders(providers []model.Provider) (int, int, []string) {
	freeCount, paidCount := 0, 0
	modelCounts := make(map[string]int)
	modelOrder := make([]string, 0)
	for _, provider := range providers {
		switch provider.Category {
		case `free`:
			freeCount++
		case `paid`:
			paidCount++
		}
		seenModels := make(map[string]struct{})
		for _, name := range ParseModels(provider.ModelsJSON) {
			name = strings.TrimSpace(name)
			if name == `` {
				continue
			}
			if _, exists := seenModels[name]; exists {
				continue
			}
			seenModels[name] = struct{}{}
			if _, exists := modelCounts[name]; !exists {
				modelOrder = append(modelOrder, name)
			}
			modelCounts[name]++
		}
	}
	sort.SliceStable(modelOrder, func(i, j int) bool {
		return modelCounts[modelOrder[i]] > modelCounts[modelOrder[j]]
	})
	if len(modelOrder) > 8 {
		modelOrder = modelOrder[:8]
	}
	return freeCount, paidCount, modelOrder
}

func (h *PublicHandler) Go(c *gin.Context) {
	provider, err := h.Store.GetPublishedProviderBySlug(c, c.Param(`slug`))
	if err != nil {
		if err == sql.ErrNoRows {
			c.Status(http.StatusNotFound)
		} else {
			c.Status(http.StatusInternalServerError)
		}
		return
	}
	if !isCrawler(c.Request.UserAgent()) {
		_ = h.Store.RecordClick(c, provider)
	}
	c.Redirect(http.StatusFound, provider.TargetURL)
}

func (h *PublicHandler) LLMS(c *gin.Context) {
	settings, err := h.Store.GetSettings(c)
	if err != nil {
		c.String(http.StatusInternalServerError, `unavailable`)
		return
	}
	categories, err := h.Store.ListCategories(c)
	if err != nil {
		c.String(http.StatusInternalServerError, `unavailable`)
		return
	}
	providers, err := h.Store.ListProviders(c, true)
	if err != nil {
		c.String(http.StatusInternalServerError, `unavailable`)
		return
	}
	var out strings.Builder
	out.WriteString(`# ` + settings.SiteNameZH + ` / ` + settings.SiteNameEN + "\n\n")
	out.WriteString(settings.SubtitleZH + "\n" + settings.SubtitleEN + "\n\n")
	out.WriteString(settings.GuideZH + "\n" + settings.GuideEN + "\n\n")
	out.WriteString(`## Disclaimer / 免责声明` + "\n" + settings.DisclaimerZH + "\n" + settings.DisclaimerEN + "\n\n")
	out.WriteString(settings.SourceNoteZH + "\n" + settings.SourceNoteEN + "\n")
	for _, cat := range categories {
		out.WriteString(fmt.Sprintf("\n## %s / %s\n", cat.NameEN, cat.NameZH))
		for _, item := range providers {
			if hasProviderCategory(item, cat.Slug) {
				out.WriteString(fmt.Sprintf("- %s: %s / %s (%s) %s/go/%s\n", item.Name, item.SummaryZH, item.SummaryEN, item.ModelsJSON, settings.Domain, item.Slug))
			}
		}
	}
	out.WriteString("\n## Links\n- Home: " + settings.Domain + "/\n- Sitemap: " + settings.Domain + "/sitemap.xml\n")
	c.Data(http.StatusOK, `text/plain; charset=utf-8`, []byte(out.String()))
}

func (h *PublicHandler) Sitemap(c *gin.Context) {
	settings, err := h.Store.GetSettings(c)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	providers, err := h.Store.ListProviders(c, true)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	out.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	out.WriteString(fmt.Sprintf(`<url><loc>%s/</loc><lastmod>%s</lastmod></url>`, template.HTMLEscapeString(settings.Domain), settings.UpdatedDate))
	for _, item := range providers {
		out.WriteString(fmt.Sprintf(`<url><loc>%s/go/%s</loc><lastmod>%s</lastmod></url>`, template.HTMLEscapeString(settings.Domain), template.HTMLEscapeString(item.Slug), item.UpdatedAt.Format(`2006-01-02`)))
	}
	out.WriteString(`</urlset>`)
	c.Data(http.StatusOK, `application/xml; charset=utf-8`, []byte(out.String()))
}

func (h *PublicHandler) Robots(c *gin.Context) {
	settings, err := h.Store.GetSettings(c)
	if err != nil {
		c.String(http.StatusInternalServerError, `unavailable`)
		return
	}
	c.Data(http.StatusOK, `text/plain; charset=utf-8`, []byte(fmt.Sprintf("User-agent: *\nAllow: /\nSitemap: %s/sitemap.xml\n", settings.Domain)))
}

func (h *PublicHandler) render(c *gin.Context, name string, data any) {
	var body bytes.Buffer
	if err := h.Templates.ExecuteTemplate(&body, name, data); err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	c.Data(http.StatusOK, `text/html; charset=utf-8`, body.Bytes())
}

func isCrawler(userAgent string) bool {
	value := strings.ToLower(userAgent)
	for _, token := range []string{`bot`, `spider`, `crawl`, `slurp`, `bingpreview`, `facebookexternalhit`} {
		if strings.Contains(value, token) {
			return true
		}
	}
	return false
}

func ParseModels(value string) []string {
	var models []string
	if json.Unmarshal([]byte(value), &models) != nil {
		return nil
	}
	return models
}

func providerCategories(item model.Provider) []string {
	if len(item.Categories) > 0 {
		return item.Categories
	}
	if item.Category != `` {
		return []string{item.Category}
	}
	return nil
}

func hasProviderCategory(item model.Provider, slug string) bool {
	for _, current := range providerCategories(item) {
		if current == slug {
			return true
		}
	}
	return false
}

func NewTemplate() (*template.Template, error) {
	return template.New(`root`).Funcs(template.FuncMap{
		`models`:      ParseModels,
		`hasCategory`: hasProviderCategory,
		`joinStrings`: strings.Join,
		`pick`: func(language, zh, en string) string {
			if language == `en` {
				return en
			}
			return zh
		},
		`categoryName`: func(categories []model.Category, slug string) string {
			for _, cat := range categories {
				if cat.Slug == slug {
					return cat.NameZH
				}
			}
			return slug
		},
		`categoryNameEN`: func(categories []model.Category, slug string) string {
			for _, cat := range categories {
				if cat.Slug == slug {
					return cat.NameEN
				}
			}
			return slug
		},
		`categoryTone`: func(categories []model.Category, slug string) string {
			for _, cat := range categories {
				if cat.Slug == slug && cat.Tone != `` {
					return cat.Tone
				}
			}
			if slug == `free` {
				return `green`
			}
			return `blue`
		},
	}).ParseFS(web.Files, `templates/*.gohtml`)
}
