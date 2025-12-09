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
	lang      string       // Language code
	context   map[string]interface{}
	registry  interface{} // Model registry
	cache     interface{} // Cache
	mu        sync.RWMutex
}

// ContextKey is a type for context keys
type ContextKey string

const (
	KeyUID     ContextKey = "uid"
	KeyCompany ContextKey = "company"
	KeyLang    ContextKey = "lang"
	KeySU      ContextKey = "su"
)

var (
	envContextKey = ContextKey("env")
)

// New creates a new environment
func New(ctx context.Context, db interface{}, uid int64) *Environment {
	return &Environment{
		ctx:     ctx,
		db:      db,
		uid:     uid,
		su:      false,
		company: 0,
		lang:    "en_US",
		context: make(map[string]interface{}),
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

// WithUser returns a new environment with a different user
func (e *Environment) WithUser(uid int64) *Environment {
	newEnv := e.clone()
	newEnv.uid = uid
	return newEnv
}

// WithCompany returns a new environment with a specific company
func (e *Environment) WithCompany(companyID int64) *Environment {
	newEnv := e.clone()
	newEnv.company = companyID
	return newEnv
}

// WithLang returns a new environment with a specific language
func (e *Environment) WithLang(lang string) *Environment {
	newEnv := e.clone()
	newEnv.lang = lang
	return newEnv
}

// Sudo returns a new environment in superuser mode
func (e *Environment) Sudo() *Environment {
	newEnv := e.clone()
	newEnv.su = true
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

// UID returns the user ID
func (e *Environment) UID() int64 {
	return e.uid
}

// Company returns the company ID
func (e *Environment) Company() int64 {
	return e.company
}

// Lang returns the language code
func (e *Environment) Lang() string {
	return e.lang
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

	return &Environment{
		ctx:      e.ctx,
		db:       e.db,
		uid:      e.uid,
		su:       e.su,
		company:  e.company,
		lang:     e.lang,
		context:  newContext,
		registry: e.registry,
		cache:    e.cache,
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

