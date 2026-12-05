// Package deploymentmanager covers the Deployment Manager: gated rollouts of
// firmware, software and configuration to device fleets. It is the REST API of
// the deployment-admin-api microservice (/service/deployment-admin-api), so the
// tenant must be subscribed to it.
//
// The API is in private preview and may still change.
//
// A deployment (identified by its key) holds versions called target states
// (identified by their version within the deployment). A target state is
// created as a draft or published right away; publishing makes it the active
// one, and activating an earlier published one rolls back.
//
// Reach it from a client with client.DeploymentManager:
//
//	res := client.DeploymentManager.Deployments.Create(ctx, deployments.CreateOptions{
//		Body: map[string]any{"key": "linux-fleet", "name": "Linux fleet", "gateController": "stepped"},
//	})
//	if res.Err != nil {
//		return res.Err
//	}
//	ts := client.DeploymentManager.TargetStates.Create(ctx, "linux-fleet", targetstates.CreateOptions{
//		Body: map[string]any{"version": "1.0.0", "modules": []any{}},
//	})
//	if ts.Err != nil {
//		return ts.Err
//	}
package deploymentmanager
