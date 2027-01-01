package main

import (
	"net/http"
	"time"
)

func (app *application) routes() http.Handler {
	mux := http.NewServeMux()
	authLimiter := newIPRateLimiter(20, time.Minute)

	// Public endpoints
	mux.HandleFunc("GET /v1/healthcheck", app.handleHealthcheck)
	mux.HandleFunc("POST /v1/auth/login", app.rateLimit(authLimiter, app.handleLogin))
	mux.HandleFunc("POST /v1/auth/refresh", app.rateLimit(authLimiter, app.handleRefresh))

	// Dishes
	mux.HandleFunc("GET /v1/dishes", app.requireAuth(app.handleListDishes))
	mux.HandleFunc("GET /v1/dishes/{id}", app.requireAuth(app.handleGetDish))
	mux.HandleFunc("POST /v1/dishes", app.requireAuth(app.handleCreateDish))
	mux.HandleFunc("PATCH /v1/dishes/{id}", app.requireAuth(app.handleUpdateDish))
	mux.HandleFunc("POST /v1/dishes/{id}/image", app.requireAuth(app.handleUploadDishImage))

	// Orders
	mux.HandleFunc("POST /v1/orders", app.requireAuth(app.handleCreateOrder))
	mux.HandleFunc("GET /v1/orders", app.requireAuth(app.handleListOrders))
	mux.HandleFunc("GET /v1/orders/{id}", app.requireAuth(app.handleGetOrder))
	mux.HandleFunc("PATCH /v1/orders/{id}", app.requireAuth(app.handleUpdateOrderStatus))
	mux.HandleFunc("GET /v1/orders/{id}/stream", app.requireAuth(app.handleOrderStream))

	// Complaints
	mux.HandleFunc("POST /v1/complaints", app.requireAuth(app.handleCreateComplaint))

	return app.recoverPanic(app.requestID(app.securityHeaders(app.logRequest(mux))))
}
