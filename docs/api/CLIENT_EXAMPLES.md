# API Client Examples

This guide provides examples of interacting with the Godo API using different programming languages and tools.

## Environment Setup

Set these variables for all examples:

```bash
export GODO_URL="http://localhost:8080"
export GODO_USER="admin"
export GODO_PASSWORD="admin"
```

---

## curl Examples

### Authentication

```bash
# Login and get token
TOKEN=$(curl -s -X POST "$GODO_URL/auth/login" \
  -H "Content-Type: application/json" \
  -d '{"login": "'"$GODO_USER"'", "password": "'"$GODO_PASSWORD"'"}' \
  | jq -r '.access_token')

echo "Token: $TOKEN"
```

### CRUD Operations

```bash
# List partners
curl -s "$GODO_URL/api/v1/res.partner" \
  -H "Authorization: Bearer $TOKEN" | jq

# Get single partner
curl -s "$GODO_URL/api/v1/res.partner/1" \
  -H "Authorization: Bearer $TOKEN" | jq

# Create partner
curl -s -X POST "$GODO_URL/api/v1/res.partner" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "New Customer",
    "email": "customer@example.com",
    "phone": "+1-555-123-4567",
    "is_company": true
  }' | jq

# Update partner
curl -s -X PUT "$GODO_URL/api/v1/res.partner/1" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "Updated Name"}' | jq

# Delete partner
curl -s -X DELETE "$GODO_URL/api/v1/res.partner/1" \
  -H "Authorization: Bearer $TOKEN"
```

### Advanced Search

```bash
# Search with domain filter
curl -s -X POST "$GODO_URL/api/v1/res.partner/search_read" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "domain": [["is_company", "=", true]],
    "fields": ["name", "email", "phone"],
    "limit": 10,
    "order": "name asc"
  }' | jq

# Complex domain with OR
curl -s -X POST "$GODO_URL/api/v1/res.partner/search_read" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "domain": ["|", ["email", "ilike", "@example.com"], ["phone", "!=", false]],
    "fields": ["name", "email", "phone"]
  }' | jq
```

### Bulk Operations

```bash
# Bulk update
curl -s -X PUT "$GODO_URL/api/v1/res.partner/bulk" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "ids": [1, 2, 3],
    "values": {"active": false}
  }' | jq

# Bulk delete
curl -s -X DELETE "$GODO_URL/api/v1/res.partner/bulk" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"ids": [4, 5, 6]}' | jq
```

---

## Python Examples

### Installation

```bash
pip install requests
```

### Basic Client Class

