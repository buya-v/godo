# 🚀 Starting Frontend

## Current Status

The frontend is being started. There was an npm permission issue that needs to be resolved.

## Manual Steps (if needed)

If the frontend doesn't start automatically, run these commands in your terminal:

### 1. Fix npm permissions (requires password)
```bash
sudo chown -R $(whoami) ~/.npm
```

### 2. Install dependencies
```bash
cd /Users/buv/odoo_development/odoo18/frontend
npm install
```

### 3. Start the dev server
```bash
npm run dev
```

## Expected Output

You should see:
```
VITE v5.x.x  ready in xxx ms

➜  Local:   http://localhost:3000/
➜  Network: use --host to expose
```

## Access

Once running:
- **Frontend**: http://localhost:3000
- **Backend API**: http://localhost:8080/api/v1

## Check Status

```bash
# Check if running
lsof -ti:3000

# Or open in browser
open http://localhost:3000
```

---

**Note**: The npm permission fix requires your password. Once fixed, `npm install` and `npm run dev` should work normally.

