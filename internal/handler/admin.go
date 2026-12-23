package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"strconv"
	"strings"

	"ai-public-station/internal/db"
	"ai-public-station/internal/middleware"
	"ai-public-station/internal/model"
	"ai-public-station/internal/service"
	"github.com/gin-gonic/gin"
)

type AdminHandler struct {
	Store     *service.Store
	Templates *template.Template
	Sessions  *middleware.Sessions
	DBPath    string
}

type AdminPage struct {
	Title      string
	Section    string
	CSRF       string
	TrendSVG   template.HTML
	Settings   model.Settings
	Stats      model.DashboardStats
	Categories []model.Category
	Category   model.Category
	Providers  []model.Provider
	Provider   model.Provider
	FAQs       []model.FAQ
	FAQ        model.FAQ
	Error      string
}

func (h *AdminHandler) LoginPage(c *gin.Context) {
	h.render(c, `admin_login.gohtml`, AdminPage{Title: `登录`})
}

func (h *AdminHandler) Login(c *gin.Context) {
	username := strings.TrimSpace(c.PostForm(`username`))
	password := c.PostForm(`password`)
	if !db.CheckPassword(c, h.Store.DB, username, password) {
		h.render(c, `admin_login.gohtml`, AdminPage{Title: `登录`, Error: `用户名或密码错误`})
		return
	}
	if _, err := h.Sessions.Issue(c.Writer, username); err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	c.Redirect(http.StatusSeeOther, `/admin`)
}

func (h *AdminHandler) Logout(c *gin.Context) {
	h.Sessions.Clear(c.Writer)
	c.Redirect(http.StatusSeeOther, `/admin/login`)
}

func (h *AdminHandler) Dashboard(c *gin.Context) {
	stats, err := h.Store.Dashboard(c)
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	h.render(c, `admin_dashboard.gohtml`, h.page(c, `dashboard`, AdminPage{Stats: stats, TrendSVG: trendSVG(stats.Days)}))
}

func (h *AdminHandler) Providers(c *gin.Context) {
	items, err := h.Store.ListProviders(c, false)
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	categories, err := h.Store.ListCategories(c)
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	h.render(c, `admin_providers.gohtml`, h.page(c, `providers`, AdminPage{Providers: items, Categories: categories}))
}

func (h *AdminHandler) ProviderEdit(c *gin.Context) {
	categories, err := h.Store.ListCategories(c)
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	var item model.Provider
	if raw := c.Param(`id`); raw != `` {
		id, _ := strconv.ParseInt(raw, 10, 64)
		item, _ = h.Store.GetProvider(c, id)
	} else {
		if len(categories) > 0 {
			item.Category = categories[0].Slug
			item.Categories = []string{categories[0].Slug}
		} else {
			item.Category = `free`
			item.Categories = []string{`free`}
		}
		item.IsPublished = true
		item.ModelsJSON = `[]`
	}
	h.render(c, `admin_provider_form.gohtml`, h.page(c, `provider_form`, AdminPage{Provider: item, Categories: categories}))
}

func (h *AdminHandler) ProviderSave(c *gin.Context) {
	item := providerFromForm(c)
	if raw := c.PostForm(`id`); raw != `` {
		item.ID, _ = strconv.ParseInt(raw, 10, 64)
	}
	if err := h.Store.SaveProvider(c, item); err != nil {
		categories, _ := h.Store.ListCategories(c)
		h.render(c, `admin_provider_form.gohtml`, h.page(c, `provider_form`, AdminPage{Provider: item, Categories: categories, Error: err.Error()}))
		return
	}
	c.Redirect(http.StatusSeeOther, `/admin/providers`)
}

func (h *AdminHandler) ProviderDelete(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param(`id`), 10, 64)
	_ = h.Store.DeleteProvider(c, id)
	c.Redirect(http.StatusSeeOther, `/admin/providers`)
}

func (h *AdminHandler) ProviderToggle(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param(`id`), 10, 64)
	_ = h.Store.ToggleProvider(c, id)
	c.Redirect(http.StatusSeeOther, `/admin/providers`)
}

