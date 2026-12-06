// Package devicepermissions provides a client service for the Cumulocity
// Device Permissions API.
//
// The package covers three related groups of endpoints:
//
//  1. Device permissions by managed object (OAS tag: Device Permissions):
//     GET  /user/devicePermissions/{id}  — who has permissions on managed object {id}
//     PUT  /user/devicePermissions/{id}  — update those permissions
//
//  2. Per-user inventory-role assignments (collection):
//     GET  /user/{tenantId}/users/{userId}/roles/inventory
//     POST /user/{tenantId}/users/{userId}/roles/inventory
//
//  3. Individual inventory-role assignment:
//     GET    /user/{tenantId}/users/{userId}/roles/inventory/{id}
//     PUT    /user/{tenantId}/users/{userId}/roles/inventory/{id}
//     DELETE /user/{tenantId}/users/{userId}/roles/inventory/{id}
//
// Required roles:
//
//   - ROLE_USER_MANAGEMENT_READ  - read access (Get*, List*)
//   - ROLE_USER_MANAGEMENT_ADMIN - write access (Assign, Update, Delete, set permissions)
package devicepermissions

import (
	"context"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/core"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/inventory/managedobjects"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/pagination"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"
	ctxhelpers "github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/contexthelpers"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/httpcore"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/membership"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/internal/servicefactory"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsonmodels"
	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/op"
	"resty.dev/v3"
)

// Endpoint templates.
var (
	// apiDevicePermissions is the managed-object-scoped device permissions endpoint.
	// The {id} path parameter is a managed-object ID.
	apiDevicePermissions        = "/user/devicePermissions/{id}"
	apiInventoryRoleAssignments = "/user/{tenantId}/users/{userId}/roles/inventory"
	apiInventoryRoleAssignment  = "/user/{tenantId}/users/{userId}/roles/inventory/{id}"
)

// Path-parameter names.
var (
	paramUserID = "userId"
	paramID     = "id"
)

// resultProperty is the JSON key wrapping the inventory-role assignment array
// in a collection response.
const resultProperty = "inventoryAssignments"

// newService creates a new Service backed by the provided httpcore.Service.
// moService resolves the device references of the managed-object-scoped
// endpoints.
func newService(s *httpcore.Service, moService *managedobjects.Service) *Service {
	svc := &Service{svc: *s}
	if moService != nil {
		svc.deviceResolver = managedobjects.NewDeviceResolver(moService)
	}
	return svc
}

// Service provides access to the Cumulocity Device Permissions API.
//
// The managed object of GetDevicePermissions and UpdateDevicePermissions
// accepts the resolver forms of the Source fields of the other services,
// besides a plain id:
//   - "12345" - direct ID
//   - "name:deviceName" - lookup by device name
//   - "ext:c8y_Serial:ABC123" - lookup by external ID
//   - "query:type eq 'c8y_Device'" - lookup by inventory query
type Service struct {
	svc            httpcore.Service
	deviceResolver *managedobjects.DeviceResolver
}