```python
#!/usr/bin/env python3
"""
Godo API Client for Python
"""
import requests
from typing import Any, Optional


class GodoClient:
    """Simple Godo API client."""

    def __init__(self, base_url: str = "http://localhost:8080"):
        self.base_url = base_url.rstrip("/")
        self.token: Optional[str] = None
        self.session = requests.Session()

    def login(self, login: str, password: str) -> dict:
        """Authenticate and store token."""
        response = self.session.post(
            f"{self.base_url}/auth/login",
            json={"login": login, "password": password}
        )
        response.raise_for_status()
        data = response.json()
        self.token = data["access_token"]
        self.session.headers["Authorization"] = f"Bearer {self.token}"
        return data

    def logout(self) -> None:
        """Clear authentication."""
        if self.token:
            self.session.post(f"{self.base_url}/auth/logout")
        self.token = None
        self.session.headers.pop("Authorization", None)

    def search_read(
        self,
        model: str,
        domain: list = None,
        fields: list = None,
        limit: int = 80,
        offset: int = 0,
        order: str = None
    ) -> list:
        """Search and read records."""
        payload = {
            "domain": domain or [],
            "limit": limit,
            "offset": offset,
        }
        if fields:
            payload["fields"] = fields
        if order:
            payload["order"] = order

        response = self.session.post(
            f"{self.base_url}/api/v1/{model}/search_read",
            json=payload
        )
        response.raise_for_status()
        return response.json()

    def read(self, model: str, record_id: int, fields: list = None) -> dict:
        """Read a single record."""
        params = {}
        if fields:
            params["fields"] = ",".join(fields)

        response = self.session.get(
            f"{self.base_url}/api/v1/{model}/{record_id}",
            params=params
        )
        response.raise_for_status()
        return response.json()

    def create(self, model: str, values: dict) -> dict:
        """Create a new record."""
        response = self.session.post(
            f"{self.base_url}/api/v1/{model}",
            json=values
        )
        response.raise_for_status()
        return response.json()

    def write(self, model: str, record_id: int, values: dict) -> dict:
        """Update an existing record."""
        response = self.session.put(
            f"{self.base_url}/api/v1/{model}/{record_id}",
            json=values
        )
        response.raise_for_status()
        return response.json()

    def unlink(self, model: str, record_id: int) -> bool:
        """Delete a record."""
        response = self.session.delete(
            f"{self.base_url}/api/v1/{model}/{record_id}"
        )
        response.raise_for_status()
        return True

    def call(self, model: str, method: str, args: list = None, kwargs: dict = None) -> Any:
        """Call a model method."""
        response = self.session.post(
            f"{self.base_url}/api/v1/{model}/call_kw/{method}",
            json={"args": args or [], "kwargs": kwargs or {}}
        )
        response.raise_for_status()
        return response.json()


# Usage example
if __name__ == "__main__":
    client = GodoClient()

    # Login
    client.login("admin", "admin")

    # Search partners
    partners = client.search_read(
        "res.partner",
        domain=[["is_company", "=", True]],
        fields=["name", "email", "phone"],
        limit=10
    )
    print(f"Found {len(partners)} companies")

    # Create a new partner
    new_partner = client.create("res.partner", {
        "name": "Python Test Company",
        "email": "test@python.example.com",
        "is_company": True
    })
    print(f"Created partner: {new_partner['id']}")

    # Update the partner
    client.write("res.partner", new_partner["id"], {
        "phone": "+1-555-999-8888"
    })

    # Read it back
    partner = client.read("res.partner", new_partner["id"])
    print(f"Partner: {partner['name']} - {partner['phone']}")

    # Delete it
    client.unlink("res.partner", new_partner["id"])
    print("Partner deleted")

    # Logout
    client.logout()
```

### Async Client with aiohttp

```python
#!/usr/bin/env python3
"""
Async Godo API Client for Python
"""
import aiohttp
import asyncio
from typing import Any, Optional


class AsyncGodoClient:
    """Async Godo API client using aiohttp."""

    def __init__(self, base_url: str = "http://localhost:8080"):
        self.base_url = base_url.rstrip("/")
        self.token: Optional[str] = None
        self._session: Optional[aiohttp.ClientSession] = None

    async def __aenter__(self):
        self._session = aiohttp.ClientSession()
        return self

    async def __aexit__(self, *args):
        if self._session:
            await self._session.close()

    @property
    def headers(self) -> dict:
        headers = {"Content-Type": "application/json"}
        if self.token:
            headers["Authorization"] = f"Bearer {self.token}"
        return headers

    async def login(self, login: str, password: str) -> dict:
        async with self._session.post(
            f"{self.base_url}/auth/login",
            json={"login": login, "password": password}
        ) as response:
            response.raise_for_status()
            data = await response.json()
            self.token = data["access_token"]
            return data

    async def search_read(
        self,
        model: str,
        domain: list = None,
        fields: list = None,
        limit: int = 80
    ) -> list:
        payload = {"domain": domain or [], "limit": limit}
        if fields:
            payload["fields"] = fields

        async with self._session.post(
            f"{self.base_url}/api/v1/{model}/search_read",
            headers=self.headers,
            json=payload
        ) as response:
            response.raise_for_status()
            return await response.json()

    async def create(self, model: str, values: dict) -> dict:
        async with self._session.post(
            f"{self.base_url}/api/v1/{model}",
            headers=self.headers,
            json=values
        ) as response:
            response.raise_for_status()
            return await response.json()


# Usage example
async def main():
    async with AsyncGodoClient() as client:
        await client.login("admin", "admin")

        partners = await client.search_read(
            "res.partner",
            domain=[["active", "=", True]],
            fields=["name", "email"],
            limit=5
        )
        for p in partners:
            print(f"  {p['name']}: {p.get('email', 'N/A')}")


if __name__ == "__main__":
    asyncio.run(main())
```

