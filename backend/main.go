package main

import (
	"database/sql"
	_ "embed"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

//go:embed schema.sql
var schemaSQL string

// newRouter builds every route. main() and the integration tests use the same function.
func newRouter(db *sql.DB, uploadDir string) *gin.Engine {
	router := gin.Default()

	// CORS middleware for local development
	router.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	})

	// Registration API
	authHandler := &AuthHandler{DB: db}
	router.POST("/api/register", authHandler.Register)

	router.POST("/api/login", authHandler.Login)

	// Logged-in routes
	secured := router.Group("/api", AuthRequired(db))
	secured.GET("/me", authHandler.Me)

	// Admin panel authorization groups for existing feature APIs:
	//   provost -> everything, admin_dining -> dining, admin_payment -> payments,
	//   admin_maintenance -> notices + complaints. Personnel management is registered below.
	secured.Group("/admin/dining", RequireRoles(DiningRoles...))
	secured.Group("/admin/payments", RequireRoles(PaymentRoles...))
	secured.Group("/admin/notices", RequireRoles(MaintenanceRoles...))
	secured.Group("/admin/complaints", RequireRoles(MaintenanceRoles...))
	peopleHandler := &PeopleHandler{DB: db}
	registerPeopleRoutes(secured, peopleHandler)
	secured.GET("/admin/students", RequireRoles(RoleProvost), peopleHandler.ListStudents)
	directoryHandler := &DirectoryHandler{DB: db}
	secured.GET("/directory", directoryHandler.List)
	registerStudentProfileRoutes(secured, NewStudentProfileHandler(db, uploadDir))
	registerNoticeRoutes(secured, &NoticeHandler{DB: db})
	diningHandler := &DiningHandler{DB: db}
	registerDiningRoutes(secured, diningHandler)
	registerComplaintRoutes(secured, &ComplaintHandler{DB: db})
	communityHandler := &CommunityHandler{DB: db, UploadDir: uploadDir}
	registerCommunityRoutes(secured, communityHandler)
	registerNotificationRoutes(secured, &NotificationHandler{DB: db})
	registerLateEntryRoutes(secured, &LateEntryHandler{DB: db})
	registerPaymentRoutes(secured, &PaymentHandler{DB: db})
	router.Static("/uploads/community", filepath.Join(uploadDir, "community"))

	// Backend health check
	router.GET("/api/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"message": "HallEase backend is running",
		})
	})

	// Database health check
	router.GET("/api/health/db", func(c *gin.Context) {
		if err := db.Ping(); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"message": "Database connection failed",
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"message":  "Database connected successfully",
			"database": "hallease_db",
		})
	})

	return router
}

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("Could not load .env file")
	}

	// fail at start-up, not at the first login, when the signing secret is not configured
	if _, err := jwtSecret(); err != nil {
		log.Fatal(err, " - set a random value of at least 32 characters in backend/.env")
	}

	db, err := ConnectDatabase()
	if err != nil {
		log.Fatal("Database connection failed: ", err)
	}
	defer db.Close()

	log.Println("PostgreSQL connected successfully!")

	// create / update tables, then bootstrap only the default Provost account
	if _, err := db.Exec(schemaSQL); err != nil {
		log.Fatal("Could not apply schema.sql: ", err)
	}
	SeedProvostAccount(db)

	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "uploads"
	}
	if err := os.MkdirAll(uploadDir, 0o750); err != nil {
		log.Fatal("Could not create upload folder: ", err)
	}

	router := newRouter(db, uploadDir)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Fatal(router.Run(":" + port))
}
