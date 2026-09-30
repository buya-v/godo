package env

import (
	"context"
	"sync"
)

// Environment represents the ORM environment
type Environment struct {
	ctx       context.Context
	db        interface{} // Database connection/pool
	uid       int64       // User ID
	su        bool        // Superuser mode
	company   int64       // Company ID
	companies []int64     // Allowed company IDs
	// companyScope is an explicit multi-company read scope: the subset of the
	// allowed set a particular call asked to read (Odoo's
	// context.allowed_company_ids). When empty, reads fall back to company.
	companyScope []int64
	// unscopedRead suspends the company read scope entirely. It is not a user
	// facing switch: the reference resolves a many2one's label by reading the
	// target as superuser (fields.Many2one.convert_to_read uses value.sudo()),
	// so a target in another company still displays its name. Internal label
	// lookups set it to keep that read from being company-filtered.
	unscopedRead bool
	lang         string // Language code
	tz           string // Timezone code
	context      map[string]interface{}
	registry     interface{} // Model registry
	cache        interface{} // Cache
	mu           sync.RWMutex
}

// ContextKey is a type for context keys
type ContextKey string

const (
	KeyUID          ContextKey = "uid"
	KeyUserID       ContextKey = "user_id"
	KeyOrganisation ContextKey = "company"
	KeyLang         ContextKey = "lang"
	KeyTZ           ContextKey = "tz"
	KeySU           ContextKey = "su"
)

var (
	envContextKey = ContextKey("env")
)

// New creates a new environment
func New(ctx context.Context, db interface{}, uid int64) *Environment {
	return &Environment{
		ctx:       ctx,
		db:        db,
		uid:       uid,
		su:        false,
		company:   0,
		companies: []int64{},
		lang:      "en_US",
		tz:        "UTC",
		context: map[string]interface{}{
			string(KeyUID):          uid,
			string(KeyUserID):       uid,
			string(KeyOrganisation): int64(0),
			string(KeyLang):         "en_US",
			string(KeyTZ):           "UTC",
			string(KeySU):           false,
		},
	}
}

// WithContext returns a new environment with updated context
func (e *Environment) WithContext(key string, value interface{}) *Environment {
	newEnv := e.clone()
	newEnv.context[key] = value
	return newEnv
}

// WithContexts returns a new environment with multiple context updates
func (e *Environment) WithContexts(ctx map[string]interface{}) *Environment {
	newEnv := e.clone()
	for k, v := range ctx {
		newEnv.context[k] = v
	}
	return newEnv
}

// WithUser returns a new environment with a different user. Mirroring Odoo's
// `with_user`, the derived environment drops superuser mode: the new identity
// is evaluated with normal access checks unless Sudo is applied again.
func (e *Environment) WithUser(uid int64) *Environment {
	newEnv := e.clone()
	newEnv.uid = uid
	newEnv.su = false
	newEnv.context[string(KeyUID)] = uid
	newEnv.context[string(KeyUserID)] = uid
	newEnv.context[string(KeySU)] = false
	return newEnv
}

// WithCompany returns a new environment with a specific company
func (e *Environment) WithOrganisation(companyID int64) *Environment {
	newEnv := e.clone()
	newEnv.company = companyID
	newEnv.context[string(KeyOrganisation)] = companyID
	return newEnv
}

// WithDB returns a new environment whose DB() is db. A caller that runs a
// unit of work in a transaction passes the transaction-bound pool, so code that
// reaches the database through the environment -- computed-field functions and
// model methods, which receive only a context -- sees the rows the unit of work
// has written and joins its transaction instead of using another connection.
func (e *Environment) WithDB(db interface{}) *Environment {
	newEnv := e.clone()
	newEnv.db = db
	return newEnv
}

// WithLang returns a new environment with a specific language
func (e *Environment) WithLang(lang string) *Environment {
	newEnv := e.clone()
	newEnv.lang = lang
	newEnv.context[string(KeyLang)] = lang
	return newEnv
}

// WithTz returns a new environment with a specific timezone.
func (e *Environment) WithTz(tz string) *Environment {
	newEnv := e.clone()
	newEnv.tz = tz
	newEnv.context[string(KeyTZ)] = tz
	return newEnv
}

// Sudo returns a new environment in superuser mode. With no arguments it keeps
// the current user identity (godo's per-user superuser flag); with one argument
// it switches to that user in superuser mode, matching Odoo's `env.sudo(user)`.
// Any extra arguments are ignored for forward compatibility.
func (e *Environment) Sudo(uid ...int64) *Environment {
	newEnv := e.clone()
	newEnv.su = true
	newEnv.context[string(KeySU)] = true
	if len(uid) > 0 {
		newEnv.uid = uid[0]
		newEnv.context[string(KeyUID)] = uid[0]
		newEnv.context[string(KeyUserID)] = uid[0]
	}
	return newEnv
}

// WithCompanies returns a new environment whose allowed-company set is the
// supplied list. The input slice is copied so later mutation of the caller's
// slice cannot alter the environment.
func (e *Environment) WithOrganisations(companyIDs []int64) *Environment {
	newEnv := e.clone()
	cp := make([]int64, len(companyIDs))
	copy(cp, companyIDs)
	newEnv.companies = cp
	return newEnv
}

// GetContext returns a context value
func (e *Environment) GetContext(key string) (interface{}, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	val, ok := e.context[key]
	return val, ok
}

// GetContextString returns a context value as string
func (e *Environment) GetContextString(key string) string {
	val, ok := e.GetContext(key)
	if !ok {
		return ""
	}
	if str, ok := val.(string); ok {
		return str
	}
	return ""
}

