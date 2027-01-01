package main

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"Seud-Behru/addis-eats-capstone/internal/auth"
	"Seud-Behru/addis-eats-capstone/internal/complaint"
	"Seud-Behru/addis-eats-capstone/internal/menu"
	"Seud-Behru/addis-eats-capstone/internal/order"
	"Seud-Behru/addis-eats-capstone/internal/policy"
	"Seud-Behru/addis-eats-capstone/internal/stream"
	"Seud-Behru/addis-eats-capstone/internal/upload"
	"Seud-Behru/addis-eats-capstone/internal/user"
)

func (app *application) handleHealthcheck(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "available",
		"system": "addis-eats-api",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

func (app *application) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	if err := user.ValidatePhone(req.Phone); err != nil || req.Password == "" {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	u, err := app.store.GetUserByPhone(req.Phone)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if err := auth.CheckPassword(u.PasswordHash, req.Password); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	app.issueTokenPair(w, u)
}

func (app *application) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	raw := strings.TrimSpace(req.RefreshToken)
	if raw == "" {
		writeError(w, http.StatusUnauthorized, "missing refresh token")
		return
	}
	rt, err := app.store.ConsumeRefreshToken(auth.HashToken(raw), time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid or expired refresh token")
		return
	}
	u, err := app.store.GetUserByID(rt.UserID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid or expired refresh token")
		return
	}
	app.issueTokenPair(w, u)
}

func (app *application) issueTokenPair(w http.ResponseWriter, u user.User) {
	accessToken, accessExp, err := app.tokens.GenerateAccessToken(u)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue access token")
		return
	}
	rawRefresh, hashRefresh, err := auth.GenerateOpaqueToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue refresh token")
		return
	}
	refreshExp := time.Now().UTC().Add(auth.DefaultRefreshTokenTTL)
	app.store.SaveRefreshToken(auth.RefreshToken{
		Hash:      hashRefresh,
		UserID:    u.ID,
		ExpiresAt: refreshExp,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  accessToken,
		"token_type":    "Bearer",
		"expires_at":    accessExp.Format(time.RFC3339),
		"refresh_token": rawRefresh,
		"user": map[string]any{
			"id":    u.ID,
			"phone": u.Phone,
			"role":  u.Role,
		},
	})
}

func (app *application) handleListDishes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := menu.Filter{
		Query:        q.Get("q"),
		RestaurantID: q.Get("restaurant_id"),
	}
	if v := q.Get("is_fasting"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "is_fasting must be a boolean")
			return
		}
		filter.IsFasting = &b
	}
	if v := q.Get("available"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "available must be a boolean")
			return
		}
		filter.Available = &b
	}
	if v := q.Get("max_price_santim"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			writeError(w, http.StatusUnprocessableEntity, "max_price_santim must be a non-negative integer")
			return
		}
		filter.MaxPrice = &n
	}
	dishes := app.store.ListDishes(filter)
	writeJSON(w, http.StatusOK, map[string]any{"dishes": dishes})
}

