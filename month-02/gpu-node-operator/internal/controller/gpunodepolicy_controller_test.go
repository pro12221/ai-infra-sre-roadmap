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

package controller

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/event"

	opsv1 "aiinfra.sre/gpu-node-operator/api/v1"
)

const policyName = "gpu-pool"

// newFixture builds a reconciler on top of a fake client that already holds
// the given objects. It returns the client, the recorder and a counter of the
// Patch calls the reconciler sent.
func newFixture(t *testing.T, objects ...client.Object) (context.Context, *GPUNodePolicyReconciler, client.Client, *record.FakeRecorder, *int) {
	t.Helper()

	sch := runtime.NewScheme()
	if err := scheme.AddToScheme(sch); err != nil {
		t.Fatalf("add client-go types to the scheme: %v", err)
	}
	if err := opsv1.AddToScheme(sch); err != nil {
		t.Fatalf("add GPUNodePolicy types to the scheme: %v", err)
	}

	patches := 0
	c := interceptor.NewClient(
		fake.NewClientBuilder().WithScheme(sch).WithObjects(objects...).WithStatusSubresource(&opsv1.GPUNodePolicy{}).Build(),
		interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				patches++
				return c.Patch(ctx, obj, patch, opts...)
			},
		},
	)
	recorder := record.NewFakeRecorder(32)
	r := &GPUNodePolicyReconciler{
		Client:   c,
		Scheme:   sch,
		Recorder: recorder,
	}
	return context.Background(), r, c, recorder, &patches
}

// gpuNode returns a Ready node that carries the GPU label, unless ready is false.
func gpuNode(name string, ready bool) *corev1.Node {
	status := corev1.ConditionTrue
	if !ready {
		status = corev1.ConditionUnknown
	}
	return &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{
			Name:   name,
			Labels: map[string]string{"kubernetes.io/hostname": name, "nvidia.com/gpu.present": "true"},
		},
		Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: status}}},
	}
}

// cpuNode returns a Ready node without the GPU label.
func cpuNode(name string) *corev1.Node {
	return &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{"kubernetes.io/hostname": name}},
		Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}},
	}
}

func gpuPolicy(name string) *opsv1.GPUNodePolicy {
	return &opsv1.GPUNodePolicy{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: opsv1.GPUNodePolicySpec{
			NodeSelector: map[string]string{"nvidia.com/gpu.present": "true"},
			Labels:       map[string]string{"pool": "ai"},
			Taints: []corev1.Taint{
				{Key: "aiinfra.sre/gpu", Value: "reserved", Effect: corev1.TaintEffectNoSchedule},
			},
		},
	}
}

// runReconcile runs Reconcile until it stops asking for a requeue and returns the number of runs.
func runReconcile(t *testing.T, r *GPUNodePolicyReconciler, name string) int {
	t.Helper()
	for runs := 1; runs <= 5; runs++ {
		result, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: types.NamespacedName{Name: name}})
		if err != nil {
			t.Fatalf("Reconcile: %v", err)
		}
		if !result.Requeue {
			return runs
		}
	}
	t.Fatal("Reconcile kept asking for a requeue")
	return 0
}

// drainEvents returns the recorded events and empties the recorder.
func drainEvents(recorder *record.FakeRecorder) []string {
	var events []string
	for {
		select {
		case e := <-recorder.Events:
			events = append(events, e)
		default:
			return events
		}
	}
}

func countEvents(events []string, reason string) int {
	n := 0
	for _, e := range events {
		if strings.Contains(e, reason) {
			n++
		}
	}
	return n
}

// updateEvent builds the event the predicate sees for an old and a new node.
func updateEvent(old, new *corev1.Node) event.TypedUpdateEvent[client.Object] {
	return event.TypedUpdateEvent[client.Object]{ObjectOld: old, ObjectNew: new}
}

