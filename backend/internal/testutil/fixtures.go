package testutil

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"sync"
	"time"

	"github.com/buya-v/godo/internal/db"

	"golang.org/x/crypto/argon2"
)

// FixtureManager manages test fixtures
type FixtureManager struct {
	pool     *db.Pool
	fixtures map[string][]int64 // model -> IDs created
	mu       sync.Mutex
}

// NewFixtureManager creates a new fixture manager
func NewFixtureManager(pool *db.Pool) *FixtureManager {
	return &FixtureManager{
		pool:     pool,
		fixtures: make(map[string][]int64),
	}
}

// Create creates a fixture and tracks it for cleanup
func (fm *FixtureManager) Create(ctx context.Context, model string, data map[string]interface{}) (int64, error) {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	var id int64
	var err error

	switch model {
	case "res.users":
		id, err = fm.createUser(ctx, data)
	case "res.partner":
		id, err = fm.createPartner(ctx, data)
	case "res.company":
		id, err = fm.createCompany(ctx, data)
	case "res.groups":
		id, err = fm.createGroup(ctx, data)
	case "product.product":
		id, err = fm.createProduct(ctx, data)
	case "crm.lead":
		id, err = fm.createLead(ctx, data)
	case "crm.stage":
		id, err = fm.createStage(ctx, data)
	default:
		return 0, fmt.Errorf("unsupported fixture model: %s", model)
	}

	if err != nil {
		return 0, err
	}

	// Track for cleanup
	if _, ok := fm.fixtures[model]; !ok {
		fm.fixtures[model] = make([]int64, 0)
	}
	fm.fixtures[model] = append(fm.fixtures[model], id)

	return id, nil
}

// Cleanup removes all created fixtures
func (fm *FixtureManager) Cleanup(ctx context.Context) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()

	// Delete in reverse dependency order
	order := []string{
		"crm.lead", "crm.stage",
		"product.product",
		"res.users", "res.partner", "res.company", "res.groups",
	}

	for _, model := range order {
		ids, ok := fm.fixtures[model]
		if !ok || len(ids) == 0 {
			continue
		}

		table := modelToTable(model)
		for _, id := range ids {
			_, _ = fm.pool.Exec(ctx, fmt.Sprintf("DELETE FROM %s WHERE id = $1", table), id)
		}
	}

	fm.fixtures = make(map[string][]int64)
	return nil
}

func modelToTable(model string) string {
	switch model {
	case "res.users":
		return "res_users"
	case "res.partner":
		return "res_partner"
	case "res.company":
		return "res_company"
	case "res.groups":
		return "res_groups"
	case "product.product":
		return "product_product"
	case "crm.lead":
		return "crm_lead"
	case "crm.stage":
		return "crm_stage"
	default:
		return model
	}
}

