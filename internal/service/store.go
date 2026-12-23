package service

import (
	"ai-public-station/internal/model"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var validCategorySlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
var validCategoryTones = map[string]bool{`green`: true, `blue`: true, `amber`: true, `purple`: true, `rose`: true}

type Store struct {
	DB       *sql.DB
	HashSalt string
}

func (s *Store) GetSettings(ctx context.Context) (model.Settings, error) {
	var item model.Settings
	err := s.DB.QueryRowContext(ctx, `SELECT site_name_zh,site_name_en,subtitle_zh,subtitle_en,domain,updated_date,guide_zh,guide_en,disclaimer_zh,disclaimer_en,source_note_zh,source_note_en FROM site_settings WHERE id=1`).Scan(
		&item.SiteNameZH, &item.SiteNameEN, &item.SubtitleZH, &item.SubtitleEN, &item.Domain, &item.UpdatedDate, &item.GuideZH, &item.GuideEN, &item.DisclaimerZH, &item.DisclaimerEN, &item.SourceNoteZH, &item.SourceNoteEN)
	return item, err
}

func (s *Store) UpdateSettings(ctx context.Context, item model.Settings) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE site_settings SET site_name_zh=?,site_name_en=?,subtitle_zh=?,subtitle_en=?,domain=?,updated_date=?,guide_zh=?,guide_en=?,disclaimer_zh=?,disclaimer_en=?,source_note_zh=?,source_note_en=? WHERE id=1`,
		item.SiteNameZH, item.SiteNameEN, item.SubtitleZH, item.SubtitleEN, strings.TrimRight(item.Domain, `/`), item.UpdatedDate, item.GuideZH, item.GuideEN, item.DisclaimerZH, item.DisclaimerEN, item.SourceNoteZH, item.SourceNoteEN)
	return err
}

func (s *Store) ListProviders(ctx context.Context, publishedOnly bool) ([]model.Provider, error) {
	query := `SELECT id,slug,name,category,badge_zh,badge_en,icon_text,icon_url,summary_zh,summary_en,login_tip_zh,login_tip_en,models_json,quota_title_zh,quota_title_en,welcome_bonus_zh,welcome_bonus_en,footnote_zh,footnote_en,promo_code,promo_note_zh,promo_note_en,target_url,cta_text_zh,cta_text_en,sort_order,is_published,click_count,updated_at FROM providers`
	if publishedOnly {
		query += ` WHERE is_published=1`
	}
	query += ` ORDER BY sort_order ASC, name ASC`
	rows, err := s.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []model.Provider
	for rows.Next() {
		item, err := scanProvider(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachProviderCategories(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) GetProvider(ctx context.Context, id int64) (model.Provider, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id,slug,name,category,badge_zh,badge_en,icon_text,icon_url,summary_zh,summary_en,login_tip_zh,login_tip_en,models_json,quota_title_zh,quota_title_en,welcome_bonus_zh,welcome_bonus_en,footnote_zh,footnote_en,promo_code,promo_note_zh,promo_note_en,target_url,cta_text_zh,cta_text_en,sort_order,is_published,click_count,updated_at FROM providers WHERE id=?`, id)
	item, err := scanProvider(row)
	if err != nil {
		return item, err
	}
	slice := []model.Provider{item}
	if err := s.attachProviderCategories(ctx, slice); err != nil {
		return item, err
	}
	return slice[0], nil
}

