# How to View Backend Logs

## Option 1: View Logs in Real-Time (Recommended)

The backend server is now running with output visible. You can:

1. **Check the terminal where you started the server** - logs will appear there in real-time
2. **Or view the log file**:
   ```bash
   tail -f backend/backend.log
   ```

## Option 2: View Logs from Background Process

If the server is running in the background, you can:

1. **Find the process**:
   ```bash
   ps aux | grep "go run ./cmd/server" | grep -v grep
   ```

2. **View recent logs** (if output was redirected):
   ```bash
   tail -f backend/backend.log
   ```

## Option 3: Restart Server with Visible Output

To restart the server and see logs in real-time:

```bash
# Stop existing server
pkill -f "go run ./cmd/server"

# Start with visible output
cd backend && go run ./cmd/server
```

## What to Look For

When testing partner update, you should see debug output like:

```
DEBUG BuildUpdate: SET args count = 3, offset = 3
DEBUG BuildUpdate: WHERE conditions before: [id IN ($1)]
DEBUG BuildUpdate: WHERE args: [1]
DEBUG BuildUpdate: WHERE clause after renumbering: id IN ($4)
DEBUG BuildUpdate: Final args count = 4
DEBUG UPDATE SQL: UPDATE res_partner SET name = $1, email = $2, updated_at = $3 WHERE id IN ($4)
DEBUG UPDATE Args Count: 4
DEBUG UPDATE Args: [Partner Name, email@example.com, 2024-01-10 12:00:00, 1]
```

This will help identify where the placeholder/argument mismatch occurs.

## Quick Commands

```bash
# View last 50 lines of log
tail -50 backend/backend.log

# Follow log in real-time
tail -f backend/backend.log

# Search for errors
grep -i error backend/backend.log

# Search for debug output
grep DEBUG backend/backend.log
```