func (app *application) handleGetDish(w http.ResponseWriter, r *http.Request) {
	d, err := app.store.GetDishByID(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, menu.ErrDishNotFound) {
			writeError(w, http.StatusNotFound, "dish not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (app *application) handleCreateDish(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromContext(r.Context())
	if !ok || !policy.CanCreateDish(actor) {
		writeError(w, http.StatusForbidden, "only restaurants can create dishes")
		return
	}
	var req struct {
		Name        string `json:"name"`
		PriceSantim int64  `json:"price_santim"`
		IsFasting   bool   `json:"is_fasting"`
		Available   *bool  `json:"available"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	available := true
	if req.Available != nil {
		available = *req.Available
	}
	dish, err := app.store.CreateDish(menu.Dish{
		RestaurantID: actor.UserID,
		Name:         strings.TrimSpace(req.Name),
		PriceSantim:  req.PriceSantim,
		IsFasting:    req.IsFasting,
		Available:    available,
	})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, dish)
}

func (app *application) handleUpdateDish(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	dish, err := app.store.GetDishByID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "dish not found")
		return
	}
	if !policy.CanModifyDish(actor, dish) {
		writeError(w, http.StatusForbidden, "you do not own this dish")
		return
	}
	var req struct {
		Name        *string `json:"name"`
		PriceSantim *int64  `json:"price_santim"`
		IsFasting   *bool   `json:"is_fasting"`
		Available   *bool   `json:"available"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	if req.Name != nil {
		dish.Name = strings.TrimSpace(*req.Name)
	}
	if req.PriceSantim != nil {
		dish.PriceSantim = *req.PriceSantim
	}
	if req.IsFasting != nil {
		dish.IsFasting = *req.IsFasting
	}
	if req.Available != nil {
		dish.Available = *req.Available
	}
	updated, err := app.store.UpdateDish(dish)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (app *application) handleUploadDishImage(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	dish, err := app.store.GetDishByID(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "dish not found")
		return
	}
	if !policy.CanModifyDish(actor, dish) {
		writeError(w, http.StatusForbidden, "you do not own this dish")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, upload.MaxImageBytes+1024)
	if err := r.ParseMultipartForm(upload.MaxImageBytes); err != nil {
		writeError(w, http.StatusBadRequest, "invalid multipart upload")
		return
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "image form field is required")
		return
	}
	defer file.Close()

	key, contentType, err := app.uploads.SaveDishImage(dish.ID, file)
	if err != nil {
		switch {
		case errors.Is(err, upload.ErrEmptyFile), errors.Is(err, upload.ErrInvalidType), errors.Is(err, upload.ErrFileTooBig):
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to store dish image")
		}
		return
	}
	dish.ImageKey = key
	dish.ImageType = contentType
	updated, err := app.store.UpdateDish(dish)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update dish image metadata")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (app *application) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromContext(r.Context())
	if !ok || !policy.CanCreateOrder(actor) {
		writeError(w, http.StatusForbidden, "only customers can create orders")
		return
	}
	var req struct {
		Items []struct {
			DishID   string `json:"dish_id"`
			Quantity int    `json:"quantity"`
		} `json:"items"`
		Area string `json:"area"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	if len(req.Items) == 0 {
		writeError(w, http.StatusUnprocessableEntity, order.ErrEmptyOrder.Error())
		return
	}
	area := strings.TrimSpace(req.Area)
	if area == "" {
		writeError(w, http.StatusUnprocessableEntity, order.ErrEmptyArea.Error())
		return
	}

	items := make([]order.OrderItem, 0, len(req.Items))
	var restaurantID string
	for _, ri := range req.Items {
		if strings.TrimSpace(ri.DishID) == "" {
			writeError(w, http.StatusUnprocessableEntity, order.ErrInvalidDishID.Error())
			return
		}
		if ri.Quantity <= 0 {
			writeError(w, http.StatusUnprocessableEntity, order.ErrInvalidQuantity.Error())
			return
		}
		dish, err := app.store.GetDishByID(ri.DishID)
		if err != nil || !dish.Available {
			writeError(w, http.StatusUnprocessableEntity, order.ErrDishUnavailable.Error())
			return
		}
		if restaurantID == "" {
			restaurantID = dish.RestaurantID
		} else if restaurantID != dish.RestaurantID {
			writeError(w, http.StatusUnprocessableEntity, order.ErrMixedRestaurants.Error())
			return
		}
		// Copy current dish price into the order item to preserve historical pricing.
		items = append(items, order.OrderItem{
			DishID:          dish.ID,
			Quantity:        ri.Quantity,
			UnitPriceSantim: dish.PriceSantim,
		})
	}

	subtotal, delivery, service, total, err := order.CalculateTotals(items, area)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	now := time.Now().UTC()
	created, err := app.store.CreateOrder(order.Order{
		UserID:         actor.UserID,
		RestaurantID:   restaurantID,
		Area:           area,
		Status:         order.StatusPending,
		Items:          items,
		SubtotalSantim: subtotal,
		DeliverySantim: delivery,
		ServiceSantim:  service,
		TotalSantim:    total,
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create order")
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (app *application) handleListOrders(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	all := app.store.ListOrders()
	scoped := make([]order.Order, 0)
	for _, o := range all {
		if policy.CanViewOrder(actor, o) {
			scoped = append(scoped, o)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": scoped})
}

func (app *application) handleGetOrder(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	o, err := app.store.GetOrderByID(r.PathValue("id"))
	if err != nil || !policy.CanViewOrder(actor, o) {
		writeError(w, http.StatusNotFound, "order not found")
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (app *application) handleUpdateOrderStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	o, err := app.store.GetOrderByID(r.PathValue("id"))
	if err != nil || !policy.CanViewOrder(actor, o) {
		// Return 404 to prevent disclosing private order existence.
		writeError(w, http.StatusNotFound, "order not found")
		return
	}
	var req struct {
		Status          order.Status `json:"status"`
		RejectionReason string       `json:"rejection_reason"`
		CourierID       *string      `json:"courier_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	if !req.Status.Valid() {
		writeError(w, http.StatusUnprocessableEntity, order.ErrInvalidStatus.Error())
		return
	}
	if !policy.CanUpdateOrderStatus(actor, o, req.Status) {
		writeError(w, http.StatusForbidden, "your role is not permitted to perform this status update")
		return
	}
	now := time.Now().UTC()
	if err := o.Transition(req.Status, req.RejectionReason, now); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if req.CourierID != nil && (actor.Role == user.RoleRestaurant || actor.Role == user.RoleOperator) {
		cid := strings.TrimSpace(*req.CourierID)
		if cid != "" {
			if _, err := app.store.GetUserByID(cid); err == nil {
				o.CourierID = &cid
			}
		}
	}
	// Automatically assign the first available courier when an order enters preparation.
	if o.Status == order.StatusPreparing && o.CourierID == nil {
		couriers := app.store.ListUsersByRole(user.RoleCourier)
		if len(couriers) > 0 {
			cid := couriers[0].ID
			o.CourierID = &cid
		}
	}

	updated, err := app.store.UpdateOrder(o)
	if err != nil {
		if errors.Is(err, order.ErrOrderNotFound) {
			writeError(w, http.StatusNotFound, "order not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update order")
		return
	}
	app.broker.Publish(stream.Event{
		OrderID:   updated.ID,
		Status:    updated.Status,
		UpdatedAt: updated.UpdatedAt,
	})
	writeJSON(w, http.StatusOK, updated)
}

func (app *application) handleCreateComplaint(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		OrderID  string             `json:"order_id"`
		Text     string             `json:"text"`
		Category complaint.Category `json:"category"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body")
		return
	}
	o, err := app.store.GetOrderByID(req.OrderID)
	if err != nil || !policy.CanViewOrder(actor, o) {
		writeError(w, http.StatusNotFound, "order not found")
		return
	}
	created, err := app.store.CreateComplaint(complaint.Complaint{
		OrderID:   o.ID,
		UserID:    actor.UserID,
		Text:      strings.TrimSpace(req.Text),
		Category:  req.Category,
		CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (app *application) handleOrderStream(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	o, err := app.store.GetOrderByID(r.PathValue("id"))
	if err != nil || !policy.CanViewOrder(actor, o) {
		writeError(w, http.StatusNotFound, "order not found")
		return
	}

	ch, unsub := app.broker.Subscribe(o.ID)
	defer unsub()

	initial := stream.Event{OrderID: o.ID, Status: o.Status, UpdatedAt: o.UpdatedAt}

	if stream.IsWebSocketUpgrade(r) {
		conn, rw, err := stream.Upgrade(w, r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "websocket upgrade failed")
			return
		}
		defer conn.Close()

		if err := stream.WriteJSONFrame(rw, initial); err != nil {
			return
		}
		for {
			select {
			case <-r.Context().Done():
				_ = stream.WriteCloseFrame(rw)
				return
			case ev, open := <-ch:
				if !open {
					return
				}
				if err := stream.WriteJSONFrame(rw, ev); err != nil {
					return
				}
				if ev.Status.IsFinal() {
					_ = stream.WriteCloseFrame(rw)
					return
				}
			}
		}
	}

	// Fallback to Server-Sent Events when client does not request WebSocket upgrade.
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	_, _ = fmt.Fprintf(w, "data: {\"order_id\":%q,\"status\":%q}\n\n", initial.OrderID, initial.Status)
	flusher.Flush()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprintf(w, "data: {\"order_id\":%q,\"status\":%q}\n\n", ev.OrderID, ev.Status)
			flusher.Flush()
			if ev.Status.IsFinal() {
				return
			}
		}
	}
}
