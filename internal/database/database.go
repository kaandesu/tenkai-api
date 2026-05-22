package database

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/models"
	"log"
	"os"
	"strconv"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	ErrAlreadyHired        = errors.New("agent already hired for this company")
	ErrInsufficientCredits = errors.New("insufficient credits")
	ErrAgentNotAvailable   = errors.New("agent is not available in the marketplace")
	ErrAlreadyInvested     = errors.New("investment already claimed")
)

type Service struct {
	DB *gorm.DB
}

func New() *Service {
	dsn := os.Getenv("DB_URL")

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatal("failed to connect database: ", err)
	}

	return &Service{DB: db}
}

func (s *Service) CreateUser(user *models.User) error {
	return s.DB.Create(user).Error
}

func (s *Service) FindUserById(id string) (models.User, error) {
	userPtr := &models.User{}
	err := s.DB.First(userPtr, id).Error
	return *userPtr, err
}

func (s *Service) FindUserByEmail(email string) (models.User, error) {
	userPtr := &models.User{}
	err := s.DB.First(userPtr, "email = ?", email).Error
	return *userPtr, err
}

func (s *Service) GetAllUsers() ([]models.User, error) {
	var users []models.User
	err := s.DB.Find(&users).Error
	return users, err
}

func (s *Service) UpdateUser(user models.User) (models.User, error) {
	if err := s.DB.First(&user, user.ID).Error; err != nil {
		return user, err
	}
	return user, s.DB.Model(&user).Updates(&user).Error
}

func (s *Service) DeleteUser(user models.User) (models.User, error) {
	if err := s.DB.First(&user, user.ID).Error; err != nil {
		return user, err
	}
	return user, s.DB.Delete(&user).Error
}

func (s *Service) CreateAgent(agent *models.Agent) error {
	return s.DB.Create(agent).Error
}

func (s *Service) GetAgentsByUserID(userID int64) ([]models.Agent, error) {
	var agents []models.Agent
	err := s.DB.Where("user_id = ?", userID).Find(&agents).Error
	return agents, err
}

func (s *Service) GetAgentByID(id string, userID int64) (models.Agent, error) {
	var agent models.Agent
	err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&agent).Error
	return agent, err
}

func (s *Service) DeleteAgent(id string, userID int64) error {
	var agent models.Agent
	if err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&agent).Error; err != nil {
		return err
	}
	return s.DB.Delete(&agent).Error
}

func (s *Service) UpdateAgent(id string, userID int64, updates map[string]any) (models.Agent, error) {
	var agent models.Agent
	if err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&agent).Error; err != nil {
		return agent, err
	}
	err := s.DB.Model(&agent).Updates(updates).Error
	return agent, err
}

func (s *Service) CreateCompany(company *models.Company) error {
	return s.DB.Create(company).Error
}

func (s *Service) GetCompaniesByUserID(userID int64) ([]models.Company, error) {
	var companies []models.Company
	err := s.DB.Where("user_id = ?", userID).Find(&companies).Error
	return companies, err
}

func (s *Service) GetCompanyByID(id string, userID int64) (models.Company, error) {
	var company models.Company
	err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&company).Error
	return company, err
}

func (s *Service) UpdateCompany(id string, userID int64, updates map[string]any) (models.Company, error) {
	var company models.Company
	if err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&company).Error; err != nil {
		return company, err
	}
	err := s.DB.Model(&company).Updates(updates).Error
	return company, err
}

func (s *Service) DeleteCompany(id string, userID int64) error {
	var company models.Company
	if err := s.DB.Where("id = ? AND user_id = ?", id, userID).First(&company).Error; err != nil {
		return err
	}
	return s.DB.Delete(&company).Error
}

func (s *Service) SeedCompanyAgents(companyID, userID int64, cfg *config.AgentsConfig) error {
	for _, id := range cfg.Seed {
		a := cfg.FindAgentByID(id)
		if a == nil {
			continue
		}
		agent := models.CompanyAgent{
			UserID:    userID,
			CompanyID: companyID,
			Name:      a.Name,
			Title:     a.Title,
			Status:    a.Status,
		}
		if err := s.DB.Create(&agent).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) GetCompanyAgentsByCompanyID(companyID string, userID int64) ([]models.CompanyAgent, error) {
	var agents []models.CompanyAgent
	err := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID).Find(&agents).Error
	return agents, err
}

func (s *Service) GetCompanyAgentByID(agentID string, companyID string, userID int64) (models.CompanyAgent, error) {
	var agent models.CompanyAgent
	err := s.DB.Where("id = ? AND company_id = ? AND user_id = ?", agentID, companyID, userID).First(&agent).Error
	return agent, err
}

func (s *Service) UpdateCompanyAgentStatus(agentID string, companyID string, userID int64, status string) error {
	result := s.DB.Model(&models.CompanyAgent{}).
		Where("id = ? AND company_id = ? AND user_id = ?", agentID, companyID, userID).
		Update("status", status)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *Service) CreateAgentTask(task *models.AgentTask) error {
	return s.DB.Create(task).Error
}

func (s *Service) GetAgentTasks(agentID string, userID int64) ([]models.AgentTask, error) {
	var tasks []models.AgentTask
	err := s.DB.Where("agent_id = ? AND user_id = ?", agentID, userID).Find(&tasks).Error
	return tasks, err
}

