package model

// IdentityManagedObjectReference is the managed object of an external id.
type IdentityManagedObjectReference struct {
	ID   string `json:"id,omitempty"`
	Self string `json:"self,omitempty"`
}
