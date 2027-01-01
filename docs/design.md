# Addis Eats — Backend Capstone Design

## 1. Project Scope

### 1.1 Domain Description

Addis Eats is a food-delivery REST API designed to connect customers, restaurants, and couriers in Addis Ababa through a centralized backend system. The backend allows customers to browse dishes and place orders, restaurants to manage menus and process orders, and couriers to manage deliveries while ensuring secure authentication, role-based access control, and reliable order lifecycle management.

### 1.2 In-Scope Features

The following features are included in the project:

1. **User authentication and authorisation:** User login, access tokens, refresh-token rotation, and role-based access control.
2. **Restaurant and dish management:** Browse, filter, create, retrieve, and update dishes.
3. **Order management:** Create orders, calculate totals, retrieve order history, and enforce valid order status transitions.
4. **Security and error handling:** Middleware, request logging, input validation, and consistent HTTP error responses.
5. **Advanced features:** Dish image uploads and real-time order updates through WebSockets.
6. **Documentation and testing:** Swagger documentation, README, automated tests, and security verification.

### 1.3 Out-of-Scope Features

| Feature | Reason for exclusion |
|---|---|
| Real TeleBirr payment integration | Payment processing is outside the current capstone scope; payment can be modelled without connecting to the actual provider. |
| Production database deployment | The current module uses in-memory storage; persistent database integration is planned for Module 5. |
| Multi-instance cloud deployment | The project focuses on backend functionality and correctness rather than distributed deployment. |
| AI customer support assistant | It is not essential to the core food-delivery workflow. |

### 1.4 Priority Classification

| Priority | Features |
|---|---|
| Must | REST API, authentication, authorisation, dish management, order management, validation, middleware, logging, security checks, two advanced features, documentation |
| Should | Courier-specific improvements, image resizing, additional notification channels |
| Will not | Real TeleBirr integration, production database, multi-instance deployment, AI customer support assistant |

---

## 2. Users and Permissions

### 2.1 User Roles

**Customer**

- Register and log in.
- Browse and filter available dishes.
- Create food orders.
- View personal order history.
- Cancel orders while they are pending.
- Submit complaints.

**Restaurant**

- Log in securely.
- Create and manage its own dishes.
- Upload dish images.
- View orders belonging to its restaurant.
- Accept or reject pending orders.
- Move accepted orders into preparation.

**Courier**

- Log in securely.
- View assigned deliveries.
- Update delivery progress.
- Mark deliveries as completed.
- Access only authorised delivery information.

**Operator**

- Monitor application health.
- Review operational information and system logs.
- Support application administration where explicitly authorised.

### 2.2 Order Status Lifecycle

The system uses six order statuses:

- `pending`
- `accepted`
- `preparing`
- `on_the_way`
- `delivered`
- `cancelled`

| Current status | Next status | Responsible role |
|---|---|---|
| New order | pending | Customer |
| pending | accepted | Restaurant |
| pending | cancelled | Customer or Restaurant |
| accepted | preparing | Restaurant |
| preparing | on_the_way | Assigned Courier |
| on_the_way | delivered | Assigned Courier |
| delivered | None | Final state |
| cancelled | None | Final state |

**Business rules:**

1. Every new order starts as `pending`.
2. Customers can cancel only pending orders.
3. Restaurants can accept or reject pending orders.
4. Restaurant rejection changes the order status to `cancelled`, with a separate rejection reason.
5. Only assigned couriers can update delivery progress.
6. Delivered and cancelled orders are final states.
7. Invalid status transitions return `422 Unprocessable Content`.

---

## 3. REST API Design

All endpoints use the `/v1` API prefix.

### 3.1 Endpoint List