func getNode(t *testing.T, c client.Client, name string) *corev1.Node {
	t.Helper()
	node := &corev1.Node{}
	if err := c.Get(context.Background(), types.NamespacedName{Name: name}, node); err != nil {
		t.Fatalf("get node %s: %v", name, err)
	}
	return node
}

func TestReconcileAppliesLabelsAndTaintsToSelectedNodesOnly(t *testing.T) {
	ctx, r, c, recorder, _ := newFixture(t, gpuPolicy(policyName), gpuNode("gpu-1", true), cpuNode("cpu-1"))

	runReconcile(t, r, policyName)

	gpu := getNode(t, c, "gpu-1")
	if gpu.Labels["pool"] != "ai" {
		t.Errorf("gpu-1 should get the label pool=ai, labels are %v", gpu.Labels)
	}
	if !hasTaint(gpu.Spec.Taints, corev1.Taint{Key: "aiinfra.sre/gpu", Value: "reserved", Effect: corev1.TaintEffectNoSchedule}) {
		t.Errorf("gpu-1 should get the taint, taints are %v", gpu.Spec.Taints)
	}

	cpu := getNode(t, c, "cpu-1")
	if _, ok := cpu.Labels["pool"]; ok {
		t.Errorf("cpu-1 is not selected by the policy and must not be changed, labels are %v", cpu.Labels)
	}
	if len(cpu.Spec.Taints) != 0 {
		t.Errorf("cpu-1 is not selected by the policy and must not get a taint, taints are %v", cpu.Spec.Taints)
	}

	policy := &opsv1.GPUNodePolicy{}
	if err := c.Get(ctx, types.NamespacedName{Name: policyName}, policy); err != nil {
		t.Fatalf("get policy: %v", err)
	}
	if policy.Status.MatchedNodes != 1 {
		t.Errorf("status.matchedNodes = %d, want 1", policy.Status.MatchedNodes)
	}
	if len(policy.Status.AbnormalNodes) != 0 {
		t.Errorf("status.abnormalNodes = %v, want it empty because the node is Ready", policy.Status.AbnormalNodes)
	}

	events := drainEvents(recorder)
	if n := countEvents(events, "PolicyApplied"); n != 1 {
		t.Errorf("got %d PolicyApplied events, want 1: %v", n, events)
	}
}

func TestReconcileIsIdempotent(t *testing.T) {
	_, r, _, recorder, patches := newFixture(t, gpuPolicy(policyName), gpuNode("gpu-1", true), gpuNode("gpu-2", true))

	runReconcile(t, r, policyName)
	drainEvents(recorder)
	before := *patches

	// Two more reconciliations: nothing differs any more, so nothing may be written.
	runReconcile(t, r, policyName)
	runReconcile(t, r, policyName)

	if events := drainEvents(recorder); len(events) != 0 {
		t.Errorf("a repeated reconciliation must not emit events, got %v", events)
	}
	if written := *patches - before; written != 0 {
		t.Errorf("a repeated reconciliation sent %d patches, want 0", written)
	}
}