func (s *Store) GetPublishedProviderBySlug(ctx context.Context, slug string) (model.Provider, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id,slug,name,category,badge_zh,badge_en,icon_text,icon_url,summary_zh,summary_en,login_tip_zh,login_tip_en,models_json,quota_title_zh,quota_title_en,welcome_bonus_zh,welcome_bonus_en,footnote_zh,footnote_en,promo_code,promo_note_zh,promo_note_en,target_url,cta_text_zh,cta_text_en,sort_order,is_published,click_count,updated_at FROM providers WHERE slug=? AND is_published=1`, slug)
	item, err := scanProvider(row)
	if err != nil {
		return item, err
	}
	slice := []model.Provider{item}
	if err := s.attachProviderCategories(ctx, slice); err != nil {
		return item, err
	}
	return slice[0], nil
}

func (s *Store) attachProviderCategories(ctx context.Context, items []model.Provider) error {
	if len(items) == 0 {
		return nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT pc.provider_id, pc.category_slug FROM provider_categories pc LEFT JOIN categories c ON c.slug = pc.category_slug ORDER BY COALESCE(c.sort_order, 999) ASC, pc.sort_order ASC, pc.category_slug ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	byID := make(map[int64][]string)
	for rows.Next() {
		var providerID int64
		var slug string
		if err := rows.Scan(&providerID, &slug); err != nil {
			return err
		}
		byID[providerID] = append(byID[providerID], slug)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range items {
		cats := byID[items[i].ID]
		if len(cats) == 0 && items[i].Category != `` {
			cats = []string{items[i].Category}
		}
		items[i].Categories = cats
		if len(cats) > 0 {
			items[i].Category = cats[0]
		}
	}
	return nil
}

func normalizeProviderCategories(primary string, cats []string) (string, []string) {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(cats)+1)
	for _, raw := range cats {
		slug := strings.ToLower(strings.TrimSpace(raw))
		if slug == `` {
			continue
		}
		if _, ok := seen[slug]; !ok {
			seen[slug] = struct{}{}
			out = append(out, slug)
		}
	}
	if p := strings.ToLower(strings.TrimSpace(primary)); p != `` {
		if _, ok := seen[p]; !ok && len(out) == 0 {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return ``, nil
	}
	return out[0], out
}

func (s *Store) ListCategories(ctx context.Context) ([]model.Category, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,slug,name_zh,name_en,tone,sort_order FROM categories ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []model.Category
	for rows.Next() {
		var item model.Category
		if err := rows.Scan(&item.ID, &item.Slug, &item.NameZH, &item.NameEN, &item.Tone, &item.SortOrder); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetCategory(ctx context.Context, id int64) (model.Category, error) {
	var item model.Category
	err := s.DB.QueryRowContext(ctx, `SELECT id,slug,name_zh,name_en,tone,sort_order FROM categories WHERE id=?`, id).Scan(
		&item.ID, &item.Slug, &item.NameZH, &item.NameEN, &item.Tone, &item.SortOrder)
	return item, err
}

func (s *Store) SaveCategory(ctx context.Context, item model.Category) error {
	item.Slug = strings.ToLower(strings.TrimSpace(item.Slug))
	item.NameZH = strings.TrimSpace(item.NameZH)
	item.NameEN = strings.TrimSpace(item.NameEN)
	item.Tone = strings.ToLower(strings.TrimSpace(item.Tone))
	if !validCategorySlug.MatchString(item.Slug) {
		return errors.New(`类型标识只能包含小写字母、数字、中划线或下划线`)
	}
	if item.NameZH == `` || item.NameEN == `` {
		return errors.New(`类型中英文名称均不能为空`)
	}
	if !validCategoryTones[item.Tone] {
		item.Tone = `blue`
	}
	if item.ID == 0 {
		_, err := s.DB.ExecContext(ctx, `INSERT INTO categories(slug,name_zh,name_en,tone,sort_order) VALUES(?,?,?,?,?)`,
			item.Slug, item.NameZH, item.NameEN, item.Tone, item.SortOrder)
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var oldSlug string
	if err := tx.QueryRowContext(ctx, `SELECT slug FROM categories WHERE id=?`, item.ID).Scan(&oldSlug); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE categories SET slug=?,name_zh=?,name_en=?,tone=?,sort_order=? WHERE id=?`,
		item.Slug, item.NameZH, item.NameEN, item.Tone, item.SortOrder, item.ID); err != nil {
		return err
	}
	if oldSlug != item.Slug {
		if _, err := tx.ExecContext(ctx, `UPDATE providers SET category=? WHERE category=?`, item.Slug, oldSlug); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE provider_categories SET category_slug=? WHERE category_slug=?`, item.Slug, oldSlug); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteCategory(ctx context.Context, id int64) error {
	var slug string
	if err := s.DB.QueryRowContext(ctx, `SELECT slug FROM categories WHERE id=?`, id).Scan(&slug); err != nil {
		return err
	}
	var count int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT provider_id) FROM provider_categories WHERE category_slug=?`, slug).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf(`仍有 %d 个站点使用类型「%s」，请先修改对应站点的类型后再删除`, count, slug)
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM categories WHERE id=?`, id)
	return err
}

func (s *Store) SaveProvider(ctx context.Context, item model.Provider) error {
	item.Category, item.Categories = normalizeProviderCategories(item.Category, item.Categories)
	if item.Slug == `` || item.Name == `` || item.TargetURL == `` {
		return errors.New(`slug、站点名和目标链接不能为空`)
	}
	if err := s.EnsureURL(item.TargetURL); err != nil {
		return errors.New(`目标链接必须是完整的 http 或 https URL`)
	}
	if len(item.Categories) == 0 {
		return errors.New(`请至少选择一个站点类型`)
	}
	for _, slug := range item.Categories {
		var categoryExists int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories WHERE slug=?`, slug).Scan(&categoryExists); err != nil {
			return err
		}
		if categoryExists == 0 {
			return fmt.Errorf(`站点类型「%s」无效，请先在类型管理中添加该类型`, slug)
		}
	}
	if item.ModelsJSON == `` {
		item.ModelsJSON = `[]`
	}
	var models []string
	if err := json.Unmarshal([]byte(item.ModelsJSON), &models); err != nil {
		return errors.New(`模型字段必须是 JSON 数组`)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	providerID := item.ID
	if providerID == 0 {
		result, err := tx.ExecContext(ctx, `INSERT INTO providers(slug,name,category,badge_zh,badge_en,icon_text,icon_url,summary_zh,summary_en,login_tip_zh,login_tip_en,models_json,quota_title_zh,quota_title_en,welcome_bonus_zh,welcome_bonus_en,footnote_zh,footnote_en,promo_code,promo_note_zh,promo_note_en,target_url,cta_text_zh,cta_text_en,sort_order,is_published,click_count,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			item.Slug, item.Name, item.Category, item.BadgeZH, item.BadgeEN, item.IconText, item.IconURL, item.SummaryZH, item.SummaryEN, item.LoginTipZH, item.LoginTipEN, item.ModelsJSON, item.QuotaTitleZH, item.QuotaTitleEN, item.WelcomeBonusZH, item.WelcomeBonusEN, item.FootnoteZH, item.FootnoteEN, item.PromoCode, item.PromoNoteZH, item.PromoNoteEN, item.TargetURL, item.CTATextZH, item.CTATextEN, item.SortOrder, boolInt(item.IsPublished), item.ClickCount, now)
		if err != nil {
			return err
		}
		providerID, err = result.LastInsertId()
		if err != nil {
			return err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE providers SET slug=?,name=?,category=?,badge_zh=?,badge_en=?,icon_text=?,icon_url=?,summary_zh=?,summary_en=?,login_tip_zh=?,login_tip_en=?,models_json=?,quota_title_zh=?,quota_title_en=?,welcome_bonus_zh=?,welcome_bonus_en=?,footnote_zh=?,footnote_en=?,promo_code=?,promo_note_zh=?,promo_note_en=?,target_url=?,cta_text_zh=?,cta_text_en=?,sort_order=?,is_published=?,updated_at=? WHERE id=?`,
			item.Slug, item.Name, item.Category, item.BadgeZH, item.BadgeEN, item.IconText, item.IconURL, item.SummaryZH, item.SummaryEN, item.LoginTipZH, item.LoginTipEN, item.ModelsJSON, item.QuotaTitleZH, item.QuotaTitleEN, item.WelcomeBonusZH, item.WelcomeBonusEN, item.FootnoteZH, item.FootnoteEN, item.PromoCode, item.PromoNoteZH, item.PromoNoteEN, item.TargetURL, item.CTATextZH, item.CTATextEN, item.SortOrder, boolInt(item.IsPublished), now, providerID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM provider_categories WHERE provider_id=?`, providerID); err != nil {
		return err
	}
	for index, slug := range item.Categories {
		if _, err := tx.ExecContext(ctx, `INSERT INTO provider_categories(provider_id,category_slug,sort_order) VALUES(?,?,?)`, providerID, slug, index); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteProvider(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM providers WHERE id=?`, id)
	return err
}

func (s *Store) ToggleProvider(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE providers SET is_published=CASE is_published WHEN 1 THEN 0 ELSE 1 END,updated_at=? WHERE id=?`, time.Now().UTC().Format(time.RFC3339), id)
	return err
}

func (s *Store) ListFAQs(ctx context.Context, publishedOnly bool) ([]model.FAQ, error) {
	query := `SELECT id,question_zh,question_en,answer_zh,answer_en,sort_order,is_published FROM faqs`
	if publishedOnly {
		query += ` WHERE is_published=1`
	}
	query += ` ORDER BY sort_order ASC, id ASC`
	rows, err := s.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []model.FAQ
	for rows.Next() {
		var item model.FAQ
		var published int
		if err := rows.Scan(&item.ID, &item.QuestionZH, &item.QuestionEN, &item.AnswerZH, &item.AnswerEN, &item.SortOrder, &published); err != nil {
			return nil, err
		}
		item.IsPublished = published == 1
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetFAQ(ctx context.Context, id int64) (model.FAQ, error) {
	var item model.FAQ
	var published int
	err := s.DB.QueryRowContext(ctx, `SELECT id,question_zh,question_en,answer_zh,answer_en,sort_order,is_published FROM faqs WHERE id=?`, id).Scan(&item.ID, &item.QuestionZH, &item.QuestionEN, &item.AnswerZH, &item.AnswerEN, &item.SortOrder, &published)
	item.IsPublished = published == 1
	return item, err
}

func (s *Store) SaveFAQ(ctx context.Context, item model.FAQ) error {
	if item.QuestionZH == `` || item.QuestionEN == `` || item.AnswerZH == `` || item.AnswerEN == `` {
		return errors.New(`FAQ 中英文问题和答案均不能为空`)
	}
	if item.ID == 0 {
		_, err := s.DB.ExecContext(ctx, `INSERT INTO faqs(question_zh,question_en,answer_zh,answer_en,sort_order,is_published) VALUES(?,?,?,?,?,?)`, item.QuestionZH, item.QuestionEN, item.AnswerZH, item.AnswerEN, item.SortOrder, boolInt(item.IsPublished))
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE faqs SET question_zh=?,question_en=?,answer_zh=?,answer_en=?,sort_order=?,is_published=? WHERE id=?`, item.QuestionZH, item.QuestionEN, item.AnswerZH, item.AnswerEN, item.SortOrder, boolInt(item.IsPublished), item.ID)
	return err
}

