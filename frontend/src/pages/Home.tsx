import React, { useState, useEffect } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { useNavigate, useLocation } from 'react-router-dom';
import { AppDispatch, RootState } from '../store/store';
import { logout, clearError } from '../store/slices/authSlice';
import apiClient from '../services/api';
import LoadingSpinner from '../components/LoadingSpinner';
import ErrorAlert from '../components/ErrorAlert';
import ListView, { Column } from '../components/ListView';
import SearchBar from '../components/SearchBar';
import ThemeToggle from '../components/ThemeToggle';
import { useCommonShortcuts } from '../hooks/useKeyboardShortcuts';
import { isExpectedError } from '../utils/errorHandler';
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
  Alert,
  Chip,
} from '@mui/material';
import { Logout, Person, Add, Settings } from '@mui/icons-material';

interface User {
  id: number;
  name: string;
  login: string;
  email?: string;
  active: boolean;
}

const Home: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const location = useLocation();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  
  // Enable keyboard shortcuts
  useCommonShortcuts();
  
  // Home page shows users - no redirect needed
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [users, setUsers] = useState<User[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(10);
  const [totalCount, setTotalCount] = useState(0);
  const [searchQuery, setSearchQuery] = useState('');
  
  // Clear any errors on mount
  useEffect(() => {
    setError(null);
    dispatch(clearError());
  }, [dispatch]);

  const loadUsers = async () => {
    try {
      setLoading(true);
      setError(null);
      
      // Build domain based on search query
      const domain: any[] = [];
      if (searchQuery) {
        domain.push('|');
        domain.push(['name', 'ilike', `%${searchQuery}%`]);
        domain.push(['login', 'ilike', `%${searchQuery}%`]);
        domain.push(['email', 'ilike', `%${searchQuery}%`]);
      }
      
      const response = await apiClient.searchRead<User>('res.users', {
        domain: domain.length > 0 ? domain : [],
        fields: ['id', 'name', 'login', 'email', 'active'],
        limit: rowsPerPage,
        offset: page * rowsPerPage,
      });
      setUsers(response.records);
      setTotalCount(response.count || response.records.length);
    } catch (err: any) {
      const errorMessage = err?.message || 'Failed to load users';
      // Handle expected errors silently (module not installed, table doesn't exist, etc.)
      const isExpected = isExpectedError(errorMessage);
      
      if (isExpected) {
        setError(null);
        setUsers([]);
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
    loadUsers();
  }, [page, rowsPerPage, searchQuery]);

  const handleSearch = (query: string) => {
    setSearchQuery(query);
    setPage(0); // Reset to first page when searching
  };

  const handleEdit = (user: User) => {
    navigate(`/users/${user.id}/edit`);
  };

  const handleDelete = async (user: User) => {
    if (window.confirm(`Are you sure you want to delete ${user.name}?`)) {
      try {
        await apiClient.delete('res.users', user.id);
        loadUsers();
      } catch (err: any) {
        setError(err?.message || 'Failed to delete user');
      }
    }
  };

  const handleView = (user: User) => {
    navigate(`/users/${user.id}/edit`); // For now, view uses edit form
  };

  const columns: Column[] = [
    { id: 'id', label: 'ID', minWidth: 50 },
    { id: 'name', label: 'Name', minWidth: 150 },
    { id: 'login', label: 'Login', minWidth: 100 },
    { id: 'email', label: 'Email', minWidth: 200 },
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

  const handleMenuOpen = (event: React.MouseEvent<HTMLElement>) => {
    setAnchorEl(event.currentTarget);
  };

  const handleMenuClose = () => {
    setAnchorEl(null);
  };

  const handleMyProfile = () => {
    handleMenuClose();
    if (user?.id) {
      navigate(`/users/${user.id}/edit`);
    }
  };

  const handleLogout = async () => {
    handleMenuClose();
    await dispatch(logout());
    navigate('/login');
  };

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar sx={{ display: 'flex', justifyContent: 'space-between' }}>
          <Typography variant="h6" component="div" sx={{ flexGrow: 1 }}>
            Users Management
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
            <MenuItem onClick={handleMyProfile}>
              <ListItemIcon>
                <Settings fontSize="small" />
              </ListItemIcon>
              My Profile
            </MenuItem>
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
          <Typography variant="h4" gutterBottom>
            Welcome{user?.name ? `, ${user.name}` : ''}!
          </Typography>
          <Typography variant="body1" color="text.secondary" paragraph>
            You are successfully logged in to godo.
          </Typography>

          <Box sx={{ mt: 4 }}>
            <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
              <Typography variant="h6">
                Users
              </Typography>
              <Button
                variant="contained"
                startIcon={<Add />}
                onClick={() => navigate('/users/new')}
              >
                Create User
              </Button>
            </Box>
            <SearchBar
              placeholder="Search users by name, login, or email..."
              onSearch={handleSearch}
            />
            <ListView
              title=""
              columns={columns}
              data={users}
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
              emptyMessage="No users found"
              model="res.users"
            />
          </Box>
        </Paper>
      </Container>
    </Box>
  );
};

export default Home;
