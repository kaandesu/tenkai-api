package server

import (
	"fmt"
	"founders-toolkit-api/internal/bucket"
	"founders-toolkit-api/internal/config"
	"founders-toolkit-api/internal/database"
	"log"
	"os"

	"github.com/gin-gonic/gin"
)

type Server struct {
	db       *database.Service
	bucket   *bucket.Service
	router   *gin.Engine
	port     string
	agentCfg *config.AgentsConfig
	appCfg   *config.AppConfig
	authCfg  *config.AuthConfig
}

func (s *Server) SetupAgentConfig() {
	agentCfg, err := config.LoadAgentsConfig()
	if err != nil {
		log.Fatal("failed to load agent config: ", err)
	}

	s.agentCfg = agentCfg
}

func NewServer() *Server {
	db := database.New()
	router := gin.Default()
	// bucket := bucket.New()

	appCfg, err := config.LoadAppConfig()
	if err != nil {
		log.Fatal("failed to load app config: ", err)
	}

	authCfg, err := config.LoadAuthConfig()
	if err != nil {
		log.Fatal("failed to load auth config: ", err)
	}

	s := &Server{
		db: db,
		// bucket: bucket,
		router:  router,
		port:    os.Getenv("PORT"),
		appCfg:  appCfg,
		authCfg: authCfg,
	}

	s.SetupAgentConfig()
	s.setupMiddlewares()
	s.registerRoutes()

	return s
}

func (s *Server) AgentsConfig() *config.AgentsConfig {
	return s.agentCfg
}

func (s *Server) Port() string {
	return s.port
}

func (s *Server) Bucket() *bucket.Service {
	return s.bucket
}

func (s *Server) Router() *gin.Engine {
	return s.router
}

func (s *Server) Run() error {
	addr := fmt.Sprintf(":%s", s.port)
	return s.router.Run(addr)
}
