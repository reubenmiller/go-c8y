package software

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/software/softwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
)

// FragmentSoftware is the type (c8y_Software) of the managed objects which are
// software items, and the name of the fragment which holds the details of a
// software version.
const FragmentSoftware = "c8y_Software"

// FragmentSoftwareBinary is the type (c8y_SoftwareBinary) of the managed objects
// which are software versions.
const FragmentSoftwareBinary = "c8y_SoftwareBinary"

func newService(s *httpcore.Service) *Service {
	return &Service{
		Items:    servicefactory.New[*softwareitems.Service](s),
		Versions: servicefactory.New[*softwareversions.Service](s),
	}
}

// Service api to interact with software items and versions
type Service struct {
	// Items interacts with the software items.
	Items *softwareitems.Service

	Versions *softwareversions.Service
}

func init() { servicefactory.Register(newService) }