func TestReconcileReportsHealthTransitionsOnce(t *testing.T) {
	_, r, c, recorder, _ := newFixture(t, gpuPolicy(policyName), gpuNode("gpu-1", false))

	// The node is not Ready from the start: one warning, and it is listed in the status.
	runReconcile(t, r, policyName)
	events := drainEvents(recorder)
	if n := countEvents(events, "NodeNotReady"); n != 1 {
		t.Errorf("got %d NodeNotReady events, want 1: %v", n, events)
	}
	policy := &opsv1.GPUNodePolicy{}
	if err := c.Get(context.Background(), types.NamespacedName{Name: policyName}, policy); err != nil {
		t.Fatalf("get policy: %v", err)
	}
	if len(policy.Status.AbnormalNodes) != 1 || policy.Status.AbnormalNodes[0] != "gpu-1" {
		t.Errorf("status.abnormalNodes = %v, want [gpu-1]", policy.Status.AbnormalNodes)
	}

	// The node is still not Ready: no second warning for the same problem.
	runReconcile(t, r, policyName)
	if events := drainEvents(recorder); len(events) != 0 {
		t.Errorf("a node that stays not Ready must not be reported again, got %v", events)
	}

	// The node recovers: one event says so, and the status is empty again.
	node := getNode(t, c, "gpu-1")
	node.Status.Conditions[0].Status = corev1.ConditionTrue
	if err := c.Status().Update(context.Background(), node); err != nil {
		t.Fatalf("update node status: %v", err)
	}
	runReconcile(t, r, policyName)
	events = drainEvents(recorder)
	if n := countEvents(events, "NodeReadyAgain"); n != 1 {
		t.Errorf("got %d NodeReadyAgain events, want 1: %v", n, events)
	}
	if err := c.Get(context.Background(), types.NamespacedName{Name: policyName}, policy); err != nil {
		t.Fatalf("get policy: %v", err)
	}
	if len(policy.Status.AbnormalNodes) != 0 {
		t.Errorf("status.abnormalNodes = %v, want it empty after recovery", policy.Status.AbnormalNodes)
	}
}

func TestReconcileDeletedPolicyUndoesItsChanges(t *testing.T) {
	ctx, r, c, recorder, _ := newFixture(t, gpuPolicy(policyName), gpuNode("gpu-1", true))
	runReconcile(t, r, policyName)
	drainEvents(recorder)

	// Deleting now only sets deletionTimestamp, because the finalizer is still there.
	policy := &opsv1.GPUNodePolicy{}
	if err := c.Get(ctx, types.NamespacedName{Name: policyName}, policy); err != nil {
		t.Fatalf("get policy: %v", err)
	}
	if err := c.Delete(ctx, policy); err != nil {
		t.Fatalf("delete policy: %v", err)
	}
	if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: policyName}}); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}

	node := getNode(t, c, "gpu-1")
	if _, ok := node.Labels["pool"]; ok {
		t.Errorf("the label must be removed with the policy, labels are %v", node.Labels)
	}
	if len(node.Spec.Taints) != 0 {
		t.Errorf("the taint must be removed with the policy, taints are %v", node.Spec.Taints)
	}
	if events := drainEvents(recorder); countEvents(events, "PolicyRemoved") != 1 {
		t.Errorf("want one PolicyRemoved event, got %v", events)
	}

	// Without the finalizer the policy is gone.
	err := c.Get(ctx, types.NamespacedName{Name: policyName}, policy)
	if err == nil {
		t.Errorf("the policy should be deleted after the finalizer was removed, it is still there")
	}
}

func TestNodeChangedPredicate(t *testing.T) {
	p := nodeChangedPredicate{}
	ready := gpuNode("gpu-1", true)

	// kubelet refreshes this field every few seconds; that alone must not start a reconciliation.
	heartbeat := ready.DeepCopy()
	heartbeat.Status.Conditions[0].LastHeartbeatTime = metav1.NewTime(time.Now().Add(time.Hour))
	if p.Update(updateEvent(ready, heartbeat)) {
		t.Error("a heartbeat update must not trigger a reconciliation")
	}

	labelled := ready.DeepCopy()
	labelled.Labels["pool"] = "ai"
	if !p.Update(updateEvent(ready, labelled)) {
		t.Error("a label change must trigger a reconciliation")
	}

	tainted := ready.DeepCopy()
	tainted.Spec.Taints = append(tainted.Spec.Taints, corev1.Taint{Key: "k", Effect: corev1.TaintEffectNoSchedule})
	if !p.Update(updateEvent(ready, tainted)) {
		t.Error("a taint change must trigger a reconciliation")
	}

	if !p.Update(updateEvent(ready, gpuNode("gpu-1", false))) {
		t.Error("a Ready change must trigger a reconciliation")
	}
}
