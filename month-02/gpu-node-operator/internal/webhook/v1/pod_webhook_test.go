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

package v1

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// container builds a container with the given limits. A nil value means "no limits at all".
func container(name string, limits corev1.ResourceList) corev1.Container {
	return corev1.Container{Name: name, Image: "busybox", Resources: corev1.ResourceRequirements{Limits: limits}}
}

func gpuLimits(cpu, memory string) corev1.ResourceList {
	limits := corev1.ResourceList{corev1.ResourceName(gpuResource): resource.MustParse("1")}
	if cpu != "" {
		limits[corev1.ResourceCPU] = resource.MustParse(cpu)
	}
	if memory != "" {
		limits[corev1.ResourceMemory] = resource.MustParse(memory)
	}
	return limits
}

func pod(name string, nodeSelector map[string]string, containers ...corev1.Container) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "llm"},
		Spec: corev1.PodSpec{
			NodeSelector: nodeSelector,
			Containers:   containers,
		},
	}
}

func TestPodCustomValidator(t *testing.T) {
	tests := []struct {
		name    string
		pod     *corev1.Pod
		wantNil bool
		// want holds one fragment that must appear in the error message.
		want []string
	}{
		{
			name:    "plain pod without GPU is admitted",
			pod:     pod("web", nil, container("web", nil)),
			wantNil: true,
		},
		{
			name: "pod that selects GPU nodes without requesting a GPU is rejected",
			pod: pod("web", map[string]string{gpuNodeLabel: "true"},
				container("web", corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("500m")})),
			want: []string{"spec.nodeSelector: Forbidden", "requests no nvidia.com/gpu"},
		},
		{
			name: "GPU request without cpu and memory limits is rejected",
			pod: pod("vllm", nil, container("vllm", gpuLimits("", ""))),
			want: []string{"spec.containers[0].resources.limits.cpu: Required value", "spec.containers[0].resources.limits.memory: Required value"},
		},
		{
			name: "GPU request with only a cpu limit is rejected for the memory limit",
			pod: pod("vllm", nil, container("vllm", gpuLimits("4", ""))),
			want: []string{"spec.containers[0].resources.limits.memory: Required value"},
		},
		{
			name: "GPU request in an init container is checked as well",
			pod: func() *corev1.Pod {
				p := pod("vllm", nil, container("vllm", gpuLimits("4", "8Gi")))
				p.Spec.InitContainers = []corev1.Container{container("init", gpuLimits("", ""))}
				return p
			}(),
			want: []string{"spec.initContainers[0].resources.limits.cpu: Required value"},
		},
		{
			name: "GPU request with both limits is admitted",
			pod: pod("vllm", map[string]string{gpuNodeLabel: "true"},
				container("sidecar", nil),
				container("vllm", gpuLimits("4", "8Gi"))),
			wantNil: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := &PodCustomValidator{}
			warnings, err := v.ValidateCreate(context.Background(), tt.pod)
			if len(warnings) != 0 {
				t.Errorf("ValidateCreate returned warnings %v, want none", warnings)
			}
			checkError(t, err, tt.wantNil, tt.want)

			// An update is judged by the new state of the Pod.
			_, err = v.ValidateUpdate(context.Background(), pod("old", nil, container("web", nil)), tt.pod)
			checkError(t, err, tt.wantNil, tt.want)
		})
	}
}

func checkError(t *testing.T, err error, wantNil bool, want []string) {
	t.Helper()
	if wantNil {
		if err != nil {
			t.Fatalf("got error %v, want the Pod to be admitted", err)
		}
		return
	}
	if err == nil {
		t.Fatalf("got no error, want the Pod to be rejected with %v", want)
	}
	if !apierrors.IsInvalid(err) {
		t.Errorf("the error should be an Invalid error (HTTP 422), got %T: %v", err, err)
	}
	for _, fragment := range want {
		if !strings.Contains(err.Error(), fragment) {
			t.Errorf("error message %q does not contain %q", err.Error(), fragment)
		}
	}
}

func TestValidateDeleteIsAlwaysAdmitted(t *testing.T) {
	v := &PodCustomValidator{}
	if _, err := v.ValidateDelete(context.Background(), pod("web", map[string]string{gpuNodeLabel: "true"}, container("web", nil))); err != nil {
		t.Errorf("deleting a Pod must never be blocked, got %v", err)
	}
}
