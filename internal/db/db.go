package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ai-public-station/internal/model"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf(`create database directory: %w`, err)
	}
	database, err := sql.Open(`sqlite`, path)
	if err != nil {
		return nil, err
	}
	database.SetMaxOpenConns(1)
	database.SetMaxIdleConns(1)
	database.SetConnMaxLifetime(0)
	for _, statement := range []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA synchronous=NORMAL`,
		`PRAGMA foreign_keys=ON`,
		`PRAGMA busy_timeout=5000`,
	} {
		if _, err := database.Exec(statement); err != nil {
			database.Close()
			return nil, fmt.Errorf(`configure sqlite: %w`, err)
		}
	}
	if err := migrate(database); err != nil {
		database.Close()
		return nil, err
	}
	return database, nil
}

func migrate(database *sql.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS site_settings (
			id INTEGER PRIMARY KEY CHECK (id = 1), site_name_zh TEXT NOT NULL, site_name_en TEXT NOT NULL,
			subtitle_zh TEXT NOT NULL, subtitle_en TEXT NOT NULL, domain TEXT NOT NULL, updated_date TEXT NOT NULL,
			guide_zh TEXT NOT NULL, guide_en TEXT NOT NULL, disclaimer_zh TEXT NOT NULL, disclaimer_en TEXT NOT NULL,
			source_note_zh TEXT NOT NULL, source_note_en TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS categories (
			id INTEGER PRIMARY KEY AUTOINCREMENT, slug TEXT NOT NULL UNIQUE, name_zh TEXT NOT NULL, name_en TEXT NOT NULL,
			tone TEXT NOT NULL DEFAULT 'blue', sort_order INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS provider_categories (
			provider_id INTEGER NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
			category_slug TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY(provider_id, category_slug)
		)`,
		`CREATE TABLE IF NOT EXISTS providers (
			id INTEGER PRIMARY KEY AUTOINCREMENT, slug TEXT NOT NULL UNIQUE, name TEXT NOT NULL, category TEXT NOT NULL,
			badge_zh TEXT NOT NULL DEFAULT '', badge_en TEXT NOT NULL DEFAULT '', icon_text TEXT NOT NULL DEFAULT '', icon_url TEXT NOT NULL DEFAULT '',
			summary_zh TEXT NOT NULL DEFAULT '', summary_en TEXT NOT NULL DEFAULT '', login_tip_zh TEXT NOT NULL DEFAULT '', login_tip_en TEXT NOT NULL DEFAULT '',
			models_json TEXT NOT NULL DEFAULT '[]', quota_title_zh TEXT NOT NULL DEFAULT '', quota_title_en TEXT NOT NULL DEFAULT '',
			welcome_bonus_zh TEXT NOT NULL DEFAULT '', welcome_bonus_en TEXT NOT NULL DEFAULT '', footnote_zh TEXT NOT NULL DEFAULT '', footnote_en TEXT NOT NULL DEFAULT '',
			promo_code TEXT NOT NULL DEFAULT '', promo_note_zh TEXT NOT NULL DEFAULT '', promo_note_en TEXT NOT NULL DEFAULT '',
			target_url TEXT NOT NULL, cta_text_zh TEXT NOT NULL DEFAULT '', cta_text_en TEXT NOT NULL DEFAULT '', sort_order INTEGER NOT NULL DEFAULT 0,
			is_published INTEGER NOT NULL DEFAULT 1, click_count INTEGER NOT NULL DEFAULT 0, updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS faqs (
			id INTEGER PRIMARY KEY AUTOINCREMENT, question_zh TEXT NOT NULL, question_en TEXT NOT NULL,
			answer_zh TEXT NOT NULL, answer_en TEXT NOT NULL, sort_order INTEGER NOT NULL DEFAULT 0, is_published INTEGER NOT NULL DEFAULT 1
		)`,
		`CREATE TABLE IF NOT EXISTS analytics_daily (date TEXT PRIMARY KEY, pv INTEGER NOT NULL DEFAULT 0, uv INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE IF NOT EXISTS analytics_uv_hashes (date TEXT NOT NULL, visitor_hash TEXT NOT NULL, PRIMARY KEY(date, visitor_hash))`,
		`CREATE TABLE IF NOT EXISTS provider_clicks_daily (
			date TEXT NOT NULL, provider_id INTEGER NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
			clicks INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(date, provider_id)
		)`,
		`CREATE TABLE IF NOT EXISTS admin_users (
			id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_providers_public_sort ON providers(is_published, category, sort_order, name)`,
		`CREATE INDEX IF NOT EXISTS idx_provider_categories_slug ON provider_categories(category_slug)`,
		`CREATE INDEX IF NOT EXISTS idx_clicks_date ON provider_clicks_daily(date)`,
	}
	for _, statement := range statements {
		if _, err := database.Exec(statement); err != nil {
			return fmt.Errorf(`run migration: %w`, err)
		}
	}
	if err := dropProviderCategoryCheck(database); err != nil {
		return fmt.Errorf(`migrate provider categories: %w`, err)
	}
	if err := ensureDefaultCategories(database); err != nil {
		return fmt.Errorf(`seed default categories: %w`, err)
	}
	if _, err := database.Exec(`INSERT OR IGNORE INTO provider_categories(provider_id,category_slug,sort_order) SELECT id,category,0 FROM providers WHERE category <> ''`); err != nil {
		return fmt.Errorf(`backfill provider categories: %w`, err)
	}
	return nil
}