// resolveDevice resolves a managed object reference. An id and an empty value
// pass through without a lookup.
func (s *Service) resolveDevice(ctx context.Context, ref string) (string, error) {
	if ref == "" || s.deviceResolver == nil {
		return ref, nil
	}
	return s.deviceResolver.ResolveID(ctxhelpers.ResolutionContext(ctx), ref, nil)
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// GetDevicePermissionsOptions are the options of [Service.GetDevicePermissions].
// It has no fields yet.
type GetDevicePermissionsOptions struct{}

// UpdateDevicePermissionsOptions are the options of
// [Service.UpdateDevicePermissions].
type UpdateDevicePermissionsOptions struct {
	// Body is the request body, sent as it is: the users and groups with their
	// device permissions (the OAS schema UpdatedDevicePermissions).
	Body any `url:"-"`
}

// UserScopedOptions carries the tenant path parameter shared by the
// inventory-role assignment operations. The user is the positional parameter
// of each operation: a user id (the user name) or a self link of the user.
type UserScopedOptions struct {
	// Tenant is the owning tenant. Leave empty to use the client default.
	Tenant string `url:"-"`
}

// ListInventoryRoleAssignmentsOptions carries path parameters and pagination
// for listing a user's inventory-role assignments
// ([Service.ListInventoryRoleAssignments] and
// [Service.ListAllInventoryRoleAssignments]).
type ListInventoryRoleAssignmentsOptions struct {
	UserScopedOptions
	pagination.PaginationOptions
}

// GetInventoryRoleAssignmentOptions are the options of
// [Service.GetInventoryRoleAssignment]: the tenant and the user of the
// assignment.
type GetInventoryRoleAssignmentOptions struct {
	UserScopedOptions
}

// AssignInventoryRoleOptions are the options of [Service.AssignInventoryRole].
type AssignInventoryRoleOptions struct {
	UserScopedOptions

	// Body is the request body, sent as it is (see [Service.AssignInventoryRole]).
	Body any `url:"-"`
}

// UpdateInventoryRoleAssignmentOptions are the options of
// [Service.UpdateInventoryRoleAssignment].
type UpdateInventoryRoleAssignmentOptions struct {
	UserScopedOptions

	// Body is the request body, sent as it is: the same shape as the body of
	// [Service.AssignInventoryRole].
	Body any `url:"-"`
}

// DeleteInventoryRoleAssignmentOptions are the options of
// [Service.DeleteInventoryRoleAssignment]: the tenant and the user of the
// assignment.
type DeleteInventoryRoleAssignmentOptions struct {
	UserScopedOptions
}

// ---------------------------------------------------------------------------
// Device Permissions
// ---------------------------------------------------------------------------

// GetDevicePermissions retrieves the users and groups that have device-level
// permissions on a specific managed object.
//
// Endpoint: GET /user/devicePermissions/{id}
// OAS response schema: DevicePermissionOwners
func (s *Service) GetDevicePermissions(ctx context.Context, managedObjectID string, opt GetDevicePermissionsOptions) op.Result[jsonmodels.DevicePermissionOwners] {
	id, err := s.resolveDevice(ctx, managedObjectID)
	if err != nil {
		return httpcore.FailedBefore[jsonmodels.DevicePermissionOwners](err)
	}
	return httpcore.Execute(ctx, s.getDevicePermissionsB(id), jsonmodels.NewDevicePermissionOwners)
}

func (s *Service) getDevicePermissionsB(managedObjectID string) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, managedObjectID).
		SetURL(apiDevicePermissions)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateDevicePermissions updates the device-level permissions for users and
// groups on a specific managed object.
//
// Endpoint: PUT /user/devicePermissions/{id}
// OAS request schema: UpdatedDevicePermissions
//
// Example body (opt.Body):
//
//	map[string]any{
//	  "users": []map[string]any{{
//	    "userName": "jdoe",
//	    "devicePermissions": map[string]any{
//	      "12345": []string{"MANAGED_OBJECT:*:ADMIN"},
//	    },
//	  }},
//	  "groups": []map[string]any{{
//	    "id": "7",
//	    "devicePermissions": map[string]any{
//	      "12345": []string{"READ"},
//	    },
//	  }},
//	}
//
// The PUT returns HTTP 200 with no response body.
func (s *Service) UpdateDevicePermissions(ctx context.Context, managedObjectID string, opt UpdateDevicePermissionsOptions) op.Result[core.NoContent] {
	id, err := s.resolveDevice(ctx, managedObjectID)
	if err != nil {
		return httpcore.FailedBefore[core.NoContent](err)
	}
	return httpcore.ExecuteNoContent(ctx, s.updateDevicePermissionsB(id, opt.Body))
}

func (s *Service) updateDevicePermissionsB(managedObjectID string, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(paramID, managedObjectID).
		SetBody(body).
		SetURL(apiDevicePermissions)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ---------------------------------------------------------------------------
// Inventory Role Assignments (collection)
// ---------------------------------------------------------------------------

// ListInventoryRoleAssignments retrieves a single page of inventory-role
// assignments for the specified user.
func (s *Service) ListInventoryRoleAssignments(ctx context.Context, user string, opt ListInventoryRoleAssignmentsOptions) op.Result[jsonmodels.InventoryRoleAssignment] {
	return httpcore.ExecuteCollection(ctx, s.listInventoryRoleAssignmentsB(user, opt), resultProperty, types.ResponseFieldStatistics, jsonmodels.NewInventoryRoleAssignment)
}

// ListAllInventoryRoleAssignments returns a lazy iterator that transparently
// pages through all inventory-role assignments for the specified user.
func (s *Service) ListAllInventoryRoleAssignments(ctx context.Context, user string, opts ListInventoryRoleAssignmentsOptions) *pagination.Iterator[jsonmodels.InventoryRoleAssignment] {
	return pagination.Paginate(
		ctx,
		opts.PaginationOptions,
		func(pageOpts pagination.PaginationOptions) op.Result[jsonmodels.InventoryRoleAssignment] {
			o := opts
			o.PaginationOptions = pageOpts
			return s.ListInventoryRoleAssignments(ctx, user, o)
		},
		jsonmodels.NewInventoryRoleAssignment,
	)
}

func (s *Service) listInventoryRoleAssignmentsB(user string, opt ListInventoryRoleAssignmentsOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramUserID, membership.UserID(user)).
		SetQueryParamsFromValues(httpcore.QueryParameters(opt)).
		SetURL(apiInventoryRoleAssignments)
	return httpcore.NewTryRequest(s.svc.Client, req, resultProperty)
}

