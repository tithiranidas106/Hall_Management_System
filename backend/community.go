package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type CommunityHandler struct {
	DB        *sql.DB
	UploadDir string
}

type CommunityPostRequest struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	Price *int   `json:"price"`
	Image string `json:"img"`
}

type CommunityPost struct {
	ID             int64          `json:"id"`
	UserID         int64          `json:"user_id"`
	Name           string         `json:"name"`
	Type           string         `json:"type"`
	Text           string         `json:"text"`
	Price          *int           `json:"price"`
	Image          string         `json:"img"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	ReactionCounts map[string]int `json:"reaction_counts"`
	MyReaction     string         `json:"my_reaction"`
	CommentCount   int            `json:"comment_count"`
}

type CommunityComment struct {
	ID              int64     `json:"id"`
	PostID          int64     `json:"post_id"`
	UserID          int64     `json:"user_id"`
	ParentCommentID *int64    `json:"parent_comment_id"`
	Name            string    `json:"name"`
	Text            string    `json:"text"`
	CreatedAt       time.Time `json:"created_at"`
}

var communityReactions = map[string]bool{"👍": true, "❤️": true, "😂": true, "😮": true}
var communityPostTypes = map[string]bool{"General": true, "Buy & Sell": true, "Lost & Found": true}

func communityID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID."})
		return 0, false
	}
	return id, true
}

func (h *CommunityHandler) ListPosts(c *gin.Context) {
	uid := c.GetInt64("user_id")
	rows, err := h.DB.Query(`
		SELECT p.id, p.user_id, COALESCE(u.name,'Former member'), p.type, p.text, p.price,
		       COALESCE(p.img,''), p.created_at, p.updated_at,
		       COALESCE((SELECT r.emoji FROM public.community_reactions r WHERE r.post_id=p.id AND r.user_id=$1 LIMIT 1),''),
		       (SELECT COUNT(*) FROM public.community_comments cm WHERE cm.post_id=p.id)
		FROM public.community_posts p
		LEFT JOIN public.users u ON u.id=p.user_id
		WHERE ($2::text='' OR p.type=$2)
		ORDER BY p.created_at DESC, p.id DESC`, uid, strings.TrimSpace(c.Query("type")))
	if err != nil {
		log.Println("community list:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load community posts."})
		return
	}
	defer rows.Close()
	posts := make([]CommunityPost, 0)
	for rows.Next() {
		var x CommunityPost
		var price sql.NullInt64
		if err := rows.Scan(&x.ID, &x.UserID, &x.Name, &x.Type, &x.Text, &price, &x.Image, &x.CreatedAt, &x.UpdatedAt, &x.MyReaction, &x.CommentCount); err != nil {
			log.Println("community scan:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load community posts."})
			return
		}
		if price.Valid {
			v := int(price.Int64)
			x.Price = &v
		}
		x.ReactionCounts = map[string]int{}
		countRows, qerr := h.DB.Query(`SELECT emoji, COUNT(*) FROM public.community_reactions WHERE post_id=$1 GROUP BY emoji`, x.ID)
		if qerr != nil {
			log.Println("community reactions:", qerr)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load reactions."})
			return
		}
		for countRows.Next() {
			var emoji string
			var count int
			if err := countRows.Scan(&emoji, &count); err != nil {
				countRows.Close()
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load reactions."})
				return
			}
			x.ReactionCounts[emoji] = count
		}
		countRows.Close()
		posts = append(posts, x)
	}
	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load community posts."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"posts": posts, "total": len(posts)})
}

func cleanCommunityPost(r *CommunityPostRequest) {
	r.Type = strings.TrimSpace(r.Type)
	r.Text = strings.TrimSpace(r.Text)
	r.Image = strings.TrimSpace(r.Image)
}
func validateCommunityPost(r CommunityPostRequest) string {
	if !communityPostTypes[r.Type] {
		return "Select a valid post type."
	}
	if len([]rune(r.Text)) > 5000 {
		return "Post text must be at most 5000 characters."
	}
	if r.Text == "" && r.Image == "" {
		return "Write something or add a photo first."
	}
	if r.Price != nil && (*r.Price < 0 || *r.Price > 100000000) {
		return "Enter a valid price."
	}
	if r.Type != "Buy & Sell" && r.Price != nil {
		return "Price is only available for Buy & Sell posts."
	}
	return ""
}
func bindCommunityPost(c *gin.Context) (CommunityPostRequest, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var r CommunityPostRequest
	if err := c.ShouldBindJSON(&r); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request."})
		return r, false
	}
	cleanCommunityPost(&r)
	if msg := validateCommunityPost(r); msg != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": msg})
		return r, false
	}
	return r, true
}

func (h *CommunityHandler) CreatePost(c *gin.Context) {
	r, ok := bindCommunityPost(c)
	if !ok {
		return
	}
	uid := c.GetInt64("user_id")
	var id int64
	err := h.DB.QueryRow(`INSERT INTO public.community_posts(user_id,type,text,price,img) VALUES($1,$2,$3,$4,NULLIF($5,'')) RETURNING id`, uid, r.Type, r.Text, r.Price, r.Image).Scan(&id)
	if err != nil {
		log.Println("community create:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not publish post."})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Post published.", "id": id})
}
func (h *CommunityHandler) UpdatePost(c *gin.Context) {
	id, ok := communityID(c)
	if !ok {
		return
	}
	r, ok := bindCommunityPost(c)
	if !ok {
		return
	}
	res, err := h.DB.Exec(`UPDATE public.community_posts SET type=$1,text=$2,price=$3,img=NULLIF($4,''),updated_at=NOW() WHERE id=$5 AND user_id=$6`, r.Type, r.Text, r.Price, r.Image, id, c.GetInt64("user_id"))
	if err != nil {
		log.Println("community update:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not update post."})
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		var exists bool
		_ = h.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM public.community_posts WHERE id=$1)`, id).Scan(&exists)
		if exists {
			c.JSON(http.StatusForbidden, gin.H{"error": "You can only edit your own post."})
		} else {
			c.JSON(http.StatusNotFound, gin.H{"error": "Post not found."})
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Post updated."})
}
func (h *CommunityHandler) DeletePost(c *gin.Context) {
	id, ok := communityID(c)
	if !ok {
		return
	}
	res, err := h.DB.Exec(`DELETE FROM public.community_posts WHERE id=$1 AND user_id=$2`, id, c.GetInt64("user_id"))
	if err != nil {
		log.Println("community delete:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not delete post."})
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		var exists bool
		_ = h.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM public.community_posts WHERE id=$1)`, id).Scan(&exists)
		if exists {
			c.JSON(http.StatusForbidden, gin.H{"error": "You can only delete your own post."})
		} else {
			c.JSON(http.StatusNotFound, gin.H{"error": "Post not found."})
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Post deleted."})
}
func (h *CommunityHandler) React(c *gin.Context) {
	id, ok := communityID(c)
	if !ok {
		return
	}
	var req struct {
		Emoji string `json:"emoji"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid reaction."})
		return
	}
	if !communityReactions[req.Emoji] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unsupported reaction."})
		return
	}
	uid := c.GetInt64("user_id")
	tx, err := h.DB.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save reaction."})
		return
	}
	defer tx.Rollback()
	var owner int64
	if err = tx.QueryRow(`SELECT user_id FROM public.community_posts WHERE id=$1 FOR UPDATE`, id).Scan(&owner); errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Post not found."})
		return
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save reaction."})
		return
	}
	var existing string
	lookupErr := tx.QueryRow(`SELECT emoji FROM public.community_reactions WHERE post_id=$1 AND user_id=$2`, id, uid).Scan(&existing)
	changed := false
	if lookupErr == nil && existing == req.Emoji {
		_, err = tx.Exec(`DELETE FROM public.community_reactions WHERE post_id=$1 AND user_id=$2`, id, uid)
	} else if errors.Is(lookupErr, sql.ErrNoRows) {
		_, err = tx.Exec(`INSERT INTO public.community_reactions(post_id,user_id,emoji) VALUES($1,$2,$3)`, id, uid, req.Emoji)
		changed = true
	} else if lookupErr == nil {
		_, err = tx.Exec(`UPDATE public.community_reactions SET emoji=$1,created_at=NOW() WHERE post_id=$2 AND user_id=$3`, req.Emoji, id, uid)
		changed = true
	} else {
		err = lookupErr
	}
	if err != nil {
		log.Println("community react:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save reaction."})
		return
	}
	if owner != uid && changed {
		_, _ = tx.Exec(`INSERT INTO public.notifications(recipient_user_id,actor_user_id,post_id,message,is_read) VALUES($1,$2,$3,$4,FALSE)`, owner, uid, id, "reacted "+req.Emoji+" to your post")
	}
	if err = tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not save reaction."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Reaction saved."})
}
func (h *CommunityHandler) ListComments(c *gin.Context) {
	id, ok := communityID(c)
	if !ok {
		return
	}
	rows, err := h.DB.Query(`SELECT cm.id,cm.post_id,cm.user_id,cm.parent_comment_id,
		COALESCE(u.name,'Former member'),cm.text,cm.created_at
		FROM public.community_comments cm
		LEFT JOIN public.users u ON u.id=cm.user_id
		WHERE cm.post_id=$1
		ORDER BY cm.created_at ASC,cm.id ASC`, id)
	if err != nil {
		log.Println("community list comments:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load comments."})
		return
	}
	defer rows.Close()
	out := make([]CommunityComment, 0)
	for rows.Next() {
		var x CommunityComment
		var parent sql.NullInt64
		if err := rows.Scan(&x.ID, &x.PostID, &x.UserID, &parent, &x.Name, &x.Text, &x.CreatedAt); err != nil {
			log.Println("community scan comment:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load comments."})
			return
		}
		if parent.Valid {
			v := parent.Int64
			x.ParentCommentID = &v
		}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load comments."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"comments": out})
}

