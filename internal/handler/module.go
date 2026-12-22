package handler

import (
	"net/http"

	"github.com/e-spl/e-sp-line2/internal/service"
	"github.com/gin-gonic/gin"
)

// ListModules lists registered modules. Optional query filters:
//
//	?scope=global
//	?default_global=true
func ListModules(moduleService *service.ModuleService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var descriptors = moduleService.List()
		if c.Query("scope") == "global" {
			descriptors = moduleService.Global()
		}
		if c.Query("default_global") == "true" {
			descriptors = moduleService.DefaultGlobal()
		}
		c.JSON(http.StatusOK, gin.H{
			"data":  descriptors,
			"total": len(descriptors),
		})
	}
}

// GetModule returns one registered module by ID.
func GetModule(moduleService *service.ModuleService) gin.HandlerFunc {
	return func(c *gin.Context) {
		descriptor, ok := moduleService.Get(c.Param("id"))
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "module not found"})
			return
		}
		c.JSON(http.StatusOK, descriptor)
	}
}

// GetModuleHealth returns the live health of every bound module.
func GetModuleHealth(moduleService *service.ModuleService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": moduleService.Health(c.Request.Context())})
	}
}
