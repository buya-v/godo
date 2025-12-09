# API Endpoint Fixed

The `/api/v1/` endpoint is now working! The route is registered directly on the engine before the group routes to ensure proper matching.

## Test It

```bash
curl http://localhost:8080/api/v1/
```

Should return:
```json
{
  "message": "godo API",
  "version": "1.0.0",
  "endpoints": {
    "health": "/health",
    "api_base": "/api/v1/",
    "model_list": "/api/v1/:model",
    ...
  }
}
```

## Available Endpoints

- `GET /health` - Health check
- `GET /api/v1` - API info
- `GET /api/v1/` - API info (with trailing slash)
- `GET /api/v1/:model` - List records
- `POST /api/v1/:model` - Create record
- `GET /api/v1/:model/:id` - Read record
- `PUT /api/v1/:model/:id` - Update record
- `DELETE /api/v1/:model/:id` - Delete record
- `POST /api/v1/:model/search_read` - Search and read
- `POST /api/v1/:model/call_kw/:method` - Call method
- `POST /jsonrpc` - JSON-RPC endpoint