---

## JavaScript/TypeScript Examples

### Installation

```bash
npm install axios
# or
npm install node-fetch
```

### Basic Client Class

```typescript
// godo-client.ts
import axios, { AxiosInstance, AxiosResponse } from 'axios';

interface LoginResponse {
  access_token: string;
  token_type: string;
  expires_in: number;
  user_id: number;
  name: string;
}

interface SearchReadParams {
  domain?: any[];
  fields?: string[];
  limit?: number;
  offset?: number;
  order?: string;
}

class GodoClient {
  private baseUrl: string;
  private token: string | null = null;
  private client: AxiosInstance;

  constructor(baseUrl: string = 'http://localhost:8080') {
    this.baseUrl = baseUrl.replace(/\/$/, '');
    this.client = axios.create({
      baseURL: this.baseUrl,
      headers: { 'Content-Type': 'application/json' },
    });
  }

  async login(login: string, password: string): Promise<LoginResponse> {
    const response = await this.client.post<LoginResponse>('/auth/login', {
      login,
      password,
    });
    this.token = response.data.access_token;
    this.client.defaults.headers.common['Authorization'] = `Bearer ${this.token}`;
    return response.data;
  }

  async logout(): Promise<void> {
    if (this.token) {
      await this.client.post('/auth/logout');
    }
    this.token = null;
    delete this.client.defaults.headers.common['Authorization'];
  }

  async searchRead<T = any>(
    model: string,
    params: SearchReadParams = {}
  ): Promise<T[]> {
    const response = await this.client.post<T[]>(
      `/api/v1/${model}/search_read`,
      {
        domain: params.domain || [],
        fields: params.fields,
        limit: params.limit || 80,
        offset: params.offset || 0,
        order: params.order,
      }
    );
    return response.data;
  }

  async read<T = any>(
    model: string,
    id: number,
    fields?: string[]
  ): Promise<T> {
    const params = fields ? { fields: fields.join(',') } : {};
    const response = await this.client.get<T>(`/api/v1/${model}/${id}`, {
      params,
    });
    return response.data;
  }

  async create<T = any>(model: string, values: Record<string, any>): Promise<T> {
    const response = await this.client.post<T>(`/api/v1/${model}`, values);
    return response.data;
  }

  async write<T = any>(
    model: string,
    id: number,
    values: Record<string, any>
  ): Promise<T> {
    const response = await this.client.put<T>(`/api/v1/${model}/${id}`, values);
    return response.data;
  }

  async unlink(model: string, id: number): Promise<boolean> {
    await this.client.delete(`/api/v1/${model}/${id}`);
    return true;
  }
}

// Usage example
async function main() {
  const client = new GodoClient();

  try {
    // Login
    await client.login('admin', 'admin');

    // Search partners
    const partners = await client.searchRead('res.partner', {
      domain: [['is_company', '=', true]],
      fields: ['name', 'email', 'phone'],
      limit: 10,
    });
    console.log(`Found ${partners.length} companies`);

    // Create partner
    const newPartner = await client.create('res.partner', {
      name: 'TypeScript Test Company',
      email: 'test@typescript.example.com',
      is_company: true,
    });
    console.log(`Created partner: ${newPartner.id}`);

    // Update partner
    await client.write('res.partner', newPartner.id, {
      phone: '+1-555-TS-TEST',
    });

    // Delete partner
    await client.unlink('res.partner', newPartner.id);
    console.log('Partner deleted');

    // Logout
    await client.logout();
  } catch (error) {
    console.error('Error:', error);
  }
}

main();
```

### Browser/React Example

