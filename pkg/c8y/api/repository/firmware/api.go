package firmware

import (
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareitems"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwarepatches"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/repository/firmware/firmwareversions"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
)

// FragmentFirmware is the type (c8y_Firmware) of the managed objects which are
// firmware items, and the name of the fragment which holds the details of a
// firmware version.
const FragmentFirmware = "c8y_Firmware"

// FragmentFirmwareBinary is the type (c8y_FirmwareBinary) of the managed objects
// which are firmware versions.
const FragmentFirmwareBinary = "c8y_FirmwareBinary"

func newService(s *httpcore.Service) *Service {
	return &Service{
		Items:    servicefactory.New[*firmwareitems.Service](s),
		Versions: servicefactory.New[*firmwareversions.Service](s),
		Patches:  servicefactory.New[*firmwarepatches.Service](s),
	}
}

// Service api to interact with firmware items, versions and patches
type Service struct {
	// Items interacts with the firmware items.
	Items *firmwareitems.Service

	Versions *firmwareversions.Service
	Patches  *firmwarepatches.Service
}

func init() { servicefactory.Register(newService) }
