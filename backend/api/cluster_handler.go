package api

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"goboard/service"
)

type ClusterHandler struct {
	clusterService *service.ClusterService
}

func NewClusterHandler(clusterService *service.ClusterService) *ClusterHandler {
	return &ClusterHandler{clusterService: clusterService}
}

type createClusterRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Kubeconfig  string `json:"kubeconfig" binding:"required"`
}

type clusterResponse struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Description    string    `json:"description,omitempty"`
	Contexts       []string  `json:"contexts"`
	CurrentContext string    `json:"currentContext"`
	CreatedAt      time.Time `json:"createdAt"`
}

type namespaceResponse struct {
	Name string `json:"name"`
}

type podResponse struct {
	Name        string            `json:"name"`
	Namespace   string            `json:"namespace"`
	Status      string            `json:"status"`
	PodIP       string            `json:"podIP,omitempty"`
	NodeName    string            `json:"nodeName,omitempty"`
	HostIP      string            `json:"hostIP,omitempty"`
	Restarts    int32             `json:"restartCount"`
	CreatedAt   time.Time         `json:"createdAt"`
	Containers  []string          `json:"containers"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

func (h *ClusterHandler) CreateCluster(c *gin.Context) {
	var req createClusterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求体解析失败: " + err.Error()})
		return
	}

	kubeconfigRaw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.Kubeconfig))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "kubeconfig 解码失败: " + err.Error()})
		return
	}

	cluster, err := h.clusterService.CreateCluster(req.Name, req.Description, kubeconfigRaw)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, toClusterResponse(cluster))
}

func (h *ClusterHandler) ListClusters(c *gin.Context) {
	clusters := h.clusterService.ListClusters()

	results := make([]clusterResponse, 0, len(clusters))
	for _, cluster := range clusters {
		clusterCopy := cluster
		results = append(results, toClusterResponse(&clusterCopy))
	}

	c.JSON(http.StatusOK, gin.H{"items": results})
}

func (h *ClusterHandler) GetCluster(c *gin.Context) {
	id := c.Param("id")

	cluster, err := h.clusterService.GetCluster(id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, service.ErrClusterNotFound) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, toClusterResponse(cluster))
}

func (h *ClusterHandler) DeleteCluster(c *gin.Context) {
	id := c.Param("id")
	if err := h.clusterService.DeleteCluster(id); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, service.ErrClusterNotFound) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *ClusterHandler) ListNamespaces(c *gin.Context) {
	id := c.Param("id")
	contextName := c.Query("context")

	clientset, err := h.clusterService.GetClientset(id, contextName)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, service.ErrClusterNotFound):
			status = http.StatusNotFound
		case errors.Is(err, service.ErrContextNotFound):
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	namespaces, err := clientset.CoreV1().Namespaces().List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取命名空间失败: " + err.Error()})
		return
	}

	results := make([]namespaceResponse, 0, len(namespaces.Items))
	for _, ns := range namespaces.Items {
		results = append(results, namespaceResponse{Name: ns.Name})
	}

	c.JSON(http.StatusOK, gin.H{"items": results})
}

func (h *ClusterHandler) ListPods(c *gin.Context) {
	id := c.Param("id")
	contextName := c.Query("context")
	namespace := strings.TrimSpace(c.DefaultQuery("namespace", "default"))

	clientset, err := h.clusterService.GetClientset(id, contextName)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, service.ErrClusterNotFound):
			status = http.StatusNotFound
		case errors.Is(err, service.ErrContextNotFound):
			status = http.StatusBadRequest
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	scope := namespace
	if namespace == "" {
		scope = "default"
	}
	if strings.EqualFold(scope, "all") {
		scope = metav1.NamespaceAll
	}

	pods, err := clientset.CoreV1().Pods(scope).List(c.Request.Context(), metav1.ListOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取 Pod 列表失败: " + err.Error()})
		return
	}

	results := make([]podResponse, 0, len(pods.Items))
	for _, pod := range pods.Items {
		containers := make([]string, 0, len(pod.Spec.Containers))
		for _, container := range pod.Spec.Containers {
			containers = append(containers, container.Name)
		}

		var restartCount int32
		for _, status := range pod.Status.ContainerStatuses {
			restartCount += status.RestartCount
		}

		results = append(results, podResponse{
			Name:        pod.Name,
			Namespace:   pod.Namespace,
			Status:      string(pod.Status.Phase),
			PodIP:       pod.Status.PodIP,
			NodeName:    pod.Spec.NodeName,
			HostIP:      pod.Status.HostIP,
			Restarts:    restartCount,
			CreatedAt:   pod.CreationTimestamp.Time,
			Containers:  containers,
			Annotations: pod.Annotations,
		})
	}

	c.JSON(http.StatusOK, gin.H{"items": results})
}

func toClusterResponse(cluster *service.Cluster) clusterResponse {
	return clusterResponse{
		ID:             cluster.ID,
		Name:           cluster.Name,
		Description:    cluster.Description,
		Contexts:       append([]string(nil), cluster.Contexts...),
		CurrentContext: cluster.CurrentContext,
		CreatedAt:      cluster.CreatedAt,
	}
}
