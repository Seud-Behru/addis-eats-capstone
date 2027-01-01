package store

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"Seud-Behru/addis-eats-capstone/internal/auth"
	"Seud-Behru/addis-eats-capstone/internal/complaint"
	"Seud-Behru/addis-eats-capstone/internal/menu"
	"Seud-Behru/addis-eats-capstone/internal/order"
	"Seud-Behru/addis-eats-capstone/internal/user"
)

var (
	ErrUserNotFound       = errors.New("user not found")
	ErrUserAlreadyExists  = errors.New("user with this phone already exists")
	ErrTokenNotFound      = errors.New("token not found or already revoked")
	ErrTokenExpired       = errors.New("token has expired")
	ErrDuplicateImageKey  = errors.New("dish image key must be unique")
)

// MemoryStore is a concurrency-safe in-memory repository for Addis Eats.
// All returned orders and dishes are copies to prevent data races.
type MemoryStore struct {
	mu            sync.RWMutex
	users         map[string]user.User
	usersByPhone  map[string]string
	dishes        map[string]menu.Dish
	imageKeys     map[string]string
	orders        map[string]order.Order
	complaints    map[string]complaint.Complaint
	refreshTokens map[string]auth.RefreshToken
	streamTickets map[string]auth.StreamTicket

	nextDishID      int
	nextOrderID     int
	nextComplaintID int
}

// NewMemoryStore creates an initialized empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:           make(map[string]user.User),
		usersByPhone:    make(map[string]string),
		dishes:          make(map[string]menu.Dish),
		imageKeys:       make(map[string]string),
		orders:          make(map[string]order.Order),
		complaints:      make(map[string]complaint.Complaint),
		refreshTokens:   make(map[string]auth.RefreshToken),
		streamTickets:   make(map[string]auth.StreamTicket),
		nextDishID:      1,
		nextOrderID:     101,
		nextComplaintID: 1,
	}
}

// CreateUser stores a new user with a unique normalized phone number.
func (s *MemoryStore) CreateUser(u user.User) error {
	u.Phone = user.NormalizePhone(u.Phone)
	if err := u.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.usersByPhone[u.Phone]; exists {
		return ErrUserAlreadyExists
	}
	s.users[u.ID] = u
	s.usersByPhone[u.Phone] = u.ID
	return nil
}

// GetUserByID retrieves a user by ID.
func (s *MemoryStore) GetUserByID(id string) (user.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	if !ok {
		return user.User{}, ErrUserNotFound
	}
	return u, nil
}

// GetUserByPhone retrieves a user by normalized Ethiopian phone number.
func (s *MemoryStore) GetUserByPhone(phone string) (user.User, error) {
	norm := user.NormalizePhone(phone)
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.usersByPhone[norm]
	if !ok {
		return user.User{}, ErrUserNotFound
	}
	return s.users[id], nil
}

