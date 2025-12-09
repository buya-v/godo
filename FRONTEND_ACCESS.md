# 🌐 Frontend Access

## Current Status

✅ **Frontend is running on port 5173**

The Vite configuration has been updated to use port 5173.

## Access the Application

**Open in your browser:**
- http://localhost:5173

## Login Credentials

- **Login**: `admin`
- **Password**: `admin`

## If Port 5173 Doesn't Work

1. **Check if frontend is running:**
   ```bash
   lsof -ti:5173
   ```

2. **Check Vite output:**
   - Look at the terminal where `npm run dev` is running
   - It will show the actual port being used

3. **Alternative ports:**
   - If Vite shows a different port, use that port
   - Common ports: 3000, 5173, 5174

4. **Restart frontend:**
   ```bash
   cd frontend
   npm run dev
   ```

## Troubleshooting

### "Connection refused"
- Frontend might still be starting (wait 10-15 seconds)
- Check if process is running: `ps aux | grep vite`

### "Page not found"
- Make sure you're using the correct port
- Check browser console for errors

### "Cannot connect to API"
- Make sure backend is running on port 8080
- Check CORS configuration

---

**The frontend should now be accessible at http://localhost:5173** 🎉

