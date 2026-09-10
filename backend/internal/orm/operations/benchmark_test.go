package operations

import (
	"context"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/constraint"
	"github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/registry"
)

func setupBenchmarkDB(b *testing.B) (*db.Pool, *registry.Registry) {
	ctx := context.Background()

	// Create database connection directly (skip if DB not available)
	config := &db.Config{
		Host:            "localhost",
		Port:            5432,
		User:            "postgres",
		Password:        "postgres",
		Name:            "godo_test",
		SSLMode:         "disable",
		MaxConnections:  10,
		MaxIdleConns:    5,
		ConnMaxLifetime: 5 * time.Minute,
	}

	pool, err := db.NewPool(ctx, config)
	if err != nil {
		b.Skipf("Skipping benchmark: database not available: %v", err)
		return nil, nil
	}

	// Run migrations manually
	migrationSQL := `
	CREATE TABLE IF NOT EXISTS res_partner (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		email VARCHAR(255),
		phone VARCHAR(255),
		active BOOLEAN DEFAULT true,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	);
	`
	_, err = pool.Exec(ctx, migrationSQL)
	if err != nil {
		pool.Close()
		b.Fatalf("Failed to run migrations: %v", err)
	}

	reg := registry.GetRegistry()

	// Register test model
	reg.Register(registry.NewModel("res.partner", "res_partner", "Partners", "", map[string]*registry.Field{
		"id":    registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":  registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"email": registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
		"phone": registry.NewField("phone", "char", "Phone", false, false, false, "", "", "", "", nil),
	}))

	return pool, reg
}