func (h *AdminHandler) Categories(c *gin.Context) {
	items, err := h.Store.ListCategories(c)
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	h.render(c, `admin_categories.gohtml`, h.page(c, `categories`, AdminPage{Categories: items}))
}

func (h *AdminHandler) CategoryEdit(c *gin.Context) {
	var item model.Category
	if raw := c.Param(`id`); raw != `` {
		id, _ := strconv.ParseInt(raw, 10, 64)
		item, _ = h.Store.GetCategory(c, id)
	} else {
		item.Tone = `blue`
		item.SortOrder = 30
	}
	h.render(c, `admin_category_form.gohtml`, h.page(c, `category_form`, AdminPage{Category: item}))
}

func (h *AdminHandler) CategorySave(c *gin.Context) {
	item := model.Category{
		Slug:      c.PostForm(`slug`),
		NameZH:    c.PostForm(`name_zh`),
		NameEN:    c.PostForm(`name_en`),
		Tone:      c.PostForm(`tone`),
		SortOrder: parseInt(c.PostForm(`sort_order`)),
	}
	if raw := c.PostForm(`id`); raw != `` {
		item.ID, _ = strconv.ParseInt(raw, 10, 64)
	}
	if err := h.Store.SaveCategory(c, item); err != nil {
		h.render(c, `admin_category_form.gohtml`, h.page(c, `category_form`, AdminPage{Category: item, Error: err.Error()}))
		return
	}
	c.Redirect(http.StatusSeeOther, `/admin/categories`)
}

func (h *AdminHandler) CategoryDelete(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param(`id`), 10, 64)
	if err := h.Store.DeleteCategory(c, id); err != nil {
		items, _ := h.Store.ListCategories(c)
		h.render(c, `admin_categories.gohtml`, h.page(c, `categories`, AdminPage{Categories: items, Error: err.Error()}))
		return
	}
	c.Redirect(http.StatusSeeOther, `/admin/categories`)
}

func (h *AdminHandler) FAQs(c *gin.Context) {
	items, err := h.Store.ListFAQs(c, false)
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	h.render(c, `admin_faqs.gohtml`, h.page(c, `faqs`, AdminPage{FAQs: items}))
}

func (h *AdminHandler) FAQEdit(c *gin.Context) {
	var item model.FAQ
	if raw := c.Param(`id`); raw != `` {
		id, _ := strconv.ParseInt(raw, 10, 64)
		item, _ = h.Store.GetFAQ(c, id)
	}
	h.render(c, `admin_faq_form.gohtml`, h.page(c, `faq_form`, AdminPage{FAQ: item}))
}

func (h *AdminHandler) FAQSave(c *gin.Context) {
	item := model.FAQ{QuestionZH: c.PostForm(`question_zh`), QuestionEN: c.PostForm(`question_en`), AnswerZH: c.PostForm(`answer_zh`), AnswerEN: c.PostForm(`answer_en`), SortOrder: parseInt(c.PostForm(`sort_order`)), IsPublished: c.PostForm(`is_published`) == `1`}
	if raw := c.PostForm(`id`); raw != `` {
		item.ID, _ = strconv.ParseInt(raw, 10, 64)
	}
	if err := h.Store.SaveFAQ(c, item); err != nil {
		h.render(c, `admin_faq_form.gohtml`, h.page(c, `faq_form`, AdminPage{FAQ: item, Error: err.Error()}))
		return
	}
	c.Redirect(http.StatusSeeOther, `/admin/faqs`)
}

func (h *AdminHandler) FAQDelete(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param(`id`), 10, 64)
	_ = h.Store.DeleteFAQ(c, id)
	c.Redirect(http.StatusSeeOther, `/admin/faqs`)
}

func (h *AdminHandler) Settings(c *gin.Context) {
	settings, err := h.Store.GetSettings(c)
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	h.render(c, `admin_settings.gohtml`, h.page(c, `settings`, AdminPage{Settings: settings}))
}

