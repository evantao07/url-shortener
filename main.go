package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func main() {
	// Creates a Gin router with logger and recovery middleware
	router := gin.Default()

	router.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"message": "Gin server is running",
		})
	})

	// Health check route
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})

	// Start server on port 8080
	router.Run(":8080")
}