// AssignInventoryRole assigns one or more inventory roles to a user for a
// specific managed object.
//
// Per the OAS spec, "managedObject" in the request body (opt.Body) is a plain
// string (the managed-object ID), for example:
//
//	map[string]any{
//	  "managedObject": "12345",
//	  "roles": []map[string]any{{"id": 1}},
//	}
func (s *Service) AssignInventoryRole(ctx context.Context, user string, opt AssignInventoryRoleOptions) op.Result[jsonmodels.InventoryRoleAssignment] {
	return httpcore.Execute(ctx, s.assignInventoryRoleB(user, opt.UserScopedOptions, opt.Body), jsonmodels.NewInventoryRoleAssignment)
}

func (s *Service) assignInventoryRoleB(user string, opt UserScopedOptions, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPost).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramUserID, membership.UserID(user)).
		SetBody(body).
		SetURL(apiInventoryRoleAssignments)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// ---------------------------------------------------------------------------
// Inventory Role Assignment (single)
// ---------------------------------------------------------------------------

// GetInventoryRoleAssignment retrieves a single inventory-role assignment.
func (s *Service) GetInventoryRoleAssignment(ctx context.Context, user, id string, opt GetInventoryRoleAssignmentOptions) op.Result[jsonmodels.InventoryRoleAssignment] {
	return httpcore.Execute(ctx, s.getInventoryRoleAssignmentB(user, id, opt.UserScopedOptions), jsonmodels.NewInventoryRoleAssignment)
}

func (s *Service) getInventoryRoleAssignmentB(user, id string, opt UserScopedOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodGet).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramUserID, membership.UserID(user)).
		SetPathParam(paramID, id).
		SetURL(apiInventoryRoleAssignment)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// UpdateInventoryRoleAssignment modifies an existing inventory-role assignment.
// The body (opt.Body) has the same shape as the body of AssignInventoryRole.
func (s *Service) UpdateInventoryRoleAssignment(ctx context.Context, user, id string, opt UpdateInventoryRoleAssignmentOptions) op.Result[jsonmodels.InventoryRoleAssignment] {
	return httpcore.Execute(ctx, s.updateInventoryRoleAssignmentB(user, id, opt.UserScopedOptions, opt.Body), jsonmodels.NewInventoryRoleAssignment)
}

func (s *Service) updateInventoryRoleAssignmentB(user, id string, opt UserScopedOptions, body any) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodPut).
		SetHeader("Accept", types.MimeTypeApplicationJSON).
		SetHeader("Content-Type", types.MimeTypeApplicationJSON).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramUserID, membership.UserID(user)).
		SetPathParam(paramID, id).
		SetBody(body).
		SetURL(apiInventoryRoleAssignment)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

// DeleteInventoryRoleAssignment removes an inventory-role assignment.
func (s *Service) DeleteInventoryRoleAssignment(ctx context.Context, user, id string, opt DeleteInventoryRoleAssignmentOptions) op.Result[core.NoContent] {
	return httpcore.ExecuteNoContent(ctx, s.deleteInventoryRoleAssignmentB(user, id, opt.UserScopedOptions))
}

func (s *Service) deleteInventoryRoleAssignmentB(user, id string, opt UserScopedOptions) *httpcore.TryRequest {
	req := s.svc.Client.R().
		SetMethod(resty.MethodDelete).
		SetPathParam(core.PathParamTenantID, opt.Tenant).
		SetPathParam(paramUserID, membership.UserID(user)).
		SetPathParam(paramID, id).
		SetURL(apiInventoryRoleAssignment)
	return httpcore.NewTryRequest(s.svc.Client, req)
}

func init() { servicefactory.Register1(newService) }
