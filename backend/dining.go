package main

import (
	"database/sql"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type DiningHandler struct{ DB *sql.DB }
type diningItem struct {
	Name  string `json:"name"`
	Price int    `json:"price"`
}
type diningMeal struct {
	Time  string       `json:"time"`
	Items []diningItem `json:"items"`
}
type diningMenu struct {
	Date  string                `json:"date"`
	Meals map[string]diningMeal `json:"meals"`
}

var diningMeals = []string{"Breakfast", "Lunch", "Dinner"}
var diningTimes = map[string]string{"Breakfast": "8:00 – 10:00", "Lunch": "1:00 – 2:30", "Dinner": "8:00 – 9:30"}
var diningDateRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func (h *DiningHandler) List(c *gin.Context) {
	date := c.Query("date")
	if date != "" && !diningDateRE.MatchString(date) {
		c.JSON(400, gin.H{"error": "Date must be YYYY-MM-DD."})
		return
	}
	q := `SELECT m.menu_date, ml.meal_type, i.item_name, i.price FROM public.dining_menus m JOIN public.dining_menu_meals ml ON ml.menu_id=m.id LEFT JOIN public.dining_menu_items i ON i.meal_id=ml.id`
	args := []interface{}{}
	if date != "" {
		q += ` WHERE m.menu_date=$1`
		args = append(args, date)
	} else {
		q += ` WHERE m.menu_date >= CURRENT_DATE - INTERVAL '30 days'`
	}
	q += ` ORDER BY m.menu_date DESC, CASE ml.meal_type WHEN 'Breakfast' THEN 1 WHEN 'Lunch' THEN 2 WHEN 'Dinner' THEN 3 ELSE 4 END, i.sort_order, i.id`
	rows, err := h.DB.Query(q, args...)
	if err != nil {
		log.Println("dining list:", err)
		c.JSON(500, gin.H{"error": "Could not load dining menus."})
		return
	}
	defer rows.Close()
	menus := map[string]*diningMenu{}
	for rows.Next() {
		var d time.Time
		var meal string
		var name sql.NullString
		var price sql.NullInt64
		if err := rows.Scan(&d, &meal, &name, &price); err != nil {
			c.JSON(500, gin.H{"error": "Could not read dining menus."})
			return
		}
		key := d.Format("2006-01-02")
		if menus[key] == nil {
			menus[key] = &diningMenu{Date: key, Meals: map[string]diningMeal{}}
			for _, m := range diningMeals {
				menus[key].Meals[m] = diningMeal{Time: diningTimes[m], Items: []diningItem{}}
			}
		}
		m, ok := menus[key].Meals[meal]
		if !ok {
			continue
		}
		if name.Valid {
			p := 0
			if price.Valid {
				p = int(price.Int64)
			}
			m.Items = append(m.Items, diningItem{Name: name.String, Price: p})
		}
		menus[key].Meals[meal] = m
	}
	if err := rows.Err(); err != nil {
		c.JSON(500, gin.H{"error": "Could not read dining menus."})
		return
	}
	if date != "" {
		if menus[date] == nil {
			c.JSON(200, gin.H{"menu": nil})
			return
		}
		c.JSON(200, gin.H{"menu": menus[date]})
		return
	}
	out := make([]*diningMenu, 0, len(menus))
	for _, m := range menus {
		out = append(out, m)
	}
	c.JSON(200, gin.H{"menus": out})
}

func diningMenuMatches(tx *sql.Tx, menuID int64, req diningMenu) (bool, error) {
	rows, err := tx.Query(`
        SELECT ml.meal_type, ml.meal_time, i.item_name, i.price
        FROM public.dining_menu_meals ml
        LEFT JOIN public.dining_menu_items i ON i.meal_id = ml.id
        WHERE ml.menu_id = $1
        ORDER BY ml.meal_type, i.sort_order, i.id
    `, menuID)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	saved := make(map[string]diningMeal)

	for rows.Next() {
		var mealType, mealTime string
		var name sql.NullString
		var price sql.NullInt64

		if err := rows.Scan(&mealType, &mealTime, &name, &price); err != nil {
			return false, err
		}

		meal, exists := saved[mealType]
		if !exists {
			meal = diningMeal{Time: mealTime, Items: []diningItem{}}
		}

		if name.Valid {
			amount := 0
			if price.Valid {
				amount = int(price.Int64)
			}
			meal.Items = append(meal.Items, diningItem{
				Name:  strings.TrimSpace(name.String),
				Price: amount,
			})
		}
		saved[mealType] = meal
	}

	if err := rows.Err(); err != nil {
		return false, err
	}

	if len(saved) != len(diningMeals) {
		return false, nil
	}

	for _, mealType := range diningMeals {
		oldMeal, exists := saved[mealType]
		if !exists {
			return false, nil
		}

		newMeal := req.Meals[mealType]
		newTime := strings.TrimSpace(newMeal.Time)
		if newTime == "" {
			newTime = diningTimes[mealType]
		}

		if oldMeal.Time != newTime || len(oldMeal.Items) != len(newMeal.Items) {
			return false, nil
		}

		for i, item := range newMeal.Items {
			if oldMeal.Items[i].Name != strings.TrimSpace(item.Name) ||
				oldMeal.Items[i].Price != item.Price {
				return false, nil
			}
		}
	}

	return true, nil
}

func (h *DiningHandler) Save(c *gin.Context) {
	var req diningMenu
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "Invalid menu data."})
		return
	}
	if !diningDateRE.MatchString(req.Date) {
		c.JSON(400, gin.H{"error": "Choose a valid menu date."})
		return
	}
	parsed, err := time.Parse("2006-01-02", req.Date)
	if err != nil {
		c.JSON(400, gin.H{"error": "Choose a valid menu date."})
		return
	}
	for _, meal := range diningMeals {
		m, ok := req.Meals[meal]
		if !ok || len(m.Items) == 0 {
			c.JSON(400, gin.H{"error": meal + " must contain at least one item."})
			return
		}
		for _, it := range m.Items {
			if strings.TrimSpace(it.Name) == "" || it.Price < 0 {
				c.JSON(400, gin.H{"error": "Each item needs a name and a non-negative price."})
				return
			}
		}
	}
	tx, err := h.DB.Begin()
	if err != nil {
		c.JSON(500, gin.H{"error": "Could not save menu."})
		return
	}
	defer tx.Rollback()
	uid := c.GetInt64("user_id")
	var menuID int64
	err = tx.QueryRow(`INSERT INTO public.dining_menus(menu_date,created_by,updated_by) VALUES($1,$2,$2) ON CONFLICT(menu_date) DO UPDATE SET updated_by=EXCLUDED.updated_by, updated_at=NOW() RETURNING id`, parsed, uid).Scan(&menuID)
	if err != nil {
		log.Println("dining upsert menu:", err)
		c.JSON(500, gin.H{"error": "Could not save menu. Check dining database columns."})
		return
	}
	unchanged, checkErr := diningMenuMatches(tx, menuID, req)
	if checkErr != nil {
		log.Println("dining compare menu:", checkErr)
		c.JSON(500, gin.H{"error": "Could not compare existing menu."})
		return
	}

	if unchanged {
		if err = tx.Commit(); err != nil {
			c.JSON(500, gin.H{"error": "Could not finish saving menu."})
			return
		}
		c.JSON(200, gin.H{
			"message":   "Menu unchanged. No new notification sent.",
			"date":      req.Date,
			"menu_id":   menuID,
			"unchanged": true,
		})
		return
	}

	if _, err = tx.Exec(`DELETE FROM public.dining_menu_items WHERE meal_id IN (SELECT id FROM public.dining_menu_meals WHERE menu_id=$1)`, menuID); err != nil {
		log.Println("dining clear items:", err)
		c.JSON(500, gin.H{"error": "Could not replace menu items."})
		return
	}
	if _, err = tx.Exec(`DELETE FROM public.dining_menu_meals WHERE menu_id=$1`, menuID); err != nil {
		log.Println("dining replace meals:", err)
		c.JSON(500, gin.H{"error": "Could not replace menu meals."})
		return
	}
	for _, meal := range diningMeals {
		var mealID int64
		mealTime := strings.TrimSpace(req.Meals[meal].Time)
		if mealTime == "" {
			mealTime = diningTimes[meal]
		}
		if err = tx.QueryRow(`INSERT INTO public.dining_menu_meals(menu_id,meal_type,meal_time) VALUES($1,$2,$3) RETURNING id`, menuID, meal, mealTime).Scan(&mealID); err != nil {
			log.Println("dining insert meal:", err)
			c.JSON(500, gin.H{"error": "Could not save meal."})
			return
		}
		for i, it := range req.Meals[meal].Items {
			if _, err = tx.Exec(`INSERT INTO public.dining_menu_items(meal_id,item_name,price,sort_order) VALUES($1,$2,$3,$4)`, mealID, strings.TrimSpace(it.Name), it.Price, i); err != nil {
				log.Println("dining insert item:", err)
				c.JSON(500, gin.H{"error": "Could not save meal items."})
				return
			}
		}
	}
	// Notify all students only after the complete menu has been saved successfully.
	_, err = tx.Exec(`INSERT INTO public.notifications(recipient_user_id,actor_user_id,message,is_read,dining_date) SELECT id,$1,$2,FALSE,$3::date FROM public.users WHERE role='student' AND id<>$1`, uid, "Dining menu updated for "+req.Date, req.Date)
	if err != nil {
		log.Println("dining notifications:", err)
		c.JSON(500, gin.H{"error": "Menu saved but student notifications could not be created."})
		return
	}
	if err = tx.Commit(); err != nil {
		log.Println("dining commit:", err)
		c.JSON(500, gin.H{"error": "Could not finish saving menu."})
		return
	}
	c.JSON(200, gin.H{"message": "Dining menu saved.", "date": req.Date, "menu_id": menuID})
}

