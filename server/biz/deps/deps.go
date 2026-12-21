package deps

import (
	"github.com/skytt/cyberecho/server/internal/repository"
	"github.com/skytt/cyberecho/server/internal/service"
)

var (
	Repo      *repository.Repo
	AuthSvc   *service.AuthService
	JWTSecret string
)

func Init(repo *repository.Repo, authSvc *service.AuthService, jwtSecret string) {
	Repo = repo
	AuthSvc = authSvc
	JWTSecret = jwtSecret
}