| Method | Endpoint | Purpose | Access |
|---|---|---|---|
| GET | `/v1/healthcheck` | Check API health | Public |
| POST | `/v1/auth/login` | Authenticate a user | Public |
| POST | `/v1/auth/refresh` | Refresh access token | Refresh token |
| GET | `/v1/dishes` | List and filter dishes | Authenticated |
| GET | `/v1/dishes/{id}` | Retrieve one dish | Authenticated |
| POST | `/v1/dishes` | Create a dish | Restaurant |
| PATCH | `/v1/dishes/{id}` | Update a dish | Owning restaurant |
| POST | `/v1/dishes/{id}/image` | Upload dish image | Owning restaurant |
| POST | `/v1/orders` | Create an order | Customer |
| GET | `/v1/orders` | List authorised orders | Authenticated |
| GET | `/v1/orders/{id}` | Retrieve an order | Owner or authorised participant |
| PATCH | `/v1/orders/{id}` | Update order status | Authorised role |
| POST | `/v1/complaints` | Submit a complaint | Authenticated |
| GET | `/v1/orders/{id}/stream` | Receive real-time order updates | Authorised participant |

### 3.2 Order Creation — POST `/v1/orders`

**Purpose:** Create a new customer order.

**Authentication:** Customer access token required.

**Request body:**

```json
{
  "items": [
    {
      "dish_id": "dish-001",
      "quantity": 2
    },
    {
      "dish_id": "dish-002",
      "quantity": 1
    }
  ],
  "area": "Bole"
}
```

**Processing:**

1. Authenticate the customer.
2. Decode and validate the request.
3. Verify that the order contains at least one item.
4. Validate dish IDs and positive quantities.
5. Retrieve current dish prices from the store.
6. Copy each dish's current price into its order item.
7. Calculate subtotal, delivery fee, service fee, and total using integer santim.
8. Create the order with `pending` status.
9. Save the order and its items.
10. Return the created order.

The client must not supply trusted prices or calculated totals. All pricing calculations are performed by the backend.

**Successful response: `201 Created`**

```json
{
  "id": "order-101",
  "status": "pending",
  "items": [
    {
      "dish_id": "dish-001",
      "quantity": 2,
      "unit_price_santim": 50000
    }
  ],
  "subtotal_santim": 100000,
  "delivery_santim": 5000,
  "service_santim": 0,
  "total_santim": 105000
}
```

**Possible errors:**

| Status | Condition |
|---|---|
| 400 | Malformed JSON |
| 401 | Missing or invalid access token |
| 422 | Empty order, invalid quantity, unavailable dish, or invalid order data |
| 500 | Unexpected internal server error |

### 3.3 Order Status Update — PATCH `/v1/orders/{id}`

**Purpose:** Update an order's status according to the defined lifecycle.

**Authentication:** Valid access token required.

**Request body example:**

```json
{
  "status": "accepted"
}
```

**Processing:**

1. Authenticate the user.
2. Retrieve the order.
3. Check that the user can access the order.
4. Verify that the user's role permits the requested action.
5. Check whether the requested status transition is valid.
6. Update the order status.
7. Persist the change.
8. Publish an order update when appropriate.
9. Return the updated order.

**Successful response: `200 OK`**

```json
{
  "id": "order-101",
  "status": "accepted"
}
```

**Possible errors:**

| Status | Condition |
|---|---|
| 400 | Malformed JSON |
| 401 | Missing or invalid token |
| 404 | Order does not exist or user does not own or participate in it |
| 422 | Invalid status transition |
| 403 | Authenticated user lacks permission for the operation |
| 500 | Unexpected internal server error |

The API must not reveal whether another user's private order exists.

### 3.4 HTTP Status Code Standards

| Status | Meaning |
|---|---|
| 200 | Successful request |
| 201 | Resource created |
| 400 | Invalid request format |
| 401 | Authentication required or invalid |
| 403 | Authenticated user lacks permission |
| 404 | Resource not found or not accessible |
| 422 | Request violates validation or business rules |
| 429 | Too many requests |
| 500 | Unexpected server error |

Internal error details must never be exposed to API clients.

---

## 4. Data Model

### 4.1 Main Entities

**User**

- `id`
- `phone`
- `role`
- `password_hash`

**Dish**

