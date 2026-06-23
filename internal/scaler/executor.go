package scaler

import (
	"context"
	"fmt"
	"log"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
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

func NewScalingExecutor(deploymentName, namespace string, min, max int32) (*ScalingExecutor, error) {
	// Use in-cluster config when running inside Kubernetes
	config, err := rest.InClusterConfig()
	if err != nil {
		// Fallback to kubeconfig for local testing
		log.Println("Not running in cluster, using kubeconfig")
		return nil, fmt.Errorf("in-cluster config failed: %w", err)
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
	e.cooldown = d
}

func (e *ScalingExecutor) GetCurrentReplicas(ctx context.Context) (int32, error) {
	deploy, err := e.clientset.AppsV1().Deployments(e.namespace).Get(ctx, e.deploymentName, metav1.GetOptions{})
	if err != nil {
		return 0, err
	}
	return *deploy.Spec.Replicas, nil
}

func (e *ScalingExecutor) ScaleTo(ctx context.Context, targetReplicas int32) error {
	if targetReplicas < e.minReplicas {
		targetReplicas = e.minReplicas
	}
	if targetReplicas > e.maxReplicas {
		targetReplicas = e.maxReplicas
	}
	current, err := e.GetCurrentReplicas(ctx)
	if err != nil {
		return err
	}
	if current == targetReplicas {
		return nil
	}
	// Respect cooldown
	if time.Since(e.lastScaleTime) < e.cooldown {
		log.Printf("Cooldown active, skipping scale from %d to %d", current, targetReplicas)
		return nil
	}
	log.Printf("Scaling deployment %s from %d to %d replicas", e.deploymentName, current, targetReplicas)
	deploy, err := e.clientset.AppsV1().Deployments(e.namespace).Get(ctx, e.deploymentName, metav1.GetOptions{})
	if err != nil {
		return err
	}
	deploy.Spec.Replicas = &targetReplicas
	_, err = e.clientset.AppsV1().Deployments(e.namespace).Update(ctx, deploy, metav1.UpdateOptions{})
	if err == nil {
		e.lastScaleTime = time.Now()
	}
	return err
}
