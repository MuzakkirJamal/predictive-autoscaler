package scaler

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

type ScalingExecutor struct {
	clientset      *kubernetes.Clientset
	deploymentName string
	namespace      string
	minReplicas    int32
	maxReplicas    int32
	lastScaleTime  time.Time
	cooldown       time.Duration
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

	if max < min {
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

	if deploy.Spec.Replicas == nil {
		return e.minReplicas, nil
	}

	return *deploy.Spec.Replicas, nil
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
	if targetReplicas < e.minReplicas {
		targetReplicas = e.minReplicas
	}

	if targetReplicas > e.maxReplicas {
		targetReplicas = e.maxReplicas
	}

	current, err := e.GetCurrentReplicas(ctx)
	if err != nil {
		return false, err
	}

	if current == targetReplicas {
		return false, nil
	}

	// Respect cooldown.
	if !e.lastScaleTime.IsZero() &&
		time.Since(e.lastScaleTime) < e.cooldown {
		log.Printf(
			"Cooldown active, suppressing scale from %d to %d",
			current,
			targetReplicas,
		)

		return false, nil
	}

	log.Printf(
		"Scaling deployment %s from %d to %d replicas",
		e.deploymentName,
		current,
		targetReplicas,
	)

	deploy, err := e.clientset.
		AppsV1().
		Deployments(e.namespace).
		Get(
			ctx,
			e.deploymentName,
			metav1.GetOptions{},
		)

	if err != nil {
		return false, err
	}

	// Re-check immediately before update in case the deployment changed
	// between the first read and this update.
	if deploy.Spec.Replicas != nil &&
		*deploy.Spec.Replicas == targetReplicas {
		return false, nil
	}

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
		return false, err
	}

	e.lastScaleTime = time.Now()

	return true, nil
}
