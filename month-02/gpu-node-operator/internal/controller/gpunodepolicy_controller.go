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

// Package controller contains the GPUNodePolicy reconciler.
package controller

import (
	"context"
	"sort"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	opsv1 "aiinfra.sre/gpu-node-operator/api/v1"
)

// finalizer is set on every GPUNodePolicy. It keeps the object in the cluster until
// Reconcile has removed the labels and taints it added to nodes.
const finalizer = "ops.aiinfra.sre/cleanup"

// GPUNodePolicyReconciler reconciles a GPUNodePolicy object.
type GPUNodePolicyReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder record.EventRecorder
}

// +kubebuilder:rbac:groups=ops.aiinfra.sre,resources=gpunodepolicies,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=ops.aiinfra.sre,resources=gpunodepolicies/status,verbs=get;update;patch
// +kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch;patch
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch

// Reconcile makes the nodes selected by the policy match spec.labels and spec.taints,
// then records which selected nodes are not Ready.
//
// Reconcile is called again for every change, so everything here is written to be
// safe to repeat: it first compares the node with the desired state and only sends
// a patch, an event or a status update when something actually differs.
func (r *GPUNodePolicyReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := log.FromContext(ctx)

	var policy opsv1.GPUNodePolicy
	if err := r.Get(ctx, req.NamespacedName, &policy); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// The policy is being deleted: undo its changes on the nodes, then let the deletion finish.
	if !policy.DeletionTimestamp.IsZero() {
		if err := r.undoOnNodes(ctx, &policy); err != nil {
			return ctrl.Result{}, err
		}
		if controllerutil.ContainsFinalizer(&policy, finalizer) {
			controllerutil.RemoveFinalizer(&policy, finalizer)
			if err := r.Update(ctx, &policy); err != nil {
				return ctrl.Result{}, err
			}
			log.Info("removed the finalizer, the policy can now be deleted", "policy", policy.Name)
		}
		return ctrl.Result{}, nil
	}

	// Make sure the finalizer exists, otherwise a later deletion would skip the cleanup above.
	if !controllerutil.ContainsFinalizer(&policy, finalizer) {
		controllerutil.AddFinalizer(&policy, finalizer)
		if err := r.Update(ctx, &policy); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil
	}

	var nodes corev1.NodeList
	if err := r.List(ctx, &nodes); err != nil {
		return ctrl.Result{}, err
	}

	matched := int32(0)
	var abnormal []*corev1.Node
	for i := range nodes.Items {
		node := &nodes.Items[i]
		if !opsv1.NodeMatches(node, policy.Spec.NodeSelector) {
			continue
		}
		matched++
		if _, err := r.ensureDesiredState(ctx, &policy, node); err != nil {
			return ctrl.Result{}, err
		}
		if !opsv1.NodeIsReady(node) {
			abnormal = append(abnormal, node)
		}
	}

	r.reportHealthTransitions(ctx, &policy, nodes.Items, abnormal)

	names := abnormalNames(abnormal)
	if policy.Status.MatchedNodes != matched || !equality.Semantic.DeepEqual(policy.Status.AbnormalNodes, names) {
		policy.Status.MatchedNodes = matched
		policy.Status.AbnormalNodes = names
		if err := r.Status().Update(ctx, &policy); err != nil {
			return ctrl.Result{}, err
		}
	}
	return ctrl.Result{}, nil
}

// ensureDesiredState adds the policy's labels and taints to one node when they are missing.
// It returns true when it sent a patch.
func (r *GPUNodePolicyReconciler) ensureDesiredState(ctx context.Context, policy *opsv1.GPUNodePolicy, node *corev1.Node) (bool, error) {
	before := node.DeepCopy()

	for key, value := range policy.Spec.Labels {
		if node.Labels == nil {
			node.Labels = map[string]string{}
		}
		if node.Labels[key] != value {
			node.Labels[key] = value
		}
	}
	for _, taint := range policy.Spec.Taints {
		if !hasTaint(node.Spec.Taints, taint) {
			node.Spec.Taints = append(node.Spec.Taints, taint)
		}
	}

	unchanged := equality.Semantic.DeepEqual(before.Labels, node.Labels) &&
		equality.Semantic.DeepEqual(before.Spec.Taints, node.Spec.Taints)
	if unchanged {
		return false, nil
	}
	if err := r.Patch(ctx, node, client.MergeFrom(before)); err != nil {
		return false, err
	}
	r.Recorder.Eventf(node, corev1.EventTypeNormal, "PolicyApplied",
		"GPUNodePolicy %q applied its labels and taints", policy.Name)
	return true, nil
}

