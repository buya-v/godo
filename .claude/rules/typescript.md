---
paths: "frontend/**/*.ts,frontend/**/*.tsx"
---

# TypeScript/React Rules

## Type Safety
- NEVER use `any` type - define proper interfaces
- Use explicit return types for functions
- Handle null/undefined explicitly
- Use type guards for runtime type checking

## Interfaces
```typescript
// Define interfaces for all API responses
interface Partner {
  id: number;
  name: string;
  email: string | null;
  active: boolean;
}

// Use for component props
interface PartnerListProps {
  partners: Partner[];
  onSelect: (partner: Partner) => void;
  loading?: boolean;
}
```

## React Components
- Use functional components with hooks
- Handle loading, error, and empty states
- Use `React.FC<Props>` or explicit prop types
- Memoize expensive computations with `useMemo`/`useCallback`

## State Management
- Use local state for component-specific data
- Use Redux for shared application state
- Handle async operations in slices with proper loading/error states

## API Calls
```typescript
// Always handle loading and errors
const [loading, setLoading] = useState(true);
const [error, setError] = useState<string | null>(null);
const [data, setData] = useState<Partner[]>([]);

useEffect(() => {
  const loadData = async () => {
    try {
      setLoading(true);
      setError(null);
      const response = await apiClient.searchRead<Partner>('res.partner', { domain: [] });
      setData(response.records);
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Failed to load data';
      setError(message);
    } finally {
      setLoading(false);
    }
  };
  loadData();
}, []);
```

## Error Handling
- Use try/catch for async operations
- Display user-friendly error messages
- Log errors to console for debugging
- Type catch clause variables as `unknown`

## Material-UI
- Use MUI components consistently
- Follow the theme for colors and spacing
- Use `sx` prop for inline styles
- Use `Box`, `Stack`, `Grid` for layout

## Common Patterns

### Form Handling
```typescript
const [formData, setFormData] = useState<PartnerForm>({
  name: '',
  email: '',
});

const handleChange = (field: keyof PartnerForm) => (
  e: React.ChangeEvent<HTMLInputElement>
) => {
  setFormData(prev => ({ ...prev, [field]: e.target.value }));
};
```

### Table with Pagination
```typescript
const [page, setPage] = useState(0);
const [rowsPerPage, setRowsPerPage] = useState(25);
const [totalCount, setTotalCount] = useState(0);

// Fetch with pagination
const response = await apiClient.searchRead<Partner>('res.partner', {
  domain: [],
  limit: rowsPerPage,
  offset: page * rowsPerPage,
});
setTotalCount(response.count);
```

## File Organization
- One component per file
- Co-locate related files (component, types, styles)
- Use index.ts for public exports
- Keep components focused and small