func (s *Store) DeleteFAQ(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM faqs WHERE id=?`, id)
	return err
}

func (s *Store) RecordPageView(ctx context.Context, request *http.Request) error {
	if isCrawler(request.UserAgent()) {
		return nil
	}
	date := time.Now().UTC().Format(`2006-01-02`)
	ip := request.Header.Get(`CF-Connecting-IP`)
	if ip == `` {
		ip, _, _ = net.SplitHostPort(request.RemoteAddr)
		if ip == `` {
			ip = request.RemoteAddr
		}
	}
	sum := sha256.Sum256([]byte(date + s.HashSalt + ip + request.UserAgent()))
	visitorHash := hex.EncodeToString(sum[:])
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO analytics_daily(date,pv,uv) VALUES(?,?,0) ON CONFLICT(date) DO UPDATE SET pv=pv+1`, date, 1); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO analytics_uv_hashes(date,visitor_hash) VALUES(?,?)`, date, visitorHash)
	if err != nil {
		return err
	}
	added, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if added > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE analytics_daily SET uv=uv+1 WHERE date=?`, date); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM analytics_uv_hashes WHERE date < date('now','-7 day')`); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) RecordClick(ctx context.Context, item model.Provider) error {
	date := time.Now().UTC().Format(`2006-01-02`)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE providers SET click_count=click_count+1 WHERE id=?`, item.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO provider_clicks_daily(date,provider_id,clicks) VALUES(?,?,1) ON CONFLICT(date,provider_id) DO UPDATE SET clicks=clicks+1`, date, item.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Dashboard(ctx context.Context) (model.DashboardStats, error) {
	var out model.DashboardStats
	today := time.Now().UTC().Format(`2006-01-02`)
	if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(pv,0) FROM analytics_daily WHERE date=?`, today).Scan(&out.TodayPV); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(pv),0),COALESCE(SUM(uv),0) FROM analytics_daily`).Scan(&out.TotalPV, &out.TotalUV); err != nil {
		return out, err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(uv,0) FROM analytics_daily WHERE date=?`, today).Scan(&out.TodayUV); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(clicks),0) FROM provider_clicks_daily WHERE date=?`, today).Scan(&out.TodayClicks); err != nil {
		return out, err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM providers WHERE is_published=1`).Scan(&out.PublishedSite); err != nil {
		return out, err
	}
	rows, err := s.DB.QueryContext(ctx, `WITH RECURSIVE dates(date) AS (SELECT date('now','-13 day') UNION ALL SELECT date(date,'+1 day') FROM dates WHERE date < date('now')) SELECT dates.date,COALESCE(d.pv,0),COALESCE(d.uv,0),COALESCE(c.clicks,0) FROM dates LEFT JOIN analytics_daily d ON d.date=dates.date LEFT JOIN (SELECT date,SUM(clicks) clicks FROM provider_clicks_daily GROUP BY date) c ON c.date=dates.date ORDER BY dates.date`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var item model.DayStat
		if err := rows.Scan(&item.Date, &item.PV, &item.UV, &item.Clicks); err != nil {
			rows.Close()
			return out, err
		}
		out.Days = append(out.Days, item)
	}
	rows.Close()
	providers, err := s.ListProviders(ctx, false)
	if err != nil {
		return out, err
	}
	for i := 0; i < len(providers); i++ {
		for j := i + 1; j < len(providers); j++ {
			if providers[j].ClickCount > providers[i].ClickCount {
				providers[i], providers[j] = providers[j], providers[i]
			}
		}
	}
	if len(providers) > 8 {
		providers = providers[:8]
	}
	out.TopProviders = providers
	return out, nil
}