// undoOnNodes removes the policy's labels and taints from every node that still carries them.
func (r *GPUNodePolicyReconciler) undoOnNodes(ctx context.Context, policy *opsv1.GPUNodePolicy) error {
	var nodes corev1.NodeList
	if err := r.List(ctx, &nodes); err != nil {
		return err
	}
	for i := range nodes.Items {
		node := &nodes.Items[i]
		before := node.DeepCopy()

		for key, value := range policy.Spec.Labels {
			if node.Labels[key] == value {
				delete(node.Labels, key)
			}
		}
		kept := node.Spec.Taints[:0]
		for _, taint := range node.Spec.Taints {
			if !hasTaint(policy.Spec.Taints, taint) {
				kept = append(kept, taint)
			}
		}
		node.Spec.Taints = kept

		unchanged := equality.Semantic.DeepEqual(before.Labels, node.Labels) &&
			equality.Semantic.DeepEqual(before.Spec.Taints, node.Spec.Taints)
		if unchanged {
			continue
		}
		if err := r.Patch(ctx, node, client.MergeFrom(before)); err != nil {
			return err
		}
		r.Recorder.Eventf(node, corev1.EventTypeNormal, "PolicyRemoved",
			"GPUNodePolicy %q was deleted, its labels and taints were removed", policy.Name)
	}
	return nil
}

// reportHealthTransitions emits one event when a node becomes not Ready and one when it recovers.
// The list from the previous run is kept in status.abnormalNodes, so a node that has been
// not Ready for an hour produces one event, not one per reconciliation.
func (r *GPUNodePolicyReconciler) reportHealthTransitions(ctx context.Context, policy *opsv1.GPUNodePolicy, nodes []corev1.Node, abnormal []*corev1.Node) {
	previous := map[string]bool{}
	for _, name := range policy.Status.AbnormalNodes {
		previous[name] = true
	}
	byName := map[string]*corev1.Node{}
	for i := range nodes {
		byName[nodes[i].Name] = &nodes[i]
	}
	current := map[string]bool{}
	for _, node := range abnormal {
		current[node.Name] = true
		if !previous[node.Name] {
			r.Recorder.Eventf(node, corev1.EventTypeWarning, "NodeNotReady",
				"node is not Ready (managed by GPUNodePolicy %q)", policy.Name)
		}
	}
	for name := range previous {
		if !current[name] {
			// The node is healthy again, so it is not in "abnormal"; look it up to address the event to it.
			r.Recorder.Eventf(byName[name], corev1.EventTypeNormal, "NodeReadyAgain",
				"node is Ready again (managed by GPUNodePolicy %q)", policy.Name)
		}
	}
}

// abnormalNames returns the sorted names of the nodes, so the stored list never changes order.
func abnormalNames(nodes []*corev1.Node) []string {
	names := make([]string, 0, len(nodes))
	for _, node := range nodes {
		names = append(names, node.Name)
	}
	sort.Strings(names)
	return names
}

// hasTaint reports whether a taint with the same key, value and effect is already in the list.
func hasTaint(taints []corev1.Taint, taint corev1.Taint) bool {
	for _, t := range taints {
		if t.Key == taint.Key && t.Value == taint.Value && t.Effect == taint.Effect {
			return true
		}
	}
	return false
}

// nodeChangedPredicate lets only the node changes through that can change the outcome of Reconcile.
// kubelet updates other parts of the node object every few seconds; without this filter
// every one of those updates would trigger a reconciliation.
type nodeChangedPredicate struct {
	predicate.Funcs
}

// Update implements the default UpdateEvent filter.
func (nodeChangedPredicate) Update(e event.TypedUpdateEvent[client.Object]) bool {
	oldNode, okOld := e.ObjectOld.(*corev1.Node)
	newNode, okNew := e.ObjectNew.(*corev1.Node)
	if !okOld || !okNew {
		return true
	}
	return !equality.Semantic.DeepEqual(oldNode.Labels, newNode.Labels) ||
		!equality.Semantic.DeepEqual(oldNode.Spec.Taints, newNode.Spec.Taints) ||
		opsv1.NodeIsReady(oldNode) != opsv1.NodeIsReady(newNode)
}

// policiesForNode maps a node event to every GPUNodePolicy, since a node is not owned by a policy.
func (r *GPUNodePolicyReconciler) policiesForNode(ctx context.Context, _ client.Object) []reconcile.Request {
	var policies opsv1.GPUNodePolicyList
	if err := r.List(ctx, &policies); err != nil {
		return nil
	}
	requests := make([]reconcile.Request, 0, len(policies.Items))
	for i := range policies.Items {
		requests = append(requests, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(&policies.Items[i])})
	}
	return requests
}

// SetupWithManager registers the reconciler with the manager.
func (r *GPUNodePolicyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&opsv1.GPUNodePolicy{}).
		Watches(
			&corev1.Node{},
			handler.EnqueueRequestsFromMapFunc(r.policiesForNode),
			builder.WithPredicates(nodeChangedPredicate{}),
		).
		Named("gpunodepolicy").
		Complete(r)
}