func (h *AdminHandler) SaveSettings(c *gin.Context) {
	item := model.Settings{SiteNameZH: c.PostForm(`site_name_zh`), SiteNameEN: c.PostForm(`site_name_en`), SubtitleZH: c.PostForm(`subtitle_zh`), SubtitleEN: c.PostForm(`subtitle_en`), Domain: strings.TrimRight(c.PostForm(`domain`), `/`), UpdatedDate: c.PostForm(`updated_date`), GuideZH: c.PostForm(`guide_zh`), GuideEN: c.PostForm(`guide_en`), DisclaimerZH: c.PostForm(`disclaimer_zh`), DisclaimerEN: c.PostForm(`disclaimer_en`), SourceNoteZH: c.PostForm(`source_note_zh`), SourceNoteEN: c.PostForm(`source_note_en`)}
	if err := h.Store.EnsureURL(item.Domain); err != nil {
		h.render(c, `admin_settings.gohtml`, h.page(c, `settings`, AdminPage{Settings: item, Error: err.Error()}))
		return
	}
	if err := h.Store.UpdateSettings(c, item); err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	c.Redirect(http.StatusSeeOther, `/admin/settings`)
}

func (h *AdminHandler) ChangePassword(c *gin.Context) {
	password := c.PostForm(`password`)
	if len(password) < 12 {
		c.String(http.StatusBadRequest, `密码至少 12 位`)
		return
	}
	if err := db.ChangePassword(c, h.Store.DB, middleware.CurrentSession(c).Username, password); err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	c.Redirect(http.StatusSeeOther, `/admin/settings`)
}

func (h *AdminHandler) Export(c *gin.Context) {
	bundle, err := h.Store.Export(c)
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	data, _ := json.MarshalIndent(bundle, ``, `  `)
	c.Data(http.StatusOK, `application/json; charset=utf-8`, data)
}

func (h *AdminHandler) Import(c *gin.Context) {
	file, _, err := c.Request.FormFile(`backup`)
	if err != nil {
		c.String(http.StatusBadRequest, `请选择 JSON 备份文件`)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 10<<20))
	if err != nil {
		c.String(http.StatusBadRequest, err.Error())
		return
	}
	var bundle model.ExportBundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		c.String(http.StatusBadRequest, `JSON 格式无效`)
		return
	}
	if err := h.Store.Import(c, bundle); err != nil {
		c.String(http.StatusBadRequest, err.Error())
		return
	}
	c.Redirect(http.StatusSeeOther, `/admin/settings`)
}

func (h *AdminHandler) BackupDB(c *gin.Context) {
	var checkpointBusy, logFrames, checkpointedFrames int
	err := h.Store.DB.QueryRowContext(c, `PRAGMA wal_checkpoint(FULL)`).Scan(&checkpointBusy, &logFrames, &checkpointedFrames)
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	c.Header(`Content-Disposition`, `attachment; filename="ai-public-station.db"`)
	c.File(h.DBPath)
}

func (h *AdminHandler) page(c *gin.Context, section string, page AdminPage) AdminPage {
	session := middleware.CurrentSession(c)
	page.Section = section
	page.CSRF = session.CSRF
	page.Title = map[string]string{
		`dashboard`: `数据总览`, `providers`: `中转站管理`, `provider_form`: `中转站管理`,
		`categories`: `类型管理`, `category_form`: `类型管理`,
		`faqs`: `FAQ 管理`, `faq_form`: `FAQ 管理`, `settings`: `站点设置与备份`,
	}[section]
	return page
}