- `id`
- `restaurant_id`
- `name`
- `price_santim`
- `is_fasting`
- `available`
- `image_key`
- `image_type`

**Order**

- `id`
- `user_id`
- `restaurant_id`
- `courier_id` (nullable)
- `area`
- `status`
- `subtotal_santim`
- `delivery_santim`
- `service_santim`
- `total_santim`
- `created_at`

**OrderItem**

- `order_id`
- `dish_id`
- `quantity`
- `unit_santim`

**Complaint**

- `id`
- `order_id`
- `user_id`
- `text`
- `category`
- `created_at`

**RefreshToken**

- `hash`
- `user_id`
- `expires_at`

**StreamTicket**

- `hash`
- `user_id`
- `expires_at`

### 4.2 Entity Relationships

| Relationship | Description |
|---|---|
| User → Order | One customer can create many orders. |
| Courier → Order | One courier can be assigned many orders. |
| Restaurant → Dish | One restaurant can own many dishes. |
| Order → OrderItem | One order contains multiple order items. |
| Dish → OrderItem | One dish can appear in many order items. |
| Order → Complaint | One order can have multiple complaints. |

An order and its dishes have a many-to-many relationship, implemented through the `OrderItem` junction entity.

### 4.3 Data Integrity and Business Invariants

| Invariant | Enforcement layer |
|---|---|
| An order must contain at least one item. | Domain validation |
| Order total equals subtotal plus delivery and service fees. | Domain |
| Money values must be non-negative integer santim. | Domain types and validation |
| Quantity must be greater than zero. | Domain validation |
| Order status transitions must be valid. | Order domain |
| Users can access only authorised orders. | Policy layer |
| Restaurants can modify only their own dishes. | Policy layer |
| Phone numbers must follow Ethiopian mobile-number validation rules. | Input validation |
| Dish image keys must be unique to their dishes. | Upload service and store |

### 4.4 Historical Data Preservation

Order items store the unit price at the time the order is created.

For example, if a pizza costs 500 ETB when an order is placed and later increases to 600 ETB, the old order must continue to display 500 ETB.

Dish records referenced by historical orders must not be physically deleted. Instead, dishes should be marked unavailable or soft-deleted.

This preserves historical orders, prices, and financial records.

---

## 5. Architecture and Non-Functional Requirements

### 5.1 Project Architecture

The project follows a layered architecture with dependencies directed toward business logic.

```text
addis-eats/
│
├── cmd/
│   └── api/
│       ├── main.go
│       ├── handlers.go
│       ├── routes.go
│       └── middleware.go
│
├── internal/
│   ├── order/
│   ├── menu/
│   ├── user/
│   ├── policy/
│   └── store/
│
├── docs/
│   └── design.md
│
├── go.mod
└── Makefile
```

### 5.2 Layer Responsibilities

| Layer | Responsibility |
|---|---|
| Transport / Handler | Receives HTTP requests, decodes input, and sends responses. |
| Middleware | Authentication, logging, request IDs, rate limiting, and security headers. |
| Policy | Enforces role permissions and resource ownership. |
| Domain | Contains entities, validation, pricing calculations, and order lifecycle rules. |
| Store | Defines and implements data persistence and retrieval. |
| Services | Handles image storage, notifications, background jobs, and real-time streaming. |

The domain layer must not import HTTP handler packages. Business logic should remain independent of transport and infrastructure.

### 5.3 Request Execution Flow

Example: A customer creates an order.

1. The request enters the HTTP server.
2. Middleware assigns a request ID, logs the request, and validates authentication.
3. The handler decodes and validates the request structure.
4. The handler retrieves dish information through the store.
5. The domain validates quantities and calculates the order total.
6. The store persists the order and order items.
7. The notification or streaming service publishes an update where appropriate.
8. The handler returns a `201 Created` response.
9. Middleware records the completed request.

### 5.4 Non-Functional Requirements

