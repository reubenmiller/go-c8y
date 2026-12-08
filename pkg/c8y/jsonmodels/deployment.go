package jsonmodels

import (
	"time"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/api/types"

	"github.com/reubenmiller/go-c8y/v2/pkg/c8y/jsondoc"
	"github.com/tidwall/gjson"
)

// Deployment is a Deployment Manager deployment: a gated rollout of target
// states (versions) to the devices which poll it, identified by its key.
type Deployment struct {
	jsondoc.Facade
}

// NewDeployment wraps the JSON of a deployment.
func NewDeployment(b []byte) Deployment {
	return Deployment{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// Key is the stable identifier of the deployment.
func (d Deployment) Key() string {
	return d.Get("key").String()
}

// Name is the human-readable name of the deployment.
func (d Deployment) Name() string {
	return d.Get("name").String()
}

// Description is the optional description of the deployment.
func (d Deployment) Description() string {
	return d.Get("description").String()
}

// Status is ACTIVE, PAUSED or STOPPED.
func (d Deployment) Status() types.DeploymentStatus {
	return types.DeploymentStatus(d.Get("status").String())
}

// StatusReason is the reason of the current status.
func (d Deployment) StatusReason() string {
	return d.Get("statusReason").String()
}

// GateController identifies the gate controller of the deployment.
func (d Deployment) GateController() string {
	return d.Get("gateController").String()
}

// GateConfigurationRevision is the revision of the gate configuration, sent
// as If-Match by a write which replaces the configuration.
func (d Deployment) GateConfigurationRevision() int64 {
	return d.Get("gateConfigurationRevision").Int()
}

// PriorityResolution is the size of the hash-priority space (fixed at creation).
func (d Deployment) PriorityResolution() int64 {
	return d.Get("priorityResolution").Int()
}

// AllowClientSuppliedPriority reports whether devices may supply their own priority.
func (d Deployment) AllowClientSuppliedPriority() bool {
	return d.Get("allowClientSuppliedPriority").Bool()
}

// ActiveTargetStateVersion is the version of the active target state, or ""
// when no target state is active.
func (d Deployment) ActiveTargetStateVersion() string {
	return d.Get("activeTargetStateVersion").String()
}

// Created is when the deployment was created.
func (d Deployment) Created() time.Time {
	return d.Get("created").Time()
}

// LastUpdated is when the deployment was last changed.
func (d Deployment) LastUpdated() time.Time {
	return d.Get("lastUpdated").Time()
}

// DeploymentTargetState is a version of a deployment: a named snapshot of the
// firmware, software, configuration and parameters the devices should run.
type DeploymentTargetState struct {
	jsondoc.Facade
}

// NewDeploymentTargetState wraps the JSON of a target state.
func NewDeploymentTargetState(b []byte) DeploymentTargetState {
	return DeploymentTargetState{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// DeploymentKey is the key of the deployment of the target state.
func (t DeploymentTargetState) DeploymentKey() string {
	return t.Get("deploymentKey").String()
}

// Version identifies the target state within its deployment.
func (t DeploymentTargetState) Version() string {
	return t.Get("version").String()
}

// Description is the optional description of the target state.
func (t DeploymentTargetState) Description() string {
	return t.Get("description").String()
}

// Status is DRAFT or PUBLISHED.
func (t DeploymentTargetState) Status() types.TargetStateStatus {
	return types.TargetStateStatus(t.Get("status").String())
}

// PublishedAt is when the target state last became the active one (zero for a draft).
func (t DeploymentTargetState) PublishedAt() time.Time {
	return t.Get("publishedAt").Time()
}

// Created is when the target state was created.
func (t DeploymentTargetState) Created() time.Time {
	return t.Get("created").Time()
}

// DeploymentGateConfiguration is the gate configuration of a deployment with
// its revision.
type DeploymentGateConfiguration struct {
	jsondoc.Facade
}

// NewDeploymentGateConfiguration wraps the JSON of a gate configuration envelope.
func NewDeploymentGateConfiguration(b []byte) DeploymentGateConfiguration {
	return DeploymentGateConfiguration{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// DeploymentKey is the key of the deployment.
func (g DeploymentGateConfiguration) DeploymentKey() string {
	return g.Get("deploymentKey").String()
}

// Revision is the revision to send as If-Match when replacing the configuration.
func (g DeploymentGateConfiguration) Revision() int64 {
	return g.Get("revision").Int()
}

// DeploymentFleetStatistics is the latest fleet statistics snapshot of a deployment.
type DeploymentFleetStatistics struct {
	jsondoc.Facade
}

// NewDeploymentFleetStatistics wraps the JSON of a fleet statistics snapshot.
func NewDeploymentFleetStatistics(b []byte) DeploymentFleetStatistics {
	return DeploymentFleetStatistics{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// DeploymentKey is the key of the deployment.
func (f DeploymentFleetStatistics) DeploymentKey() string {
	return f.Get("deploymentKey").String()
}

// SnapshotAt is when the snapshot was taken.
func (f DeploymentFleetStatistics) SnapshotAt() time.Time {
	return f.Get("snapshotAt").Time()
}

// DeploymentAdmissionThreshold is the admission threshold of a target state.
type DeploymentAdmissionThreshold struct {
	jsondoc.Facade
}

// NewDeploymentAdmissionThreshold wraps the JSON of an admission threshold.
func NewDeploymentAdmissionThreshold(b []byte) DeploymentAdmissionThreshold {
	return DeploymentAdmissionThreshold{jsondoc.Facade{JSONDoc: jsondoc.New(b)}}
}

// DeploymentKey is the key of the deployment.
func (a DeploymentAdmissionThreshold) DeploymentKey() string {
	return a.Get("deploymentKey").String()
}

// Version is the version of the target state.
func (a DeploymentAdmissionThreshold) Version() string {
	return a.Get("version").String()
}

// Threshold is the upper bound (exclusive) of the priorities admitted; ok is
// false while no gate controller has written one (no device is admitted).
func (a DeploymentAdmissionThreshold) Threshold() (value int64, ok bool) {
	v := a.Get("threshold")
	if !v.Exists() || v.Type == gjson.Null {
		return 0, false
	}
	return v.Int(), true
}