func (fm *FixtureManager) createUser(ctx context.Context, data map[string]interface{}) (int64, error) {
	name := getStringOrDefault(data, "name", "Test User")
	login := getStringOrDefault(data, "login", fmt.Sprintf("user_%d", time.Now().UnixNano()))
	email := getStringOrDefault(data, "email", "test@example.com")
	password := getStringOrDefault(data, "password", "password123")
	active := getBoolOrDefault(data, "active", true)
	isSuperuser := getBoolOrDefault(data, "is_superuser", false)

	hashedPassword, err := hashPasswordForTest(password)
	if err != nil {
		return 0, fmt.Errorf("failed to hash password: %w", err)
	}

	var id int64
	err = fm.pool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, is_superuser, create_date, write_date)
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		RETURNING id
	`, name, login, email, hashedPassword, active, isSuperuser).Scan(&id)

	return id, err
}

func (fm *FixtureManager) createPartner(ctx context.Context, data map[string]interface{}) (int64, error) {
	name := getStringOrDefault(data, "name", "Test Partner")
	email := getStringOrDefault(data, "email", "partner@example.com")
	phone := getStringOrDefault(data, "phone", "")
	active := getBoolOrDefault(data, "active", true)
	isCompany := getBoolOrDefault(data, "is_company", false)

	var id int64
	err := fm.pool.QueryRow(ctx, `
		INSERT INTO res_partner (name, email, phone, active, is_company, create_date, write_date)
		VALUES ($1, $2, $3, $4, $5, NOW(), NOW())
		RETURNING id
	`, name, email, phone, active, isCompany).Scan(&id)

	return id, err
}

func (fm *FixtureManager) createCompany(ctx context.Context, data map[string]interface{}) (int64, error) {
	name := getStringOrDefault(data, "name", "Test Company")
	email := getStringOrDefault(data, "email", "company@example.com")
	active := getBoolOrDefault(data, "active", true)

	var id int64
	err := fm.pool.QueryRow(ctx, `
		INSERT INTO res_company (name, email, active, create_date, write_date)
		VALUES ($1, $2, $3, NOW(), NOW())
		RETURNING id
	`, name, email, active).Scan(&id)

	return id, err
}

func (fm *FixtureManager) createGroup(ctx context.Context, data map[string]interface{}) (int64, error) {
	name := getStringOrDefault(data, "name", "Test Group")
	comment := getStringOrDefault(data, "comment", "")

	var id int64
	err := fm.pool.QueryRow(ctx, `
		INSERT INTO res_groups (name, comment, create_date, write_date)
		VALUES ($1, $2, NOW(), NOW())
		RETURNING id
	`, name, comment).Scan(&id)

	return id, err
}

func (fm *FixtureManager) createProduct(ctx context.Context, data map[string]interface{}) (int64, error) {
	name := getStringOrDefault(data, "name", "Test Product")
	active := getBoolOrDefault(data, "active", true)
	listPrice := getFloatOrDefault(data, "list_price", 0.0)

	var id int64
	err := fm.pool.QueryRow(ctx, `
		INSERT INTO product_product (name, active, list_price, create_date, write_date)
		VALUES ($1, $2, $3, NOW(), NOW())
		RETURNING id
	`, name, active, listPrice).Scan(&id)

	return id, err
}

func (fm *FixtureManager) createLead(ctx context.Context, data map[string]interface{}) (int64, error) {
	name := getStringOrDefault(data, "name", "Test Lead")
	leadType := getStringOrDefault(data, "type", "lead")
	active := getBoolOrDefault(data, "active", true)
	probability := getFloatOrDefault(data, "probability", 0.0)
	expectedRevenue := getFloatOrDefault(data, "expected_revenue", 0.0)

	var id int64
	err := fm.pool.QueryRow(ctx, `
		INSERT INTO crm_lead (name, type, active, probability, expected_revenue, create_date, write_date)
		VALUES ($1, $2, $3, $4, $5, NOW(), NOW())
		RETURNING id
	`, name, leadType, active, probability, expectedRevenue).Scan(&id)

	return id, err
}

func (fm *FixtureManager) createStage(ctx context.Context, data map[string]interface{}) (int64, error) {
	name := getStringOrDefault(data, "name", "Test Stage")
	sequence := getIntOrDefault(data, "sequence", 10)
	fold := getBoolOrDefault(data, "fold", false)
	isWon := getBoolOrDefault(data, "is_won", false)

	var id int64
	err := fm.pool.QueryRow(ctx, `
		INSERT INTO crm_stage (name, sequence, fold, is_won, create_date, write_date)
		VALUES ($1, $2, $3, $4, NOW(), NOW())
		RETURNING id
	`, name, sequence, fold, isWon).Scan(&id)

	return id, err
}

// Helper functions
func getStringOrDefault(data map[string]interface{}, key, defaultVal string) string {
	if v, ok := data[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return defaultVal
}

func getBoolOrDefault(data map[string]interface{}, key string, defaultVal bool) bool {
	if v, ok := data[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return defaultVal
}

func getFloatOrDefault(data map[string]interface{}, key string, defaultVal float64) float64 {
	if v, ok := data[key]; ok {
		switch f := v.(type) {
		case float64:
			return f
		case float32:
			return float64(f)
		case int:
			return float64(f)
		case int64:
			return float64(f)
		}
	}
	return defaultVal
}

func getIntOrDefault(data map[string]interface{}, key string, defaultVal int) int {
	if v, ok := data[key]; ok {
		switch i := v.(type) {
		case int:
			return i
		case int64:
			return int(i)
		case float64:
			return int(i)
		}
	}
	return defaultVal
}

// Pre-defined Fixtures

// UserFixture represents a user fixture
type UserFixture struct {
	ID          int64
	Login       string
	Name        string
	Password    string
	IsSuperuser bool
}

// PartnerFixture represents a partner fixture
type PartnerFixture struct {
	ID             int64
	Name           string
	Email          string
	IsOrganisation bool
}

// CreateAdminUser creates an admin user fixture
func (fm *FixtureManager) CreateAdminUser(ctx context.Context) (*UserFixture, error) {
	id, err := fm.Create(ctx, "res.users", map[string]interface{}{
		"name":         "Admin User",
		"login":        fmt.Sprintf("admin_%d", time.Now().UnixNano()),
		"email":        "admin@test.com",
		"password":     "admin123",
		"is_superuser": true,
	})
	if err != nil {
		return nil, err
	}

	return &UserFixture{
		ID:          id,
		Login:       fmt.Sprintf("admin_%d", time.Now().UnixNano()),
		Name:        "Admin User",
		Password:    "admin123",
		IsSuperuser: true,
	}, nil
}

// CreateRegularUser creates a regular user fixture
func (fm *FixtureManager) CreateRegularUser(ctx context.Context) (*UserFixture, error) {
	login := fmt.Sprintf("user_%d", time.Now().UnixNano())
	id, err := fm.Create(ctx, "res.users", map[string]interface{}{
		"name":         "Regular User",
		"login":        login,
		"email":        "user@test.com",
		"password":     "user123",
		"is_superuser": false,
	})
	if err != nil {
		return nil, err
	}

	return &UserFixture{
		ID:          id,
		Login:       login,
		Name:        "Regular User",
		Password:    "user123",
		IsSuperuser: false,
	}, nil
}

// CreateCompanyPartner creates a company partner fixture
func (fm *FixtureManager) CreateOrganisationPartner(ctx context.Context, name string) (*PartnerFixture, error) {
	id, err := fm.Create(ctx, "res.partner", map[string]interface{}{
		"name":       name,
		"email":      fmt.Sprintf("%s@test.com", name),
		"is_company": true,
	})
	if err != nil {
		return nil, err
	}

	return &PartnerFixture{
		ID:             id,
		Name:           name,
		Email:          fmt.Sprintf("%s@test.com", name),
		IsOrganisation: true,
	}, nil
}

// CreateContactPartner creates a contact partner fixture
func (fm *FixtureManager) CreateContactPartner(ctx context.Context, name string) (*PartnerFixture, error) {
	id, err := fm.Create(ctx, "res.partner", map[string]interface{}{
		"name":       name,
		"email":      fmt.Sprintf("%s@test.com", name),
		"is_company": false,
	})
	if err != nil {
		return nil, err
	}

	return &PartnerFixture{
		ID:             id,
		Name:           name,
		Email:          fmt.Sprintf("%s@test.com", name),
		IsOrganisation: false,
	}, nil
}

// CreateMultiplePartners creates multiple partner fixtures
func (fm *FixtureManager) CreateMultiplePartners(ctx context.Context, count int) ([]*PartnerFixture, error) {
	partners := make([]*PartnerFixture, count)
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("Partner %d", i+1)
		partner, err := fm.CreateContactPartner(ctx, name)
		if err != nil {
			return nil, err
		}
		partners[i] = partner
	}
	return partners, nil
}

// hashPasswordForTest hashes a password using Argon2id for test fixtures.
// This is a local copy to avoid import cycle with auth package.
func hashPasswordForTest(password string) (string, error) {
	// Use fast parameters for testing
	const (
		argon2Time    uint32 = 1
		argon2Memory  uint32 = 16 * 1024 // 16MB - fast for tests
		argon2Threads uint8  = 4
		argon2KeyLen  uint32 = 32
	)

	// Generate a random salt
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("failed to generate salt: %w", err)
	}

	// Hash the password
	hash := argon2.IDKey([]byte(password), salt, argon2Time, argon2Memory, argon2Threads, argon2KeyLen)

	// Encode the hash and salt
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)

	// Return the encoded hash
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argon2Memory, argon2Time, argon2Threads, b64Salt, b64Hash), nil
}
