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
import { locale } from '../i18n/locale';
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

interface Product {
  id: number;
  name: string;
  description?: string;
  list_price?: number;
  standard_price?: number;
  categ_id?: number;
  categ_id_name?: string;
  type?: string;
  sale_ok?: boolean;
  purchase_ok?: boolean;
  active: boolean;
  barcode?: string;
  default_code?: string;
  uom_id?: number;
  uom_id_name?: string;
  margin?: number;
  margin_percent?: number;
  display_name?: string;
}

const Products: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  
  useCommonShortcuts();
  const [products, setProducts] = useState<Product[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(10);
  const [totalCount, setTotalCount] = useState(0);
  const [searchQuery, setSearchQuery] = useState('');
  const [openAdvancedSearchDialog, setOpenAdvancedSearchDialog] = useState(false);
  const [advancedDomain, setAdvancedDomain] = useState<any[]>([]);
  const [activeFilters, setActiveFilters] = useState<string[]>([]);
  const [viewFields, setViewFields] = useState<ViewField[]>([]);
  const [visibleColumnNames, setVisibleColumnNames] = useState<Set<string>>(new Set());
  const [viewType, setViewType] = useState<ViewType>('list');

  useEffect(() => {
    setError(null);
    dispatch(clearError());
  }, [dispatch]);

  // Load view definition for optional columns
  useEffect(() => {
    const loadViewDefinition = async () => {
      try {
        const viewDef = await apiClient.getViewDefinition('product.product', 'list');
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

  const loadProducts = async () => {
    try {
      setLoading(true);
      setError(null);
      
      const domain: any[] = [];
      
      if (advancedDomain.length > 0) {
        domain.push(...advancedDomain);
      }
      
      if (searchQuery) {
        const searchDomain: any[] = ['|'];
        searchDomain.push(['name', 'ilike', `%${searchQuery}%`]);
        searchDomain.push(['default_code', 'ilike', `%${searchQuery}%`]);
        searchDomain.push(['barcode', 'ilike', `%${searchQuery}%`]);
        
        if (domain.length > 0) {
          domain.push('&');
          domain.push(searchDomain);
        } else {
          domain.push(...searchDomain);
        }
      }
      
      const response = await apiClient.searchRead<Product>('product.product', {
        domain: domain.length > 0 ? domain : [],
        fields: ['id', 'name', 'list_price', 'standard_price', 'categ_id', 'type', 'sale_ok', 'purchase_ok', 'active', 'barcode', 'default_code', 'uom_id'],
        limit: rowsPerPage,
        offset: page * rowsPerPage,
      });
      // Calculate margin for each product
      const productsWithMargin = response.records.map(p => ({
        ...p,
        margin: (p.list_price || 0) - (p.standard_price || 0),
        margin_percent: p.list_price && p.list_price > 0 
          ? (((p.list_price - (p.standard_price || 0)) / p.list_price) * 100)
          : 0,
      }));
      setProducts(productsWithMargin);
      setTotalCount(response.count || response.records.length);
    } catch (err: any) {
      const errorMessage = err?.message || 'Failed to load products';
      
      // Handle expected errors silently (module not installed, table doesn't exist)
      const isExpectedError = 
        errorMessage.includes('product_product') ||
        errorMessage.includes('does not exist') ||
        errorMessage.includes('relation') ||
        errorMessage.includes('model') && errorMessage.includes('not found') ||
        errorMessage.includes('404');
      
      if (isExpectedError) {
        // Module not installed - show user-friendly message instead of error
        setError(null);
        setProducts([]);
        setTotalCount(0);
        // Don't log expected errors to console
        return;
      }
      
      // For other errors, show them but don't spam console
      if (errorMessage && !errorMessage.includes('404')) {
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
    loadProducts();
  }, [page, rowsPerPage, searchQuery, advancedDomain]);

  const handleSearch = (query: string) => {
    setSearchQuery(query);
    setPage(0);
  };

  const handleEdit = (product: Product) => {
    navigate(`/products/${product.id}/edit`);
  };

  const handleDelete = async (product: Product) => {
    if (window.confirm(`Are you sure you want to delete ${product.name}?`)) {
      try {
        await apiClient.delete('product.product', product.id);
        loadProducts();
        setSuccessMessage(`Product "${product.name}" deleted successfully`);
      } catch (err: any) {
        setError(err?.message || 'Failed to delete product');
      }
    }
  };

  const handleBulkDelete = async (ids: number[]) => {
    try {
      await Promise.all(ids.map(id => apiClient.delete('product.product', id)));
      loadProducts();
      setSuccessMessage(`${ids.length} product(s) deleted successfully`);
    } catch (err: any) {
      setError(err?.message || 'Failed to delete products');
    }
  };

  const handleBulkUpdate = async (ids: number[], values: Record<string, any>) => {
    try {
      await Promise.all(ids.map(id => apiClient.update('product.product', id, values)));
      loadProducts();
      setSuccessMessage(`${ids.length} product(s) updated successfully`);
    } catch (err: any) {
      setError(err?.message || 'Failed to update products');
    }
  };

  const handleAdvancedSearch = (domain: any[], filters?: string[]) => {
    setAdvancedDomain(domain);
    setPage(0);
    
    // Update active filters display
    if (filters && filters.length > 0) {
      setActiveFilters(filters);
    } else {
      const filterStrings: string[] = [];
      domain.forEach((item: any) => {
        if (Array.isArray(item) && item.length >= 3) {
          filterStrings.push(`${item[0]} ${item[1]} ${item[2]}`);
        }
      });
      setActiveFilters(filterStrings);
    }
  };

  const handleClearFilters = () => {
    setAdvancedDomain([]);
    setActiveFilters([]);
    setPage(0);
  };

  // All available columns with inline editing support
  const allColumns: Column[] = [
    { id: 'name', label: 'Product Name', minWidth: 200, editable: true, type: 'char', required: true },
    { id: 'default_code', label: 'Internal Reference', minWidth: 150, editable: true, type: 'char' },
    {
      id: 'list_price',
      label: 'Sales Price',
      minWidth: 120,
      align: 'right',
      editable: true,
      type: 'float',
      format: (value: number | undefined) => formatCurrency(value),
    },
    {
      id: 'standard_price',
      label: 'Cost',
      minWidth: 120,
      align: 'right',
      editable: true,
      type: 'float',
      format: (value: number | undefined) => formatCurrency(value),
    },
    {
      id: 'margin',
      label: 'Margin',
      minWidth: 120,
      align: 'right',
      format: (value: number | undefined) => formatCurrency(value),
    },
    {
      id: 'margin_percent',
      label: 'Margin %',
      minWidth: 100,
      align: 'right',
      format: (value: number | undefined) => value !== undefined && value !== null ? `${formatFloat(value)}%` : '-',
    },
    { id: 'categ_id', label: 'Category', minWidth: 150 },
    { id: 'barcode', label: 'Barcode', minWidth: 120, editable: true, type: 'char' },
    { id: 'uom_id', label: 'Unit of Measure', minWidth: 120 },
    {
      id: 'type',
      label: 'Type',
      minWidth: 100,
      editable: true,
      type: 'selection',
      options: [
        { value: 'consu', label: 'Consumable' },
        { value: 'service', label: 'Service' },
        { value: 'product', label: 'Storable' },
      ],
      format: (value: string) => {
        const typeMap: Record<string, string> = {
          'consu': 'Consumable',
          'service': 'Service',
          'product': 'Storable',
        };
        return typeMap[value] || value || '-';
      },
    },
    {
      id: 'active',
      label: 'Active',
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
      return allColumns.filter(c => ['name', 'default_code', 'list_price', 'standard_price', 'active'].includes(c.id));
    }

    // Get non-optional fields (always show) and visible optional fields
    const alwaysVisible = viewFields.filter(f => f.optional === null || f.optional === undefined).map(f => f.name);

    return allColumns.filter(col => {
      // Always show non-optional fields
      if (alwaysVisible.includes(col.id)) return true;
      // Show optional fields based on user preference
      return visibleColumnNames.has(col.id);
    });
  }, [viewFields, visibleColumnNames]);

  const handleMenuOpen = (event: React.MouseEvent<HTMLElement>) => {
    setAnchorEl(event.currentTarget);
  };

  const handleMenuClose = () => {
    setAnchorEl(null);
  };

  const handleLogout = () => {
    dispatch(logout());
    navigate('/login');
    handleMenuClose();
  };

  const formatCurrency = (value: number | undefined): string => {
    if (value === undefined || value === null) return '-';
    return locale.formatCurrency(value);
  };

  const formatFloat = (value: number | undefined): string => {
    if (value === undefined || value === null) return '-';
    return locale.formatNumber(value, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  };


  // Handle removing a single filter from the domain
  const handleRemoveFilter = useCallback((index: number) => {
    setAdvancedDomain(prev => {
      const newDomain = [...prev];
      newDomain.splice(index, 1);
      return newDomain.filter((item, i) => {
        if (typeof item !== 'string') return true;
        const hasPrev = i > 0 && typeof newDomain[i-1] !== 'string';
        const hasNext = i < newDomain.length - 1 && typeof newDomain[i+1] !== 'string';
        return hasPrev || hasNext;
      });
    });
    setActiveFilters(prev => prev.filter((_, i) => i !== index));
    setPage(0);
  }, []);

  const productFields = useMemo(() => [
    { name: 'name', label: 'Product Name', type: 'text' },
    { name: 'default_code', label: 'Internal Reference', type: 'text' },
    { name: 'barcode', label: 'Barcode', type: 'text' },
    { name: 'list_price', label: 'Sales Price', type: 'float' },
    { name: 'standard_price', label: 'Cost', type: 'float' },
    { name: 'type', label: 'Product Type', type: 'selection' },
    { name: 'sale_ok', label: 'Can be Sold', type: 'boolean' },
    { name: 'purchase_ok', label: 'Can be Purchased', type: 'boolean' },
    { name: 'active', label: 'Active', type: 'boolean' },
  ], []);

  // Field labels for filter chips
  const fieldLabels = useMemo(() => {
    const labels: Record<string, string> = {};
    productFields.forEach(f => {
      labels[f.name] = f.label;
    });
    return labels;
  }, [productFields]);

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', minHeight: '100vh' }}>
      <AppBar position="static">
        <Toolbar>
          <Typography variant="h6" component="div" sx={{ flexGrow: 1 }}>
            Products Management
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
              <Box>
                <Typography variant="body2">{user?.name}</Typography>
                <Typography variant="caption" color="text.secondary">
                  {user?.email}
                </Typography>
              </Box>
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

      <Container maxWidth="xl" sx={{ mt: 4, mb: 4, flex: 1 }}>
        {error && <ErrorAlert error={error} onClose={() => setError(null)} />}
        {successMessage && (
          <SuccessAlert message={successMessage} onClose={() => setSuccessMessage(null)} />
        )}

        <Paper sx={{ p: 3 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 3 }}>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
              <Typography variant="h5" component="h1">
                Products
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
            <Button
              variant="contained"
              startIcon={<Add />}
              onClick={() => navigate('/products/new')}
            >
              New Product
            </Button>
          </Box>

          <Box sx={{ mb: 2, display: 'flex', gap: 2, alignItems: 'center', flexWrap: 'wrap' }}>
            <SearchBar
              onSearch={handleSearch}
              placeholder="Search products by name, code, or barcode..."
            />
            <SavedFilters
              modelId="product.product"
              currentDomain={advancedDomain}
              onApplyFilter={(domain) => {
                setAdvancedDomain(domain);
                setActiveFilters(domain.length > 0 ? ['Saved filter applied'] : []);
                setPage(0);
              }}
            />
            <Button
              variant="outlined"
              startIcon={<FilterList />}
              onClick={() => setOpenAdvancedSearchDialog(true)}
            >
              Advanced Search
            </Button>
            {activeFilters.length > 0 && (
              <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap', alignItems: 'center' }}>
                {activeFilters.map((filter, index) => (
                  <Chip
                    key={index}
                    label={filter}
                    onDelete={handleClearFilters}
                    deleteIcon={<Close />}
                    size="small"
                  />
                ))}
                <Button size="small" onClick={handleClearFilters}>
                  Clear All
                </Button>
              </Box>
            )}
          </Box>


          {/* Render view based on viewType */}
          {viewType === 'list' && (
            <ListView
              title="Products"
              columns={columns}
              data={products}
              loading={loading}
              onEdit={handleEdit}
              onDelete={handleDelete}
              page={page}
              rowsPerPage={rowsPerPage}
              totalCount={totalCount}
              onPageChange={setPage}
              onRowsPerPageChange={setRowsPerPage}
              onBulkDelete={handleBulkDelete}
              onBulkUpdate={handleBulkUpdate}
              model="product.product"
              fields={[
                { name: 'name', label: 'Product Name', type: 'text' },
                { name: 'list_price', label: 'Sales Price', type: 'float' },
                { name: 'standard_price', label: 'Cost', type: 'float' },
                { name: 'active', label: 'Active', type: 'boolean' },
              ]}
              viewFields={viewFields}
              onColumnsChange={handleColumnsChange}
              enableInlineEdit={true}
              onDataChange={loadProducts}
              activeDomain={advancedDomain}
              onRemoveFilter={handleRemoveFilter}
              onClearFilters={handleClearFilters}
              fieldLabels={fieldLabels}
            />
          )}

          {viewType === 'kanban' && (
            <KanbanView
              model="product.product"
              domain={advancedDomain}
              context={{
                group_by_field: 'type',
                title_field: 'name',
                fields: ['list_price', 'default_code', 'active'],
              }}
            />
          )}

          {viewType === 'graph' && (
            <GraphView
              model="product.product"
              domain={advancedDomain}
              context={{
                chart_type: 'bar',
                x_field: 'type',
                y_field: 'list_price',
                measure: 'sum',
              }}
            />
          )}

          {viewType === 'pivot' && (
            <PivotView
              model="product.product"
              domain={advancedDomain}
              context={{}}
            />
          )}
        </Paper>
      </Container>

      <AdvancedSearchDialog
        open={openAdvancedSearchDialog}
        onClose={() => setOpenAdvancedSearchDialog(false)}
        onApply={handleAdvancedSearch}
        fields={productFields}
        currentDomain={advancedDomain}
      />
    </Box>
  );
};

export default Products;

