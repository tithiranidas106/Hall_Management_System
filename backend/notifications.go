package main

import (
	"database/sql"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

type NotificationHandler struct{ DB *sql.DB }

type Notification struct {
	ID          int64   `json:"id"`
	UserID      int64   `json:"user_id"`
	ActorUserID *int64  `json:"actor_user_id"`
	ActorName   string  `json:"actor_name"`
	PostID      *int64  `json:"post_id"`
	NoticeID    *int64  `json:"notice_id"`
	DiningDate  *string `json:"dining_date"`
	CommentID   *int64  `json:"comment_id"`
	Message     string  `json:"message"`
	Type        string  `json:"type"`
	IsRead      bool    `json:"is_read"`
	CreatedAt   string  `json:"created_at"`
}

func (h *NotificationHandler) List(c *gin.Context) {
	uid := c.GetInt64("user_id")
	limit := 50
	if raw := c.Query("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	rows, err := h.DB.Query(`SELECT n.id,n.recipient_user_id,n.actor_user_id,COALESCE(u.name,''),n.post_id,n.notice_id,n.dining_date,n.comment_id,n.message,n.type,n.is_read,n.created_at
		FROM public.notifications n LEFT JOIN public.users u ON u.id=n.actor_user_id
		WHERE n.recipient_user_id=$1 ORDER BY n.created_at DESC,n.id DESC LIMIT $2`, uid, limit)
	if err != nil {
		log.Println("notifications list:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load notifications."})
		return
	}
	defer rows.Close()
	items := make([]Notification, 0)
	for rows.Next() {
		var x Notification
		var actor, post, notice, comment sql.NullInt64
		var diningDate sql.NullTime
		var created time.Time
		if err := rows.Scan(&x.ID, &x.UserID, &actor, &x.ActorName, &post, &notice, &diningDate, &comment, &x.Message, &x.Type, &x.IsRead, &created); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load notifications."})
			return
		}
		if actor.Valid {
			v := actor.Int64
			x.ActorUserID = &v
		}
		if post.Valid {
			v := post.Int64
			x.PostID = &v
		}
		if notice.Valid {
			v := notice.Int64
			x.NoticeID = &v
		}
		if comment.Valid {
			v := comment.Int64
			x.CommentID = &v
		}
		if diningDate.Valid {
			v := diningDate.Time.Format("2006-01-02")
			x.DiningDate = &v
		}
		x.CreatedAt = created.UTC().Format(time.RFC3339)
		items = append(items, x)
	}
	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load notifications."})
		return
	}
	var unread int
	if err := h.DB.QueryRow(`SELECT COUNT(*) FROM public.notifications WHERE recipient_user_id=$1 AND is_read=FALSE`, uid).Scan(&unread); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not count notifications."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"notifications": items, "unread_count": unread, "total": len(items)})
}
func (h *NotificationHandler) UnreadCount(c *gin.Context) {
	var n int
	if err := h.DB.QueryRow(`SELECT COUNT(*) FROM public.notifications WHERE recipient_user_id=$1 AND is_read=FALSE`, c.GetInt64("user_id")).Scan(&n); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not count notifications."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"unread_count": n})
}
func (h *NotificationHandler) MarkRead(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid notification ID."})
		return
	}
	res, err := h.DB.Exec(`UPDATE public.notifications SET is_read=TRUE WHERE id=$1 AND recipient_user_id=$2`, id, c.GetInt64("user_id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not update notification."})
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Notification not found."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Notification marked as read."})
}
func (h *NotificationHandler) MarkAllRead(c *gin.Context) {
	if _, err := h.DB.Exec(`UPDATE public.notifications SET is_read=TRUE WHERE recipient_user_id=$1 AND is_read=FALSE`, c.GetInt64("user_id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not update notifications."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "All notifications marked as read."})
}
func registerNotificationRoutes(secured *gin.RouterGroup, h *NotificationHandler) {
	g := secured.Group("/notifications")
	g.GET("", h.List)
	g.GET("/unread-count", h.UnreadCount)
	g.PUT("/:id/read", h.MarkRead)
	g.PUT("/read-all", h.MarkAllRead)
}