func dropProviderCategoryCheck(database *sql.DB) error {
	var createSQL string
	if err := database.QueryRow(`SELECT sql FROM sqlite_master WHERE type='table' AND name='providers'`).Scan(&createSQL); err != nil {
		return err
	}
	if !strings.Contains(createSQL, `CHECK`) {
		return nil
	}
	if _, err := database.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		return err
	}
	defer func() { _, _ = database.Exec(`PRAGMA foreign_keys=ON`) }()

	tx, err := database.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	steps := []string{
		`CREATE TABLE providers_new (
			id INTEGER PRIMARY KEY AUTOINCREMENT, slug TEXT NOT NULL UNIQUE, name TEXT NOT NULL, category TEXT NOT NULL,
			badge_zh TEXT NOT NULL DEFAULT '', badge_en TEXT NOT NULL DEFAULT '', icon_text TEXT NOT NULL DEFAULT '', icon_url TEXT NOT NULL DEFAULT '',
			summary_zh TEXT NOT NULL DEFAULT '', summary_en TEXT NOT NULL DEFAULT '', login_tip_zh TEXT NOT NULL DEFAULT '', login_tip_en TEXT NOT NULL DEFAULT '',
			models_json TEXT NOT NULL DEFAULT '[]', quota_title_zh TEXT NOT NULL DEFAULT '', quota_title_en TEXT NOT NULL DEFAULT '',
			welcome_bonus_zh TEXT NOT NULL DEFAULT '', welcome_bonus_en TEXT NOT NULL DEFAULT '', footnote_zh TEXT NOT NULL DEFAULT '', footnote_en TEXT NOT NULL DEFAULT '',
			promo_code TEXT NOT NULL DEFAULT '', promo_note_zh TEXT NOT NULL DEFAULT '', promo_note_en TEXT NOT NULL DEFAULT '',
			target_url TEXT NOT NULL, cta_text_zh TEXT NOT NULL DEFAULT '', cta_text_en TEXT NOT NULL DEFAULT '', sort_order INTEGER NOT NULL DEFAULT 0,
			is_published INTEGER NOT NULL DEFAULT 1, click_count INTEGER NOT NULL DEFAULT 0, updated_at TEXT NOT NULL
		)`,
		`INSERT INTO providers_new(id,slug,name,category,badge_zh,badge_en,icon_text,icon_url,summary_zh,summary_en,login_tip_zh,login_tip_en,models_json,quota_title_zh,quota_title_en,welcome_bonus_zh,welcome_bonus_en,footnote_zh,footnote_en,promo_code,promo_note_zh,promo_note_en,target_url,cta_text_zh,cta_text_en,sort_order,is_published,click_count,updated_at)
		 SELECT id,slug,name,category,badge_zh,badge_en,icon_text,icon_url,summary_zh,summary_en,login_tip_zh,login_tip_en,models_json,quota_title_zh,quota_title_en,welcome_bonus_zh,welcome_bonus_en,footnote_zh,footnote_en,promo_code,promo_note_zh,promo_note_en,target_url,cta_text_zh,cta_text_en,sort_order,is_published,click_count,updated_at FROM providers`,
		`DROP TABLE providers`,
		`ALTER TABLE providers_new RENAME TO providers`,
		`CREATE INDEX IF NOT EXISTS idx_providers_public_sort ON providers(is_published, category, sort_order, name)`,
	}
	for _, stmt := range steps {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func ensureDefaultCategories(database *sql.DB) error {
	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM categories`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		defaults := []model.Category{
			{Slug: `free`, NameZH: `免费公益`, NameEN: `Community`, Tone: `green`, SortOrder: 10},
			{Slug: `paid`, NameZH: `付费`, NameEN: `Paid`, Tone: `blue`, SortOrder: 20},
		}
		for _, item := range defaults {
			if _, err := database.Exec(`INSERT OR IGNORE INTO categories(slug,name_zh,name_en,tone,sort_order) VALUES(?,?,?,?,?)`, item.Slug, item.NameZH, item.NameEN, item.Tone, item.SortOrder); err != nil {
				return err
			}
		}
	}
	rows, err := database.Query(`SELECT DISTINCT category FROM providers WHERE category <> ''`)
	if err != nil {
		return err
	}
	var extra []string
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			rows.Close()
			return err
		}
		extra = append(extra, slug)
	}
	rows.Close()
	for i, slug := range extra {
		if _, err := database.Exec(`INSERT OR IGNORE INTO categories(slug,name_zh,name_en,tone,sort_order) VALUES(?,?,?,?,?)`, slug, slug, slug, `blue`, 30+i*10); err != nil {
			return err
		}
	}
	return nil
}

func SeedIfEmpty(ctx context.Context, database *sql.DB, siteURL string) error {
	var existing int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM site_settings`).Scan(&existing); err != nil {
		return err
	}
	if existing != 0 {
		return nil
	}
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	settings := model.Settings{
		SiteNameZH: `AI公益站`, SiteNameEN: `AI Free Relay Directory`, SubtitleZH: `精选 AI 中转站福利导航`, SubtitleEN: `A curated directory of AI relay benefits`,
		Domain: siteURL, UpdatedDate: time.Now().Format(`2006-01-02`),
		GuideZH: `先明确使用场景：轻量对话与学习测试可优先从免费公益站入手，关注支持的模型列表、每日签到或体验额度是否满足需求；若用于代码开发、长文本处理或高频调用，建议再横向对比付费中转的并发限制、接口稳定性及按量计费单价，先小额试用确认可用再长期使用。`,
		GuideEN: `Start by matching a service to your workload: for casual testing or learning, community-run free relays are ideal—check supported models and daily check-in or trial quotas first. For coding workflows, long-context tasks, or production use, compare rate limits, uptime, and pay-as-you-go pricing, and test with a small balance before committing.`,
		DisclaimerZH: `本站仅作公开资源导航与信息整理，不直接运营具体中转站，也不对第三方站点的可用性、额度变更或服务质量作出担保。访问或充值前，请务必核对目标站点官方页面的最新条款与隐私政策，切勿提交不必要的个人敏感信息或核心业务机密。`,
		DisclaimerEN: `This directory only aggregates public information and does not operate the listed relay services. Availability, quotas, and policies are controlled by each provider. Always review official terms and privacy notices before signing up or topping up, and avoid sending sensitive personal or proprietary data.`,
		SourceNoteZH: `收录信息整理自各站点公开公告、文档说明及社区真实反馈，额度与活动策略可能随时调整，实际权益请以目标站点页面实时展示为准。`,
		SourceNoteEN: `Listings are compiled from public provider announcements, documentation, and community feedback. Quotas and promotions may change at any time—please verify live details on each provider's site before use.`,
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO site_settings(id,site_name_zh,site_name_en,subtitle_zh,subtitle_en,domain,updated_date,guide_zh,guide_en,disclaimer_zh,disclaimer_en,source_note_zh,source_note_en) VALUES(1,?,?,?,?,?,?,?,?,?,?,?,?)`,
		settings.SiteNameZH, settings.SiteNameEN, settings.SubtitleZH, settings.SubtitleEN, settings.Domain, settings.UpdatedDate, settings.GuideZH, settings.GuideEN, settings.DisclaimerZH, settings.DisclaimerEN, settings.SourceNoteZH, settings.SourceNoteEN)
	if err != nil {
		return err
	}
	providers := seedProviders(siteURL)
	for i := range providers {
		if err := insertProvider(ctx, tx, &providers[i]); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO provider_categories(provider_id,category_slug,sort_order) VALUES(?,?,0)`, providers[i].ID, providers[i].Category); err != nil {
			return err
		}
	}
	for index, faq := range seedFAQs() {
		_, err := tx.ExecContext(ctx, `INSERT INTO faqs(question_zh,question_en,answer_zh,answer_en,sort_order,is_published) VALUES(?,?,?,?,?,1)`, faq.QuestionZH, faq.QuestionEN, faq.AnswerZH, faq.AnswerEN, (index+1)*10)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func EnsureAdmin(ctx context.Context, database *sql.DB, username, password string) error {
	var count int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM admin_users`).Scan(&count); err != nil || count != 0 {
		return err
	}
	if password == `` {
		return fmt.Errorf(`ADMIN_INITIAL_PASSWORD is required to create the first administrator`)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = database.ExecContext(ctx, `INSERT INTO admin_users(username,password_hash,updated_at) VALUES(?,?,?)`, username, string(hash), time.Now().UTC().Format(time.RFC3339))
	return err
}

func CheckPassword(ctx context.Context, database *sql.DB, username, password string) bool {
	var hash string
	if err := database.QueryRowContext(ctx, `SELECT password_hash FROM admin_users WHERE username=?`, username).Scan(&hash); err != nil {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func ChangePassword(ctx context.Context, database *sql.DB, username, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = database.ExecContext(ctx, `UPDATE admin_users SET password_hash=?,updated_at=? WHERE username=?`, string(hash), time.Now().UTC().Format(time.RFC3339), username)
	return err
}

func seedProviders(siteURL string) []model.Provider {
	items := []model.Provider{
		{Slug: `spark-free`, Name: `星火公益站`, Category: `free`, BadgeZH: `公益体验`, BadgeEN: `Community`, IconText: `星`, SummaryZH: `面向日常体验的公益 AI 中转入口。`, SummaryEN: `A community relay for everyday AI experiments.`, LoginTipZH: `新账号登录后查看可用额度。`, LoginTipEN: `Sign in to view available quota.`, ModelsJSON: `["DeepSeek","GLM","Qwen"]`, QuotaTitleZH: `每日签到额度`, QuotaTitleEN: `Daily check-in quota`, WelcomeBonusZH: `新用户可查看站内活动福利。`, WelcomeBonusEN: `New users can check current welcome offers.`, FootnoteZH: `额度与模型可能随活动调整。`, FootnoteEN: `Quota and models may change with promotions.`, PromoCode: `DEMO-CODE`, PromoNoteZH: `请在管理后台替换为你的推广链接。`, PromoNoteEN: `Replace this demo link in the admin panel.`, CTATextZH: `前往站点`, CTATextEN: `Visit provider`},
		{Slug: `openai-hub`, Name: `OpenAI Hub`, Category: `paid`, BadgeZH: `按量付费`, BadgeEN: `Pay as you go`, IconText: `OH`, SummaryZH: `提供常用模型 API 的聚合调用服务。`, SummaryEN: `Aggregated API access to popular models.`, ModelsJSON: `["GPT-4o","GPT-4.1","o3"]`, QuotaTitleZH: `按模型计费`, QuotaTitleEN: `Model-based billing`, WelcomeBonusZH: `注册后按官方页面查看优惠。`, WelcomeBonusEN: `Check the official page for signup offers.`, FootnoteZH: `请先了解计费与退款规则。`, FootnoteEN: `Review billing and refund terms first.`, PromoCode: `DEMO-CODE`, PromoNoteZH: `请在管理后台替换为你的推广链接。`, PromoNoteEN: `Replace this demo link in the admin panel.`, CTATextZH: `查看服务`, CTATextEN: `View service`},
		{Slug: `deepseek-lab`, Name: `DeepSeek Lab`, Category: `free`, BadgeZH: `免费额度`, BadgeEN: `Free quota`, IconText: `深`, SummaryZH: `提供 DeepSeek 系列模型的体验额度。`, SummaryEN: `Trial access to DeepSeek family models.`, ModelsJSON: `["DeepSeek-V3","DeepSeek-R1"]`, QuotaTitleZH: `注册赠送体验额度`, QuotaTitleEN: `Signup trial quota`, WelcomeBonusZH: `活动额度以页面展示为准。`, WelcomeBonusEN: `Promotional quota is shown on the provider page.`, PromoCode: `DEMO-CODE`, PromoNoteZH: `请在管理后台替换为你的推广链接。`, PromoNoteEN: `Replace this demo link in the admin panel.`, CTATextZH: `领取体验`, CTATextEN: `Get started`},
		{Slug: `qwen-cloud`, Name: `Qwen Cloud`, Category: `paid`, BadgeZH: `稳定服务`, BadgeEN: `Pro service`, IconText: `Q`, SummaryZH: `面向开发者的模型 API 服务。`, SummaryEN: `Model API service for developers.`, ModelsJSON: `["Qwen-Max","Qwen-Plus","Qwen-Turbo"]`, QuotaTitleZH: `按量结算`, QuotaTitleEN: `Usage-based billing`, WelcomeBonusZH: `新用户权益请以官方说明为准。`, WelcomeBonusEN: `See official terms for new-user benefits.`, PromoCode: `DEMO-CODE`, PromoNoteZH: `请在管理后台替换为你的推广链接。`, PromoNoteEN: `Replace this demo link in the admin panel.`, CTATextZH: `了解详情`, CTATextEN: `Learn more`},
		{Slug: `glm-community`, Name: `GLM 社区站`, Category: `free`, BadgeZH: `公益共享`, BadgeEN: `Community`, IconText: `GL`, SummaryZH: `社区维护的国产模型体验服务。`, SummaryEN: `Community-run access to Chinese models.`, ModelsJSON: `["GLM-4-Flash","GLM-4-Plus"]`, QuotaTitleZH: `签到与活动额度`, QuotaTitleEN: `Check-in and event quota`, WelcomeBonusZH: `关注站内公告获取活动信息。`, WelcomeBonusEN: `Follow provider announcements for events.`, PromoCode: `DEMO-CODE`, PromoNoteZH: `请在管理后台替换为你的推广链接。`, PromoNoteEN: `Replace this demo link in the admin panel.`, CTATextZH: `进入体验`, CTATextEN: `Try it`},
		{Slug: `claude-gateway`, Name: `Claude Gateway`, Category: `paid`, BadgeZH: `按量付费`, BadgeEN: `Pay as you go`, IconText: `C`, SummaryZH: `聚合 Claude 模型的第三方 API 入口。`, SummaryEN: `Third-party API access to Claude models.`, ModelsJSON: `["Claude 3.5 Sonnet","Claude 3 Haiku"]`, QuotaTitleZH: `按模型计费`, QuotaTitleEN: `Model-based billing`, WelcomeBonusZH: `开通前请核对服务范围。`, WelcomeBonusEN: `Review service coverage before subscribing.`, PromoCode: `DEMO-CODE`, PromoNoteZH: `请在管理后台替换为你的推广链接。`, PromoNoteEN: `Replace this demo link in the admin panel.`, CTATextZH: `查看入口`, CTATextEN: `Open gateway`},
		{Slug: `moonshot-share`, Name: `Moonshot Share`, Category: `free`, BadgeZH: `免费体验`, BadgeEN: `Free trial`, IconText: `月`, SummaryZH: `适合轻量尝试的模型共享服务。`, SummaryEN: `Shared model access for lightweight trials.`, ModelsJSON: `["Moonshot-v1-8k","Moonshot-v1-32k"]`, QuotaTitleZH: `体验额度按规则重置`, QuotaTitleEN: `Trial quota resets by policy`, WelcomeBonusZH: `登录后查看最新额度。`, WelcomeBonusEN: `Sign in to see current quota.`, PromoCode: `DEMO-CODE`, PromoNoteZH: `请在管理后台替换为你的推广链接。`, PromoNoteEN: `Replace this demo link in the admin panel.`, CTATextZH: `立即体验`, CTATextEN: `Try now`},
		{Slug: `azure-models`, Name: `Azure Models`, Category: `paid`, BadgeZH: `开发者服务`, BadgeEN: `Developer`, IconText: `AZ`, SummaryZH: `适用于应用开发的云端模型接口。`, SummaryEN: `Cloud model endpoints for application development.`, ModelsJSON: `["GPT-4o","Embedding","Phi"]`, QuotaTitleZH: `云资源计费`, QuotaTitleEN: `Cloud resource billing`, WelcomeBonusZH: `需以云平台账户及条款为准。`, WelcomeBonusEN: `Subject to cloud account and service terms.`, PromoCode: `DEMO-CODE`, PromoNoteZH: `请在管理后台替换为你的推广链接。`, PromoNoteEN: `Replace this demo link in the admin panel.`, CTATextZH: `查看服务`, CTATextEN: `View service`},
		{Slug: `community-mix`, Name: `社区模型集`, Category: `free`, BadgeZH: `社区公益`, BadgeEN: `Community`, IconText: `AI`, SummaryZH: `汇集多种模型的公益体验导航。`, SummaryEN: `A community directory for trying multiple models.`, ModelsJSON: `["Llama","Qwen","DeepSeek"]`, QuotaTitleZH: `开放额度请查看公告`, QuotaTitleEN: `See announcements for quota`, WelcomeBonusZH: `各模型开放策略可能不同。`, WelcomeBonusEN: `Availability varies by model.`, PromoCode: `DEMO-CODE`, PromoNoteZH: `请在管理后台替换为你的推广链接。`, PromoNoteEN: `Replace this demo link in the admin panel.`, CTATextZH: `查看详情`, CTATextEN: `View details`},
		{Slug: `api-market`, Name: `API Market`, Category: `paid`, BadgeZH: `模型聚合`, BadgeEN: `Model API`, IconText: `AM`, SummaryZH: `一个账户管理多家模型 API 的入口。`, SummaryEN: `Manage APIs from multiple model providers in one account.`, ModelsJSON: `["GPT-4o","Claude","Gemini"]`, QuotaTitleZH: `依模型与用量计费`, QuotaTitleEN: `Billed by model and usage`, WelcomeBonusZH: `注册活动以服务商说明为准。`, WelcomeBonusEN: `Signup promotions follow provider terms.`, PromoCode: `DEMO-CODE`, PromoNoteZH: `请在管理后台替换为你的推广链接。`, PromoNoteEN: `Replace this demo link in the admin panel.`, CTATextZH: `前往查看`, CTATextEN: `Visit marketplace`},
	}
	for i := range items {
		items[i].SortOrder = (i + 1) * 10
		items[i].IsPublished = true
		items[i].TargetURL = siteURL + `/#demo-replace`
		items[i].UpdatedAt = time.Now().UTC()
	}
	return items
}

