package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
)

func getEnv(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func connectMySQL() (*sql.DB, error) {
	user := getEnv("MYSQL_USER", "root")
	password := getEnv("MYSQL_PASSWORD", "password")
	host := getEnv("MYSQL_HOST", "mysql")
	port := getEnv("MYSQL_PORT", "3306")
	database := getEnv("MYSQL_DATABASE", "url_shortener")

	dsn := fmt.Sprintf(
		"%s:%s@tcp(%s:%s)/%s?parseTime=true",
		user,
		password,
		host,
		port,
		database,
	)

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}

	return db, nil
}

func connectRedis() *redis.Client {
	addr := getEnv("REDIS_ADDR", "redis:6379")

	client := redis.NewClient(&redis.Options{
		Addr: addr,
	})

	return client
}

type shortenRequest struct {
	URL string `json:"url" binding:"required"`
}

type shortenResponse struct {
	OriginalURL string `json:"original_url"`
	ShortCode   string `json:"short_code"`
	ShortURL    string `json:"short_url"`
}

func isValidURL(rawURL string) bool {
	parsedURL, err := url.ParseRequestURI(rawURL)
	if err != nil {
		return false
	}

	return parsedURL.Scheme == "http" || parsedURL.Scheme == "https"
}

func generateShortCode(length int) (string, error) {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}

	for i := range bytes {
		bytes[i] = charset[int(bytes[i])%len(charset)]
	}

	return string(bytes), nil
}

func main() {
	port := getEnv("PORT", "8080")

	db, err := connectMySQL()
	if err != nil {
		panic(err)
	}
	defer db.Close()

	redisClient := connectRedis()
	defer redisClient.Close()

	router := gin.Default()
	if err := router.SetTrustedProxies(nil); err != nil {
		panic(err)
	}

	router.GET("/health", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		mysqlStatus := "connected"
		redisStatus := "connected"

		if err := db.PingContext(ctx); err != nil {
			mysqlStatus = "disconnected"
		}

		if err := redisClient.Ping(ctx).Err(); err != nil {
			redisStatus = "disconnected"
		}

		statusCode := http.StatusOK
		overallStatus := "ok"

		if mysqlStatus != "connected" || redisStatus != "connected" {
			statusCode = http.StatusServiceUnavailable
			overallStatus = "error"
		}

		c.JSON(statusCode, gin.H{
			"status": overallStatus,
			"mysql":  mysqlStatus,
			"redis":  redisStatus,
		})
	})

	router.POST("/api/shorten", func(c *gin.Context) {
		var req shortenRequest

		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "url is required",
			})
			return
		}

		if !isValidURL(req.URL) {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "url must be a valid http or https URL",
			})
			return
		}

		shortCode, err := generateShortCode(6)

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "failed to generate short code",
			})
			return
		}

		baseURL := getEnv("BASE_URL", "http://localhost:8080")

		c.JSON(http.StatusOK, shortenResponse{
			OriginalURL: req.URL,
			ShortCode:   shortCode,
			ShortURL:    baseURL + "/" + shortCode,
		})
	})

	router.Run(":" + port)
	//WOW you're actually reading this, easter egg #4.
	//did you find the other others? :)
}
