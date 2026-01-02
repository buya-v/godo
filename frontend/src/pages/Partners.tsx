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
import AdvancedSearchDialog from '../components/AdvancedSearchDialog';
import BulkUpdateDialog from '../components/BulkUpdateDialog';
import ThemeToggle from '../components/ThemeToggle';
import CompanySwitcher from '../components/CompanySwitcher';
import { useCommonShortcuts } from '../hooks/useKeyboardShortcuts';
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
import { Logout, Person, Add, FilterList, Close } from '@mui/icons-material';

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
  
  // Enable keyboard shortcuts
  useCommonShortcuts();
  const [partners, setPartners] = useState<Partner[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(10);
  const [totalCount, setTotalCount] = useState(0);
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set());
  const [bulkUpdating, setBulkUpdating] = useState(false);
  const [openBulkUpdateDialog, setOpenBulkUpdateDialog] = useState(false);
  const [openAdvancedSearchDialog, setOpenAdvancedSearchDialog] = useState(false);
  const [advancedDomain, setAdvancedDomain] = useState<any[]>([]);
  const [activeFilters, setActiveFilters] = useState<string[]>([]);

  useEffect(() => {
    setError(null);
    dispatch(clearError());
  }, [dispatch]);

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

  const handleBulkUpdate = async (values: Record<string, any>): Promise<void> => {
    if (selectedIds.size === 0) return;

    setBulkUpdating(true);
    try {
      await apiClient.bulkUpdate('res.partner', Array.from(selectedIds), values);
      setSuccessMessage(`Successfully updated ${selectedIds.size} partner${selectedIds.size > 1 ? 's' : ''}`);
      setTimeout(() => setSuccessMessage(null), 5000);
      setOpenBulkUpdateDialog(false);
      setSelectedIds(new Set()); // Clear selection after update
      loadPartners();
    } catch (err: any) {
      setError(err?.message || 'Failed to bulk update partners');
      throw err; // Re-throw to let dialog handle it
    } finally {
      setBulkUpdating(false);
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
            <Typography variant="h6">
              Partners
            </Typography>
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
              initialQuery={searchQuery}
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
            onBulkUpdate={() => setOpenBulkUpdateDialog(true)}
            enableBulkOperations={true}
            selectedIds={selectedIds}
            setSelectedIds={setSelectedIds}
            exportDomain={advancedDomain.length > 0 ? advancedDomain : (searchQuery ? ['|', ['name', 'ilike', `%${searchQuery}%`], ['email', 'ilike', `%${searchQuery}%`], ['phone', 'ilike', `%${searchQuery}%`]] : [])}
            exportFields={columns.map(col => col.id)}
          />
        </Paper>
        
        {/* Bulk Update Dialog */}
        <BulkUpdateDialog
          open={openBulkUpdateDialog}
          onClose={() => setOpenBulkUpdateDialog(false)}
          fields={bulkUpdateFields}
          selectedCount={selectedIds.size}
          onConfirm={handleBulkUpdate}
        />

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

