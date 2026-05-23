package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type StringArray []string

func (s StringArray) Value() (driver.Value, error) {
	if s == nil {
		return nil, nil
	}
	elems := make([]string, len(s))
	for i, v := range s {
		elems[i] = `"` + strings.ReplaceAll(v, `"`, `\"`) + `"`
	}
	return "{" + strings.Join(elems, ",") + "}", nil
}

func (s *StringArray) Scan(value interface{}) error {
	if value == nil {
		*s = nil
		return nil
	}
	var str string
	switch v := value.(type) {
	case []byte:
		str = string(v)
	case string:
		str = v
	default:
		return fmt.Errorf("failed to scan StringArray: %v", value)
	}
	str = strings.TrimSpace(str)
	if str == "{}" {
		*s = StringArray{}
		return nil
	}
	if !strings.HasPrefix(str, "{") || !strings.HasSuffix(str, "}") {
		return fmt.Errorf("invalid postgres array: %s", str)
	}
	str = str[1 : len(str)-1]
	parts := strings.Split(str, ",")
	result := make(StringArray, len(parts))
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if strings.HasPrefix(p, `"`) && strings.HasSuffix(p, `"`) {
			p = p[1 : len(p)-1]
			p = strings.ReplaceAll(p, `\"`, `"`)
		}
		result[i] = p
	}
	*s = result
	return nil
}

type User struct {
	ID            int64     `json:"id,omitempty" gorm:"column:id;primaryKey;autoIncrement"`
	Email         string    `json:"email,omitempty" gorm:"column:email;uniqueIndex;not null"`
	Password      *string   `json:"password,omitempty" gorm:"column:password"`
	AuthProvider  string    `json:"auth_provider,omitempty" gorm:"column:auth_provider;default:custom"`
	Credits       int64     `json:"credits,omitempty" gorm:"column:credits;"`
	Role          string    `json:"role,omitempty" gorm:"column:role;"`
	RunBackground bool      `json:"run_background,omitempty" gorm:"column:run_background;"`
	Invested      bool      `json:"invested" gorm:"column:invested;default:false"`
	ReferredBy    *string   `json:"referred_by,omitempty" gorm:"column:referred_by"`
	HearAbout     *string   `json:"hear_about,omitempty" gorm:"column:hear_about"`
	CreatedAt     time.Time `json:"created_at,omitempty" gorm:"column:created_at;autoCreateTime"`
	UpdatedAt     time.Time `json:"updated_at,omitempty" gorm:"column:updated_at;autoUpdateTime"`
}

func (User) TableName() string { return "users" }

type JSONB json.RawMessage

func (j *JSONB) Scan(value interface{}) error {
	if value == nil {
		*j = nil
		return nil
	}

	b, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("failed to scan JSONB: %v", value)
	}

	*j = JSONB(b)
	return nil
}

func (j JSONB) Value() (driver.Value, error) {
	if j == nil {
		return []byte("null"), nil
	}
	return []byte(j), nil
}

func (j JSONB) MarshalJSON() ([]byte, error) {
	return json.RawMessage(j).MarshalJSON()
}

func (j *JSONB) UnmarshalJSON(data []byte) error {
	*j = JSONB(data)
	return nil
}

func (j JSONB) UnmarshalTo(v interface{}) error {
	if j == nil {
		return fmt.Errorf("JSONB is nil")
	}
	return json.Unmarshal(j, v)
}