func (s *Service) CreateCompanyDoc(doc *models.CompanyDoc) error {
	return s.DB.Create(doc).Error
}

func (s *Service) GetCompanyDoc(companyID string, userID int64) (models.CompanyDoc, error) {
	var doc models.CompanyDoc
	err := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID).First(&doc).Error
	return doc, err
}

func (s *Service) UpdateCompanyDocField(companyID string, userID int64, field string, value string) error {
	result := s.DB.Model(&models.CompanyDoc{}).
		Where("company_id = ? AND user_id = ?", companyID, userID).
		Update(field, value)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *Service) CreateLandingPage(lp *models.LandingPage) error {
	return s.DB.Create(lp).Error
}

func (s *Service) GetLatestLandingPageByCompany(companyID string, userID int64) (models.LandingPage, error) {
	var lp models.LandingPage
	err := s.DB.Where("company_id = ? AND user_id = ? AND status = 'completed'", companyID, userID).
		Order("created_at DESC").
		First(&lp).Error
	return lp, err
}

func (s *Service) GetLatestPublishedLandingPage(companyID string, userID int64) (models.LandingPage, error) {
	var lp models.LandingPage
	err := s.DB.Where("company_id = ? AND user_id = ? AND published = true", companyID, userID).
		Order("published_at DESC").
		First(&lp).Error
	return lp, err
}

func (s *Service) CountSocialMediaPostsByCompany(companyID string, userID int64) (int64, error) {
	var count int64
	err := s.DB.Model(&models.SocialMediaPost{}).
		Where("company_id = ? AND user_id = ? AND status = 'completed'", companyID, userID).
		Count(&count).Error
	return count, err
}

func (s *Service) CountLandingPagesByCompany(companyID string, userID int64) (int64, error) {
	var count int64
	err := s.DB.Model(&models.LandingPage{}).
		Where("company_id = ? AND user_id = ? AND status = 'completed'", companyID, userID).
		Count(&count).Error
	return count, err
}

func (s *Service) CountWaitingListByCompany(companyID string, userID int64) (int64, error) {
	var count int64
	err := s.DB.Model(&models.WaitingListEntry{}).
		Where("company_id = ? AND user_id = ?", companyID, userID).
		Count(&count).Error
	return count, err
}

func (s *Service) GetLandingPagesByCompany(companyID string, userID int64) ([]models.LandingPageEntry, error) {
	var entries []models.LandingPageEntry
	err := s.DB.Model(&models.LandingPage{}).
		Select("id, created_at, html, status, published, slug, published_at").
		Where("company_id = ? AND user_id = ? AND status != 'failed'", companyID, userID).
		Order("created_at DESC").
		Find(&entries).Error
	return entries, err
}

func (s *Service) FinalizeLandingPage(id int64, html, status string) error {
	return s.DB.Model(&models.LandingPage{}).
		Where("id = ?", id).
		Updates(map[string]any{"html": html, "status": status}).Error
}

func (s *Service) GetLandingPageBySlug(slug string) (models.LandingPage, error) {
	var lp models.LandingPage
	err := s.DB.Where("slug = ?", slug).First(&lp).Error
	return lp, err
}

func (s *Service) SetLandingPagePublished(pageID string, companyID string, userID int64, published bool) error {
	updates := map[string]any{"published": published, "published_at": nil}
	if published {
		now := time.Now()
		updates["published_at"] = now
	}
	result := s.DB.Model(&models.LandingPage{}).
		Where("id = ? AND company_id = ? AND user_id = ?", pageID, companyID, userID).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *Service) GetLandingPageByID(pageID string, companyID string, userID int64) (models.LandingPage, error) {
	var lp models.LandingPage
	err := s.DB.Where("id = ? AND company_id = ? AND user_id = ?", pageID, companyID, userID).First(&lp).Error
	return lp, err
}

func (s *Service) GetCompanyByIDPublic(id int64) (models.Company, error) {
	var company models.Company
	err := s.DB.First(&company, id).Error
	return company, err
}

func (s *Service) CreateWaitingListEntry(entry *models.WaitingListEntry) error {
	return s.DB.Create(entry).Error
}

func (s *Service) GetWaitingListByCompany(companyID string, userID int64) ([]models.WaitingListEntry, error) {
	var entries []models.WaitingListEntry
	err := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID).
		Order("created_at DESC").
		Find(&entries).Error
	return entries, err
}

func (s *Service) CreateKampaiWaitingListEntry(entry *models.KampaiWaitingListEntry) error {
	return s.DB.Create(entry).Error
}

func (s *Service) GetKampaiWaitingList() ([]models.KampaiWaitingListEntry, error) {
	var entries []models.KampaiWaitingListEntry
	err := s.DB.Select("*").
		Order("created_at DESC").
		Find(&entries).Error
	return entries, err
}

func (s *Service) GetAgentPlan(companyID string, userID int64, planType string) (models.AgentPlan, error) {
	var plan models.AgentPlan
	err := s.DB.Where("company_id = ? AND user_id = ? AND type = ?", companyID, userID, planType).First(&plan).Error
	return plan, err
}

func (s *Service) CreateAgentPlan(plan *models.AgentPlan) error {
	return s.DB.Create(plan).Error
}

