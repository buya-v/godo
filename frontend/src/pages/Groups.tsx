import React, { useState, useEffect, useMemo, useCallback } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { useNavigate } from 'react-router-dom';
import { AppDispatch, RootState } from '../store/store';
import { logout, clearError } from '../store/slices/authSlice';
import apiClient, { ViewField } from '../services/api';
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
        const viewDef = await apiClient.getViewDefinition('res.groups', 'list');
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
        // category_id is deliberately absent: the reference models it as a
        // many2one to ir.module.category, which godo has no model or table for,
        // and the column is NULL on every group. Requesting it only produced a
        // silently dropped field and a permanently empty column.
        fields: ['id', 'name', 'comment'],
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

  const handleEdit = (group: Group) => {
    navigate(`/groups/${group.id}/edit`);
  };

  const handleDelete = async (group: Group) => {
    if (!window.confirm(`Are you sure you want to delete the group "${group.name}"?`)) {
      return;
    }

    try {
      setLoading(true);
      setError(null);
      await apiClient.delete('res.groups', group.id);
      loadGroups();
    } catch (err: any) {
      setError(err.message || 'Failed to delete group');
    } finally {
      setLoading(false);
    }
  };

  const handleSearch = (query: string) => {
    setSearchQuery(query);
    setPage(0);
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
    { id: 'id', label: 'ID', minWidth: 80 },
    { id: 'name', label: 'Name', minWidth: 200 },
    { id: 'comment', label: 'Comment', minWidth: 300 },
  ];

  // Filter columns based on visibility from view definition
  const columns = useMemo(() => {
    // Always show columns if no view definition loaded yet
    if (viewFields.length === 0) {
      return allColumns.filter(c => ['id', 'name', 'comment'].includes(c.id));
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

          <SearchBar
            placeholder="Search groups..."
            onSearch={handleSearch}
          />

          <ListView
            title=""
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
            viewFields={viewFields}
            onColumnsChange={handleColumnsChange}
          />
        </Paper>
      </Container>
    </Box>
  );
};

export default Groups;

