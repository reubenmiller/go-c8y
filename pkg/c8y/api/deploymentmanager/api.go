package deploymentmanager

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deploymentmanager/deployments"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/deploymentmanager/targetstates"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
)

// Service groups the Deployment Manager APIs.
type Service struct {
	svc httpcore.Service

	// Deployments manages the deployments.
	Deployments *deployments.Service

	// TargetStates manages the versions (target states) of a deployment.
	TargetStates *targetstates.Service
}

func newService(s *httpcore.Service) *Service {
	return &Service{
		svc:          *s,
		Deployments:  servicefactory.New[*deployments.Service](s),
		TargetStates: servicefactory.New[*targetstates.Service](s),
	}
}

func init() { servicefactory.Register(newService) }
