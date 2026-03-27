package service

import (
	pkgcopilot "github.com/Wei-Shaw/sub2api/internal/pkg/copilot"
)

type OpenCodeVersionService interface {
	UserAgent() string
}

type StaticOpenCodeVersionService struct{}

func NewStaticOpenCodeVersionService() OpenCodeVersionService {
	return StaticOpenCodeVersionService{}
}

func (StaticOpenCodeVersionService) UserAgent() string {
	return pkgcopilot.DefaultOpenCodeUserAgent
}