func trendSVG(days []model.DayStat) template.HTML {
	if len(days) == 0 {
		return template.HTML(`<svg class="trend-chart" viewBox="0 0 900 240" role="img" aria-label="近 14 天访问与点击趋势"><line x1="40" y1="200" x2="860" y2="200" stroke="#3b4352"/><text x="40" y="130" fill="#9099aa">暂无访问数据</text></svg>`)
	}
	maxValue := int64(1)
	for _, day := range days {
		for _, value := range []int64{day.PV, day.UV, day.Clicks} {
			if value > maxValue {
				maxValue = value
			}
		}
	}
	var points [3][]string
	for index, day := range days {
		x := 40 + index*60
		values := []int64{day.PV, day.UV, day.Clicks}
		for series, value := range values {
			y := 200 - int(value*160/maxValue)
			points[series] = append(points[series], fmt.Sprintf(`%d,%d`, x, y))
		}
	}
	var out strings.Builder
	out.WriteString(`<svg class="trend-chart" viewBox="0 0 900 240" role="img" aria-label="近 14 天 PV、UV 与点击趋势">`)
	for _, y := range []int{40, 93, 147, 200} {
		out.WriteString(fmt.Sprintf(`<line x1="40" y1="%d" x2="860" y2="%d" stroke="#303745" stroke-dasharray="3 5"/>`, y, y))
	}
	out.WriteString(`<polyline fill="none" stroke="#f59e0b" stroke-width="3" points="` + strings.Join(points[0], ` `) + `"/>`)
	out.WriteString(`<polyline fill="none" stroke="#8ad5a4" stroke-width="2" points="` + strings.Join(points[1], ` `) + `"/>`)
	out.WriteString(`<polyline fill="none" stroke="#9caecb" stroke-width="2" points="` + strings.Join(points[2], ` `) + `"/>`)
	out.WriteString(`<text x="40" y="226" fill="#9099aa">` + days[0].Date + `</text><text x="790" y="226" fill="#9099aa">` + days[len(days)-1].Date + `</text></svg>`)
	return template.HTML(out.String())
}

func (h *AdminHandler) render(c *gin.Context, name string, data AdminPage) {
	var body bytes.Buffer
	if err := h.Templates.ExecuteTemplate(&body, name, data); err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	c.Data(http.StatusOK, `text/html; charset=utf-8`, body.Bytes())
}

func providerFromForm(c *gin.Context) model.Provider {
	models := strings.FieldsFunc(c.PostForm(`models`), func(r rune) bool { return r == ',' || r == '\n' || r == '\r' })
	for i := range models {
		models[i] = strings.TrimSpace(models[i])
	}
	encoded, _ := json.Marshal(models)
	categories := c.PostFormArray(`categories`)
	if len(categories) == 0 {
		if single := strings.TrimSpace(c.PostForm(`category`)); single != `` {
			categories = []string{single}
		}
	}
	primary := ``
	if len(categories) > 0 {
		primary = categories[0]
	}
	return model.Provider{Slug: c.PostForm(`slug`), Name: c.PostForm(`name`), Category: primary, Categories: categories, BadgeZH: c.PostForm(`badge_zh`), BadgeEN: c.PostForm(`badge_en`), IconText: c.PostForm(`icon_text`), IconURL: c.PostForm(`icon_url`), SummaryZH: c.PostForm(`summary_zh`), SummaryEN: c.PostForm(`summary_en`), LoginTipZH: c.PostForm(`login_tip_zh`), LoginTipEN: c.PostForm(`login_tip_en`), ModelsJSON: string(encoded), QuotaTitleZH: c.PostForm(`quota_title_zh`), QuotaTitleEN: c.PostForm(`quota_title_en`), WelcomeBonusZH: c.PostForm(`welcome_bonus_zh`), WelcomeBonusEN: c.PostForm(`welcome_bonus_en`), FootnoteZH: c.PostForm(`footnote_zh`), FootnoteEN: c.PostForm(`footnote_en`), PromoCode: c.PostForm(`promo_code`), PromoNoteZH: c.PostForm(`promo_note_zh`), PromoNoteEN: c.PostForm(`promo_note_en`), TargetURL: c.PostForm(`target_url`), CTATextZH: c.PostForm(`cta_text_zh`), CTATextEN: c.PostForm(`cta_text_en`), SortOrder: parseInt(c.PostForm(`sort_order`)), IsPublished: c.PostForm(`is_published`) == `1`}
}

func parseInt(value string) int { parsed, _ := strconv.Atoi(value); return parsed }
