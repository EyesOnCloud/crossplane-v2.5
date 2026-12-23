package main

import (
	"context"
	"fmt"

	"github.com/crossplane/function-sdk-go/errors"
	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"
	"github.com/crossplane/function-sdk-go/resource/composed"
	"github.com/crossplane/function-sdk-go/response"
)

// deploymentKey identifies the Deployment in both the desired
// and the observed composed resources.
const deploymentKey = resource.Name("deployment")

// observedAvailablePath is where provider-kubernetes copies the
// target Deployment's available replicas into the Object.
const observedAvailablePath = "status.atProvider.manifest." +
	"status.availableReplicas"

// Function composes a Deployment on the target cluster and tracks
// its rollout.
type Function struct {
	fnv1.UnimplementedFunctionRunnerServiceServer

	log logging.Logger
}

// RunFunction is called by Crossplane on every reconcile
// of a WebApp composite resource.
func (f *Function) RunFunction(_ context.Context,
	req *fnv1.RunFunctionRequest) (*fnv1.RunFunctionResponse, error) {

	rsp := response.To(req, response.DefaultTTL)

	// STEP 1: Read the observed XR (what the developer asked for).
	oxr, err := request.GetObservedCompositeResource(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err,
			"cannot read the observed composite resource"))
		return rsp, nil
	}

	image, err := oxr.Resource.GetString("spec.image")
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err,
			"cannot read spec.image"))
		return rsp, nil
	}

	target, err := oxr.Resource.GetInteger("spec.replicas")
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err,
			"cannot read spec.replicas"))
		return rsp, nil
	}

	// STEP 2: Build the desired Deployment. It is added on EVERY
	// call - a resource missing from desired state is deleted.
	appName := oxr.Resource.GetName()
	labels := map[string]any{"app": appName}

	container := map[string]any{
		"name":  "web",
		"image": image,
		"ports": []any{
			map[string]any{"containerPort": int64(80)},
		},
		"readinessProbe": map[string]any{
			"httpGet": map[string]any{
				"path": "/",
				"port": int64(80),
			},
			"initialDelaySeconds": int64(20),
			"periodSeconds":       int64(5),
		},
		"resources": map[string]any{
			"requests": map[string]any{
				"cpu":    "50m",
				"memory": "64Mi",
			},
			"limits": map[string]any{"memory": "128Mi"},
		},
	}

	manifest := map[string]any{
		"apiVersion": "apps/v1",
		"kind":       "Deployment",
		"metadata": map[string]any{
			"name":      appName,
			"namespace": oxr.Resource.GetNamespace(),
			"labels":    labels,
		},
		"spec": map[string]any{
			"replicas": target,
			"selector": map[string]any{"matchLabels": labels},
			"template": map[string]any{
				"metadata": map[string]any{"labels": labels},
				"spec": map[string]any{
					"containers": []any{container},
				},
			},
		},
	}

	// The Deployment runs on the target cluster, so it is wrapped
	// in a provider-kubernetes Object.
	deploy := composed.New()
	deploy.Object = map[string]any{
		"apiVersion": "kubernetes.m.crossplane.io/v1alpha1",
		"kind":       "Object",
		"metadata": map[string]any{
			"name": appName + "-deployment",
		},
		"spec": map[string]any{
			"providerConfigRef": map[string]any{
				"kind": "ClusterProviderConfig",
				"name": "target-cluster",
			},
			"forProvider": map[string]any{
				"manifest": manifest,
			},
		},
	}

	// STEP 3: Read the observed composed resources.
	observed, err := request.GetObservedComposedResources(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err,
			"cannot read the observed composed resources"))
		return rsp, nil
	}

	ready := resource.ReadyFalse
	var available int64
	var rollout string

	obsDeploy, exists := observed[deploymentKey]
	if !exists {
		// First reconcile: the Object is not created yet.
		rollout = "Deployment is being created"
		response.Normal(rsp,
			"first reconcile: no observed Deployment yet")
	} else {
		// The Object reports the target Deployment as last seen by
		// provider-kubernetes. Kubernetes omits availableReplicas
		// while it is 0, so a missing field means 0 available.
		available, err = obsDeploy.Resource.GetInteger(
			observedAvailablePath)
		if err != nil {
			available = 0
		}

		// STEP 4: The rule - compare observed with target.
		if available >= target {
			ready = resource.ReadyTrue
			rollout = "Available"
		} else {
			rollout = fmt.Sprintf(
				"Waiting: %d of %d replicas available",
				available, target)
		}
	}

	// STEP 5: Report progress on the XR status.
	dxr, err := request.GetDesiredCompositeResource(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err,
			"cannot read the desired composite resource"))
		return rsp, nil
	}
	dxr.Resource.SetAPIVersion(oxr.Resource.GetAPIVersion())
	dxr.Resource.SetKind(oxr.Resource.GetKind())
	if err := dxr.Resource.SetValue("status.availableReplicas",
		available); err != nil {
		response.Fatal(rsp, errors.Wrap(err,
			"cannot set status.availableReplicas"))
		return rsp, nil
	}
	if err := dxr.Resource.SetValue("status.rolloutStatus",
		rollout); err != nil {
		response.Fatal(rsp, errors.Wrap(err,
			"cannot set status.rolloutStatus"))
		return rsp, nil
	}
	if err := response.SetDesiredCompositeResource(rsp,
		dxr); err != nil {
		response.Fatal(rsp, errors.Wrap(err,
			"cannot set the desired composite resource"))
		return rsp, nil
	}

	// STEP 6: Return the Deployment with the readiness decision.
	desired, err := request.GetDesiredComposedResources(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err,
			"cannot read the desired composed resources"))
		return rsp, nil
	}
	desired[deploymentKey] = &resource.DesiredComposed{
		Resource: deploy,
		Ready:    ready,
	}
	if err := response.SetDesiredComposedResources(rsp,
		desired); err != nil {
		response.Fatal(rsp, errors.Wrap(err,
			"cannot set the desired composed resources"))
		return rsp, nil
	}

	f.log.Info("Rollout checked", "xr", appName,
		"available", available, "target", target)

	return rsp, nil
}