func (s *Service) CreateSocialMediaPost(post *models.SocialMediaPost) error {
	return s.DB.Create(post).Error
}

func (s *Service) FinalizeSocialMediaPost(id int64, title, caption, imagePrompt, imageURL, imageBase64, status string) error {
	return s.DB.Model(&models.SocialMediaPost{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"title":        title,
			"caption":      caption,
			"image_prompt": imagePrompt,
			"image_url":    imageURL,
			"image_base64": imageBase64,
			"status":       status,
		}).Error
}

func (s *Service) GetSocialMediaPostsByPlatform(companyID string, userID int64, platform string) ([]models.SocialMediaPost, error) {
	var posts []models.SocialMediaPost
	err := s.DB.Where("company_id = ? AND user_id = ? AND platform = ? AND status != 'failed'", companyID, userID, platform).
		Order("created_at DESC").
		Find(&posts).Error
	return posts, err
}

func (s *Service) GetSocialMediaPostsByCompany(companyID string, userID int64) ([]models.SocialMediaPost, error) {
	var posts []models.SocialMediaPost
	err := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID).
		Order("created_at DESC").
		Find(&posts).Error
	return posts, err
}

func (s *Service) GetSocialMediaPostByID(postID, companyID string, userID int64) (models.SocialMediaPost, error) {
	var post models.SocialMediaPost
	err := s.DB.Where("id = ? AND company_id = ? AND user_id = ?", postID, companyID, userID).First(&post).Error
	return post, err
}

func (s *Service) SetTweetID(postID int64, tweetID string, postedAt time.Time) error {
	return s.DB.Model(&models.SocialMediaPost{}).
		Where("id = ?", postID).
		Updates(map[string]any{
			"tweet_id":  tweetID,
			"posted_at": postedAt,
		}).Error
}

func (s *Service) CountTwitterPostsByCompany(companyID string, userID int64) (int64, error) {
	var count int64
	err := s.DB.Model(&models.SocialMediaPost{}).
		Where("company_id = ? AND user_id = ? AND platform = ?", companyID, userID, "twitter").
		Count(&count).Error
	return count, err
}

func (s *Service) GetTwitterPostsByCompany(companyID string, userID int64) ([]models.SocialMediaPost, error) {
	var posts []models.SocialMediaPost
	err := s.DB.Where("company_id = ? AND user_id = ? AND platform = ?", companyID, userID, "twitter").
		Order("created_at DESC").
		Find(&posts).Error
	return posts, err
}

func (s *Service) GetTwitterPostByID(postID, companyID string, userID int64) (models.SocialMediaPost, error) {
	var post models.SocialMediaPost
	err := s.DB.Where("id = ? AND company_id = ? AND user_id = ? AND platform = ?", postID, companyID, userID, "twitter").First(&post).Error
	return post, err
}

func (s *Service) GetLatestAgentPrompt(promptType string) (models.AgentPrompt, error) {
	var prompt models.AgentPrompt
	err := s.DB.Where("type = ?", promptType).Order("created_at DESC").First(&prompt).Error
	return prompt, err
}

func (s *Service) CreateAgentPrompt(prompt *models.AgentPrompt) error {
	return s.DB.Create(prompt).Error
}

// --- Scheduled Jobs ---

func (s *Service) CreateScheduledJob(job *models.ScheduledJob) error {
	return s.DB.Create(job).Error
}

func (s *Service) GetScheduledJobByID(id int64) (models.ScheduledJob, error) {
	var job models.ScheduledJob
	err := s.DB.First(&job, id).Error
	return job, err
}

func (s *Service) GetScheduledJobsByCompany(companyID string, userID int64) ([]models.ScheduledJob, error) {
	var jobs []models.ScheduledJob
	err := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID).Find(&jobs).Error
	return jobs, err
}

func (s *Service) UpdateScheduledJob(id int64, updates map[string]any) error {
	return s.DB.Model(&models.ScheduledJob{}).Where("id = ?", id).Updates(updates).Error
}

func (s *Service) DeleteScheduledJob(id int64, userID int64) error {
	return s.DB.Where("id = ? AND user_id = ?", id, userID).Delete(&models.ScheduledJob{}).Error
}

func (s *Service) GetDueJobs(window time.Duration) ([]models.ScheduledJob, error) {
	var jobs []models.ScheduledJob
	cutoff := time.Now().Add(window)
	err := s.DB.Where("status = ? AND next_run_at <= ?", "active", cutoff).Find(&jobs).Error
	return jobs, err
}

func (s *Service) MarkJobRun(id int64, lastStatus string, nextRunAt time.Time) error {
	now := time.Now()
	return s.DB.Model(&models.ScheduledJob{}).Where("id = ?", id).
		Updates(map[string]any{
			"last_run_at": now,
			"last_status": lastStatus,
			"next_run_at": nextRunAt,
			"updated_at":  now,
		}).Error
}