func BenchmarkCreate(b *testing.B) {
	ctx := context.Background()
	pool, reg := setupBenchmarkDB(b)
	defer pool.Close()

	recomputeMgr := computed.NewRecomputeManager(pool)
	constraintValidator := constraint.NewValidator(pool)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := Create(ctx, pool, reg, recomputeMgr, constraintValidator, "res.partner", "res_partner", map[string]interface{}{
			"name":  "Benchmark Partner",
			"email": "bench@example.com",
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCreateBatch(b *testing.B) {
	ctx := context.Background()
	pool, _ := setupBenchmarkDB(b)
	defer pool.Close()

	// Pre-create records for batch operations
	records := make([]map[string]interface{}, 100)
	for i := 0; i < 100; i++ {
		records[i] = map[string]interface{}{
			"name":  "Batch Partner",
			"email": "batch@example.com",
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := CreateBatch(ctx, pool, nil, nil, nil, "res.partner", "res_partner", records)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRead(b *testing.B) {
	ctx := context.Background()
	pool, reg := setupBenchmarkDB(b)
	defer pool.Close()

	recomputeMgr := computed.NewRecomputeManager(pool)
	constraintValidator := constraint.NewValidator(pool)

	// Pre-create a record
	id, err := Create(ctx, pool, reg, recomputeMgr, constraintValidator, "res.partner", "res_partner", map[string]interface{}{
		"name":  "Read Benchmark Partner",
		"email": "read@example.com",
	})
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := Read(ctx, pool, reg, "res.partner", "res_partner", []int64{id}, nil)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReadMultiple(b *testing.B) {
	ctx := context.Background()
	pool, reg := setupBenchmarkDB(b)
	defer pool.Close()

	recomputeMgr := computed.NewRecomputeManager(pool)
	constraintValidator := constraint.NewValidator(pool)

	// Pre-create multiple records
	ids := make([]int64, 100)
	for i := 0; i < 100; i++ {
		id, err := Create(ctx, pool, reg, recomputeMgr, constraintValidator, "res.partner", "res_partner", map[string]interface{}{
			"name":  "Multi Read Partner",
			"email": "multi@example.com",
		})
		if err != nil {
			b.Fatal(err)
		}
		ids[i] = id
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := Read(ctx, pool, reg, "res.partner", "res_partner", ids, nil)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWrite(b *testing.B) {
	ctx := context.Background()
	pool, reg := setupBenchmarkDB(b)
	defer pool.Close()

	recomputeMgr := computed.NewRecomputeManager(pool)
	constraintValidator := constraint.NewValidator(pool)

	// Pre-create a record
	id, err := Create(ctx, pool, reg, recomputeMgr, constraintValidator, "res.partner", "res_partner", map[string]interface{}{
		"name":  "Write Benchmark Partner",
		"email": "write@example.com",
	})
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		err := Write(ctx, pool, reg, recomputeMgr, constraintValidator, "res.partner", "res_partner", []int64{id}, map[string]interface{}{
			"phone": "123-456-7890",
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearch(b *testing.B) {
	ctx := context.Background()
	pool, reg := setupBenchmarkDB(b)
	defer pool.Close()

	recomputeMgr := computed.NewRecomputeManager(pool)
	constraintValidator := constraint.NewValidator(pool)

	// Pre-create records
	for i := 0; i < 1000; i++ {
		_, err := Create(ctx, pool, reg, recomputeMgr, constraintValidator, "res.partner", "res_partner", map[string]interface{}{
			"name":  "Search Partner",
			"email": "search@example.com",
		})
		if err != nil {
			b.Fatal(err)
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := Search(ctx, pool, "res.partner", "res_partner", domain.Domain{}, 0, 0, "")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearchWithDomain(b *testing.B) {
	ctx := context.Background()
	pool, reg := setupBenchmarkDB(b)
	defer pool.Close()

	recomputeMgr := computed.NewRecomputeManager(pool)
	constraintValidator := constraint.NewValidator(pool)

	// Pre-create records
	for i := 0; i < 1000; i++ {
		_, err := Create(ctx, pool, reg, recomputeMgr, constraintValidator, "res.partner", "res_partner", map[string]interface{}{
			"name":  "Domain Search Partner",
			"email": "domain@example.com",
		})
		if err != nil {
			b.Fatal(err)
		}
	}

	dom := domain.Domain{
		[]interface{}{"email", "=", "domain@example.com"},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := Search(ctx, pool, "res.partner", "res_partner", dom, 0, 0, "")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSearchWithLimit(b *testing.B) {
	ctx := context.Background()
	pool, reg := setupBenchmarkDB(b)
	defer pool.Close()

	recomputeMgr := computed.NewRecomputeManager(pool)
	constraintValidator := constraint.NewValidator(pool)

	// Pre-create records
	for i := 0; i < 1000; i++ {
		_, err := Create(ctx, pool, reg, recomputeMgr, constraintValidator, "res.partner", "res_partner", map[string]interface{}{
			"name":  "Limit Search Partner",
			"email": "limit@example.com",
		})
		if err != nil {
			b.Fatal(err)
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := Search(ctx, pool, "res.partner", "res_partner", domain.Domain{}, 10, 0, "")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUnlink(b *testing.B) {
	ctx := context.Background()
	pool, reg := setupBenchmarkDB(b)
	defer pool.Close()

	recomputeMgr := computed.NewRecomputeManager(pool)
	constraintValidator := constraint.NewValidator(pool)

	// Pre-create records for each iteration
	ids := make([]int64, b.N)
	for i := 0; i < b.N; i++ {
		id, err := Create(ctx, pool, reg, recomputeMgr, constraintValidator, "res.partner", "res_partner", map[string]interface{}{
			"name":  "Unlink Benchmark Partner",
			"email": "unlink@example.com",
		})
		if err != nil {
			b.Fatal(err)
		}
		ids[i] = id
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		err := Unlink(ctx, pool, nil, nil, "res.partner", "res_partner", []int64{ids[i]})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUnlinkBatch(b *testing.B) {
	ctx := context.Background()
	pool, reg := setupBenchmarkDB(b)
	defer pool.Close()

	recomputeMgr := computed.NewRecomputeManager(pool)
	constraintValidator := constraint.NewValidator(pool)

	batchSize := 100

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Create batch
		ids := make([]int64, batchSize)
		for j := 0; j < batchSize; j++ {
			id, err := Create(ctx, pool, reg, recomputeMgr, constraintValidator, "res.partner", "res_partner", map[string]interface{}{
				"name":  "Batch Unlink Partner",
				"email": "batchunlink@example.com",
			})
			if err != nil {
				b.Fatal(err)
			}
			ids[j] = id
		}

		// Delete batch
		err := Unlink(ctx, pool, reg, recomputeMgr, "res.partner", "res_partner", ids)
		if err != nil {
			b.Fatal(err)
		}
	}
}
