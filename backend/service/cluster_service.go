package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

var (
	ErrClusterNotFound   = errors.New("cluster not found")
	ErrContextNotFound   = errors.New("context not found in kubeconfig")
	ErrInvalidKubeconfig = errors.New("invalid kubeconfig")
)

type Cluster struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Description    string    `json:"description,omitempty"`
	Contexts       []string  `json:"contexts"`
	CurrentContext string    `json:"currentContext"`
	CreatedAt      time.Time `json:"createdAt"`
}

type clusterRecord struct {
	cluster       Cluster
	kubeconfigRaw []byte
}

type ClusterService struct {
	mu       sync.RWMutex
	clusters map[string]*clusterRecord
}

func NewClusterService() *ClusterService {
	return &ClusterService{
		clusters: make(map[string]*clusterRecord),
	}
}

func (s *ClusterService) CreateCluster(name, description string, kubeconfig []byte) (*Cluster, error) {
	if len(kubeconfig) == 0 {
		return nil, fmt.Errorf("%w: kubeconfig is empty", ErrInvalidKubeconfig)
	}

	cfg, err := clientcmd.Load(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidKubeconfig, err)
	}

	contextNames := extractContextNames(cfg)
	if len(contextNames) == 0 {
		return nil, fmt.Errorf("%w: kubeconfig does not include any contexts", ErrInvalidKubeconfig)
	}

	currentContext := cfg.CurrentContext
	if currentContext == "" {
		currentContext = contextNames[0]
	}

	clusterName := strings.TrimSpace(name)
	if clusterName == "" {
		clusterName = deriveClusterName(cfg, currentContext)
	}

	record := &clusterRecord{
		cluster: Cluster{
			ID:             uuid.NewString(),
			Name:           clusterName,
			Description:    strings.TrimSpace(description),
			Contexts:       contextNames,
			CurrentContext: currentContext,
			CreatedAt:      time.Now().UTC(),
		},
		kubeconfigRaw: kubeconfig,
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.clusters[record.cluster.ID] = record

	clusterCopy := record.cluster
	return &clusterCopy, nil
}

func (s *ClusterService) ListClusters() []Cluster {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]Cluster, 0, len(s.clusters))
	for _, record := range s.clusters {
		result = append(result, record.cluster)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})

	return result
}

func (s *ClusterService) GetCluster(id string) (*Cluster, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	record, ok := s.clusters[id]
	if !ok {
		return nil, ErrClusterNotFound
	}

	clusterCopy := record.cluster
	return &clusterCopy, nil
}

func (s *ClusterService) DeleteCluster(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.clusters[id]; !ok {
		return ErrClusterNotFound
	}

	delete(s.clusters, id)
	return nil
}

func (s *ClusterService) GetRESTConfig(id string, contextName string) (*rest.Config, error) {
	record, err := s.getRecord(id)
	if err != nil {
		return nil, err
	}

	cfg, err := clientcmd.Load(record.kubeconfigRaw)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidKubeconfig, err)
	}

	targetContext := cfg.CurrentContext
	if contextName != "" {
		if _, ok := cfg.Contexts[contextName]; !ok {
			return nil, ErrContextNotFound
		}
		targetContext = contextName
	}

	if targetContext == "" {
		return nil, fmt.Errorf("%w: kubeconfig current context is empty", ErrInvalidKubeconfig)
	}

	overrides := &clientcmd.ConfigOverrides{
		CurrentContext: targetContext,
	}

	clientConfig := clientcmd.NewNonInteractiveClientConfig(*cfg, targetContext, overrides, nil)
	restConfig, err := clientConfig.ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("build rest config: %w", err)
	}

	return restConfig, nil
}

func (s *ClusterService) GetClientset(id string, contextName string) (*kubernetes.Clientset, error) {
	restConfig, err := s.GetRESTConfig(id, contextName)
	if err != nil {
		return nil, err
	}

	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("create clientset: %w", err)
	}

	return clientset, nil
}

func (s *ClusterService) getRecord(id string) (*clusterRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	record, ok := s.clusters[id]
	if !ok {
		return nil, ErrClusterNotFound
	}

	return record, nil
}

func extractContextNames(cfg *clientcmdapi.Config) []string {
	contextNames := make([]string, 0, len(cfg.Contexts))
	for name := range cfg.Contexts {
		contextNames = append(contextNames, name)
	}
	sort.Strings(contextNames)
	return contextNames
}

func deriveClusterName(cfg *clientcmdapi.Config, contextName string) string {
	if ctx, ok := cfg.Contexts[contextName]; ok && ctx.Cluster != "" {
		return ctx.Cluster
	}
	if contextName != "" {
		return contextName
	}
	return "kubernetes-cluster"
}
