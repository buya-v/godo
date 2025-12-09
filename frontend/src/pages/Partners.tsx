import React, { useState, useEffect } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { useNavigate } from 'react-router-dom';
import { AppDispatch, RootState } from '../store/store';
import { logout, clearError } from '../store/slices/authSlice';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import SuccessAlert from '../components/SuccessAlert';
import ListView, { Column } from '../components/ListView';
import SearchBar from '../components/SearchBar';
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

interface Partner {
  id: number;
  name: string;
  email?: string;
  phone?: string;
  address?: string;
  city?: string;
  country?: string;
  website?: string;
  is_company: boolean;
  active: boolean;
}

const Partners: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [partners, setPartners] = useState<Partner[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(10);
  const [totalCount, setTotalCount] = useState(0);
  const [searchQuery, setSearchQuery] = useState('');

  useEffect(() => {
    setError(null);
    dispatch(clearError());
  }, [dispatch]);

  const loadPartners = async () => {
    try {
      setLoading(true);
      setError(null);
      
      const domain: any[] = [];
      if (searchQuery) {
        domain.push('|');
        domain.push(['name', 'ilike', `%${searchQuery}%`]);
        domain.push(['email', 'ilike', `%${searchQuery}%`]);
        domain.push(['phone', 'ilike', `%${searchQuery}%`]);
      }
      
      const response = await apiClient.searchRead<Partner>('res.partner', {
        domain: domain.length > 0 ? domain : [],
        fields: ['id', 'name', 'email', 'phone', 'address', 'city', 'country', 'website', 'is_company', 'active'],
        limit: rowsPerPage,
        offset: page * rowsPerPage,
      });
      setPartners(response.records);
      setTotalCount(response.count || response.records.length);
    } catch (err: any) {
      const errorMessage = err?.message || 'Failed to load partners';
      if (errorMessage && !errorMessage.includes('404')) {
        setError(errorMessage);
      } else {
        setError(null);
      }
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadPartners();
  }, [page, rowsPerPage, searchQuery]);

  const handleSearch = (query: string) => {
    setSearchQuery(query);
    setPage(0);
  };

  const handleEdit = (partner: Partner) => {
    navigate(`/partners/${partner.id}/edit`);
  };

  const handleDelete = async (partner: Partner) => {
    if (window.confirm(`Are you sure you want to delete ${partner.name}?`)) {
      try {
        await apiClient.delete('res.partner', partner.id);
        loadPartners();
      } catch (err: any) {
        setError(err?.message || 'Failed to delete partner');
      }
    }
  };

  const handleBulkDelete = async (ids: number[]) => {
    try {
      // Delete all selected partners
      await Promise.all(ids.map(id => apiClient.delete('res.partner', id)));
      setSuccessMessage(`Successfully deleted ${ids.length} partner${ids.length > 1 ? 's' : ''}`);
      setTimeout(() => setSuccessMessage(null), 5000);
      loadPartners();
    } catch (err: any) {
      setError(err?.message || 'Failed to delete partners');
      throw err; // Re-throw to let ListView handle it
    }
  };

  const handleView = (partner: Partner) => {
    navigate(`/partners/${partner.id}/edit`);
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
    { id: 'name', label: 'Name', minWidth: 200 },
    { id: 'email', label: 'Email', minWidth: 200 },
    { id: 'phone', label: 'Phone', minWidth: 150 },
    {
      id: 'is_company',
      label: 'Type',
      minWidth: 100,
      format: (value: boolean) => (
        <Chip
          label={value ? 'Company' : 'Individual'}
          color={value ? 'primary' : 'default'}
          size="small"
        />
      ),
    },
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
            Partners Management
          </Typography>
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
        {successMessage && (
          <SuccessAlert 
            message={successMessage} 
            onClose={() => setSuccessMessage(null)} 
          />
        )}
        
        <Paper sx={{ p: 3 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
            <Typography variant="h6">
              Partners
            </Typography>
            <Button
              variant="contained"
              startIcon={<Add />}
              onClick={() => navigate('/partners/new')}
            >
              Create Partner
            </Button>
          </Box>
          <SearchBar
            placeholder="Search partners by name, email, or phone..."
            onSearch={handleSearch}
          />
          <ListView
            title=""
            columns={columns}
            data={partners}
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
            model="res.partner"
            emptyMessage="No partners found"
            onBulkDelete={handleBulkDelete}
            enableBulkOperations={true}
          />
        </Paper>
      </Container>
    </Box>
  );
};

export default Partners;

