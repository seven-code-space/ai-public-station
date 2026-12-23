package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"ai-public-station/internal/db"
	"ai-public-station/internal/model"
	"ai-public-station/internal/service"
	"github.com/gin-gonic/gin"
)

func TestSummarizeProvidersCountsUniqueModelsPerProvider(t *testing.T) {
	providers := []model.Provider{
		{Category: "free", ModelsJSON: encodeModels(t, "GPT-4.1", "GPT-4.1", "Claude")},
		{Category: "paid", ModelsJSON: encodeModels(t, "Claude", "Qwen")},
		{Category: "free", ModelsJSON: encodeModels(t, "Qwen", "GPT-4.1")},
	}

	freeCount, paidCount, popularModels := summarizeProviders(providers)
	if freeCount != 2 || paidCount != 1 {
		t.Fatalf("category counts = (%d, %d), want (2, 1)", freeCount, paidCount)
	}
	if want := []string{"GPT-4.1", "Claude", "Qwen"}; !reflect.DeepEqual(popularModels, want) {
		t.Fatalf("popular models = %v, want %v", popularModels, want)
	}
}

func TestCrawlerFilesUseUnixNewlines(t *testing.T) {
	public := seededPublicHandler(t)
	newline := string(rune(10))

	llmsRecorder := httptest.NewRecorder()
	llmsContext, _ := gin.CreateTestContext(llmsRecorder)
	llmsContext.Request = httptest.NewRequest("GET", "/llms.txt", nil)
	public.LLMS(llmsContext)
	if llmsRecorder.Code != 200 {
		t.Fatalf("llms status = %d, want 200", llmsRecorder.Code)
	}
	if strings.IndexByte(llmsRecorder.Body.String(), 13) >= 0 {
		t.Fatal("llms.txt contains carriage-return line endings")
	}
	if !strings.Contains(llmsRecorder.Body.String(), "## Community / 免费公益"+newline) {
		t.Fatal("llms.txt is missing the free providers section")
	}

	robotsRecorder := httptest.NewRecorder()
	robotsContext, _ := gin.CreateTestContext(robotsRecorder)
	robotsContext.Request = httptest.NewRequest("GET", "/robots.txt", nil)
	public.Robots(robotsContext)
	wantRobots := strings.Join([]string{"User-agent: *", "Allow: /", "Sitemap: https://example.test/sitemap.xml", ""}, newline)
	if robotsRecorder.Code != 200 || robotsRecorder.Body.String() != wantRobots {
		t.Fatalf("robots response = (%d, %q), want (200, %q)", robotsRecorder.Code, robotsRecorder.Body.String(), wantRobots)
	}
}

func TestPublicPagesRenderAndProviderRedirects(t *testing.T) {
	public := seededPublicHandler(t)

	homeRecorder := httptest.NewRecorder()
	homeContext, _ := gin.CreateTestContext(homeRecorder)
	homeContext.Request = httptest.NewRequest("GET", "/", nil)
	public.Home(homeContext)
	if homeRecorder.Code != 200 || !strings.Contains(homeRecorder.Body.String(), "id=\"providerGrid\"") {
		t.Fatalf("home response status/content invalid: status=%d", homeRecorder.Code)
	}

	sitemapRecorder := httptest.NewRecorder()
	sitemapContext, _ := gin.CreateTestContext(sitemapRecorder)
	sitemapContext.Request = httptest.NewRequest("GET", "/sitemap.xml", nil)
	public.Sitemap(sitemapContext)
	if sitemapRecorder.Code != 200 || !strings.Contains(sitemapRecorder.Body.String(), "https://example.test/go/spark-free") {
		t.Fatalf("sitemap response status/content invalid: status=%d", sitemapRecorder.Code)
	}

	redirectRecorder := httptest.NewRecorder()
	redirectContext, _ := gin.CreateTestContext(redirectRecorder)
	redirectContext.Request = httptest.NewRequest("GET", "/go/spark-free", nil)
	redirectContext.Params = gin.Params{{Key: "slug", Value: "spark-free"}}
	public.Go(redirectContext)
	if redirectRecorder.Code != 302 || redirectRecorder.Header().Get("Location") != "https://example.test/#demo-replace" {
		t.Fatalf("provider redirect = (%d, %q), want (302, demo URL)", redirectRecorder.Code, redirectRecorder.Header().Get("Location"))
	}

	adminRecorder := httptest.NewRecorder()
	adminContext, _ := gin.CreateTestContext(adminRecorder)
	adminContext.Request = httptest.NewRequest("GET", "/admin/login", nil)
	(&AdminHandler{Templates: public.Templates}).LoginPage(adminContext)
	if adminRecorder.Code != 200 {
		t.Fatalf("admin login status = %d, want 200", adminRecorder.Code)
	}
}

