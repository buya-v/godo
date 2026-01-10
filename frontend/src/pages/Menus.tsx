import React, { useState, useEffect, useCallback } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { useNavigate } from 'react-router-dom';
import { AppDispatch, RootState } from '../store/store';
import { logout, clearError } from '../store/slices/authSlice';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import { isExpectedError } from '../utils/errorHandler';
import SortableListView, { SortableColumn } from '../components/SortableListView';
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
  MenuItem as MuiMenuItem,
  ListItemIcon,
  Divider,
  Chip,
} from '@mui/material';
import { Add as AddIcon, Logout, Person, Menu as MenuIcon } from '@mui/icons-material';

interface MenuItem {
  id: number;
  name: string;
  parent_id?: number | null;
  sequence: number;
  action?: string;
  active?: boolean;
  parent_name?: string;
}

const Menus: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [menus, setMenus] = useState<MenuItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(25);
  const [totalCount, setTotalCount] = useState(0);
  const [searchQuery, setSearchQuery] = useState('');
  const [parentFilter, setParentFilter] = useState<number | null>(null);

  useEffect(() => {
    setError(null);
    dispatch(clearError());
  }, [dispatch]);

  const loadMenus = useCallback(async () => {
    try {
      setLoading(true);
      setError(null);

      // Build domain for search
      const domain: any[] = [];
      if (searchQuery) {
        domain.push(['name', 'ilike', searchQuery]);
      }
      if (parentFilter !== null) {
        domain.push(['parent_id', '=', parentFilter]);
      }

      const response = await apiClient.searchRead<MenuItem>('ir.ui.menu', {
        domain,
        fields: ['id', 'name', 'parent_id', 'sequence', 'action', 'active'],
        limit: rowsPerPage,
        offset: page * rowsPerPage,
        order: 'sequence asc, id asc',
      });

      // Fetch parent names for display
      const parentIds = [...new Set(response.records.filter(m => m.parent_id).map(m => m.parent_id as number))];
      let parentNames: Record<number, string> = {};

      if (parentIds.length > 0) {
        try {
          const parentsResponse = await apiClient.searchRead<{ id: number; name: string }>('ir.ui.menu', {
            domain: [['id', 'in', parentIds]],
            fields: ['id', 'name'],
          });
          parentNames = parentsResponse.records.reduce((acc, p) => {
            acc[p.id] = p.name;
            return acc;
          }, {} as Record<number, string>);
        } catch (err) {
          console.log('Failed to fetch parent names');
        }
      }

      const menusWithParentNames = response.records.map(m => ({
        ...m,
        parent_name: m.parent_id ? parentNames[m.parent_id] || `#${m.parent_id}` : undefined,
      }));

      setMenus(menusWithParentNames);
      setTotalCount(response.count || response.records.length);
    } catch (err: any) {
      const errorMessage = err?.message || 'Failed to load menus';
      const isExpected = isExpectedError(errorMessage);

      if (isExpected) {
        setError(null);
        setMenus([]);
        setTotalCount(0);
      } else if (errorMessage && !errorMessage.includes('404')) {
        setError(errorMessage);
      } else {
        setError(null);
      }
    } finally {
      setLoading(false);
    }
  }, [page, rowsPerPage, searchQuery, parentFilter]);

  useEffect(() => {
    loadMenus();
  }, [loadMenus]);

  const handleCreate = () => {
    navigate('/menus/new');
  };

  const handleEdit = (menu: MenuItem) => {
    navigate(`/menus/${menu.id}/edit`);
  };

  const handleView = (menu: MenuItem) => {
    // Filter by this menu as parent to show children
    setParentFilter(menu.id);
    setPage(0);
  };

  const handleDelete = async (menu: MenuItem) => {
    if (!window.confirm(`Are you sure you want to delete the menu "${menu.name}"?`)) {
      return;
    }

    try {
      setLoading(true);
      setError(null);
      await apiClient.delete('ir.ui.menu', menu.id);
      loadMenus();
    } catch (err: any) {
      setError(err.message || 'Failed to delete menu');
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

  const handleReorder = (newOrder: MenuItem[]) => {
    setMenus(newOrder);
  };

  const columns: SortableColumn[] = [
    { id: 'id', label: 'ID', minWidth: 60 },
    { id: 'sequence', label: 'Seq', minWidth: 60, align: 'center' },
    { id: 'name', label: 'Name', minWidth: 200 },
    {
      id: 'parent_name',
      label: 'Parent',
      minWidth: 150,
      format: (value: string | undefined) => value || <Typography color="text.secondary" variant="body2">Root</Typography>,
    },
    {
      id: 'action',
      label: 'Action',
      minWidth: 200,
      format: (value: string | undefined) => value || '-',
    },
    {
      id: 'active',
      label: 'Active',
      minWidth: 80,
      align: 'center',
      format: (value: boolean) => (
        <Chip
          size="small"
          label={value ? 'Yes' : 'No'}
          color={value ? 'success' : 'default'}
          variant="outlined"
        />
      ),
    },
  ];

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar sx={{ display: 'flex', justifyContent: 'space-between' }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <MenuIcon />
            <Typography variant="h6" component="div">
              Menu Management
            </Typography>
          </Box>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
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
              <MuiMenuItem disabled>
                <ListItemIcon>
                  <Person fontSize="small" />
                </ListItemIcon>
                {user?.name}
              </MuiMenuItem>
              <MuiMenuItem disabled>
                <Typography variant="body2" color="text.secondary">
                  {user?.email || user?.login}
                </Typography>
              </MuiMenuItem>
              <Divider />
              <MuiMenuItem onClick={handleLogout}>
                <ListItemIcon>
                  <Logout fontSize="small" />
                </ListItemIcon>
                Logout
              </MuiMenuItem>
            </Menu>
            <ThemeToggle />
          </Box>
        </Toolbar>
      </AppBar>

      <Container maxWidth="xl" sx={{ mt: 4, mb: 4 }}>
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
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 3, flexWrap: 'wrap', gap: 2 }}>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
              <Typography variant="h4">Menus</Typography>
              {parentFilter !== null && (
                <Chip
                  label={`Showing children of #${parentFilter}`}
                  onDelete={() => { setParentFilter(null); setPage(0); }}
                  color="primary"
                  variant="outlined"
                />
              )}
            </Box>
            <PermissionGuard model="ir.ui.menu" permission="create">
              <Button
                variant="contained"
                startIcon={<AddIcon />}
                onClick={handleCreate}
              >
                Add Menu
              </Button>
            </PermissionGuard>
          </Box>

          <SearchBar
            placeholder="Search menus..."
            onSearch={handleSearch}
          />

          <Box sx={{ mt: 2 }}>
            <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
              Toggle "Reorder" mode to drag and drop menus to change their display order.
            </Typography>
          </Box>

          <SortableListView
            title=""
            model="ir.ui.menu"
            columns={columns}
            data={menus}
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
            emptyMessage="No menus found"
            sequenceField="sequence"
            onReorder={handleReorder}
            enableFavorites
          />
        </Paper>
      </Container>
    </Box>
  );
};

export default Menus;
