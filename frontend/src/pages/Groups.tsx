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
import PermissionGuard from '../components/PermissionGuard';
import ThemeToggle from '../components/ThemeToggle';
import {
  Box,
  Typography,
  Button,
  Chip,
  Container,
  Paper,
  AppBar,
  Toolbar,
  Avatar,
  Menu,
  MenuItem,
  ListItemIcon,
  Divider,
} from '@mui/material';
import { Add as AddIcon, Logout, Person } from '@mui/icons-material';

interface Group {
  id: number;
  name: string;
  comment?: string;
  category_id?: number;
  active?: boolean;
}

const Groups: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [groups, setGroups] = useState<Group[]>([]);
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

  useEffect(() => {
    loadGroups();
  }, [page, rowsPerPage, searchQuery]);

  const loadGroups = async () => {
    try {
      setLoading(true);
      setError(null);

      // Build domain for search
      const domain: any[] = [];
      if (searchQuery) {
        domain.push(['name', 'ilike', searchQuery]);
      }

      const response = await apiClient.searchRead<Group>('res.groups', {
        domain,
        fields: ['id', 'name', 'comment', 'category_id'],
        limit: rowsPerPage,
        offset: page * rowsPerPage,
      });
      setGroups(response.records);
      setTotalCount(response.count || response.records.length);
    } catch (err: any) {
      const errorMessage = err?.message || 'Failed to load groups';
      // Handle expected errors silently (module not installed, table doesn't exist, etc.)
      const isExpected = isExpectedError(errorMessage);
      
      if (isExpected) {
        setError(null);
        setGroups([]);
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

  const handleCreate = () => {
    navigate('/groups/new');
  };

  const handleEdit = (id: number) => {
    navigate(`/groups/${id}/edit`);
  };

  const handleDelete = async (id: number) => {
    if (!window.confirm('Are you sure you want to delete this group?')) {
      return;
    }

    try {
      setLoading(true);
      setError(null);
      await apiClient.delete('res.groups', id);
      loadGroups();
    } catch (err: any) {
      setError(err.message || 'Failed to delete group');
    } finally {
      setLoading(false);
    }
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
    { id: 'id', label: 'ID', minWidth: 80 },
    { id: 'name', label: 'Name', minWidth: 200 },
    { id: 'comment', label: 'Comment', minWidth: 300 },
  ];

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar sx={{ display: 'flex', justifyContent: 'space-between' }}>
          <Typography variant="h6" component="div" sx={{ flexGrow: 1 }}>
            User Groups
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
          <ThemeToggle />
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
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 3 }}>
            <Typography variant="h4">User Groups</Typography>
            <PermissionGuard model="res.groups" permission="create">
              <Button
                variant="contained"
                startIcon={<AddIcon />}
                onClick={handleCreate}
              >
                Add Group
              </Button>
            </PermissionGuard>
          </Box>

      <Box sx={{ mb: 2 }}>
        <SearchBar
          value={searchQuery}
          onChange={setSearchQuery}
          placeholder="Search groups..."
        />
      </Box>

          <ListView
            model="res.groups"
            columns={columns}
            data={groups}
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
            emptyMessage="No groups found"
          />
        </Paper>
      </Container>
    </Box>
  );
};

export default Groups;

