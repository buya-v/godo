# 🚀 START THE PLATFORM NOW

## Quick Commands

### Terminal 1: Start Database
```bash
cd /Users/buv/odoo_development/odoo18
docker-compose up -d postgres redis
```

Wait 5 seconds, then:

### Terminal 2: Start Backend
```bash
cd /Users/buv/odoo_development/odoo18/backend
go run ./cmd/server
```

### Terminal 3: Start Frontend
```bash
cd /Users/buv/odoo_development/odoo18/frontend
npm install  # First time only
npm run dev
```

## Or Use the All-in-One Script

```bash
cd /Users/buv/odoo_development/odoo18
./start.sh
```

## Access Points

- **Frontend**: http://localhost:3000
- **Backend API**: http://localhost:8080
- **Health Check**: http://localhost:8080/health

---

**Everything is ready! Just run the commands above.** 🎉

