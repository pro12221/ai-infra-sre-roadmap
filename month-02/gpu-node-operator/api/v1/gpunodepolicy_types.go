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

// Package v1 contains the GPUNodePolicy API.
package v1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// GPUNodePolicySpec defines the desired state of GPUNodePolicy.
type GPUNodePolicySpec struct {
	// nodeSelector selects the nodes this policy manages. A node is selected
	// when every label here is present on it with the same value.
	// +kubebuilder:validation:MinProperties=1
	// +kubebuilder:validation:MaxProperties=10
	NodeSelector map[string]string `json:"nodeSelector"`

	// labels are added to every selected node while this policy exists,
	// and removed when the policy is deleted.
	// +kubebuilder:validation:MinProperties=1
	// +kubebuilder:validation:MaxProperties=20
	Labels map[string]string `json:"labels"`

	// taints are added to every selected node while this policy exists,
	// and removed when the policy is deleted.
	// +optional
	// +kubebuilder:validation:MaxItems=5
	Taints []corev1.Taint `json:"taints,omitempty"`
}

// GPUNodePolicyStatus defines the observed state of GPUNodePolicy.
type GPUNodePolicyStatus struct {
	// matchedNodes is the number of nodes that match spec.nodeSelector.
	// +optional
	MatchedNodes int32 `json:"matchedNodes"`

	// abnormalNodes lists the matched nodes whose Ready condition is not True.
	// +optional
	// +listType=atomic
	AbnormalNodes []string `json:"abnormalNodes,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=gpunp

// GPUNodePolicy is the Schema for the gpunodepolicies API.
//
// One policy adds labels and taints to the nodes selected by spec.nodeSelector,
// and lists the nodes of that group that are not Ready.
type GPUNodePolicy struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of GPUNodePolicy
	// +required
	Spec GPUNodePolicySpec `json:"spec"`

	// status defines the observed state of GPUNodePolicy
	// +optional
	Status GPUNodePolicyStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// GPUNodePolicyList contains a list of GPUNodePolicy objects.
type GPUNodePolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []GPUNodePolicy `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(GroupVersion, &GPUNodePolicy{}, &GPUNodePolicyList{})
		return nil
	})
}

// NodeIsReady reports whether the node's Ready condition is True.
func NodeIsReady(node *corev1.Node) bool {
	for _, c := range node.Status.Conditions {
		if c.Type == corev1.NodeReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}

// NodeMatches reports whether the node carries every label of the selector with the same value.
func NodeMatches(node *corev1.Node, selector map[string]string) bool {
	for k, v := range selector {
		if node.Labels[k] != v {
			return false
		}
	}
	return true
}
