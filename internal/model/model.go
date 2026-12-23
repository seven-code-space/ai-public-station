package model

import "time"

type Settings struct {
	SiteNameZH   string `json:"site_name_zh"`
	SiteNameEN   string `json:"site_name_en"`
	SubtitleZH   string `json:"subtitle_zh"`
	SubtitleEN   string `json:"subtitle_en"`
	Domain       string `json:"domain"`
	UpdatedDate  string `json:"updated_date"`
	GuideZH      string `json:"guide_zh"`
	GuideEN      string `json:"guide_en"`
	DisclaimerZH string `json:"disclaimer_zh"`
	DisclaimerEN string `json:"disclaimer_en"`
	SourceNoteZH string `json:"source_note_zh"`
	SourceNoteEN string `json:"source_note_en"`
}

type Category struct {
	ID        int64  `json:"id"`
	Slug      string `json:"slug"`
	NameZH    string `json:"name_zh"`
	NameEN    string `json:"name_en"`
	Tone      string `json:"tone"`
	SortOrder int    `json:"sort_order"`
}

type Provider struct {
	ID             int64     `json:"id"`
	Slug           string    `json:"slug"`
	Name           string    `json:"name"`
	Category       string    `json:"category"`
	Categories     []string  `json:"categories,omitempty"`
	BadgeZH        string    `json:"badge_zh"`
	BadgeEN        string    `json:"badge_en"`
	IconText       string    `json:"icon_text"`
	IconURL        string    `json:"icon_url"`
	SummaryZH      string    `json:"summary_zh"`
	SummaryEN      string    `json:"summary_en"`
	LoginTipZH     string    `json:"login_tip_zh"`
	LoginTipEN     string    `json:"login_tip_en"`
	ModelsJSON     string    `json:"models_json"`
	QuotaTitleZH   string    `json:"quota_title_zh"`
	QuotaTitleEN   string    `json:"quota_title_en"`
	WelcomeBonusZH string    `json:"welcome_bonus_zh"`
	WelcomeBonusEN string    `json:"welcome_bonus_en"`
	FootnoteZH     string    `json:"footnote_zh"`
	FootnoteEN     string    `json:"footnote_en"`
	PromoCode      string    `json:"promo_code"`
	PromoNoteZH    string    `json:"promo_note_zh"`
	PromoNoteEN    string    `json:"promo_note_en"`
	TargetURL      string    `json:"target_url"`
	CTATextZH      string    `json:"cta_text_zh"`
	CTATextEN      string    `json:"cta_text_en"`
	SortOrder      int       `json:"sort_order"`
	IsPublished    bool      `json:"is_published"`
	ClickCount     int64     `json:"click_count"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type FAQ struct {
	ID          int64  `json:"id"`
	QuestionZH  string `json:"question_zh"`
	QuestionEN  string `json:"question_en"`
	AnswerZH    string `json:"answer_zh"`
	AnswerEN    string `json:"answer_en"`
	SortOrder   int    `json:"sort_order"`
	IsPublished bool   `json:"is_published"`
}

type DayStat struct {
	Date   string `json:"date"`
	PV     int64  `json:"pv"`
	UV     int64  `json:"uv"`
	Clicks int64  `json:"clicks"`
}

type DashboardStats struct {
	TodayPV       int64
	TotalPV       int64
	TodayUV       int64
	TotalUV       int64
	TodayClicks   int64
	PublishedSite int64
	Days          []DayStat
	TopProviders  []Provider
}

type ExportBundle struct {
	Settings   Settings   `json:"settings"`
	Categories []Category `json:"categories,omitempty"`
	Providers  []Provider `json:"providers"`
	FAQs       []FAQ      `json:"faqs"`
}
