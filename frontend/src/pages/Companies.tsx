import React, { useState, useEffect, useMemo, useCallback } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { useNavigate } from 'react-router-dom';
import { AppDispatch, RootState } from '../store/store';
import { logout, clearError } from '../store/slices/authSlice';
import apiClient, { ViewField } from '../services/api';
import { orDomain } from '../utils/domain';
import type { DomainCondition } from '../types';
import ErrorAlert from '../components/ErrorAlert';
import { isExpectedError } from '../utils/errorHandler';
import ListView, { Column } from '../components/ListView';
import SearchBar from '../components/SearchBar';
import CompanySwitcher from '../components/CompanySwitcher';
import {
  Container,
  Typography,
  Button,
  Box,
  Paper,
  AppBar,
  Toolbar,
  Avatar,
  Menu,
  MenuItem,
  ListItemIcon,
  Divider,
  Chip,
} from '@mui/material';
import { Logout, Person, Add } from '@mui/icons-material';

interface Company {
  id: number;
  name: string;
  email?: string;
  phone?: string;
  website?: string;
  logo?: string;
  vat?: string;
  company_registry?: string;
  active: boolean;
}

const Companies: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [companies, setCompanies] = useState<Company[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(10);
  const [totalCount, setTotalCount] = useState(0);
  const [searchQuery, setSearchQuery] = useState('');
  const [viewFields, setViewFields] = useState<ViewField[]>([]);
  const [visibleColumnNames, setVisibleColumnNames] = useState<Set<string>>(new Set());

  useEffect(() => {
    setError(null);
    dispatch(clearError());
  }, [dispatch]);

  // Load view definition for optional columns
  useEffect(() => {
    const loadViewDefinition = async () => {
      try {
        const viewDef = await apiClient.getViewDefinition('res.company', 'list');
        setViewFields(viewDef.fields);
        // Initialize visible columns based on view definition
        const visible = new Set<string>();
        viewDef.fields.forEach(f => {
          if (f.visible) {
            visible.add(f.name);
          }
        });
        setVisibleColumnNames(visible);
      } catch (err) {
        // View definition not available - use all columns
        console.log('View definition not available, using default columns');
      }
    };
    loadViewDefinition();
  }, []);

  // Handle column visibility changes from ColumnPicker
  const handleColumnsChange = useCallback((visibleFields: string[]) => {
    setVisibleColumnNames(new Set(visibleFields));
  }, []);

  const loadCompanies = async () => {
    try {
      setLoading(true);
      setError(null);
      
      const searchLeaves: DomainCondition[] = searchQuery
        ? [
            ['name', 'ilike', `%${searchQuery}%`],
            ['email', 'ilike', `%${searchQuery}%`],
            ['website', 'ilike', `%${searchQuery}%`],
          ]
        : [];

      const domain = orDomain(searchLeaves);

      const response = await apiClient.searchRead<Company>('res.company', {
        domain,
        fields: ['id', 'name', 'email', 'phone', 'website', 'logo', 'vat', 'company_registry', 'active'],
        limit: rowsPerPage,
        offset: page * rowsPerPage,
      });
      setCompanies(response.records);
      setTotalCount(response.count || response.records.length);
    } catch (err: any) {
      const errorMessage = err?.message || 'Failed to load organisations';
      // Handle expected errors silently (module not installed, table doesn't exist, etc.)
      const isExpected = isExpectedError(errorMessage);
      
      if (isExpected) {
        setError(null);
        setCompanies([]);
        setTotalCount(0);
      } else if (errorMessage && !errorMessage.includes('404')) {
        setError(errorMessage);
      } else {
        setError(null);
      }
      // Don't log errors - they're already handled by apiClient
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadCompanies();
  }, [page, rowsPerPage, searchQuery]);

  const handleSearch = (query: string) => {
    setSearchQuery(query);
    setPage(0);
  };

  const handleEdit = (company: Company) => {
    navigate(`/companies/${company.id}/edit`);
  };

  const handleDelete = async (company: Company) => {
    if (window.confirm(`Are you sure you want to delete ${company.name}?`)) {
      try {
        await apiClient.delete('res.company', company.id);
        loadCompanies();
      } catch (err: any) {
        setError(err?.message || 'Failed to delete organisation');
      }
    }
  };

  const handleView = (company: Company) => {
    navigate(`/companies/${company.id}/edit`);
  };

  const handleMenuOpen = (event: React.MouseEvent<HTMLElement>) => {
    setAnchorEl(event.currentTarget);
  };

  const handleMenuClose = () => {
    setAnchorEl(null);
  };

  const handleLogout = async () => {
    handleMenuClose();
    await dispatch(logout());
    navigate('/login');
  };

  // All available columns
  const allColumns: Column[] = [
    { id: 'id', label: 'ID', minWidth: 50 },
    { id: 'name', label: 'Organisation Name', minWidth: 200 },
    { id: 'email', label: 'Email', minWidth: 200 },
    { id: 'phone', label: 'Phone', minWidth: 150 },
    { id: 'website', label: 'Website', minWidth: 200 },
    { id: 'currency_id', label: 'Currency', minWidth: 100 },
    {
      id: 'active',
      label: 'Status',
      minWidth: 100,
      format: (value: boolean) => (
        <Chip
          label={value ? 'Active' : 'Inactive'}
          color={value ? 'success' : 'default'}
          size="small"
        />
      ),
    },
  ];

  // Filter columns based on visibility from view definition
  const columns = useMemo(() => {
    // Always show columns if no view definition loaded yet
    if (viewFields.length === 0) {
      return allColumns.filter(c => ['id', 'name', 'email', 'phone', 'active'].includes(c.id));
    }

    // Get non-optional fields (always show) and visible optional fields
    const alwaysVisible = viewFields.filter(f => f.optional === null || f.optional === undefined).map(f => f.name);

    return allColumns.filter(col => {
      // ID is always shown
      if (col.id === 'id') return true;
      // Always show non-optional fields
      if (alwaysVisible.includes(col.id)) return true;
      // Show optional fields based on user preference
      return visibleColumnNames.has(col.id);
    });
  }, [viewFields, visibleColumnNames]);

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar>
          <Typography variant="h6" component="div" sx={{ flexGrow: 1 }}>
            Organisations Management
          </Typography>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 2, mr: 2 }}>
            <CompanySwitcher size="small" />
          </Box>
          <Button
            color="inherit"
            onClick={handleMenuOpen}
            startIcon={<Avatar sx={{ width: 24, height: 24 }}>{user?.name?.[0] || 'U'}</Avatar>}
          >
            {user?.name || 'User'}
          </Button>
          <Menu
            anchorEl={anchorEl}
            open={Boolean(anchorEl)}
            onClose={handleMenuClose}
          >
            <MenuItem disabled>
              <ListItemIcon>
                <Person fontSize="small" />
              </ListItemIcon>
              {user?.name}
            </MenuItem>
            <MenuItem disabled>
              <Typography variant="body2" color="text.secondary">
                {user?.email || user?.login}
              </Typography>
            </MenuItem>
            <Divider />
            <MenuItem onClick={handleLogout}>
              <ListItemIcon>
                <Logout fontSize="small" />
              </ListItemIcon>
              Logout
            </MenuItem>
          </Menu>
        </Toolbar>
      </AppBar>

      <Container maxWidth="lg" sx={{ mt: 4, mb: 4 }}>
        {(error || authError) && (
          <ErrorAlert 
            error={error || authError || null} 
            onClose={() => {
              setError(null);
              if (authError) dispatch(clearError());
            }} 
          />
        )}
        
        <Paper sx={{ p: 3 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
            <Typography variant="h6">
              Organisations
            </Typography>
            <Button
              variant="contained"
              startIcon={<Add />}
              onClick={() => navigate('/companies/new')}
            >
              Create Organisation
            </Button>
          </Box>
          <SearchBar
            placeholder="Search organisations by name, email, or website..."
            onSearch={handleSearch}
          />
          <ListView
            title=""
            columns={columns}
            data={companies}
            loading={loading}
            page={page}
            rowsPerPage={rowsPerPage}
            totalCount={totalCount}
            onPageChange={setPage}
            onRowsPerPageChange={(newRowsPerPage) => {
              setRowsPerPage(newRowsPerPage);
              setPage(0);
            }}
            onEdit={handleEdit}
            onDelete={handleDelete}
            onView={handleView}
            emptyMessage="No organisations found"
            model="res.company"
            viewFields={viewFields}
            onColumnsChange={handleColumnsChange}
          />
        </Paper>
      </Container>
    </Box>
  );
};

export default Companies;