// ListUsersByRole returns all users matching the given role.
func (s *MemoryStore) ListUsersByRole(role user.Role) []user.User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []user.User
	for _, u := range s.users {
		if u.Role == role {
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// CreateDish validates and saves a new dish. If d.ID is empty, a sequential ID is assigned.
func (s *MemoryStore) CreateDish(d menu.Dish) (menu.Dish, error) {
	if err := d.Validate(); err != nil {
		return menu.Dish{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.ID == "" {
		d.ID = fmt.Sprintf("dish-%03d", s.nextDishID)
		s.nextDishID++
	}
	if d.ImageKey != "" {
		if owner, exists := s.imageKeys[d.ImageKey]; exists && owner != d.ID {
			return menu.Dish{}, ErrDuplicateImageKey
		}
		s.imageKeys[d.ImageKey] = d.ID
	}
	s.dishes[d.ID] = d
	return d, nil
}

// GetDishByID retrieves a dish by its ID.
func (s *MemoryStore) GetDishByID(id string) (menu.Dish, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.dishes[id]
	if !ok {
		return menu.Dish{}, menu.ErrDishNotFound
	}
	return d, nil
}

// ListDishes returns all dishes matching filter sorted by ID.
func (s *MemoryStore) ListDishes(f menu.Filter) []menu.Dish {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]menu.Dish, 0)
	for _, d := range s.dishes {
		if f.Matches(d) {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// UpdateDish replaces an existing dish after validation and image-key uniqueness checks.
func (s *MemoryStore) UpdateDish(d menu.Dish) (menu.Dish, error) {
	if err := d.Validate(); err != nil {
		return menu.Dish{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.dishes[d.ID]
	if !ok {
		return menu.Dish{}, menu.ErrDishNotFound
	}
	if d.ImageKey != "" && d.ImageKey != existing.ImageKey {
		if owner, exists := s.imageKeys[d.ImageKey]; exists && owner != d.ID {
			return menu.Dish{}, ErrDuplicateImageKey
		}
		if existing.ImageKey != "" {
			delete(s.imageKeys, existing.ImageKey)
		}
		s.imageKeys[d.ImageKey] = d.ID
	}
	s.dishes[d.ID] = d
	return d, nil
}

func cloneOrder(o order.Order) order.Order {
	if o.CourierID != nil {
		c := *o.CourierID
		o.CourierID = &c
	}
	if o.Items != nil {
		items := make([]order.OrderItem, len(o.Items))
		copy(items, o.Items)
		o.Items = items
	}
	return o
}

// CreateOrder saves a new order with a generated sequential ID.
func (s *MemoryStore) CreateOrder(o order.Order) (order.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o.ID == "" {
		o.ID = fmt.Sprintf("order-%d", s.nextOrderID)
		s.nextOrderID++
	}
	for i := range o.Items {
		o.Items[i].OrderID = o.ID
	}
	s.orders[o.ID] = cloneOrder(o)
	return cloneOrder(o), nil
}

// GetOrderByID returns a copy of the order with the given ID.
func (s *MemoryStore) GetOrderByID(id string) (order.Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.orders[id]
	if !ok {
		return order.Order{}, order.ErrOrderNotFound
	}
	return cloneOrder(o), nil
}

// ListOrders returns copies of all orders sorted by ID.
func (s *MemoryStore) ListOrders() []order.Order {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]order.Order, 0, len(s.orders))
	for _, o := range s.orders {
		out = append(out, cloneOrder(o))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// UpdateOrder replaces an existing order.
func (s *MemoryStore) UpdateOrder(o order.Order) (order.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.orders[o.ID]; !ok {
		return order.Order{}, order.ErrOrderNotFound
	}
	s.orders[o.ID] = cloneOrder(o)
	return cloneOrder(o), nil
}

// CreateComplaint validates and stores a new complaint.
func (s *MemoryStore) CreateComplaint(c complaint.Complaint) (complaint.Complaint, error) {
	if err := c.Validate(); err != nil {
		return complaint.Complaint{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.ID == "" {
		c.ID = fmt.Sprintf("cmp-%03d", s.nextComplaintID)
		s.nextComplaintID++
	}
	s.complaints[c.ID] = c
	return c, nil
}

// SaveRefreshToken stores a hashed refresh token.
func (s *MemoryStore) SaveRefreshToken(rt auth.RefreshToken) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshTokens[rt.Hash] = rt
}

// ConsumeRefreshToken atomically verifies and deletes a refresh token for rotation.
func (s *MemoryStore) ConsumeRefreshToken(hash string, now time.Time) (auth.RefreshToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rt, ok := s.refreshTokens[hash]
	if !ok {
		return auth.RefreshToken{}, ErrTokenNotFound
	}
	delete(s.refreshTokens, hash)
	if now.After(rt.ExpiresAt) {
		return auth.RefreshToken{}, ErrTokenExpired
	}
	return rt, nil
}

// SaveStreamTicket stores a hashed short-lived stream ticket.
func (s *MemoryStore) SaveStreamTicket(st auth.StreamTicket) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.streamTickets[st.Hash] = st
}

// ConsumeStreamTicket atomically verifies and deletes a stream ticket.
func (s *MemoryStore) ConsumeStreamTicket(hash string, now time.Time) (auth.StreamTicket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.streamTickets[hash]
	if !ok {
		return auth.StreamTicket{}, ErrTokenNotFound
	}
	delete(s.streamTickets, hash)
	if now.After(st.ExpiresAt) {
		return auth.StreamTicket{}, ErrTokenExpired
	}
	return st, nil
}

// Seed populates the store with realistic Addis Ababa users and menu items.
func (s *MemoryStore) Seed() error {
	passHash, err := auth.HashPassword("AddisEats2027!")
	if err != nil {
		return err
	}

	users := []user.User{
		{ID: "cust-001", Phone: "+251911000001", Role: user.RoleCustomer, PasswordHash: passHash},
		{ID: "cust-002", Phone: "+251911000002", Role: user.RoleCustomer, PasswordHash: passHash},
		{ID: "rest-001", Phone: "+251911000010", Role: user.RoleRestaurant, PasswordHash: passHash},
		{ID: "rest-002", Phone: "+251911000020", Role: user.RoleRestaurant, PasswordHash: passHash},
		{ID: "cour-001", Phone: "+251911000030", Role: user.RoleCourier, PasswordHash: passHash},
		{ID: "op-001", Phone: "+251911000099", Role: user.RoleOperator, PasswordHash: passHash},
	}
	for _, u := range users {
		if err := s.CreateUser(u); err != nil {
			return err
		}
	}

	dishes := []menu.Dish{
		{RestaurantID: "rest-001", Name: "Doro Wat", PriceSantim: 50000, IsFasting: false, Available: true},
		{RestaurantID: "rest-001", Name: "Shiro Tegabino", PriceSantim: 22000, IsFasting: true, Available: true},
		{RestaurantID: "rest-001", Name: "Beyaynetu Platter", PriceSantim: 28000, IsFasting: true, Available: true},
		{RestaurantID: "rest-002", Name: "Special Kitfo", PriceSantim: 55000, IsFasting: false, Available: true},
		{RestaurantID: "rest-002", Name: "Beef Tibs", PriceSantim: 42000, IsFasting: false, Available: true},
		{RestaurantID: "rest-002", Name: "Fasting Firfir", PriceSantim: 18000, IsFasting: true, Available: false},
	}
	for _, d := range dishes {
		if _, err := s.CreateDish(d); err != nil {
			return err
		}
	}
	return nil
}