func seedFAQs() []model.FAQ {
	return []model.FAQ{
		{
			QuestionZH: `什么是 AI 中转站？公益站和官方 API 有什么区别？`,
			QuestionEN: `What is an AI relay, and how does it differ from official APIs?`,
			AnswerZH: `AI 中转站通常提供兼容 OpenAI 等主流格式的统一 API 入口，方便在同一客户端或开发工具里切换不同模型。免费公益站多由社区爱好者或服务商以体验额度形式提供，适合尝鲜与轻量使用；官方 API 或正规商业中转则更强调高并发、SLA 稳定性与明确计费规则。`,
			AnswerEN: `An AI relay provides a unified, OpenAI-compatible API endpoint so you can switch models in one client or IDE. Community free relays offer trial or check-in quotas for lightweight testing, whereas official APIs or commercial relays focus on higher concurrency, reliability, and clear billing guarantees.`,
		},
		{
			QuestionZH: `免费公益站的额度会长期稳定吗？`,
			QuestionEN: `Are free community relay quotas guaranteed to last?`,
			AnswerZH: `不一定。公益站的免费额度、每日签到规则、可调用模型和并发限制完全取决于站点的算力成本与运营策略，可能会随时调整或临时维护，建议把它当作辅助体验或备用入口。`,
			AnswerEN: `Not always. Free quotas, daily check-in rules, available models, and rate limits depend on each operator's compute budget and policies, and may change or undergo maintenance at any time. Treat them as trial or backup endpoints.`,
		},
		{
			QuestionZH: `使用第三方中转站时，账号与数据安全需要注意什么？`,
			QuestionEN: `What should I keep in mind regarding account and data security?`,
			AnswerZH: `建议遵循最小权限原则：注册时尽量使用独立密码（不要复用常用站点密码），在客户端调用时妥善保管自己的 API Key、不要公开到代码仓库，也避免通过公共或公益节点传输身份证号、银行卡、公司内部源码等高敏数据。`,
			AnswerEN: `Follow least-privilege habits: use a unique password when signing up, keep your API keys out of public repositories, and avoid sending sensitive personal records or confidential business data through third-party or community relays.`,
		},
		{
			QuestionZH: `免费公益站和付费中转应该如何搭配选择？`,
			QuestionEN: `How should I choose between free relays and paid services?`,
			AnswerZH: `日常简单问答、测试提示词或体验新模型，可以优先选免门槛或每日签到的公益站；如果用于 IDE 编程助手、自动化脚本或持续工作流，建议先小额充值测试付费站的延迟与稳定性，并对比模型倍率与退款规则。`,
			AnswerEN: `Use free or check-in relays for casual prompts, testing, and exploring new models. For IDE coding assistants, automation, or steady workloads, test a paid relay with a small balance first to verify latency, pricing multipliers, and refund terms.`,
		},
		{
			QuestionZH: `为什么有时会出现连接超时、限流或额度突然不可用？`,
			QuestionEN: `Why do timeouts, rate limits, or sudden quota changes happen?`,
			AnswerZH: `高峰期大量用户集中调用、上游接口波动、站点调整风控策略或推广活动到期，都可能导致报错或限流。遇到此类情况可先查看目标站点的公告与模型状态，或在目录中切换其他备选入口。`,
			AnswerEN: `Peak traffic, upstream provider hiccups, anti-abuse adjustments, or expiring promotions can all trigger timeouts or rate limits. Check the provider's status announcements first or switch to another option in the directory.`,
		},
		{
			QuestionZH: `本站收录的信息多久更新？如何核实最新优惠与推广码？`,
			QuestionEN: `How often is the directory updated, and how do I verify offers?`,
			AnswerZH: `本站会定期核对各站点的基础信息与活动状态，并在页面顶部标注最近更新日期。不过优惠活动与推广码规则由各服务商实时维护，点击卡片展开推广说明或跳转目标站点后，请以对方当前页面显示为准。`,
			AnswerEN: `Listings are reviewed periodically with the latest update date shown at the top of the page. Since promotions and referral terms are controlled by each provider in real time, verify the live details after visiting the provider's page.`,
		},
	}
}

