import React, { useState, useEffect, useMemo, useCallback } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { useNavigate } from 'react-router-dom';
import { AppDispatch, RootState } from '../store/store';
import { logout, clearError } from '../store/slices/authSlice';
import apiClient, { ViewField } from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import SuccessAlert from '../components/SuccessAlert';
import ListView, { Column } from '../components/ListView';
import SearchBar from '../components/SearchBar';
import AdvancedSearchDialog from '../components/AdvancedSearchDialog';
import SavedFilters from '../components/SavedFilters';
import ThemeToggle from '../components/ThemeToggle';
import CompanySwitcher from '../components/CompanySwitcher';
import { useCommonShortcuts } from '../hooks/useKeyboardShortcuts';
import { readListState, usePersistListState } from '../hooks/useListStatePersistence';
import GraphView from '../views/graph/GraphView';
import KanbanView from '../views/kanban/KanbanView';
import PivotView from '../views/pivot/PivotView';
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
  ToggleButtonGroup,
  ToggleButton,
  Tooltip,
} from '@mui/material';
import {
  Logout,
  Person,
  Add,
  FilterList,
  Close,
  ViewList,
  BarChart,
  ViewKanban,
  TableChart,
} from '@mui/icons-material';

type ViewType = 'list' | 'kanban' | 'graph' | 'pivot';

interface Partner {
  id: number;
  name: string;
  display_name?: string;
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
  
  // Enable keyboard shortcuts
  useCommonShortcuts();
  const [partners, setPartners] = useState<Partner[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);
  // Re-open the list with the search, filters and page the user left. The
  // state is read once on mount (browser Back remounts this route) and written
  // back when the route unmounts, so a record edit and Back restores the list.
  const [restoredListState] = useState(() => readListState('/partners'));
  const [page, setPage] = useState(restoredListState?.page ?? 0);
  const [rowsPerPage, setRowsPerPage] = useState(restoredListState?.rowsPerPage ?? 10);
  const [totalCount, setTotalCount] = useState(0);
  const [searchQuery, setSearchQuery] = useState(restoredListState?.searchQuery ?? '');
  const [openAdvancedSearchDialog, setOpenAdvancedSearchDialog] = useState(false);
  const [advancedDomain, setAdvancedDomain] = useState<any[]>(
    restoredListState?.advancedDomain ?? []
  );
  const [activeFilters, setActiveFilters] = useState<string[]>(
    restoredListState?.activeFilters ?? []
  );
  const [viewFields, setViewFields] = useState<ViewField[]>([]);
  const [visibleColumnNames, setVisibleColumnNames] = useState<Set<string>>(new Set());
  const [viewType, setViewType] = useState<ViewType>('list');

  usePersistListState('/partners', () => ({
    searchQuery,
    advancedDomain,
    activeFilters,
    page,
    rowsPerPage,
  }));

  useEffect(() => {
    setError(null);
    dispatch(clearError());
  }, [dispatch]);