```typescript
// hooks/useGodoApi.ts
import { useState, useCallback } from 'react';

const API_URL = process.env.REACT_APP_API_URL || 'http://localhost:8080';

export function useGodoApi() {
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<Error | null>(null);

  const getToken = () => localStorage.getItem('godo_token');

  const fetchApi = useCallback(async (
    endpoint: string,
    options: RequestInit = {}
  ) => {
    setLoading(true);
    setError(null);

    try {
      const token = getToken();
      const headers: HeadersInit = {
        'Content-Type': 'application/json',
        ...(token && { Authorization: `Bearer ${token}` }),
        ...options.headers,
      };

      const response = await fetch(`${API_URL}${endpoint}`, {
        ...options,
        headers,
      });

      if (!response.ok) {
        throw new Error(`HTTP ${response.status}: ${response.statusText}`);
      }

      return await response.json();
    } catch (err) {
      setError(err as Error);
      throw err;
    } finally {
      setLoading(false);
    }
  }, []);

  const login = useCallback(async (login: string, password: string) => {
    const data = await fetchApi('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ login, password }),
    });
    localStorage.setItem('godo_token', data.access_token);
    return data;
  }, [fetchApi]);

  const searchRead = useCallback(async (
    model: string,
    domain: any[] = [],
    fields?: string[],
    limit = 80
  ) => {
    return fetchApi(`/api/v1/${model}/search_read`, {
      method: 'POST',
      body: JSON.stringify({ domain, fields, limit }),
    });
  }, [fetchApi]);

  return {
    loading,
    error,
    login,
    searchRead,
    fetchApi,
  };
}

// Usage in component
// const { login, searchRead, loading, error } = useGodoApi();
```

---

## JSON-RPC Examples

Godo also supports JSON-RPC 2.0 at `/jsonrpc`.

### curl

```bash
# Search partners via JSON-RPC
curl -s -X POST "$GODO_URL/jsonrpc" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "method": "call",
    "params": {
      "service": "object",
      "method": "execute_kw",
      "args": ["res.partner", "search_read", [[["is_company", "=", true]]], {"fields": ["name", "email"]}]
    },
    "id": 1
  }' | jq
```

### Python

```python
import requests

def jsonrpc_call(url, method, params, token=None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"Bearer {token}"

    payload = {
        "jsonrpc": "2.0",
        "method": method,
        "params": params,
        "id": 1
    }

    response = requests.post(url, json=payload, headers=headers)
    result = response.json()

    if "error" in result:
        raise Exception(result["error"]["message"])

    return result["result"]

# Example usage
result = jsonrpc_call(
    "http://localhost:8080/jsonrpc",
    "call",
    {
        "service": "object",
        "method": "execute_kw",
        "args": ["res.partner", "search_read", [[["active", "=", True]]], {"fields": ["name"]}]
    },
    token="your-token-here"
)
```

---

## Error Handling

All clients should handle these common errors:

| HTTP Code | Meaning | Action |
|-----------|---------|--------|
| 400 | Bad Request | Check request format/parameters |
| 401 | Unauthorized | Token expired, re-login |
| 403 | Forbidden | User lacks permission |
| 404 | Not Found | Record doesn't exist |
| 422 | Validation Error | Check field values |
| 429 | Rate Limited | Wait and retry |
| 500 | Server Error | Report bug |

### Python Error Handling

```python
from requests.exceptions import HTTPError

try:
    partner = client.read("res.partner", 99999)
except HTTPError as e:
    if e.response.status_code == 404:
        print("Partner not found")
    elif e.response.status_code == 401:
        client.login("admin", "admin")  # Re-authenticate
        partner = client.read("res.partner", 99999)
    else:
        raise
```

### JavaScript Error Handling

```typescript
try {
  const partner = await client.read('res.partner', 99999);
} catch (error) {
  if (axios.isAxiosError(error)) {
    if (error.response?.status === 404) {
      console.log('Partner not found');
    } else if (error.response?.status === 401) {
      await client.login('admin', 'admin');
      const partner = await client.read('res.partner', 99999);
    }
  }
  throw error;
}
```