| Requirement | Target |
|---|---|
| Performance | Local API read requests should respond in under 50 ms under normal test conditions. |
| Load handling | Support 200 requests and 20 concurrent users without unexpected 500 errors in the defined test. |
| Reliability | A recovered panic must not terminate the entire server process. |
| Graceful shutdown | Server should shut down within 20 seconds. |
| Security | All nine required security audit checks must pass. |
| Observability | Every request should generate one structured log entry containing its request ID. |
| Maintainability | Business logic must remain separate from HTTP transport and storage implementation. |

### 5.5 Security Measures

The application will implement the following security controls:

1. Password hashing using bcrypt or Argon2id.
2. Signed access-token validation and expiration checks.
3. Refresh-token rotation and revocation.
4. Role-based access control.
5. Resource ownership verification.
6. Input validation and safe JSON decoding.
7. Rate limiting on sensitive endpoints.
8. Secure HTTP headers and controlled CORS.
9. Panic recovery and prevention of internal error disclosure.

---

## 6. Three-Day Implementation Plan

### Day 72 — Build I: Core Resources and Orders

**Tasks:**

- Implement dish listing, filtering, fetching, creation, and editing.
- Implement order creation with server-calculated totals.
- Implement order retrieval with ownership checks.
- Build the order status transition map.
- Implement order status updates.
- Implement role-scoped order listing.
- Write automated tests.
- Update the API collection.

**Definition of Done:**

- All required core endpoints respond correctly.
- Order totals are calculated using integer santim.
- Invalid transitions return `422`.
- Customer, restaurant, and courier order lists are correctly scoped.
- `go test -race ./...` passes.
- `make verify` completes successfully.

### Day 73 — Build II: Authentication and Security

**Tasks:**

- Implement login and refresh endpoints.
- Implement password hashing.
- Implement access-token validation.
- Implement refresh-token rotation and revocation.
- Implement role and ownership policies.
- Implement dish image uploads.
- Implement real-time order updates.
- Complete security checks and tests.

**Definition of Done:**

- Protected endpoints reject unauthenticated requests.
- Users cannot access other users' private resources.
- Restaurants cannot modify other restaurants' dishes.
- Refresh tokens are rotated and revocable.
- At least two advanced features are implemented and tested.
- Security audit checks pass.

### Day 74 — Build III: Documentation and Finalisation

**Tasks:**

- Complete Swagger API documentation.
- Write the project README.
- Document important architectural decisions.
- Update the API testing collection.
- Review endpoint error handling.
- Run the full automated test suite.
- Fix outstanding issues.
- Prepare a working project demonstration.

**Definition of Done:**

- Documentation describes all required endpoints.
- A fresh project clone can be built and run using the README.
- All automated tests pass.
- `make verify` succeeds.
- The project demonstration is ready.

### Day 75 — Review and Assessment

No new feature development is planned.

The focus is on:

- Reviewing architecture and design decisions.
- Demonstrating the implemented endpoints.
- Explaining authentication and authorisation.
- Demonstrating order lifecycle enforcement.
- Explaining data relationships and business invariants.
- Showing test results and security controls.

---

## Final Design Decisions

| Decision | Reason |
|---|---|
| Store prices in integer santim | Avoid floating-point rounding errors. |
| Store unit price in OrderItem | Preserve historical order prices. |
| Use OrderItem as a junction entity | Represent the many-to-many relationship between orders and dishes. |
| Use soft deletion for dishes | Preserve historical order records. |
| Use 404 for inaccessible private resources | Prevent resource-existence disclosure. |
| Keep business rules in the domain layer | Maintain reusable and testable business logic. |
| Use refresh-token rotation | Reduce the risk of long-lived token compromise. |
| Enforce status transitions in the domain | Prevent invalid order lifecycle changes. |
| Use in-memory storage initially | Match the current module's implementation scope. |

**Conclusion**

Addis Eats will provide a secure and maintainable food-delivery backend for customers, restaurants, and couriers in Addis Ababa. The design prioritises correct business rules, historical data integrity, secure resource access, testability, and a clear separation of responsibilities between architectural layers.
