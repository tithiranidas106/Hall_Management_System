package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// AuthRequired checks the "Authorization: Bearer <token>" header (signature, HS256 only,
// expiry required) and then loads the user's CURRENT role from the database, so a changed
// or deleted account takes effect immediately and the role never comes from the client.
func AuthRequired(db *sql.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := strings.TrimSpace(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "))
		if raw == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Please log in."})
			return
		}

		secret, err := jwtSecret()
		if err != nil {
			log.Println("auth:", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Authentication is not available."})
			return
		}

		token, err := jwt.Parse(raw, func(*jwt.Token) (interface{}, error) { return secret, nil },
			jwt.WithValidMethods([]string{"HS256"}),
			jwt.WithExpirationRequired())
		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Session expired. Please log in again."})
			return
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		uid, _ := claims["user_id"].(float64)
		if !ok || uid <= 0 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token."})
			return
		}

		var role string
		err = db.QueryRow(`SELECT role FROM public.users WHERE id = $1`, int64(uid)).Scan(&role)
		if errors.Is(err, sql.ErrNoRows) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Account no longer exists."})
			return
		}
		if err != nil {
			log.Println("auth: database error:", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Authentication failed. Please try again."})
			return
		}

		c.Set("user_id", int64(uid))
		c.Set("role", role)
		c.Next()
	}
}

// RequireRoles allows the request only for the listed roles (use after AuthRequired).
func RequireRoles(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role := c.GetString("role")
		for _, r := range roles {
			if r == role {
				c.Next()
				return
			}
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "You do not have access to this section."})
	}
}