func (s *Service) DeductUserCredits(userID int64, amount int) error {
	result := s.DB.Model(&models.User{}).
		Where("id = ? AND credits >= ?", userID, amount).
		UpdateColumn("credits", gorm.Expr("credits - ?", amount))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *Service) ClaimInvestment(userID int64) error {
	result := s.DB.Model(&models.User{}).
		Where("id = ? AND invested = FALSE", userID).
		Updates(map[string]any{
			"invested": true,
			"credits":  gorm.Expr("credits + ?", 500),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAlreadyInvested
	}
	return nil
}

func (s *Service) CreateAgentAction(action *models.AgentAction) error {
	return s.DB.Create(action).Error
}

func (s *Service) GetAllAgentActions(userID int64) ([]models.AgentAction, error) {
	var actions []models.AgentAction
	err := s.DB.
		Joins("JOIN company_agents ON company_agents.id = agent_actions.agent_id").
		Joins("JOIN companies ON companies.id = company_agents.company_id").
		Where("companies.user_id = ?", userID).
		Order("agent_actions.created_at DESC").
		Find(&actions).Error
	return actions, err
}

func (s *Service) GetAgentActionsPaginated(userID int64, start, end int) ([]models.AgentAction, error) {
	var actions []models.AgentAction
	limit := end - start
	if limit <= 0 {
		return actions, nil
	}
	err := s.DB.
		Joins("JOIN company_agents ON company_agents.id = agent_actions.agent_id").
		Joins("JOIN companies ON companies.id = company_agents.company_id").
		Where("companies.user_id = ?", userID).
		Order("agent_actions.created_at DESC").
		Offset(start).Limit(limit).
		Find(&actions).Error
	return actions, err
}

type CompanyCreditSummary struct {
	CompanyID    int64  `json:"company_id"`
	CompanyName  string `json:"company_name"`
	TotalCredits int64  `json:"total_credits"`
}

func (s *Service) GetCreditSpendByUserID(userID int64) ([]CompanyCreditSummary, error) {
	var results []CompanyCreditSummary
	err := s.DB.
		Model(&models.AgentAction{}).
		Select("companies.id AS company_id, companies.name AS company_name, SUM(agent_actions.credit_cost) AS total_credits").
		Joins("JOIN company_agents ON company_agents.id = agent_actions.agent_id").
		Joins("JOIN companies ON companies.id = company_agents.company_id").
		Where("companies.user_id = ?", userID).
		Group("companies.id, companies.name").
		Order("total_credits DESC").
		Scan(&results).Error
	return results, err
}

// --- Chat Messages ---

func (s *Service) SaveChatMessage(msg *models.ChatMessage) error {
	return s.DB.Create(msg).Error
}

func (s *Service) GetRecentChatMessages(userID, companyID int64, limit int) ([]models.ChatMessage, error) {
	var messages []models.ChatMessage
	err := s.DB.
		Where("user_id = ? AND company_id = ?", userID, companyID).
		Order("created_at DESC").
		Limit(limit).
		Find(&messages).Error
	if err != nil {
		return nil, err
	}
	// Reverse so oldest first
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
	return messages, nil
}

func (s *Service) TrimChatMessages(userID, companyID int64, keepN int) error {
	// Delete all but the most recent keepN messages
	return s.DB.Exec(`
		DELETE FROM chat_messages
		WHERE user_id = ? AND company_id = ? AND id NOT IN (
			SELECT id FROM chat_messages
			WHERE user_id = ? AND company_id = ?
			ORDER BY created_at DESC
			LIMIT ?
		)`, userID, companyID, userID, companyID, keepN).Error
}

func (s *Service) UpsertTopUpRequest(req *models.TopUpRequest) error {
	return s.DB.Exec(`
		INSERT INTO top_up_requests (user_id, amount, created_at, updated_at)
		VALUES (?, ?, NOW(), NOW())
		ON CONFLICT (user_id) DO UPDATE SET amount = EXCLUDED.amount, updated_at = NOW()
	`, req.UserID, req.Amount).Error
}

func (s *Service) GetAgentActionsByCompany(companyID string, userID int64, limit int) ([]models.AgentAction, error) {
	var actions []models.AgentAction
	err := s.DB.
		Joins("JOIN company_agents ON company_agents.id = agent_actions.agent_id").
		Where("company_agents.company_id = ? AND company_agents.user_id = ?", companyID, userID).
		Order("agent_actions.created_at DESC").
		Limit(limit).
		Find(&actions).Error
	return actions, err
}

// --- Admin ---

func (s *Service) GetAllUsersPaginated(page, pageSize int, search string) ([]models.User, int64, error) {
	var users []models.User
	var total int64
	offset := (page - 1) * pageSize
	q := s.DB.Model(&models.User{})
	if search != "" {
		q = q.Where("email ILIKE ?", "%"+search+"%")
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&users).Error
	return users, total, err
}

func (s *Service) GetAllCompaniesPaginated(page, pageSize int, search string) ([]models.Company, int64, error) {
	var companies []models.Company
	var total int64
	offset := (page - 1) * pageSize
	q := s.DB.Model(&models.Company{})
	if search != "" {
		q = q.Where("name ILIKE ?", "%"+search+"%")
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&companies).Error
	return companies, total, err
}

func (s *Service) AdminUpdateUser(userID int64, updates map[string]any) (models.User, error) {
	var user models.User
	if err := s.DB.First(&user, userID).Error; err != nil {
		return user, err
	}
	err := s.DB.Model(&user).Updates(updates).Error
	return user, err
}

func (s *Service) AdminDeleteUser(userID int64) error {
	return s.DB.Delete(&models.User{}, userID).Error
}

func (s *Service) GetConfig(key string) (string, error) {
	var cfg models.AdminConfiguration
	err := s.DB.Where("key = ?", key).First(&cfg).Error
	if err != nil {
		return "", err
	}
	return cfg.Value, nil
}

func (s *Service) SetConfig(key string, value string) error {
	cfg := models.AdminConfiguration{Key: key, Value: value}
	return s.DB.Save(&cfg).Error
}

func (s *Service) GetAllConfig() ([]models.AdminConfiguration, error) {
	var configs []models.AdminConfiguration
	err := s.DB.Order("key ASC").Find(&configs).Error
	return configs, err
}

func (s *Service) GetLandingPagesByUserID(userID int64) ([]models.LandingPage, error) {
	var pages []models.LandingPage
	err := s.DB.Where("user_id = ?", userID).Order("created_at DESC").Find(&pages).Error
	return pages, err
}

func (s *Service) GetSocialMediaPostsByUserID(userID int64) ([]models.SocialMediaPost, error) {
	var posts []models.SocialMediaPost
	err := s.DB.Where("user_id = ?", userID).Order("created_at DESC").Find(&posts).Error
	return posts, err
}

func (s *Service) GetWaitingListCountByUserID(userID int64) (int64, error) {
	var count int64
	err := s.DB.Model(&models.WaitingListEntry{}).Where("user_id = ?", userID).Count(&count).Error
	return count, err
}

func (s *Service) GetUniqueWaitingListEmailCount() (int64, error) {
	var count int64
	err := s.DB.Model(&models.WaitingListEntry{}).Distinct("email").Count(&count).Error
	return count, err
}

type TopUpRequestWithEmail struct {
	UserID    int64     `json:"user_id"`
	Email     string    `json:"email"`
	Amount    float64   `json:"amount"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Service) GetAllTopUpRequests() ([]TopUpRequestWithEmail, error) {
	var results []TopUpRequestWithEmail
	err := s.DB.
		Model(&models.TopUpRequest{}).
		Select("top_up_requests.user_id, users.email, top_up_requests.amount, top_up_requests.updated_at").
		Joins("JOIN users ON users.id = top_up_requests.user_id").
		Order("top_up_requests.updated_at DESC").
		Scan(&results).Error
	return results, err
}

type AdminStats struct {
	TotalUsers                int64 `json:"total_users"`
	TotalCompanies            int64 `json:"total_companies"`
	TotalLandingPages         int64 `json:"total_landing_pages"`
	UniqueWaitlistEmails      int64 `json:"unique_waitlist_emails"`
	TotalCreditsInCirculation int64 `json:"total_credits_in_circulation"`
	PendingTopUpRequests      int64 `json:"pending_top_up_requests"`
}

// --- Marketplace ---

type MarketplaceAgentResponse struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Title        string               `json:"title"`
	Role         string               `json:"role"`
	Department   string               `json:"department"`
	Tier         string               `json:"tier"`
	Metrics      config.MetricsConfig `json:"metrics"`
	HireCost     int                  `json:"hire_cost"`
	CostPerRun   int                  `json:"cost_per_run"`
	Image        string               `json:"image"`
	PanelImage   string               `json:"panel_image"`
	About        string               `json:"about"`
	Capabilities []string             `json:"capabilities"`
	Available    bool                 `json:"available"`
	Visible      bool                 `json:"visible"`
}

func (s *Service) GetMarketplaceAgents(agentCfg *config.AgentsConfig) ([]MarketplaceAgentResponse, error) {
	var dbAgents []models.MarketplaceAgent
	if err := s.DB.Find(&dbAgents).Error; err != nil {
		return nil, err
	}
	type dbState struct{ available, visible bool }
	stateMap := make(map[string]dbState)
	for _, a := range dbAgents {
		stateMap[a.ID] = dbState{a.Available, a.Visible}
	}
	var result []MarketplaceAgentResponse
	for _, a := range agentCfg.Agents {
		st := stateMap[a.ID]
		result = append(result, MarketplaceAgentResponse{
			ID:           a.ID,
			Name:         a.Name,
			Title:        a.Title,
			Role:         a.Marketplace.Role,
			Department:   a.Marketplace.Department,
			Tier:         a.Marketplace.Tier,
			Metrics:      a.Marketplace.Metrics,
			HireCost:     a.HireCost,
			CostPerRun:   a.Cost,
			Image:        a.Marketplace.Image,
			PanelImage:   a.Marketplace.PanelImage,
			About:        a.Marketplace.About,
			Capabilities: a.Marketplace.Capabilities,
			Available:    st.available,
			Visible:      st.visible,
		})
	}
	return result, nil
}


// ToggleMarketplaceField flips the boolean value of "available" or "visible"
// for the given agent. field must be one of "availability" or "visibility".
func (s *Service) ToggleMarketplaceField(id string, field string) error {
	var col string
	switch field {
	case "availability":
		col = "available"
	case "visibility":
		col = "visible"
	default:
		return errors.New("invalid field: must be 'availability' or 'visibility'")
	}
	result := s.DB.Exec(
		fmt.Sprintf("UPDATE marketplace_agents SET %s = NOT %s, updated_at = NOW() WHERE id = ?", col, col),
		id,
	)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *Service) HireAgent(userID, companyID int64, a *config.AgentConfig) (*models.CompanyAgent, error) {
	// Guard 1: agent must exist in marketplace, be visible, and be available to hire.
	var mAgent models.MarketplaceAgent
	if err := s.DB.First(&mAgent, "id = ?", a.ID).Error; err != nil {
		return nil, ErrAgentNotAvailable
	}
	if !mAgent.Visible || !mAgent.Available {
		return nil, ErrAgentNotAvailable
	}

	// Guard 2: agent must not already be on this company's team.
	var count int64
	s.DB.Model(&models.CompanyAgent{}).
		Where("user_id = ? AND company_id = ? AND name = ?", userID, companyID, a.Name).
		Count(&count)
	if count > 0 {
		return nil, ErrAlreadyHired
	}

	// Guard 3: deduct hire cost atomically.
	if a.HireCost > 0 {
		if err := s.DeductUserCredits(userID, a.HireCost); err != nil {
			return nil, ErrInsufficientCredits
		}
	}

	agent := &models.CompanyAgent{
		UserID:    userID,
		CompanyID: companyID,
		Name:      a.Name,
		Title:     a.Title,
		Status:    a.Status,
	}
	if err := s.DB.Create(agent).Error; err != nil {
		return nil, err
	}
	return agent, nil
}

func (s *Service) GetAdminStats() (AdminStats, error) {
	var stats AdminStats
	if err := s.DB.Model(&models.User{}).Count(&stats.TotalUsers).Error; err != nil {
		return stats, err
	}
	if err := s.DB.Model(&models.Company{}).Count(&stats.TotalCompanies).Error; err != nil {
		return stats, err
	}
	if err := s.DB.Model(&models.LandingPage{}).Where("status = 'completed'").Count(&stats.TotalLandingPages).Error; err != nil {
		return stats, err
	}
	if err := s.DB.Model(&models.WaitingListEntry{}).Distinct("email").Count(&stats.UniqueWaitlistEmails).Error; err != nil {
		return stats, err
	}
	if err := s.DB.Model(&models.User{}).Select("COALESCE(SUM(credits), 0)").Scan(&stats.TotalCreditsInCirculation).Error; err != nil {
		return stats, err
	}
	if err := s.DB.Model(&models.TopUpRequest{}).Count(&stats.PendingTopUpRequests).Error; err != nil {
		return stats, err
	}
	return stats, nil
}

func (s *Service) GetOrCreateReferral(userID int64) (*models.Referral, error) {
	var referral models.Referral
	err := s.DB.Where("user_id = ?", userID).First(&referral).Error
	if err == nil {
		return &referral, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("failed to generate referral id: %w", err)
	}
	referral = models.Referral{
		ID:     hex.EncodeToString(b),
		UserID: userID,
	}
	if err := s.DB.Create(&referral).Error; err != nil {
		return nil, err
	}
	return &referral, nil
}

func (s *Service) GetReferralByID(id string) (*models.Referral, error) {
	var referral models.Referral
	err := s.DB.Where("id = ?", id).First(&referral).Error
	if err != nil {
		return nil, err
	}
	return &referral, nil
}

func (s *Service) ClaimReferral(referralID string, newUserID int64, referrerCredits int, signupCredits int) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var referral models.Referral
		if err := tx.Where("id = ?", referralID).First(&referral).Error; err != nil {
			return err
		}
		// Self-referral guard
		if referral.UserID == newUserID {
			return nil
		}

		// Award credits to new user and mark as referred (only if not already referred)
		result := tx.Model(&models.User{}).
			Where("id = ? AND referred_by IS NULL", newUserID).
			Updates(map[string]any{
				"referred_by": referralID,
				"credits":     gorm.Expr("credits + ?", signupCredits),
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			// Already claimed — skip silently
			return nil
		}

		// Award credits to referrer
		if err := tx.Model(&models.User{}).
			Where("id = ?", referral.UserID).
			UpdateColumn("credits", gorm.Expr("credits + ?", referrerCredits)).Error; err != nil {
			return err
		}

		// Increment uses_count
		return tx.Model(&models.Referral{}).
			Where("id = ?", referralID).
			Updates(map[string]any{
				"uses_count": gorm.Expr("uses_count + 1"),
				"updated_at": time.Now(),
			}).Error
	})
}

func (s *Service) GetReferralConfig() (referrerCredits int, signupCredits int, err error) {
	referrerCredits = 50
	signupCredits = 50
	if raw, e := s.GetConfig("referral_referrer_credits"); e == nil {
		if v, e := strconv.Atoi(raw); e == nil {
			referrerCredits = v
		}
	}
	if raw, e := s.GetConfig("referral_signup_credits"); e == nil {
		if v, e := strconv.Atoi(raw); e == nil {
			signupCredits = v
		}
	}
	return referrerCredits, signupCredits, nil
}

func (s *Service) UpdateReferralConfig(referrerCredits int, signupCredits int) error {
	if err := s.SetConfig("referral_referrer_credits", strconv.Itoa(referrerCredits)); err != nil {
		return err
	}
	return s.SetConfig("referral_signup_credits", strconv.Itoa(signupCredits))
}

// --- Next Features ---

func (s *Service) CreateCompanyNextFeature(entry *models.CompanyNextFeature) error {
	return s.DB.Create(entry).Error
}

func (s *Service) GetNextFeaturesByCompanyID(companyID int64) ([]models.CompanyNextFeature, error) {
	var entries []models.CompanyNextFeature
	err := s.DB.Where("company_id = ?", companyID).Order("created_at DESC").Find(&entries).Error
	return entries, err
}

type HearAboutCount struct {
	HearAbout string `json:"hear_about"`
	Count     int64  `json:"count"`
}

func (s *Service) GetHearAboutStats() ([]HearAboutCount, error) {
	var results []HearAboutCount
	err := s.DB.Model(&models.User{}).
		Select("hear_about, COUNT(*) as count").
		Where("hear_about IS NOT NULL AND hear_about != ''").
		Group("hear_about").
		Order("count DESC").
		Scan(&results).Error
	return results, err
}

type NextFeatureCount struct {
	Feature string `json:"feature"`
	Count   int64  `json:"count"`
}

func (s *Service) GetNextFeaturesStats() ([]NextFeatureCount, error) {
	var results []NextFeatureCount
	err := s.DB.Raw(`
		SELECT unnest(features) AS feature, COUNT(*) AS count
		FROM company_next_features
		GROUP BY feature
		ORDER BY count DESC
	`).Scan(&results).Error
	return results, err
}

func (s *Service) GetAllNextFeatures(page, pageSize int) ([]models.CompanyNextFeature, int64, error) {
	var entries []models.CompanyNextFeature
	var total int64
	s.DB.Model(&models.CompanyNextFeature{}).Count(&total)
	err := s.DB.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&entries).Error
	return entries, total, err
}

func (s *Service) FindCompanyBySlug(slug string) (models.Company, error) {
	var company models.Company
	err := s.DB.Where("slug = ?", slug).First(&company).Error
	return company, err
}

func (s *Service) CreateBuildTask(task *models.BuildTask) error {
	return s.DB.Create(task).Error
}

func (s *Service) GetLatestBuildTask(companySlug string) (models.BuildTask, error) {
	var task models.BuildTask
	err := s.DB.Where("company_slug = ?", companySlug).
		Order("created_at DESC").
		First(&task).Error
	return task, err
}

func (s *Service) GetBuildHistory(companySlug string) ([]models.BuildTask, error) {
	var tasks []models.BuildTask
	err := s.DB.Where("company_slug = ?", companySlug).
		Order("created_at DESC").
		Find(&tasks).Error
	return tasks, err
}

func (s *Service) GetLastCompletedBuildTask(companySlug string) (models.BuildTask, error) {
	var task models.BuildTask
	err := s.DB.Where("company_slug = ? AND status = 'completed'", companySlug).
		Order("created_at DESC").
		First(&task).Error
	return task, err
}

func (s *Service) HasActiveBuildTask(companySlug string) (bool, error) {
	var count int64
	err := s.DB.Model(&models.BuildTask{}).
		Where("company_slug = ? AND status IN ('queued','in_progress')", companySlug).
		Count(&count).Error
	return count > 0, err
}

func (s *Service) UpdateBuildTask(task *models.BuildTask) error {
	return s.DB.Save(task).Error
}

func (s *Service) ClaimBuildTask(workerID string) (*models.BuildTask, error) {
	var task models.BuildTask
	err := s.DB.Raw(`
		UPDATE build_tasks
		SET status = 'in_progress',
		    worker_id = ?,
		    claimed_at = NOW(),
		    updated_at = NOW()
		WHERE id = (
		    SELECT id FROM build_tasks
		    WHERE status = 'queued'
		    ORDER BY created_at ASC
		    FOR UPDATE SKIP LOCKED
		    LIMIT 1
		)
		RETURNING *
	`, workerID).Scan(&task).Error
	if err != nil {
		return nil, err
	}
	if task.ID == "" {
		return nil, nil
	}
	return &task, nil
}

func (s *Service) MarkBuildTaskFailed(id, errMsg string) error {
	return s.DB.Exec(
		`UPDATE build_tasks SET status = 'failed', error_msg = ?, updated_at = NOW() WHERE id = ?`,
		errMsg, id,
	).Error
}

func (s *Service) MarkBuildTaskCompleted(id string) error {
	return s.DB.Exec(
		`UPDATE build_tasks SET status = 'completed', completed_at = NOW(), updated_at = NOW() WHERE id = ?`, id,
	).Error
}

func (s *Service) ResetBuildTaskToQueued(id string) error {
	return s.DB.Exec(
		`UPDATE build_tasks SET status = 'queued', worker_id = NULL, claimed_at = NULL, retry_count = retry_count + 1, updated_at = NOW() WHERE id = ?`, id,
	).Error
}

func (s *Service) RecoverStaleBuildTasks() error {
	return s.DB.Exec(`
		UPDATE build_tasks
		SET status = 'queued',
		    worker_id = NULL,
		    claimed_at = NULL,
		    retry_count = retry_count + 1,
		    updated_at = NOW()
		WHERE status = 'in_progress'
		  AND claimed_at < NOW() - INTERVAL '3 hours'
		  AND retry_count < max_retries
	`).Error
}

func (s *Service) IncrementBuildTaskRetry(id string) error {
	return s.DB.Exec(
		`UPDATE build_tasks SET retry_count = retry_count + 1, updated_at = NOW() WHERE id = ?`, id,
	).Error
}

func (s *Service) UpdateBuildTaskPlan(id string, plan models.JSONB) error {
	return s.DB.Model(&models.BuildTask{}).
		Where("id = ?", id).
		Update("plan", plan).Error
}

func (s *Service) UpdateBuildTaskProgress(id string, progress models.JSONB) error {
	return s.DB.Model(&models.BuildTask{}).
		Where("id = ?", id).
		Update("progress", progress).Error
}

// ── deploy_tasks (ephemeral queue) ──────────────────────────────────────────

func (s *Service) CreateDeployTask(task *models.DeployTask) error {
	return s.DB.Create(task).Error
}

func (s *Service) GetLatestDeployTask(companySlug string) (models.DeployTask, error) {
	var task models.DeployTask
	err := s.DB.Where("company_slug = ?", companySlug).
		Order("created_at DESC").
		First(&task).Error
	return task, err
}

func (s *Service) HasActiveDeployTask(companySlug string) (bool, error) {
	var count int64
	err := s.DB.Model(&models.DeployTask{}).
		Where("company_slug = ? AND status IN ('queued','in_progress')", companySlug).
		Count(&count).Error
	return count > 0, err
}

func (s *Service) ClaimDeployTask(workerID string) (*models.DeployTask, error) {
	var task models.DeployTask
	err := s.DB.Raw(`
		UPDATE deploy_tasks
		SET status = 'in_progress',
		    worker_id = ?,
		    claimed_at = NOW(),
		    updated_at = NOW()
		WHERE id = (
		    SELECT id FROM deploy_tasks
		    WHERE status = 'queued'
		    ORDER BY created_at ASC
		    FOR UPDATE SKIP LOCKED
		    LIMIT 1
		)
		RETURNING *
	`, workerID).Scan(&task).Error
	if err != nil {
		return nil, err
	}
	if task.ID == "" {
		return nil, nil
	}
	return &task, nil
}

func (s *Service) MarkDeployTaskCompleted(id string) error {
	return s.DB.Exec(
		`UPDATE deploy_tasks SET status = 'completed', completed_at = NOW(), updated_at = NOW() WHERE id = ?`, id,
	).Error
}

func (s *Service) MarkDeployTaskFailed(id, errMsg string) error {
	return s.DB.Exec(
		`UPDATE deploy_tasks SET status = 'failed', error_msg = ?, updated_at = NOW() WHERE id = ?`,
		errMsg, id,
	).Error
}

func (s *Service) ResetDeployTaskToQueued(id string) (bool, error) {
	result := s.DB.Exec(
		`UPDATE deploy_tasks SET status = 'queued', worker_id = NULL, claimed_at = NULL, retry_count = retry_count + 1, updated_at = NOW() WHERE id = ? AND status = 'in_progress'`, id,
	)
	return result.RowsAffected > 0, result.Error
}

func (s *Service) CancelActiveDeployTask(companySlug string) (bool, error) {
	result := s.DB.Exec(`
		UPDATE deploy_tasks SET status = 'cancelled', updated_at = NOW()
		WHERE id = (
			SELECT id FROM deploy_tasks
			WHERE company_slug = ? AND status IN ('queued', 'in_progress')
			ORDER BY created_at DESC LIMIT 1
		)`, companySlug)
	return result.RowsAffected > 0, result.Error
}

func (s *Service) ListDeployTasks(companySlug string, limit, offset int) ([]models.DeployTask, error) {
	var tasks []models.DeployTask
	err := s.DB.Where("company_slug = ?", companySlug).
		Order("created_at DESC").Limit(limit).Offset(offset).Find(&tasks).Error
	return tasks, err
}

func (s *Service) RecoverStaleDeployTasks() error {
	return s.DB.Exec(`
		UPDATE deploy_tasks
		SET status = 'queued',
		    worker_id = NULL,
		    claimed_at = NULL,
		    retry_count = retry_count + 1,
		    updated_at = NOW()
		WHERE status = 'in_progress'
		  AND claimed_at < NOW() - INTERVAL '3 hours'
		  AND retry_count < max_retries
	`).Error
}

// ── company_deployments (persistent infra state) ─────────────────────────────

func (s *Service) CreateCompanyDeployment(d *models.CompanyDeployment) error {
	return s.DB.Create(d).Error
}

func (s *Service) GetCompanyDeployment(companySlug string) (*models.CompanyDeployment, error) {
	var d models.CompanyDeployment
	err := s.DB.Where("company_slug = ?", companySlug).First(&d).Error
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Service) UpdateCompanyDeploymentStatus(companySlug, status string) error {
	return s.DB.Exec(
		`UPDATE company_deployments SET status = ?, updated_at = NOW() WHERE company_slug = ?`,
		status, companySlug,
	).Error
}

func (s *Service) DeleteCompanyDeployment(companySlug string) error {
	return s.DB.Exec(
		`UPDATE company_deployments SET status = 'destroyed', updated_at = NOW() WHERE company_slug = ?`,
		companySlug,
	).Error
}
