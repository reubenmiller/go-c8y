package remoteaccess

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/remoteaccess/remoteaccess_configurations"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
)

func newService(s *httpcore.Service, moService *managedobjects.Service) *Service {
	return &Service{
		svc:            *s,
		Configurations: servicefactory.New1[*remoteaccess_configurations.Service](s, moService),
	}
}

// Service provides api to managed Cloud Remote Access in Cumulocity
type Service struct {
	svc            httpcore.Service
	Configurations *remoteaccess_configurations.Service
}

func init() { servicefactory.Register1(newService) }
