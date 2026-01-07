import React, { useState, useEffect, useCallback, useRef } from 'react';
import {
  Box,
  TextField,
  InputAdornment,
  Paper,
  List,
  ListItem,
  ListItemText,
  ListItemIcon,
  Typography,
  Chip,
  CircularProgress,
  Popper,
  ClickAwayListener,
  Divider,
  IconButton,
} from '@mui/material';
import {
  Search as SearchIcon,
  Person as PersonIcon,
  Business as BusinessIcon,
  Inventory as InventoryIcon,
  Menu as MenuIcon,
  Close as CloseIcon,
  ArrowForward as ArrowForwardIcon,
} from '@mui/icons-material';
import { useNavigate } from 'react-router-dom';

// API helper for search endpoint
const searchApi = {
  async get(url: string) {
    const token = localStorage.getItem('auth_token');
    const response = await fetch(`/api/v1${url}`, {
      headers: {
        'Content-Type': 'application/json',
        ...(token && { Authorization: `Bearer ${token}` }),
      },
    });
    if (!response.ok) throw new Error(`HTTP error: ${response.status}`);
    return { data: await response.json() };
  },
};

interface SearchRecord {
  id: number;
  name?: string;
  email?: string;
  login?: string;
  default_code?: string;
  [key: string]: unknown;
}

interface SearchResult {
  model: string;
  model_name: string;
  records: SearchRecord[];
  total_count: number;
  has_more: boolean;
}

interface GlobalSearchResponse {
  query: string;
  results: SearchResult[];
  total: number;
}

// Model icons mapping
const modelIcons: Record<string, React.ReactNode> = {
  'res.partner': <PersonIcon />,
  'res.users': <PersonIcon />,
  'product.product': <InventoryIcon />,
  'ir.ui.menu': <MenuIcon />,
};

// Model route mapping for navigation
const modelRoutes: Record<string, string> = {
  'res.partner': '/partners',
  'res.users': '/users',
  'product.product': '/products',
  'ir.ui.menu': '/menus',
};

// Debounce hook
function useDebounce<T>(value: T, delay: number): T {
  const [debouncedValue, setDebouncedValue] = useState<T>(value);

  useEffect(() => {
    const handler = setTimeout(() => {
      setDebouncedValue(value);
    }, delay);

    return () => {
      clearTimeout(handler);
    };
  }, [value, delay]);

  return debouncedValue;
}

interface GlobalSearchProps {
  placeholder?: string;
}

