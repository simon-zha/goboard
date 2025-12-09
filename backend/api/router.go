package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"goboard/service"
)

func RegisterRoutes(r *gin.Engine, clusterService *service.ClusterService) {
	api := r.Group("/api")

	api.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	clusterHandler := NewClusterHandler(clusterService)
	api.POST("/clusters", clusterHandler.CreateCluster)
	api.GET("/clusters", clusterHandler.ListClusters)
	api.GET("/clusters/:id", clusterHandler.GetCluster)
	api.DELETE("/clusters/:id", clusterHandler.DeleteCluster)
	api.GET("/clusters/:id/namespaces", clusterHandler.ListNamespaces)
	api.GET("/clusters/:id/pods", clusterHandler.ListPods)
}