func (h *DiningHandler) Delete(c *gin.Context) {
	date := c.Param("date")
	if !diningDateRE.MatchString(date) {
		c.JSON(400, gin.H{"error": "Invalid menu date."})
		return
	}
	tx, err := h.DB.Begin()
	if err != nil {
		c.JSON(500, gin.H{"error": "Could not delete menu."})
		return
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRow(`SELECT id FROM public.dining_menus WHERE menu_date=$1`, date).Scan(&id)
	if err == sql.ErrNoRows {
		c.JSON(404, gin.H{"error": "Menu not found."})
		return
	}
	if err != nil {
		log.Println("dining find delete:", err)
		c.JSON(500, gin.H{"error": "Could not delete menu."})
		return
	}
	if _, err = tx.Exec(`DELETE FROM public.dining_menu_items WHERE meal_id IN (SELECT id FROM public.dining_menu_meals WHERE menu_id=$1)`, id); err != nil {
		c.JSON(500, gin.H{"error": "Could not delete menu items."})
		return
	}
	if _, err = tx.Exec(`DELETE FROM public.dining_menu_meals WHERE menu_id=$1`, id); err != nil {
		c.JSON(500, gin.H{"error": "Could not delete meals."})
		return
	}
	if _, err = tx.Exec(`DELETE FROM public.dining_menus WHERE id=$1`, id); err != nil {
		c.JSON(500, gin.H{"error": "Could not delete menu."})
		return
	}
	if err = tx.Commit(); err != nil {
		c.JSON(500, gin.H{"error": "Could not finish deleting menu."})
		return
	}
	c.JSON(200, gin.H{"message": "Menu deleted."})
}
func registerDiningRoutes(secured *gin.RouterGroup, h *DiningHandler) {
	g := secured.Group("/dining")
	g.GET("/menus", h.List)
	g.POST("/menus", RequireRoles(DiningRoles...), h.Save)
	g.PUT("/menus/:date", RequireRoles(DiningRoles...), h.Save)
	g.DELETE("/menus/:date", RequireRoles(DiningRoles...), h.Delete)
}
