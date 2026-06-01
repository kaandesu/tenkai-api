package models

import "time"

type CompanyDoc struct {
	ID             int64       `json:"id,omitempty"              gorm:"column:id;primaryKey;autoIncrement"`
	UserID         int64       `json:"user_id,omitempty"         gorm:"column:user_id;not null"`
	CompanyID      int64       `json:"company_id,omitempty"      gorm:"column:company_id;not null"`
	UserName       string      `json:"user_name,omitempty"       gorm:"column:user_name;not null"`
	About          string      `json:"about,omitempty"           gorm:"column:about"`
	CompanyName    string      `json:"company_name,omitempty"    gorm:"column:company_name;not null"`
	CompanyIdea    string      `json:"company_idea,omitempty"    gorm:"column:company_idea"`
	Involvement    int         `json:"involvement,omitempty"     gorm:"column:involvement"`
	BrandVibe      string      `json:"brand_vibe,omitempty"      gorm:"column:brand_vibe"`
	SelectedColors StringArray `json:"selected_colors,omitempty" gorm:"column:selected_colors;type:text[]"`
	BrandingDoc    string      `json:"branding_doc,omitempty"    gorm:"column:branding_doc"`
	DesignDoc      string      `json:"design_doc,omitempty"      gorm:"column:design_doc"`
	PreferenceDoc  string      `json:"preference_doc,omitempty"  gorm:"column:preference_doc"`
	IdeaJSON       JSONB       `json:"idea_json,omitempty"       gorm:"column:idea_json;type:jsonb"`
	SetupStep      string      `json:"setup_step,omitempty"      gorm:"column:setup_step"`
	CreatedAt      time.Time   `json:"created_at,omitempty"      gorm:"column:created_at;autoCreateTime"`
	UpdatedAt      time.Time   `json:"updated_at,omitempty"      gorm:"column:updated_at;autoUpdateTime"`
}

func (CompanyDoc) TableName() string { return "company_docs" }
