/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package v1 contains the admission webhook that protects GPU nodes.
package v1

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
	ctrl "sigs.k8s.io/controller-runtime"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

const (
	// gpuResource is the resource name the NVIDIA device plugin registers.
	gpuResource = "nvidia.com/gpu"
	// gpuNodeLabel is set by the NVIDIA GPU Operator (nvidia-driver-daemonset) on GPU nodes.
	gpuNodeLabel = "nvidia.com/gpu.present"
)

// podlog is for logging in this package.
var podlog = logf.Log.WithName("pod-resource")

// SetupPodWebhookWithManager registers the webhook for Pod in the manager.
func SetupPodWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr, &corev1.Pod{}).
		WithValidator(&PodCustomValidator{}).
		Complete()
}

// +kubebuilder:webhook:path=/validate--v1-pod,mutating=false,failurePolicy=fail,sideEffects=None,groups="",resources=pods,verbs=create;update,versions=v1,name=vpod.aiinfra.sre,admissionReviewVersions=v1

// PodCustomValidator validates Pods so that GPU nodes are not wasted.
//
// The ValidatingWebhookConfiguration limits it to namespaces labelled
// aiinfra.sre/gpu-policy=enabled, so other namespaces are not affected.
type PodCustomValidator struct{}

// ValidateCreate implements webhook.CustomValidator so a webhook will be registered for the type Pod.
func (v *PodCustomValidator) ValidateCreate(_ context.Context, obj *corev1.Pod) (admission.Warnings, error) {
	return v.validate(obj)
}

// ValidateUpdate implements webhook.CustomValidator so a webhook will be registered for the type Pod.
func (v *PodCustomValidator) ValidateUpdate(_ context.Context, _, newObj *corev1.Pod) (admission.Warnings, error) {
	return v.validate(newObj)
}

// ValidateDelete implements webhook.CustomValidator so a webhook will be registered for the type Pod.
func (v *PodCustomValidator) ValidateDelete(_ context.Context, _ *corev1.Pod) (admission.Warnings, error) {
	return nil, nil
}

// validate enforces two rules:
//
//  1. A Pod that selects GPU nodes (nodeSelector nvidia.com/gpu.present=true)
//     must request nvidia.com/gpu in at least one container. Otherwise it would
//     be scheduled onto a GPU node and occupy it without using the GPU.
//  2. A container that requests nvidia.com/gpu must also set cpu and memory
//     limits, otherwise the scheduler places it without knowing what it needs
//     and it can starve the GPU processes sharing the node.
func (v *PodCustomValidator) validate(pod *corev1.Pod) (admission.Warnings, error) {
	var allErrs field.ErrorList
	usesGPU := false

	for i := range pod.Spec.Containers {
		allErrs = append(allErrs, checkContainer(field.NewPath("spec", "containers").Index(i), &pod.Spec.Containers[i], &usesGPU)...)
	}
	for i := range pod.Spec.InitContainers {
		allErrs = append(allErrs, checkContainer(field.NewPath("spec", "initContainers").Index(i), &pod.Spec.InitContainers[i], &usesGPU)...)
	}

	if pod.Spec.NodeSelector[gpuNodeLabel] == "true" && !usesGPU {
		allErrs = append(allErrs, field.Forbidden(field.NewPath("spec", "nodeSelector"),
			fmt.Sprintf("this Pod selects GPU nodes (%s=true) but requests no %s, so it would occupy a GPU node without using the GPU; remove the nodeSelector or add %s to the limits of a container",
				gpuNodeLabel, gpuResource, gpuResource)))
	}

	if len(allErrs) == 0 {
		return nil, nil
	}
	podlog.Info("Pod rejected", "pod", pod.Name, "namespace", pod.Namespace, "errors", allErrs.ToAggregate().Error())
	return nil, apierrors.NewInvalid(schema.GroupKind{Kind: "Pod"}, pod.Name, allErrs)
}

// checkContainer applies rule 2 to one container and records whether it requests a GPU.
func checkContainer(path *field.Path, c *corev1.Container, usesGPU *bool) field.ErrorList {
	var allErrs field.ErrorList
	if !hasLimit(c, corev1.ResourceName(gpuResource)) {
		return allErrs
	}
	*usesGPU = true
	if !hasLimit(c, corev1.ResourceCPU) {
		allErrs = append(allErrs, field.Required(path.Child("resources", "limits", "cpu"),
			fmt.Sprintf("container %q requests %s and must also set a cpu limit", c.Name, gpuResource)))
	}
	if !hasLimit(c, corev1.ResourceMemory) {
		allErrs = append(allErrs, field.Required(path.Child("resources", "limits", "memory"),
			fmt.Sprintf("container %q requests %s and must also set a memory limit", c.Name, gpuResource)))
	}
	return allErrs
}

// hasLimit reports whether the container sets a non-zero limit for the resource.
// The value is copied out of the map first because IsZero is a pointer method.
func hasLimit(c *corev1.Container, name corev1.ResourceName) bool {
	quantity := c.Resources.Limits[name]
	return !quantity.IsZero()
}