func TestCustomCategoriesFlowAndMigration(t *testing.T) {
	public := seededPublicHandler(t)
	ctx := context.Background()

	if err := public.Store.SaveCategory(ctx, model.Category{
		Slug: `checkin`, NameZH: `签到送余额`, NameEN: `Check-in Bonus`, Tone: `amber`, SortOrder: 30,
	}); err != nil {
		t.Fatalf("save custom category: %v", err)
	}
	if err := public.Store.SaveProvider(ctx, model.Provider{
		Slug: `paid-checkin-demo`, Name: `Paid Check-in Demo`, Categories: []string{`paid`, `checkin`},
		BadgeZH: `按量付费`, BadgeEN: `Pay as you go`, ModelsJSON: `["GPT-4o"]`,
		TargetURL: `https://example.test/checkin`, IsPublished: true,
	}); err != nil {
		t.Fatalf("save provider with overlapping categories: %v", err)
	}

	homeRecorder := httptest.NewRecorder()
	homeContext, _ := gin.CreateTestContext(homeRecorder)
	homeContext.Request = httptest.NewRequest("GET", "/", nil)
	public.Home(homeContext)
	body := homeRecorder.Body.String()
	if homeRecorder.Code != 200 || !strings.Contains(body, `data-filter="checkin"`) || !strings.Contains(body, `data-categories="paid,checkin"`) || !strings.Contains(body, `tone-amber`) {
		t.Fatalf("home missing overlapping category filter/badge, status=%d", homeRecorder.Code)
	}

	llmsRecorder := httptest.NewRecorder()
	llmsContext, _ := gin.CreateTestContext(llmsRecorder)
	llmsContext.Request = httptest.NewRequest("GET", "/llms.txt", nil)
	public.LLMS(llmsContext)
	llmsBody := llmsRecorder.Body.String()
	if strings.Count(llmsBody, `Paid Check-in Demo`) != 2 {
		t.Fatalf("expected overlapping provider under both sections in llms.txt, got:\n%s", llmsBody)
	}

	// Deleting a secondary category that is still assigned to a provider should fail cleanly.
	categories, err := public.Store.ListCategories(ctx)
	if err != nil {
		t.Fatalf("list categories: %v", err)
	}
	var checkinID int64
	for _, cat := range categories {
		if cat.Slug == `checkin` {
			checkinID = cat.ID
		}
	}
	if err := public.Store.DeleteCategory(ctx, checkinID); err == nil {
		t.Fatal("expected error deleting secondary category still in use")
	}
}

func encodeModels(t *testing.T, values ...string) string {
	t.Helper()
	encoded, err := json.Marshal(values)
	if err != nil {
		t.Fatalf("encode model names: %v", err)
	}
	return string(encoded)
}

func seededPublicHandler(t *testing.T) *PublicHandler {
	t.Helper()
	database, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := db.SeedIfEmpty(context.Background(), database, "https://example.test"); err != nil {
		t.Fatalf("seed test database: %v", err)
	}
	templates, err := NewTemplate()
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
	return &PublicHandler{Store: &service.Store{DB: database}, Templates: templates}
}
