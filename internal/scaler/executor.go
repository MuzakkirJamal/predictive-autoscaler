package scaler

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

type ScalingExecutor struct {
	clientset      kubernetes.Interface
	deploymentName string
	namespace      string
	minReplicas    int32
	maxReplicas    int32
	lastScaleTime  time.Time
	cooldown       time.Duration
}

type DeploymentState struct {
	DesiredReplicas int32
	ActualReplicas  int32
	ReadyReplicas   int32
	Pods            []models.PodReadiness
}

type ScaleResult struct {
	Outcome string
	From    int32
	To      int32
}

func (e *ScalingExecutor) KubernetesServerVersion() (string, error) {
	version, err := e.clientset.Discovery().ServerVersion()
	if err != nil {
		return "", fmt.Errorf("get Kubernetes API server version: %w", err)
	}
	return version.GitVersion, nil
}

func NewScalingExecutor(
	deploymentName,
	namespace string,
	min,
	max int32,
) (*ScalingExecutor, error) {
	if min < 1 {
		min = 1
	}

	if max <= 0 {
		max = maxKubernetesReplicas
	} else if max < min {
		max = min
	}

	// Prefer in-cluster configuration.
	config, err := rest.InClusterConfig()
	if err != nil {
		log.Println("Not running in cluster, using local kubeconfig")

		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return nil, fmt.Errorf(
				"in-cluster config failed: %w; could not determine home directory: %v",
				err,
				homeErr,
			)
		}

		kubeconfigPath := filepath.Join(
			home,
			".kube",
			"config",
		)

		config, err = clientcmd.BuildConfigFromFlags(
			"",
			kubeconfigPath,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"failed to load kubeconfig: %w",
				err,
			)
		}
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}

	return &ScalingExecutor{
		clientset:      clientset,
		deploymentName: deploymentName,
		namespace:      namespace,
		minReplicas:    min,
		maxReplicas:    max,
		cooldown:       30 * time.Second,
	}, nil
}

func (e *ScalingExecutor) SetCooldown(d time.Duration) {
	if d < 0 {
		d = 0
	}

	e.cooldown = d
}

func (e *ScalingExecutor) GetCurrentReplicas(
	ctx context.Context,
) (int32, error) {
	deploy, err := e.clientset.
		AppsV1().
		Deployments(e.namespace).
		Get(
			ctx,
			e.deploymentName,
			metav1.GetOptions{},
		)

	if err != nil {
		return 0, err
	}

	return deploy.Status.Replicas, nil
}

func (e *ScalingExecutor) GetDeploymentState(ctx context.Context) (DeploymentState, error) {
	deploy, err := e.clientset.AppsV1().Deployments(e.namespace).Get(ctx, e.deploymentName, metav1.GetOptions{})
	if err != nil {
		return DeploymentState{}, fmt.Errorf("get deployment state: %w", err)
	}
	desired := e.minReplicas
	if deploy.Spec.Replicas != nil {
		desired = *deploy.Spec.Replicas
	}
	state := DeploymentState{
		DesiredReplicas: desired,
		ActualReplicas:  deploy.Status.Replicas,
		ReadyReplicas:   deploy.Status.ReadyReplicas,
		Pods:            make([]models.PodReadiness, 0),
	}
	selector, err := metav1.LabelSelectorAsSelector(deploy.Spec.Selector)
	if err != nil {
		return DeploymentState{}, fmt.Errorf("build deployment pod selector: %w", err)
	}
	pods, err := e.clientset.CoreV1().Pods(e.namespace).List(ctx, metav1.ListOptions{LabelSelector: selector.String()})
	if err != nil {
		return DeploymentState{}, fmt.Errorf("list deployment pods: %w", err)
	}
	for _, pod := range pods.Items {
		readiness := models.PodReadiness{Name: pod.Name, CreatedAt: pod.CreationTimestamp.Time}
		for _, condition := range pod.Status.Conditions {
			if condition.Type == corev1.PodReady {
				readiness.Ready = condition.Status == corev1.ConditionTrue
				if readiness.Ready {
					readiness.ReadyAt = condition.LastTransitionTime.Time
				}
				break
			}
		}
		state.Pods = append(state.Pods, readiness)
	}
	return state, nil
}

// ScaleTo attempts to change the deployment replica count.
//
// Return values:
//
//	scaled=true  -> Kubernetes Deployment was actually updated.
//	scaled=false -> no actual scale occurred, e.g. same target or cooldown.
//
// This distinction is important for experimental measurements.
func (e *ScalingExecutor) ScaleTo(
	ctx context.Context,
	targetReplicas int32,
) (bool, error) {
	result, err := e.ScaleToWithResult(ctx, targetReplicas)
	return result.Outcome == "accepted", err
}

func (e *ScalingExecutor) ScaleToWithResult(ctx context.Context, targetReplicas int32) (ScaleResult, error) {
	if targetReplicas < e.minReplicas {
		targetReplicas = e.minReplicas
	}

	if e.maxReplicas > 0 && targetReplicas > e.maxReplicas {
		targetReplicas = e.maxReplicas
	}

	deploy, err := e.clientset.
		AppsV1().
		Deployments(e.namespace).
		Get(ctx, e.deploymentName, metav1.GetOptions{})
	if err != nil {
		return ScaleResult{Outcome: "failed", To: targetReplicas}, err
	}
	currentDesired := e.minReplicas
	if deploy.Spec.Replicas != nil {
		currentDesired = *deploy.Spec.Replicas
	}
	currentActual := deploy.Status.Replicas

	if currentDesired == targetReplicas {
		return ScaleResult{Outcome: "no_op", From: currentActual, To: targetReplicas}, nil
	}

	// Respect cooldown.
	if !e.lastScaleTime.IsZero() &&
		time.Since(e.lastScaleTime) < e.cooldown {
		log.Printf(
			"Cooldown active, suppressing scale from %d to %d",
			currentDesired,
			targetReplicas,
		)

		return ScaleResult{Outcome: "cooldown_suppressed", From: currentActual, To: targetReplicas}, nil
	}

	log.Printf(
		"Scaling deployment %s from %d to %d replicas",
		e.deploymentName,
		currentDesired,
		targetReplicas,
	)

	deploy.Spec.Replicas = &targetReplicas

	_, err = e.clientset.
		AppsV1().
		Deployments(e.namespace).
		Update(
			ctx,
			deploy,
			metav1.UpdateOptions{},
		)

	if err != nil {
		return ScaleResult{Outcome: "failed", From: currentActual, To: targetReplicas}, err
	}

	e.lastScaleTime = time.Now()

	return ScaleResult{Outcome: "accepted", From: currentActual, To: targetReplicas}, nil
}
