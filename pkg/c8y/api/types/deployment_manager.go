package types

// DeploymentStatus is the status of a Deployment Manager deployment.
type DeploymentStatus string

const (
	// DeploymentStatusActive rolls the active target state out to the devices.
	DeploymentStatusActive DeploymentStatus = "ACTIVE"
	// DeploymentStatusPaused admits no more devices until the deployment is active again.
	DeploymentStatusPaused DeploymentStatus = "PAUSED"
	// DeploymentStatusStopped ends the rollout.
	DeploymentStatusStopped DeploymentStatus = "STOPPED"
)

// TargetStateStatus is the status of a Deployment Manager target state (a
// version of a deployment).
type TargetStateStatus string

const (
	// TargetStateStatusDraft is a target state which can still be edited.
	TargetStateStatusDraft TargetStateStatus = "DRAFT"
	// TargetStateStatusPublished is a target state which is immutable.
	TargetStateStatusPublished TargetStateStatus = "PUBLISHED"
)
