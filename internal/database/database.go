package database

import (
	"founders-toolkit-api/models"
	"log"
	"os"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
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

func (s *Service) AssignAgentToCompany(ca *models.CompanyAgent) error {
	return s.DB.Create(ca).Error
}

func (s *Service) GetCompanyAgents(companyID string, userID int64) ([]models.CompanyAgent, error) {
	var agents []models.CompanyAgent
	err := s.DB.Where("company_id = ? AND user_id = ?", companyID, userID).Find(&agents).Error
	return agents, err
}

func (s *Service) RemoveAgentFromCompany(companyID string, agentID string, userID int64) error {
	result := s.DB.Where("company_id = ? AND agent_id = ? AND user_id = ?", companyID, agentID, userID).Delete(&models.CompanyAgent{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