func (h *CommunityHandler) AddComment(c *gin.Context) {
	postID, ok := communityID(c)
	if !ok {
		return
	}
	var req struct {
		Text            string `json:"text"`
		ParentCommentID *int64 `json:"parent_comment_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid comment."})
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	if req.Text == "" || len([]rune(req.Text)) > 2000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Comment must contain 1–2000 characters."})
		return
	}
	if req.ParentCommentID != nil && *req.ParentCommentID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parent comment."})
		return
	}

	uid := c.GetInt64("user_id")
	tx, err := h.DB.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not add comment."})
		return
	}
	defer tx.Rollback()

	var postOwner int64
	if err := tx.QueryRow(`SELECT user_id FROM public.community_posts WHERE id=$1 FOR SHARE`, postID).Scan(&postOwner); errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Post not found."})
		return
	} else if err != nil {
		log.Println("community comment post:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not add comment."})
		return
	}

	var parentOwner int64
	if req.ParentCommentID != nil {
		err := tx.QueryRow(`SELECT user_id FROM public.community_comments WHERE id=$1 AND post_id=$2 FOR SHARE`, *req.ParentCommentID, postID).Scan(&parentOwner)
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "The comment you are replying to was not found."})
			return
		}
		if err != nil {
			log.Println("community comment parent:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not add reply."})
			return
		}
	}

	var commentID int64
	err = tx.QueryRow(`INSERT INTO public.community_comments(post_id,user_id,parent_comment_id,text)
		VALUES($1,$2,$3,$4) RETURNING id`, postID, uid, req.ParentCommentID, req.Text).Scan(&commentID)
	if err != nil {
		log.Println("community comment insert:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not add comment."})
		return
	}

	// Notify the post owner for a new top-level comment. For replies, notify the
	// parent-comment author and also the post owner (once each, never the actor).
	recipients := make([]int64, 0, 2)
	addRecipient := func(recipient int64) {
		if recipient == uid {
			return
		}
		for _, existing := range recipients {
			if existing == recipient {
				return
			}
		}
		recipients = append(recipients, recipient)
	}
	message := "commented on your post"
	if req.ParentCommentID != nil {
		message = "replied to your comment"
		addRecipient(parentOwner)
	}
	addRecipient(postOwner)

	for _, recipient := range recipients {
		if _, err := tx.Exec(`INSERT INTO public.notifications
			(recipient_user_id,actor_user_id,post_id,comment_id,message,is_read)
			VALUES($1,$2,$3,$4,$5,FALSE)`, recipient, uid, postID, commentID, message); err != nil {
			log.Println("community comment notification:", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Comment was not saved because its notification could not be created."})
			return
		}
	}
	if err := tx.Commit(); err != nil {
		log.Println("community comment commit:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not add comment."})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Comment added.", "id": commentID})
}

func (h *CommunityHandler) DeleteComment(c *gin.Context) {
	id, ok := communityID(c)
	if !ok {
		return
	}
	res, err := h.DB.Exec(`DELETE FROM public.community_comments WHERE id=$1 AND user_id=$2`, id, c.GetInt64("user_id"))
	if err != nil {
		log.Println("community delete comment:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not delete comment."})
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		var exists bool
		_ = h.DB.QueryRow(`SELECT EXISTS(SELECT 1 FROM public.community_comments WHERE id=$1)`, id).Scan(&exists)
		if exists {
			c.JSON(http.StatusForbidden, gin.H{"error": "You can only delete your own comment."})
		} else {
			c.JSON(http.StatusNotFound, gin.H{"error": "Comment not found."})
		}
		return
	}
	// The migration adds ON DELETE CASCADE from notifications.comment_id and
	// replies.parent_comment_id, so only notifications/replies for this thread are removed.
	c.JSON(http.StatusOK, gin.H{"message": "Comment and its related replies/notifications deleted."})
}

func (h *CommunityHandler) UploadImage(c *gin.Context) {
	file, header, err := c.Request.FormFile("photo")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Choose an image."})
		return
	}
	defer file.Close()
	if header.Size > 5<<20 {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Image must be 5 MB or smaller."})
		return
	}
	buf := make([]byte, 512)
	n, _ := file.Read(buf)
	contentType := http.DetectContentType(buf[:n])
	exts := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}
	ext, ok := exts[contentType]
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Use a JPG, PNG or WebP image."})
		return
	}
	if _, err = file.Seek(0, 0); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Could not read image."})
		return
	}
	dir := filepath.Join(h.UploadDir, "community")
	if err = os.MkdirAll(dir, 0o750); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not store image."})
		return
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not store image."})
		return
	}
	name := hex.EncodeToString(raw) + ext
	dst := filepath.Join(dir, name)
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not store image."})
		return
	}
	_, copyErr := io.Copy(out, file)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(dst)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not store image."})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"url": "/uploads/community/" + name})
}

func registerCommunityRoutes(secured *gin.RouterGroup, h *CommunityHandler) {
	g := secured.Group("/community")
	g.GET("/posts", h.ListPosts)
	g.POST("/posts", h.CreatePost)
	g.PUT("/posts/:id", h.UpdatePost)
	g.DELETE("/posts/:id", h.DeletePost)
	g.POST("/posts/:id/reactions", h.React)
	g.GET("/posts/:id/comments", h.ListComments)
	g.POST("/posts/:id/comments", h.AddComment)
	g.DELETE("/comments/:id", h.DeleteComment)
	g.POST("/upload", h.UploadImage)
}
