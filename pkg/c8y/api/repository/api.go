package repository

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/configuration"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware"
	software "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
)

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc:           *s,
		Software:      servicefactory.New[*software.Service](s),
		Firmware:      servicefactory.New[*firmware.Service](s),
		Configuration: servicefactory.New[*configuration.Service](s),
	}
}

// Service api to interact with repository items
type Service struct {
	svc           httpcore.Service
	Software      *software.Service
	Firmware      *firmware.Service
	Configuration *configuration.Service
}

func init() { servicefactory.Register(newService) }
