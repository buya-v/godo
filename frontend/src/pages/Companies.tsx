import React, { useState, useEffect } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { useNavigate } from 'react-router-dom';
import { AppDispatch, RootState } from '../store/store';
import { logout, clearError } from '../store/slices/authSlice';
import apiClient from '../services/api';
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
  tax_id?: string;
  registration_number?: string;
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

  useEffect(() => {
    setError(null);
    dispatch(clearError());
  }, [dispatch]);

  const loadCompanies = async () => {
    try {
      setLoading(true);
      setError(null);
      
      const domain: any[] = [];
      if (searchQuery) {
        domain.push('|');
        domain.push(['name', 'ilike', `%${searchQuery}%`]);
        domain.push(['email', 'ilike', `%${searchQuery}%`]);
        domain.push(['website', 'ilike', `%${searchQuery}%`]);
      }
      
      const response = await apiClient.searchRead<Company>('res.company', {
        domain: domain.length > 0 ? domain : [],
        fields: ['id', 'name', 'email', 'phone', 'website', 'logo', 'tax_id', 'registration_number', 'active'],
        limit: rowsPerPage,
        offset: page * rowsPerPage,
      });
      setCompanies(response.records);
      setTotalCount(response.count || response.records.length);
    } catch (err: any) {
      const errorMessage = err?.message || 'Failed to load companies';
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
        setError(err?.message || 'Failed to delete company');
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

  const columns: Column[] = [
    { id: 'id', label: 'ID', minWidth: 50 },
    { id: 'name', label: 'Company Name', minWidth: 200 },
    { id: 'email', label: 'Email', minWidth: 200 },
    { id: 'phone', label: 'Phone', minWidth: 150 },
    { id: 'website', label: 'Website', minWidth: 200 },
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

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar>
          <Typography variant="h6" component="div" sx={{ flexGrow: 1 }}>
            Companies Management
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
              Companies
            </Typography>
            <Button
              variant="contained"
              startIcon={<Add />}
              onClick={() => navigate('/companies/new')}
            >
              Create Company
            </Button>
          </Box>
          <SearchBar
            placeholder="Search companies by name, email, or website..."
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
            emptyMessage="No companies found"
            model="res.company"
          />
        </Paper>
      </Container>
    </Box>
  );
};

export default Companies;

