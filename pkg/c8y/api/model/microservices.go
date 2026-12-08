package model

import "github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"

// ServiceUser has the service user credentials for a given application subscription
type ServiceUser struct {
	Username string `json:"name"`
	Password string `json:"password"`
	Tenant   string `json:"tenant"`
}

// Microservice is the representation of a microservice application.
type Microservice struct {
	ID                string            `json:"id,omitempty"`
	Key               string            `json:"key,omitempty"`
	Name              string            `json:"name,omitempty"`
	Type              string            `json:"type,omitempty"`
	Availability      string            `json:"availability,omitempty"`
	Self              string            `json:"self,omitempty"`
	ContextPath       string            `json:"contextPath,omitempty"`
	ExternalURL       string            `json:"externalUrl,omitempty"`
	ResourcesURL      string            `json:"resourcesUrl,omitempty"`
	ResourcesUsername string            `json:"resourcesUsername,omitempty"`
	ResourcesPassword string            `json:"resourcesPassword,omitempty"`
	Owner             *ApplicationOwner `json:"owner,omitempty"`

	// Microservice roles
	RequiredRoles []string `json:"requiredRoles,omitempty"`
	Roles         []string `json:"roles,omitempty"`

	Manifest *MicroserviceManifest `json:"manifest,omitempty"`
}

// MicroserviceCollection contains information about a list of microservices
type MicroserviceCollection struct {
	*BaseResponse

	Microservices []Microservice `json:"applications"`
}

// MicroserviceManifest is the cumulocity.json manifest of a microservice.
type MicroserviceManifest struct {
	Name          string   `json:"name"`
	Version       string   `json:"version"`
	RequiredRoles []string `json:"requiredRoles"`
	Roles         []string `json:"roles,omitempty"`
	APIVersion    string   `json:"apiVersion,omitempty"`
}

// MicroserviceReference is a reference to a microservice.
type MicroserviceReference struct {
	Self        string        `json:"self,omitempty"`
	Application *Microservice `json:"application,omitempty"`
}

// NewMicroservice returns a microservice application with the given name, the
// type MICROSERVICE and the key "<name>-microservice-key".
func NewMicroservice(name string) *Microservice {
	return &Microservice{
		Name: name,
		Key:  name + "-microservice-key",
		Type: string(types.ApplicationTypeMicroservice),
	}
}