// GetContextInt returns a context value as int
func (e *Environment) GetContextInt(key string) int {
	val, ok := e.GetContext(key)
	if !ok {
		return 0
	}
	if i, ok := val.(int); ok {
		return i
	}
	if i64, ok := val.(int64); ok {
		return int(i64)
	}
	return 0
}

// GetContextBool returns a context value as bool
func (e *Environment) GetContextBool(key string) bool {
	val, ok := e.GetContext(key)
	if !ok {
		return false
	}
	if b, ok := val.(bool); ok {
		return b
	}
	return false
}

// Context returns a defensive copy of the effective ORM context. Callers may
// add or remove entries without mutating this environment or its parents.
func (e *Environment) Context() map[string]interface{} {
	e.mu.RLock()
	defer e.mu.RUnlock()
	result := make(map[string]interface{}, len(e.context))
	for key, value := range e.context {
		result[key] = value
	}
	return result
}

// UID returns the user ID
func (e *Environment) UID() int64 {
	return e.uid
}

// Company returns the company ID
func (e *Environment) Organisation() int64 {
	return e.company
}

// Companies returns a defensive copy of the allowed-company IDs.
func (e *Environment) Organisations() []int64 {
	e.mu.RLock()
	defer e.mu.RUnlock()
	cp := make([]int64, len(e.companies))
	copy(cp, e.companies)
	return cp
}

// HasCompany reports whether the given company is in the allowed set.
func (e *Environment) HasOrganisation(companyID int64) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	for _, id := range e.companies {
		if id == companyID {
			return true
		}
	}
	return false
}

// WithCompanyScope returns a new environment whose explicit read scope is the
// supplied company list. Unlike WithCompanies -- the security ceiling of every
// company the user may use -- the scope is the subset one call asked to read,
// mirroring Odoo's context.allowed_company_ids. An empty list clears the
// explicit scope so reads fall back to Company().
func (e *Environment) WithOrganisationScope(companyIDs []int64) *Environment {
	newEnv := e.clone()
	cp := make([]int64, len(companyIDs))
	copy(cp, companyIDs)
	newEnv.companyScope = cp
	return newEnv
}

// CompanyScope returns a defensive copy of the explicit read scope, or nil
// when no scope was set.
func (e *Environment) OrganisationScope() []int64 {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if len(e.companyScope) == 0 {
		return nil
	}
	cp := make([]int64, len(e.companyScope))
	copy(cp, e.companyScope)
	return cp
}

// WithUnscopedRead returns a new environment whose reads ignore the company
// scope. It backs the reference's sudo() label lookup for a many2one target in
// another company, not a caller-supplied context switch.
func (e *Environment) WithUnscopedRead() *Environment {
	newEnv := e.clone()
	newEnv.unscopedRead = true
	return newEnv
}

// UnscopedRead reports whether the environment's reads ignore the company scope.
func (e *Environment) UnscopedRead() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.unscopedRead
}

// ReadScope returns the companies a read should be restricted to: the explicit
// scope when one was set, otherwise the single current company. It returns nil
// when there is nothing to scope by, leaving the read unscoped -- including
// whenever the environment carries the internal unscoped-read marker.
func (e *Environment) ReadScope() []int64 {
	if e.UnscopedRead() {
		return nil
	}
	if scope := e.OrganisationScope(); len(scope) > 0 {
		return scope
	}
	if e.Organisation() > 0 {
		return []int64{e.Organisation()}
	}
	return nil
}

// Lang returns the language code
func (e *Environment) Lang() string {
	return e.lang
}

// Tz returns the timezone code
func (e *Environment) Tz() string {
	return e.tz
}

// IsSuperuser returns whether the environment is in superuser mode
func (e *Environment) IsSuperuser() bool {
	return e.su
}

// DB returns the database connection
func (e *Environment) DB() interface{} {
	return e.db
}

// SetRegistry sets the model registry
func (e *Environment) SetRegistry(registry interface{}) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.registry = registry
}

// Registry returns the model registry
func (e *Environment) Registry() interface{} {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.registry
}

// SetCache sets the cache
func (e *Environment) SetCache(cache interface{}) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cache = cache
}

// Cache returns the cache
func (e *Environment) Cache() interface{} {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.cache
}

// clone creates a shallow copy of the environment
func (e *Environment) clone() *Environment {
	e.mu.RLock()
	defer e.mu.RUnlock()

	newContext := make(map[string]interface{})
	for k, v := range e.context {
		newContext[k] = v
	}

	companies := make([]int64, len(e.companies))
	copy(companies, e.companies)

	var companyScope []int64
	if len(e.companyScope) > 0 {
		companyScope = make([]int64, len(e.companyScope))
		copy(companyScope, e.companyScope)
	}

	return &Environment{
		ctx:          e.ctx,
		db:           e.db,
		uid:          e.uid,
		su:           e.su,
		company:      e.company,
		companies:    companies,
		companyScope: companyScope,
		unscopedRead: e.unscopedRead,
		lang:         e.lang,
		tz:           e.tz,
		context:      newContext,
		registry:     e.registry,
		cache:        e.cache,
	}
}

// FromContext extracts environment from context
func FromContext(ctx context.Context) (*Environment, bool) {
	env, ok := ctx.Value(envContextKey).(*Environment)
	return env, ok
}

// WithEnv adds environment to context
func WithEnv(ctx context.Context, env *Environment) context.Context {
	return context.WithValue(ctx, envContextKey, env)
}