  // Load view definition for optional columns
  useEffect(() => {
    const loadViewDefinition = async () => {
      try {
        const viewDef = await apiClient.getViewDefinition('res.partner', 'list');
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

  const loadPartners = async () => {
    try {
      setLoading(true);
      setError(null);
      
      const domain: any[] = [];
      
      // Add advanced search domain first
      if (advancedDomain.length > 0) {
        domain.push(...advancedDomain);
      }
      
      // Add simple search query (combine with AND if advanced domain exists)
      if (searchQuery) {
        const searchDomain: any[] = ['|'];
        searchDomain.push(['name', 'ilike', `%${searchQuery}%`]);
        searchDomain.push(['email', 'ilike', `%${searchQuery}%`]);
        searchDomain.push(['phone', 'ilike', `%${searchQuery}%`]);
        
        if (domain.length > 0) {
          // Combine with AND
          domain.push('&');
          domain.push(searchDomain);
        } else {
          domain.push(...searchDomain);
        }
      }
      
      const response = await apiClient.searchRead<Partner>('res.partner', {
        domain: domain.length > 0 ? domain : [],
        fields: ['id', 'display_name', 'name', 'email', 'phone', 'address', 'city', 'country', 'website', 'is_company', 'active'],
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
  }, [page, rowsPerPage, searchQuery, advancedDomain]);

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

  const handleBulkUpdate = async (ids: number[], values: Record<string, any>): Promise<void> => {
    try {
      await apiClient.bulkUpdate('res.partner', ids, values);
      setSuccessMessage(`Successfully updated ${ids.length} partner${ids.length > 1 ? 's' : ''}`);
      setTimeout(() => setSuccessMessage(null), 5000);
      loadPartners();
    } catch (err: any) {
      setError(err?.message || 'Failed to bulk update partners');
      throw err; // Re-throw to let dialog handle it
    }
  };

  // Fields for bulk update dialog
  const bulkUpdateFields = [
    { name: 'name', label: 'Name', type: 'text', required: false },
    { name: 'email', label: 'Email', type: 'email', required: false },
    { name: 'phone', label: 'Phone', type: 'tel', required: false },
    { name: 'address', label: 'Address', type: 'text', required: false },
    { name: 'city', label: 'City', type: 'text', required: false },
    { name: 'country', label: 'Country', type: 'text', required: false },
    { name: 'website', label: 'Website', type: 'url', required: false },
    { name: 'is_company', label: 'Is Company', type: 'boolean', required: false },
    { name: 'active', label: 'Active', type: 'boolean', required: false },
  ];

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

  const handleAdvancedSearch = (domain: any[], filters: string[]) => {
    setAdvancedDomain(domain);
    setActiveFilters(filters);
    setOpenAdvancedSearchDialog(false);
    setPage(0); // Reset page when applying new filters
  };

  const handleClearFilters = () => {
    setAdvancedDomain([]);
    setActiveFilters([]);
    setSearchQuery(''); // Also clear simple search
    setPage(0);
  };

  // Handle removing a single filter from the domain
  const handleRemoveFilter = useCallback((index: number) => {
    setAdvancedDomain(prev => {
      const newDomain = [...prev];
      // Remove the filter at the given index
      newDomain.splice(index, 1);
      // Also remove any orphaned logical operators
      // (this is a simplified cleanup - a full implementation would be more complex)
      return newDomain.filter((item, i) => {
        // Keep non-string items (tuples)
        if (typeof item !== 'string') return true;
        // Keep operators only if they have adjacent tuples
        const hasNext = i < newDomain.length - 1 && typeof newDomain[i + 1] !== 'string';
        const hasPrev = i > 0 && typeof newDomain[i - 1] !== 'string';
        return hasNext && hasPrev;
      });
    });
    setActiveFilters(prev => prev.filter((_, i) => i !== index));
    setPage(0);
  }, []);

  // Field labels for filter chips
  const fieldLabels = useMemo(() => {
    const labels: Record<string, string> = {};
    bulkUpdateFields.forEach(f => {
      labels[f.name] = f.label;
    });
    return labels;
  }, []);

  // All available columns with inline editing support
  const allColumns: Column[] = [
    { id: 'id', label: 'ID', minWidth: 50 },
    // The list arch leads with the computed display_name (VIEW-001, as the
    // reference does) and keeps name as an optional column.
    { id: 'display_name', label: 'Name', minWidth: 200 },
    { id: 'name', label: 'Name', minWidth: 200, editable: true, type: 'char', required: true },
    { id: 'email', label: 'Email', minWidth: 200, editable: true, type: 'char' },
    { id: 'phone', label: 'Phone', minWidth: 150, editable: true, type: 'char' },
    { id: 'mobile', label: 'Mobile', minWidth: 150, editable: true, type: 'char' },
    { id: 'city', label: 'City', minWidth: 120, editable: true, type: 'char' },
    { id: 'country_id', label: 'Country', minWidth: 120 },
    {
      id: 'is_company',
      label: 'Type',
      minWidth: 100,
      editable: true,
      type: 'boolean',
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
      editable: true,
      type: 'boolean',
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
      return allColumns.filter(c => ['id', 'name', 'email', 'phone', 'is_company', 'active'].includes(c.id));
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
            Partners Management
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
        {successMessage && (
          <SuccessAlert 
            message={successMessage} 
            onClose={() => setSuccessMessage(null)} 
          />
        )}
        
        <Paper sx={{ p: 3 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
              <Typography variant="h6">
                Partners
              </Typography>
              <ToggleButtonGroup
                value={viewType}
                exclusive
                onChange={(_, newView) => newView && setViewType(newView)}
                size="small"
              >
                <ToggleButton value="list">
                  <Tooltip title="List View">
                    <ViewList />
                  </Tooltip>
                </ToggleButton>
                <ToggleButton value="kanban">
                  <Tooltip title="Kanban View">
                    <ViewKanban />
                  </Tooltip>
                </ToggleButton>
                <ToggleButton value="graph">
                  <Tooltip title="Graph View">
                    <BarChart />
                  </Tooltip>
                </ToggleButton>
                <ToggleButton value="pivot">
                  <Tooltip title="Pivot Table">
                    <TableChart />
                  </Tooltip>
                </ToggleButton>
              </ToggleButtonGroup>
            </Box>
            <Box>
              <Button
                variant="outlined"
                startIcon={<FilterList />}
                onClick={() => setOpenAdvancedSearchDialog(true)}
                sx={{ mr: 1 }}
              >
                Advanced Search
              </Button>
              <Button
                variant="contained"
                startIcon={<Add />}
                onClick={() => navigate('/partners/new')}
              >
                Create Partner
              </Button>
            </Box>
          </Box>
          <Box sx={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 1, mb: 2 }}>
            <SearchBar
              placeholder="Search partners by name, email, or phone..."
              onSearch={handleSearch}
              initialValue={searchQuery}
            />
            <SavedFilters
              modelId="res.partner"
              currentDomain={advancedDomain}
              onApplyFilter={(domain) => {
                setAdvancedDomain(domain);
                setActiveFilters(domain.length > 0 ? ['Saved filter applied'] : []);
                setPage(0);
              }}
            />
            {activeFilters.map((filter, index) => (
              <Chip
                key={index}
                label={filter}
                onDelete={handleClearFilters}
                deleteIcon={<Close />}
                color="primary"
                variant="outlined"
              />
            ))}
            {activeFilters.length > 0 && (
              <Button onClick={handleClearFilters} size="small" startIcon={<Close />}>
                Clear All Filters
              </Button>
            )}
          </Box>
          {/* Render view based on viewType */}
          {viewType === 'list' && (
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
              onBulkUpdate={handleBulkUpdate}
              enableBulkOperations={true}
              fields={bulkUpdateFields}
              exportDomain={advancedDomain.length > 0 ? advancedDomain : (searchQuery ? ['|', ['name', 'ilike', `%${searchQuery}%`], ['email', 'ilike', `%${searchQuery}%`], ['phone', 'ilike', `%${searchQuery}%`]] : [])}
              exportFields={columns.map(col => col.id)}
              viewFields={viewFields}
              onColumnsChange={handleColumnsChange}
              enableFavorites={true}
              enableInlineEdit={true}
              onDataChange={loadPartners}
              activeDomain={advancedDomain}
              onRemoveFilter={handleRemoveFilter}
              onClearFilters={handleClearFilters}
              fieldLabels={fieldLabels}
            />
          )}

          {viewType === 'kanban' && (
            <KanbanView
              model="res.partner"
              domain={advancedDomain}
              context={{
                group_by_field: 'is_company',
                title_field: 'name',
                fields: ['email', 'phone', 'city'],
              }}
            />
          )}

          {viewType === 'graph' && (
            <GraphView
              model="res.partner"
              domain={advancedDomain}
              context={{
                chart_type: 'bar',
                x_field: 'is_company',
                y_field: 'id',
                measure: 'count',
              }}
            />
          )}

          {viewType === 'pivot' && (
            <PivotView
              model="res.partner"
              domain={advancedDomain}
              context={{}}
            />
          )}
        </Paper>
        
        {/* Advanced Search Dialog */}
        <AdvancedSearchDialog
          open={openAdvancedSearchDialog}
          onClose={() => setOpenAdvancedSearchDialog(false)}
          fields={bulkUpdateFields}
          currentDomain={advancedDomain}
          onApply={(domain) => {
            // Convert domain to filters array for display
            const filters: string[] = [];
            domain.forEach((item: any) => {
              if (Array.isArray(item) && item.length >= 3) {
                filters.push(`${item[0]} ${item[1]} ${item[2]}`);
              }
            });
            handleAdvancedSearch(domain, filters);
          }}
        />
      </Container>
    </Box>
  );
};

export default Partners;

