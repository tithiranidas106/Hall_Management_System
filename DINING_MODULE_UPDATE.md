# HallEase Dining Module Update

This update replaces the old localStorage-based Dining pages with authenticated PostgreSQL API calls.

## API
- `GET /api/dining/menus` — list recent, current and future menus (last 30 days onward).
- `GET /api/dining/menus?date=YYYY-MM-DD` — fetch one date.
- `POST /api/dining/menus` — create/update a menu (Provost or Dining Admin).
- `PUT /api/dining/menus/:date` — update a menu (Provost or Dining Admin).
- `DELETE /api/dining/menus/:date` — delete a menu (Provost or Dining Admin).

## Expected existing database columns
The backend uses the existing Dining tables and does not drop or truncate them:
- `dining_menus(id, menu_date, created_by, updated_by, updated_at)` with a unique constraint on `menu_date`.
- `dining_menu_meals(id, menu_id, meal_type)`.
- `dining_menu_items(id, meal_id, item_name, price, sort_order)`.
- `notifications(recipient_user_id, actor_user_id, message, is_read)`.

The update does not include a database migration because the project already contains these Dining tables. If your local table uses different item column names, share `\\d+` output for those tables before applying any schema change.

## Run
1. Copy your existing `backend/.env` into this project's `backend/` folder (do not share it).
2. In `backend/`, run `gofmt -w dining.go main.go` and `go test ./...`.
3. Start backend with `go run .`.
4. Serve the project root with `python3 -m http.server 5501`.

No other feature modules were intentionally edited. The existing `js/data.js` demo helpers remain for any other pages, but Dining pages no longer call `getMenu`, `saveMenu`, or `getMenuHistory`.
