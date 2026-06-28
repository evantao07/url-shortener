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

	"errors"

	"regexp"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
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
	URL         string `json:"url" binding:"required"`
	CustomAlias string `json:"custom_alias"`
	ExpiresAt   string `json:"expires_at"`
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

var errAliasTaken = errors.New("custom alias is already taken")

func createShortLink(ctx context.Context, db *sql.DB, originalURL string, customAlias string, expiresAt *time.Time) (string, error) {
	if customAlias != "" {
		_, err := db.ExecContext(
			ctx,
			"INSERT INTO urls (original_url, short_code, is_custom_alias, expires_at) VALUES (?, ?, ?, ?)",
			originalURL,
			customAlias,
			true,
			expiresAt,
		)
		if err != nil {
			var mysqlErr *mysql.MySQLError
			if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
				return "", errAliasTaken
			}

			return "", err
		}

		return customAlias, nil
	}

	const maxAttempts = 5

	for attempt := 0; attempt < maxAttempts; attempt++ {
		shortCode, err := generateShortCode(6)
		if err != nil {
			return "", err
		}

		_, err = db.ExecContext(
			ctx,
			"INSERT INTO urls (original_url, short_code, expires_at) VALUES (?, ?, ?)",
			originalURL,
			shortCode,
			expiresAt,
		)
		if err == nil {
			return shortCode, nil
		}

		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			continue
		}

		return "", err
	}

	return "", errors.New("failed to generate unique short code")
}

func isValidAlias(alias string) bool {
	if len(alias) < 3 || len(alias) > 32 {
		return false
	}

	pattern := regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
	return pattern.MatchString(alias)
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

		if req.CustomAlias != "" && !isValidAlias(req.CustomAlias) {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "custom_alias must be 3-32 characters and contain only letters, numbers, hyphens, or underscores",
			})
			return
		}

		var expiresAt *time.Time

		if req.ExpiresAt != "" {
			parsedExpiresAt, err := time.Parse(time.RFC3339, req.ExpiresAt)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{
					"error": "expires_at must be a valid RFC3339 timestamp",
				})
				return
			}

			if !parsedExpiresAt.After(time.Now().UTC()) {
				c.JSON(http.StatusBadRequest, gin.H{
					"error": "expires_at must be in the future",
				})
				return
			}

			expiresAt = &parsedExpiresAt
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		shortCode, err := createShortLink(ctx, db, req.URL, req.CustomAlias, expiresAt)
		if err != nil {
			if errors.Is(err, errAliasTaken) {
				c.JSON(http.StatusConflict, gin.H{
					"error": "custom_alias is already taken",
				})
				return
			}

			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "failed to create short link",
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

	router.GET("/:shortCode", func(c *gin.Context) {
		shortCode := c.Param("shortCode")

		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		var originalURL string
		var expiresAt sql.NullTime

		err := db.QueryRowContext(
			ctx,
			"SELECT original_url, expires_at FROM urls WHERE short_code = ?",
			shortCode,
		).Scan(&originalURL, &expiresAt)

		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{
				"error": "short link not found",
			})
			return
		}

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "failed to look up short link",
			})
			return
		}

		if expiresAt.Valid && time.Now().UTC().After(expiresAt.Time) {
			c.JSON(http.StatusGone, gin.H{
				"error": "short link has expired",
			})
			return
		}

		_, err = db.ExecContext(
			ctx,
			"UPDATE urls SET click_count = click_count + 1 WHERE short_code = ?",
			shortCode,
		)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "failed to update click count",
			})
			return
		}

		c.Redirect(http.StatusFound, originalURL)
	})

	router.Run(":" + port)
	//WOW you're actually reading this, easter egg #4.
	//did you find the other others? :)
}