export const GlobalSearch: React.FC<GlobalSearchProps> = ({
  placeholder = 'Search partners, users, products...',
}) => {
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<SearchResult[]>([]);
  const [loading, setLoading] = useState(false);
  const [open, setOpen] = useState(false);
  const anchorRef = useRef<HTMLDivElement>(null);
  const navigate = useNavigate();

  const debouncedQuery = useDebounce(query, 300);

  const performSearch = useCallback(async (searchQuery: string) => {
    if (!searchQuery || searchQuery.length < 2) {
      setResults([]);
      setOpen(false);
      return;
    }

    setLoading(true);
    try {
      const response = await searchApi.get(
        `/search?q=${encodeURIComponent(searchQuery)}&limit=5`
      );
      const data = response.data as GlobalSearchResponse;
      setResults(data.results || []);
      setOpen(data.results && data.results.length > 0);
    } catch (error) {
      console.error('Search failed:', error);
      setResults([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    performSearch(debouncedQuery);
  }, [debouncedQuery, performSearch]);

  const handleQueryChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    setQuery(event.target.value);
    if (event.target.value) {
      setOpen(true);
    }
  };

  const handleClear = () => {
    setQuery('');
    setResults([]);
    setOpen(false);
  };

  const handleClickAway = () => {
    setOpen(false);
  };

  const handleRecordClick = (model: string, recordId: number) => {
    const route = modelRoutes[model];
    if (route) {
      navigate(`${route}/${recordId}`);
    }
    setOpen(false);
    setQuery('');
  };

  const handleViewAll = (model: string) => {
    const route = modelRoutes[model];
    if (route) {
      // Navigate with search query
      navigate(`${route}?search=${encodeURIComponent(query)}`);
    }
    setOpen(false);
    setQuery('');
  };

  const getDisplayName = (model: string, record: SearchRecord): string => {
    if (model === 'res.users') {
      return record.login || record.name || `User #${record.id}`;
    }
    if (model === 'product.product') {
      const code = record.default_code ? `[${record.default_code}] ` : '';
      return `${code}${record.name || `Product #${record.id}`}`;
    }
    return record.name || `#${record.id}`;
  };

  const getSecondaryText = (model: string, record: SearchRecord): string => {
    if (model === 'res.partner' || model === 'res.users') {
      return record.email ? String(record.email) : '';
    }
    if (model === 'product.product') {
      return record.list_price ? `$${record.list_price}` : '';
    }
    return '';
  };

  return (
    <ClickAwayListener onClickAway={handleClickAway}>
      <Box ref={anchorRef} sx={{ position: 'relative', width: '100%', maxWidth: 400 }}>
        <TextField
          fullWidth
          size="small"
          placeholder={placeholder}
          value={query}
          onChange={handleQueryChange}
          onFocus={() => {
            if (results.length > 0) {
              setOpen(true);
            }
          }}
          InputProps={{
            startAdornment: (
              <InputAdornment position="start">
                <SearchIcon color="action" />
              </InputAdornment>
            ),
            endAdornment: (
              <InputAdornment position="end">
                {loading ? (
                  <CircularProgress size={20} />
                ) : query ? (
                  <IconButton size="small" onClick={handleClear}>
                    <CloseIcon fontSize="small" />
                  </IconButton>
                ) : null}
              </InputAdornment>
            ),
          }}
          sx={{
            '& .MuiOutlinedInput-root': {
              backgroundColor: 'background.paper',
            },
          }}
        />

        <Popper
          open={open && results.length > 0}
          anchorEl={anchorRef.current}
          placement="bottom-start"
          style={{ width: anchorRef.current?.offsetWidth, zIndex: 1300 }}
        >
          <Paper
            elevation={8}
            sx={{
              mt: 0.5,
              maxHeight: 400,
              overflow: 'auto',
            }}
          >
            {results.map((result, resultIndex) => (
              <Box key={result.model}>
                {resultIndex > 0 && <Divider />}
                <Box
                  sx={{
                    px: 2,
                    py: 1,
                    display: 'flex',
                    justifyContent: 'space-between',
                    alignItems: 'center',
                    backgroundColor: 'grey.100',
                  }}
                >
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                    {modelIcons[result.model] || <BusinessIcon />}
                    <Typography variant="subtitle2" fontWeight="bold">
                      {result.model_name || result.model}
                    </Typography>
                    <Chip
                      label={result.total_count}
                      size="small"
                      sx={{ height: 20, fontSize: '0.7rem' }}
                    />
                  </Box>
                  {result.has_more && (
                    <Chip
                      label="View all"
                      size="small"
                      clickable
                      icon={<ArrowForwardIcon sx={{ fontSize: 14 }} />}
                      onClick={() => handleViewAll(result.model)}
                      sx={{ height: 24 }}
                    />
                  )}
                </Box>
                <List dense disablePadding>
                  {result.records.map((record) => (
                    <ListItem
                      key={record.id}
                      button
                      onClick={() => handleRecordClick(result.model, record.id)}
                      sx={{
                        '&:hover': {
                          backgroundColor: 'action.hover',
                        },
                      }}
                    >
                      <ListItemIcon sx={{ minWidth: 36 }}>
                        {modelIcons[result.model] || <BusinessIcon fontSize="small" />}
                      </ListItemIcon>
                      <ListItemText
                        primary={getDisplayName(result.model, record)}
                        secondary={getSecondaryText(result.model, record)}
                        primaryTypographyProps={{ variant: 'body2' }}
                        secondaryTypographyProps={{ variant: 'caption' }}
                      />
                    </ListItem>
                  ))}
                </List>
              </Box>
            ))}
          </Paper>
        </Popper>
      </Box>
    </ClickAwayListener>
  );
};

export default GlobalSearch;