func insertProvider(ctx context.Context, tx *sql.Tx, item *model.Provider) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO providers(slug,name,category,badge_zh,badge_en,icon_text,icon_url,summary_zh,summary_en,login_tip_zh,login_tip_en,models_json,quota_title_zh,quota_title_en,welcome_bonus_zh,welcome_bonus_en,footnote_zh,footnote_en,promo_code,promo_note_zh,promo_note_en,target_url,cta_text_zh,cta_text_en,sort_order,is_published,click_count,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		item.Slug, item.Name, item.Category, item.BadgeZH, item.BadgeEN, item.IconText, item.IconURL, item.SummaryZH, item.SummaryEN, item.LoginTipZH, item.LoginTipEN, item.ModelsJSON, item.QuotaTitleZH, item.QuotaTitleEN, item.WelcomeBonusZH, item.WelcomeBonusEN, item.FootnoteZH, item.FootnoteEN, item.PromoCode, item.PromoNoteZH, item.PromoNoteEN, item.TargetURL, item.CTATextZH, item.CTATextEN, item.SortOrder, boolInt(item.IsPublished), item.ClickCount, item.UpdatedAt.UTC().Format(time.RFC3339))
	if err != nil {
		return err
	}
	item.ID, err = result.LastInsertId()
	return err
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