func (s *Store) Export(ctx context.Context) (model.ExportBundle, error) {
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return model.ExportBundle{}, err
	}
	categories, err := s.ListCategories(ctx)
	if err != nil {
		return model.ExportBundle{}, err
	}
	providers, err := s.ListProviders(ctx, false)
	if err != nil {
		return model.ExportBundle{}, err
	}
	faqs, err := s.ListFAQs(ctx, false)
	if err != nil {
		return model.ExportBundle{}, err
	}
	return model.ExportBundle{Settings: settings, Categories: categories, Providers: providers, FAQs: faqs}, nil
}

func (s *Store) Import(ctx context.Context, bundle model.ExportBundle) error {
	if bundle.Settings.SiteNameZH == `` || bundle.Settings.Domain == `` {
		return errors.New(`导入文件缺少站点设置`)
	}
	if err := s.EnsureURL(bundle.Settings.Domain); err != nil {
		return errors.New(`站点域名必须是完整的 http 或 https URL`)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `UPDATE site_settings SET site_name_zh=?,site_name_en=?,subtitle_zh=?,subtitle_en=?,domain=?,updated_date=?,guide_zh=?,guide_en=?,disclaimer_zh=?,disclaimer_en=?,source_note_zh=?,source_note_en=? WHERE id=1`,
		bundle.Settings.SiteNameZH, bundle.Settings.SiteNameEN, bundle.Settings.SubtitleZH, bundle.Settings.SubtitleEN, bundle.Settings.Domain, bundle.Settings.UpdatedDate, bundle.Settings.GuideZH, bundle.Settings.GuideEN, bundle.Settings.DisclaimerZH, bundle.Settings.DisclaimerEN, bundle.Settings.SourceNoteZH, bundle.Settings.SourceNoteEN)
	if err != nil {
		return err
	}
	if len(bundle.Categories) > 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM categories`); err != nil {
			return err
		}
		for _, cat := range bundle.Categories {
			slug := strings.ToLower(strings.TrimSpace(cat.Slug))
			if !validCategorySlug.MatchString(slug) || strings.TrimSpace(cat.NameZH) == `` || strings.TrimSpace(cat.NameEN) == `` {
				return errors.New(`导入文件中包含无效类型`)
			}
			tone := strings.ToLower(strings.TrimSpace(cat.Tone))
			if !validCategoryTones[tone] {
				tone = `blue`
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO categories(slug,name_zh,name_en,tone,sort_order) VALUES(?,?,?,?,?)`, slug, cat.NameZH, cat.NameEN, tone, cat.SortOrder); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM provider_categories`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM provider_clicks_daily`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM providers`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM faqs`); err != nil {
		return err
	}
	for _, item := range bundle.Providers {
		item.Category, item.Categories = normalizeProviderCategories(item.Category, item.Categories)
		if item.Slug == `` || item.Name == `` || len(item.Categories) == 0 {
			return errors.New(`导入文件中包含无效站点`)
		}
		for _, slug := range item.Categories {
			if !validCategorySlug.MatchString(slug) {
				return errors.New(`导入文件中包含无效站点类型`)
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO categories(slug,name_zh,name_en,tone,sort_order) VALUES(?,?,?,?,?)`, slug, slug, slug, `blue`, 99); err != nil {
				return err
			}
		}
		if err := s.EnsureURL(item.TargetURL); err != nil {
			return errors.New(`导入文件中包含无效目标链接`)
		}
		var models []string
		if err := json.Unmarshal([]byte(item.ModelsJSON), &models); err != nil {
			return errors.New(`导入文件中包含无效模型 JSON`)
		}
		if item.UpdatedAt.IsZero() {
			item.UpdatedAt = time.Now().UTC()
		}
		insert := `INSERT INTO providers(slug,name,category,badge_zh,badge_en,icon_text,icon_url,summary_zh,summary_en,login_tip_zh,login_tip_en,models_json,quota_title_zh,quota_title_en,welcome_bonus_zh,welcome_bonus_en,footnote_zh,footnote_en,promo_code,promo_note_zh,promo_note_en,target_url,cta_text_zh,cta_text_en,sort_order,is_published,click_count,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`
		values := []any{item.Slug, item.Name, item.Category, item.BadgeZH, item.BadgeEN, item.IconText, item.IconURL, item.SummaryZH, item.SummaryEN, item.LoginTipZH, item.LoginTipEN, item.ModelsJSON, item.QuotaTitleZH, item.QuotaTitleEN, item.WelcomeBonusZH, item.WelcomeBonusEN, item.FootnoteZH, item.FootnoteEN, item.PromoCode, item.PromoNoteZH, item.PromoNoteEN, item.TargetURL, item.CTATextZH, item.CTATextEN, item.SortOrder, boolInt(item.IsPublished), item.ClickCount, item.UpdatedAt.UTC().Format(time.RFC3339)}
		if item.ID > 0 {
			insert = `INSERT INTO providers(id,slug,name,category,badge_zh,badge_en,icon_text,icon_url,summary_zh,summary_en,login_tip_zh,login_tip_en,models_json,quota_title_zh,quota_title_en,welcome_bonus_zh,welcome_bonus_en,footnote_zh,footnote_en,promo_code,promo_note_zh,promo_note_en,target_url,cta_text_zh,cta_text_en,sort_order,is_published,click_count,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`
			values = append([]any{item.ID}, values...)
		}
		res, err := tx.ExecContext(ctx, insert, values...)
		if err != nil {
			return err
		}
		providerID := item.ID
		if providerID == 0 {
			providerID, err = res.LastInsertId()
			if err != nil {
				return err
			}
		}
		for index, slug := range item.Categories {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO provider_categories(provider_id,category_slug,sort_order) VALUES(?,?,?)`, providerID, slug, index); err != nil {
				return err
			}
		}
	}
	for _, item := range bundle.FAQs {
		if item.ID > 0 {
			_, err = tx.ExecContext(ctx, `INSERT INTO faqs(id,question_zh,question_en,answer_zh,answer_en,sort_order,is_published) VALUES(?,?,?,?,?,?,?)`, item.ID, item.QuestionZH, item.QuestionEN, item.AnswerZH, item.AnswerEN, item.SortOrder, boolInt(item.IsPublished))
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO faqs(question_zh,question_en,answer_zh,answer_en,sort_order,is_published) VALUES(?,?,?,?,?,?)`, item.QuestionZH, item.QuestionEN, item.AnswerZH, item.AnswerEN, item.SortOrder, boolInt(item.IsPublished))
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanProvider(scanner interface{ Scan(...any) error }) (model.Provider, error) {
	var item model.Provider
	var published int
	var updated string
	err := scanner.Scan(&item.ID, &item.Slug, &item.Name, &item.Category, &item.BadgeZH, &item.BadgeEN, &item.IconText, &item.IconURL, &item.SummaryZH, &item.SummaryEN, &item.LoginTipZH, &item.LoginTipEN, &item.ModelsJSON, &item.QuotaTitleZH, &item.QuotaTitleEN, &item.WelcomeBonusZH, &item.WelcomeBonusEN, &item.FootnoteZH, &item.FootnoteEN, &item.PromoCode, &item.PromoNoteZH, &item.PromoNoteEN, &item.TargetURL, &item.CTATextZH, &item.CTATextEN, &item.SortOrder, &published, &item.ClickCount, &updated)
	item.IsPublished = published == 1
	item.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	return item, err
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

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (s *Store) EnsureURL(value string) error {
	parsed, err := url.ParseRequestURI(value)
	if err != nil || (parsed.Scheme != `http` && parsed.Scheme != `https`) || parsed.Host == `` {
		return fmt.Errorf(`invalid URL`)
	}
	return nil
}
