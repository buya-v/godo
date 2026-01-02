# Product Module Setup Instructions

## Issue: "model product.product not found"

This error occurs because the backend server needs to be restarted to load the new product models.

## Steps to Fix:

### 1. Restart the Backend Server

**If using Docker Compose:**
```bash
docker compose restart backend
```

**If running locally:**
```bash
# Stop the current server (Ctrl+C)
# Then restart:
cd backend
go run ./cmd/server
```

### 2. Run the Database Migration

The product tables need to be created in the database:

**If using Docker Compose:**
```bash
docker compose exec backend ./server migrate up
# Or if using the CLI:
docker compose exec backend ./godo migrate up
```

**If running locally:**
```bash
cd backend
go run ./cmd/godo migrate up
```

Or manually run the migration:
```bash
docker compose exec postgres psql -U godo -d godo -f /path/to/backend/migrations/000010_add_product_management.up.sql
```

### 3. Verify Models are Loaded

After restarting, check the backend logs. You should see:
```
Registered models: [..., product.product, product.category, product.uom, product.uom.categ, ...]
```

### 4. Verify Database Tables

Check that the tables exist:
```bash
docker compose exec postgres psql -U godo -d godo -c "\dt product_*"
```

You should see:
- `product_product`
- `product_category`
- `product_uom`
- `product_uom_categ`

## Files Created:

### Backend Models:
- `backend/modules/base/models/product_product_model.go`
- `backend/modules/base/models/product_category_model.go`
- `backend/modules/base/models/product_uom_model.go`
- `backend/modules/base/models/product_uom_categ_model.go`

### Migration:
- `backend/migrations/000010_add_product_management.up.sql`
- `backend/migrations/000010_add_product_management.down.sql`

### Frontend:
- `frontend/src/pages/Products.tsx`
- `frontend/src/pages/ProductForm.tsx`

## Troubleshooting:

1. **Models still not found after restart:**
   - Check backend logs for any panic errors during model registration
   - Verify the models package is being imported: `_ "godo/modules/base/models"`

2. **Database errors:**
   - Ensure migration has been run
   - Check that tables exist: `SELECT * FROM information_schema.tables WHERE table_name LIKE 'product_%';`

3. **Frontend still shows white screen:**
   - Check browser console for JavaScript errors
   - Verify API is responding: `curl http://localhost:8081/api/v1/product.product`

