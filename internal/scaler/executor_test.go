package scaler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func testExecutor(t *testing.T, deployment *appsv1.Deployment, pods *corev1.PodList) (*ScalingExecutor, func()) {
	t.Helper()
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/apis/apps/v1/namespaces/default/deployments/demo" && r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(deployment)
		case r.URL.Path == "/apis/apps/v1/namespaces/default/deployments/demo" && r.Method == http.MethodPut:
			if err := json.NewDecoder(r.Body).Decode(deployment); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(deployment)
		case r.URL.Path == "/api/v1/namespaces/default/pods":
			_ = json.NewEncoder(w).Encode(pods)
		default:
			http.NotFound(w, r)
		}
	}))
	client, err := kubernetes.NewForConfig(&rest.Config{
		Host: server.URL,
		ContentConfig: rest.ContentConfig{
			ContentType:        "application/json",
			AcceptContentTypes: "application/json",
		},
	})
	if err != nil {
		server.Close()
		t.Fatalf("NewForConfig() error = %v", err)
	}
	executor := &ScalingExecutor{
		clientset: client, deploymentName: "demo", namespace: "default",
		minReplicas: 1, maxReplicas: 10,
	}
	return executor, server.Close
}

func TestScaleToWithResultReportsCooldownAndAcceptedOutcomes(t *testing.T) {
	replicas := int32(2)
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "default"},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "demo"}},
			Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "demo"}}},
		},
		Status: appsv1.DeploymentStatus{Replicas: 2, ReadyReplicas: 2},
	}

	executor, closeServer := testExecutor(t, deployment, &corev1.PodList{})
	defer closeServer()
	executor.cooldown = time.Minute
	executor.lastScaleTime = time.Now()
	result, err := executor.ScaleToWithResult(context.Background(), 3)
	if err != nil {
		t.Fatalf("ScaleToWithResult() cooldown error = %v", err)
	}
	if result.Outcome != "cooldown_suppressed" || result.From != 2 || result.To != 3 {
		t.Fatalf("cooldown result = %+v", result)
	}

	executor.lastScaleTime = time.Time{}
	result, err = executor.ScaleToWithResult(context.Background(), 3)
	if err != nil {
		t.Fatalf("ScaleToWithResult() accepted error = %v", err)
	}
	if result.Outcome != "accepted" || result.From != 2 || result.To != 3 {
		t.Fatalf("accepted result = %+v", result)
	}
}

func TestScaleToWithResultDoesNotApplyTenReplicaCeilingWhenUnbounded(t *testing.T) {
	replicas := int32(2)
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "default"},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "demo"}},
			Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "demo"}}},
		},
		Status: appsv1.DeploymentStatus{Replicas: 2},
	}
	executor, closeServer := testExecutor(t, deployment, &corev1.PodList{})
	defer closeServer()
	executor.maxReplicas = 0
	result, err := executor.ScaleToWithResult(context.Background(), 25)
	if err != nil {
		t.Fatalf("ScaleToWithResult() error = %v", err)
	}
	if result.Outcome != "accepted" || result.To != 25 {
		t.Fatalf("unbounded scale result = %+v, want accepted target 25", result)
	}
}

func TestGetDeploymentStateIncludesPodReadyTimes(t *testing.T) {
	replicas := int32(1)
	created := metav1.NewTime(time.Now().Add(-time.Minute))
	readyAt := metav1.NewTime(time.Now().Add(-30 * time.Second))
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "demo", Namespace: "default"},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "demo"}},
		},
		Status: appsv1.DeploymentStatus{Replicas: 1, ReadyReplicas: 1},
	}
	pods := &corev1.PodList{Items: []corev1.Pod{{
		ObjectMeta: metav1.ObjectMeta{Name: "demo-pod", Namespace: "default", Labels: map[string]string{"app": "demo"}, CreationTimestamp: created},
		Status:     corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue, LastTransitionTime: readyAt}}},
	}}}
	executor, closeServer := testExecutor(t, deployment, pods)
	defer closeServer()
	state, err := executor.GetDeploymentState(context.Background())
	if err != nil {
		t.Fatalf("GetDeploymentState() error = %v", err)
	}
	if state.DesiredReplicas != 1 || state.ActualReplicas != 1 || state.ReadyReplicas != 1 {
		t.Fatalf("unexpected deployment state: %+v", state)
	}
	if len(state.Pods) != 1 || !state.Pods[0].Ready || state.Pods[0].CreatedAt.IsZero() || state.Pods[0].ReadyAt.IsZero() {
		t.Fatalf("pod readiness timestamps not reported: %+v", state.Pods)
	}
}
