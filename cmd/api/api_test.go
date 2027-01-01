package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"Seud-Behru/addis-eats-capstone/internal/auth"
	"Seud-Behru/addis-eats-capstone/internal/menu"
	"Seud-Behru/addis-eats-capstone/internal/order"
	"Seud-Behru/addis-eats-capstone/internal/store"
	"Seud-Behru/addis-eats-capstone/internal/stream"
	"Seud-Behru/addis-eats-capstone/internal/upload"
)

func newTestApp(t *testing.T) (*application, http.Handler) {
	t.Helper()
	mem := store.NewMemoryStore()
	if err := mem.Seed(); err != nil {
		t.Fatalf("seed failed: %v", err)
	}
	tm, err := auth.NewTokenManager([]byte("test-secret-key-at-least-32-bytes!"), auth.DefaultAccessTokenTTL)
	if err != nil {
		t.Fatalf("token manager failed: %v", err)
	}
	up, err := upload.NewService(t.TempDir())
	if err != nil {
		t.Fatalf("upload service failed: %v", err)
	}
	app := &application{
		logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		store:         mem,
		tokens:        tm,
		uploads:       up,
		broker:        stream.NewBroker(),
		allowedOrigin: "http://localhost:3000",
	}
	return app, app.routes()
}

func doJSON(t *testing.T, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:12345"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func loginAs(t *testing.T, h http.Handler, phone string) (access, refresh string) {
	t.Helper()
	rec := doJSON(t, h, http.MethodPost, "/v1/auth/login", "", map[string]string{
		"phone":    phone,
		"password": "AddisEats2027!",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed for %s: status=%d body=%s", phone, rec.Code, rec.Body.String())
	}
	var resp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	return resp.AccessToken, resp.RefreshToken
}

func TestHealthcheckAndSecurityHeaders(t *testing.T) {
	_, h := newTestApp(t)
	rec := doJSON(t, h, http.MethodGet, "/v1/healthcheck", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("expected X-Request-ID header")
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("expected nosniff security header")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("expected DENY frame header")
	}
}

func TestAuthAndRefreshTokenRotation(t *testing.T) {
	_, h := newTestApp(t)

	// Unauthenticated protected request must fail with 401.
	if rec := doJSON(t, h, http.MethodGet, "/v1/dishes", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated dishes: got %d, want 401", rec.Code)
	}

	_, refresh1 := loginAs(t, h, "+251911000001")

	// Rotate refresh token once -> 200.
	rec := doJSON(t, h, http.MethodPost, "/v1/auth/refresh", "", map[string]string{
		"refresh_token": refresh1,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("first refresh: got %d, want 200", rec.Code)
	}

	// Reusing old refresh token must fail -> 401.
	rec2 := doJSON(t, h, http.MethodPost, "/v1/auth/refresh", "", map[string]string{
		"refresh_token": refresh1,
	})
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("reused refresh: got %d, want 401", rec2.Code)
	}
}

func TestDishPermissionsAndImageUpload(t *testing.T) {
	_, h := newTestApp(t)
	custTok, _ := loginAs(t, h, "+251911000001")
	rest1Tok, _ := loginAs(t, h, "+251911000010")
	rest2Tok, _ := loginAs(t, h, "+251911000020")

	// Customer cannot create dish.
	if rec := doJSON(t, h, http.MethodPost, "/v1/dishes", custTok, map[string]any{
		"name": "Fake Dish", "price_santim": 1000,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("customer create dish: got %d, want 403", rec.Code)
	}

	// Restaurant 1 creates a dish.
	rec := doJSON(t, h, http.MethodPost, "/v1/dishes", rest1Tok, map[string]any{
		"name": "Tibs Firfir", "price_santim": 32000, "is_fasting": false,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("rest1 create dish: got %d body=%s", rec.Code, rec.Body.String())
	}
	var created menu.Dish
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	// Restaurant 2 cannot modify Restaurant 1's dish.
	if rec := doJSON(t, h, http.MethodPatch, "/v1/dishes/"+created.ID, rest2Tok, map[string]any{
		"price_santim": 99999,
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("rest2 modify rest1 dish: got %d, want 403", rec.Code)
	}

	// Restaurant 1 uploads a valid PNG image.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("image", "dish.png")
	_, _ = fw.Write([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52})
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/v1/dishes/"+created.ID+"/image", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+rest1Tok)
	imgRec := httptest.NewRecorder()
	h.ServeHTTP(imgRec, req)
	if imgRec.Code != http.StatusOK {
		t.Fatalf("upload image: got %d body=%s", imgRec.Code, imgRec.Body.String())
	}
}

func TestOrderLifecycleAndPrivacy(t *testing.T) {
	_, h := newTestApp(t)
	cust1Tok, _ := loginAs(t, h, "+251911000001")
	cust2Tok, _ := loginAs(t, h, "+251911000002")
	rest1Tok, _ := loginAs(t, h, "+251911000010")
	cour1Tok, _ := loginAs(t, h, "+251911000030")

	// Customer 1 creates an order for dish-001 (50000 santim x 2 = 100000 + 5000 delivery Bole).
	rec := doJSON(t, h, http.MethodPost, "/v1/orders", cust1Tok, map[string]any{
		"items": []map[string]any{{"dish_id": "dish-001", "quantity": 2}},
		"area":  "Bole",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create order: got %d body=%s", rec.Code, rec.Body.String())
	}
	var created order.Order
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.TotalSantim != 105000 || created.Status != order.StatusPending {
		t.Fatalf("unexpected order totals/status: %+v", created)
	}

	// Historical price preservation: restaurant increases dish price after order creation.
	_ = doJSON(t, h, http.MethodPatch, "/v1/dishes/dish-001", rest1Tok, map[string]any{
		"price_santim": 60000,
	})
	getRec := doJSON(t, h, http.MethodGet, "/v1/orders/"+created.ID, cust1Tok, nil)
	var fetched order.Order
	_ = json.Unmarshal(getRec.Body.Bytes(), &fetched)
	if fetched.Items[0].UnitPriceSantim != 50000 {
		t.Fatalf("historical price changed! got %d, want 50000", fetched.Items[0].UnitPriceSantim)
	}

	// Customer 2 must receive 404 when accessing Customer 1's order.
	if rec := doJSON(t, h, http.MethodGet, "/v1/orders/"+created.ID, cust2Tok, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("cust2 get cust1 order: got %d, want 404", rec.Code)
	}

	// Invalid transition pending -> preparing returns 422.
	if rec := doJSON(t, h, http.MethodPatch, "/v1/orders/"+created.ID, rest1Tok, map[string]any{
		"status": "preparing",
	}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid transition: got %d, want 422", rec.Code)
	}

	// Happy lifecycle: pending -> accepted -> preparing -> on_the_way -> delivered.
	steps := []struct {
		tok    string
		status string
	}{
		{rest1Tok, "accepted"},
		{rest1Tok, "preparing"},
		{cour1Tok, "on_the_way"},
		{cour1Tok, "delivered"},
	}
	for _, s := range steps {
		r := doJSON(t, h, http.MethodPatch, "/v1/orders/"+created.ID, s.tok, map[string]any{"status": s.status})
		if r.Code != http.StatusOK {
			t.Fatalf("transition to %s failed: got %d body=%s", s.status, r.Code, r.Body.String())
		}
	}

	// Customer submits complaint on own delivered order.
	cmpRec := doJSON(t, h, http.MethodPost, "/v1/complaints", cust1Tok, map[string]any{
		"order_id": created.ID,
		"text":     "Food arrived slightly cold",
		"category": "quality",
	})
	if cmpRec.Code != http.StatusCreated {
		t.Fatalf("complaint create: got %d body=%s", cmpRec.Code, cmpRec.Body.String())
	}
}

func TestOrderStreamUnauthorizedAndJSONValidation(t *testing.T) {
	_, h := newTestApp(t)
	cust1Tok, _ := loginAs(t, h, "+251911000001")

	// Reject malformed JSON with 400.
	req := httptest.NewRequest(http.MethodPost, "/v1/orders", strings.NewReader("{bad-json"))
	req.Header.Set("Authorization", "Bearer "+cust1Tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed json: got %d, want 400", rec.Code)
	}

	// Reject unknown fields (client attempting to inject trusted total_santim).
	injRec := doJSON(t, h, http.MethodPost, "/v1/orders", cust1Tok, map[string]any{
		"items":        []map[string]any{{"dish_id": "dish-001", "quantity": 1}},
		"area":         "Bole",
		"total_santim": 1,
	})
	if injRec.Code != http.StatusBadRequest {
		t.Fatalf("injected total_santim should fail: got %d, want 400", injRec.Code)
	}
}

func TestConcurrentReadsNoErrors(t *testing.T) {
	_, h := newTestApp(t)
	custTok, _ := loginAs(t, h, "+251911000001")

	var wg sync.WaitGroup
	errCh := make(chan int, 200)
	start := time.Now()
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := doJSON(t, h, http.MethodGet, "/v1/dishes?available=true", custTok, nil)
			if rec.Code != http.StatusOK {
				errCh <- rec.Code
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for code := range errCh {
		t.Fatalf("unexpected status under load: %d", code)
	}
	t.Logf("200 concurrent reads completed in %v", time.Since(start))
}
