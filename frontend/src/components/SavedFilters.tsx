import React, { useState, useEffect } from 'react';
import {
  Box,
  Button,
  Chip,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  IconButton,
  Menu,
  MenuItem,
  TextField,
  Tooltip,
  Typography,
  FormControlLabel,
  Checkbox,
  Divider,
} from '@mui/material';
import {
  FilterList as FilterListIcon,
  Save as SaveIcon,
  Delete as DeleteIcon,
  Edit as EditIcon,
  Star as StarIcon,
  StarBorder as StarBorderIcon,
  ExpandMore as ExpandMoreIcon,
} from '@mui/icons-material';

// Simple API helper for filters endpoint
const filtersApi = {
  async get(url: string) {
    const token = localStorage.getItem('auth_token');
    const response = await fetch(`/api/v1${url}`, {
      headers: {
        'Content-Type': 'application/json',
        ...(token && { 'Authorization': `Bearer ${token}` }),
      },
    });
    if (!response.ok) {
      const error = new Error(`HTTP error: ${response.status}`) as Error & { response?: { status: number } };
      error.response = { status: response.status };
      throw error;
    }
    return { data: await response.json() };
  },
  async post(url: string, data: unknown) {
    const token = localStorage.getItem('auth_token');
    const response = await fetch(`/api/v1${url}`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        ...(token && { 'Authorization': `Bearer ${token}` }),
      },
      body: JSON.stringify(data),
    });
    if (!response.ok) throw new Error(`HTTP error: ${response.status}`);
    return { data: await response.json() };
  },
  async put(url: string, data: unknown) {
    const token = localStorage.getItem('auth_token');
    const response = await fetch(`/api/v1${url}`, {
      method: 'PUT',
      headers: {
        'Content-Type': 'application/json',
        ...(token && { 'Authorization': `Bearer ${token}` }),
      },
      body: JSON.stringify(data),
    });
    if (!response.ok) throw new Error(`HTTP error: ${response.status}`);
    return { data: await response.json() };
  },
  async delete(url: string) {
    const token = localStorage.getItem('auth_token');
    const response = await fetch(`/api/v1${url}`, {
      method: 'DELETE',
      headers: {
        'Content-Type': 'application/json',
        ...(token && { 'Authorization': `Bearer ${token}` }),
      },
    });
    if (!response.ok) throw new Error(`HTTP error: ${response.status}`);
    return { data: await response.json() };
  },
};

interface SavedFilter {
  id: number;
  name: string;
  model_id: string;
  domain?: unknown[];
  context?: Record<string, unknown>;
  sort?: string;
  user_id?: number;
  is_default: boolean;
  active: boolean;
}

interface SavedFiltersProps {
  modelId: string;
  currentDomain?: unknown[];
  currentSort?: string;
  onApplyFilter: (domain: unknown[], sort?: string) => void;
}

export const SavedFilters: React.FC<SavedFiltersProps> = ({
  modelId,
  currentDomain = [],
  currentSort,
  onApplyFilter,
}) => {
  const [filters, setFilters] = useState<SavedFilter[]>([]);
  const [selectedFilter, setSelectedFilter] = useState<SavedFilter | null>(null);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [saveDialogOpen, setSaveDialogOpen] = useState(false);
  const [editDialogOpen, setEditDialogOpen] = useState(false);
  const [filterName, setFilterName] = useState('');
  const [isDefault, setIsDefault] = useState(false);
  const [isGlobal, setIsGlobal] = useState(false);
  const [editingFilter, setEditingFilter] = useState<SavedFilter | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    loadFilters();
  }, [modelId]);

  const loadFilters = async () => {
    try {
      const response = await filtersApi.get(`/filters?model_id=${encodeURIComponent(modelId)}`);
      const available = response.data.filters || [];
      setFilters(available);
      // The list response already carries the default marker. Prefer it as
      // a fallback so older backends that do not expose /filters/default do
      // not create a noisy 404 request.
      const defaultFilter = available.find((filter: SavedFilter) => filter.is_default);
      if (defaultFilter) {
        setSelectedFilter(defaultFilter);
        if (defaultFilter.domain) onApplyFilter(defaultFilter.domain, defaultFilter.sort);
      }
    } catch (error) {
      console.error('Failed to load filters:', error);
    }
  };

  const handleMenuOpen = (event: React.MouseEvent<HTMLElement>) => {
    setAnchorEl(event.currentTarget);
  };

  const handleMenuClose = () => {
    setAnchorEl(null);
  };

  const handleApplyFilter = (filter: SavedFilter) => {
    setSelectedFilter(filter);
    onApplyFilter(filter.domain || [], filter.sort);
    handleMenuClose();
  };

  const handleClearFilter = () => {
    setSelectedFilter(null);
    onApplyFilter([]);
    handleMenuClose();
  };

  const handleOpenSaveDialog = () => {
    setFilterName('');
    setIsDefault(false);
    setIsGlobal(false);
    setSaveDialogOpen(true);
    handleMenuClose();
  };

  const handleSaveFilter = async () => {
    if (!filterName.trim()) return;

    setLoading(true);
    try {
      await filtersApi.post('/filters', {
        name: filterName.trim(),
        model_id: modelId,
        domain: currentDomain,
        sort: currentSort || '',
        is_default: isDefault,
        is_global: isGlobal,
      });
      setSaveDialogOpen(false);
      loadFilters();
    } catch (error) {
      console.error('Failed to save filter:', error);
    } finally {
      setLoading(false);
    }
  };

  const handleEditFilter = (filter: SavedFilter) => {
    setEditingFilter(filter);
    setFilterName(filter.name);
    setIsDefault(filter.is_default);
    setEditDialogOpen(true);
    handleMenuClose();
  };

  const handleUpdateFilter = async () => {
    if (!editingFilter || !filterName.trim()) return;

    setLoading(true);
    try {
      await filtersApi.put(`/filters/${editingFilter.id}`, {
        name: filterName.trim(),
        is_default: isDefault,
      });
      setEditDialogOpen(false);
      setEditingFilter(null);
      loadFilters();
    } catch (error) {
      console.error('Failed to update filter:', error);
    } finally {
      setLoading(false);
    }
  };

  const handleDeleteFilter = async (filter: SavedFilter) => {
    if (!window.confirm(`Delete filter "${filter.name}"?`)) return;

    try {
      await filtersApi.delete(`/filters/${filter.id}`);
      if (selectedFilter?.id === filter.id) {
        setSelectedFilter(null);
      }
      loadFilters();
    } catch (error) {
      console.error('Failed to delete filter:', error);
    }
    handleMenuClose();
  };

  const handleSetDefault = async (filter: SavedFilter) => {
    try {
      await filtersApi.put(`/filters/${filter.id}`, {
        is_default: !filter.is_default,
      });
      loadFilters();
    } catch (error) {
      console.error('Failed to update filter:', error);
    }
    handleMenuClose();
  };

  const hasActiveFilter = currentDomain && currentDomain.length > 0;

  return (
    <>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
        {selectedFilter && (
          <Chip
            icon={<FilterListIcon />}
            label={selectedFilter.name}
            onDelete={handleClearFilter}
            color="primary"
            size="small"
          />
        )}
        <Button
          size="small"
          startIcon={<FilterListIcon />}
          endIcon={<ExpandMoreIcon />}
          onClick={handleMenuOpen}
          variant={hasActiveFilter && !selectedFilter ? 'outlined' : 'text'}
        >
          Filters
        </Button>
      </Box>

      <Menu
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={handleMenuClose}
        PaperProps={{
          sx: { minWidth: 280, maxHeight: 400 },
        }}
      >
        {/* Save current filter option */}
        {hasActiveFilter && (
          <>
            <MenuItem onClick={handleOpenSaveDialog}>
              <SaveIcon sx={{ mr: 1 }} fontSize="small" />
              Save current filter
            </MenuItem>
            <Divider />
          </>
        )}

        {/* Clear filter option */}
        {(selectedFilter || hasActiveFilter) && (
          <MenuItem onClick={handleClearFilter}>
            <Typography color="textSecondary">Clear filter</Typography>
          </MenuItem>
        )}

        {/* Saved filters list */}
        {filters.length > 0 && (
          <>
            <Divider />
            <Typography
              variant="caption"
              sx={{ px: 2, py: 1, display: 'block', color: 'text.secondary' }}
            >
              Saved Filters
            </Typography>
            {filters.map((filter) => (
              <MenuItem
                key={filter.id}
                sx={{
                  display: 'flex',
                  justifyContent: 'space-between',
                  '&:hover .filter-actions': { visibility: 'visible' },
                }}
              >
                <Box
                  onClick={() => handleApplyFilter(filter)}
                  sx={{ flex: 1, display: 'flex', alignItems: 'center' }}
                >
                  {filter.is_default ? (
                    <StarIcon fontSize="small" color="warning" sx={{ mr: 1 }} />
                  ) : (
                    <StarBorderIcon fontSize="small" sx={{ mr: 1, opacity: 0.3 }} />
                  )}
                  <Typography
                    sx={{
                      fontWeight: selectedFilter?.id === filter.id ? 'bold' : 'normal',
                    }}
                  >
                    {filter.name}
                  </Typography>
                  {!filter.user_id && (
                    <Chip
                      label="Shared"
                      size="small"
                      sx={{ ml: 1, height: 20, fontSize: '0.7rem' }}
                    />
                  )}
                </Box>
                <Box
                  className="filter-actions"
                  sx={{ visibility: 'hidden', display: 'flex' }}
                >
                  <Tooltip title="Set as default">
                    <IconButton
                      size="small"
                      onClick={(e) => {
                        e.stopPropagation();
                        handleSetDefault(filter);
                      }}
                    >
                      {filter.is_default ? (
                        <StarIcon fontSize="small" color="warning" />
                      ) : (
                        <StarBorderIcon fontSize="small" />
                      )}
                    </IconButton>
                  </Tooltip>
                  <Tooltip title="Edit">
                    <IconButton
                      size="small"
                      onClick={(e) => {
                        e.stopPropagation();
                        handleEditFilter(filter);
                      }}
                    >
                      <EditIcon fontSize="small" />
                    </IconButton>
                  </Tooltip>
                  <Tooltip title="Delete">
                    <IconButton
                      size="small"
                      onClick={(e) => {
                        e.stopPropagation();
                        handleDeleteFilter(filter);
                      }}
                    >
                      <DeleteIcon fontSize="small" />
                    </IconButton>
                  </Tooltip>
                </Box>
              </MenuItem>
            ))}
          </>
        )}

        {filters.length === 0 && !hasActiveFilter && (
          <MenuItem disabled>
            <Typography color="textSecondary" variant="body2">
              No saved filters
            </Typography>
          </MenuItem>
        )}
      </Menu>

      {/* Save Filter Dialog */}
      <Dialog open={saveDialogOpen} onClose={() => setSaveDialogOpen(false)}>
        <DialogTitle>Save Filter</DialogTitle>
        <DialogContent>
          <TextField
            autoFocus
            margin="dense"
            label="Filter Name"
            fullWidth
            value={filterName}
            onChange={(e) => setFilterName(e.target.value)}
            sx={{ mb: 2 }}
          />
          <FormControlLabel
            control={
              <Checkbox
                checked={isDefault}
                onChange={(e) => setIsDefault(e.target.checked)}
              />
            }
            label="Set as default filter"
          />
          <FormControlLabel
            control={
              <Checkbox
                checked={isGlobal}
                onChange={(e) => setIsGlobal(e.target.checked)}
              />
            }
            label="Share with all users"
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setSaveDialogOpen(false)}>Cancel</Button>
          <Button
            onClick={handleSaveFilter}
            variant="contained"
            disabled={!filterName.trim() || loading}
          >
            Save
          </Button>
        </DialogActions>
      </Dialog>

      {/* Edit Filter Dialog */}
      <Dialog open={editDialogOpen} onClose={() => setEditDialogOpen(false)}>
        <DialogTitle>Edit Filter</DialogTitle>
        <DialogContent>
          <TextField
            autoFocus
            margin="dense"
            label="Filter Name"
            fullWidth
            value={filterName}
            onChange={(e) => setFilterName(e.target.value)}
            sx={{ mb: 2 }}
          />
          <FormControlLabel
            control={
              <Checkbox
                checked={isDefault}
                onChange={(e) => setIsDefault(e.target.checked)}
              />
            }
            label="Set as default filter"
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditDialogOpen(false)}>Cancel</Button>
          <Button
            onClick={handleUpdateFilter}
            variant="contained"
            disabled={!filterName.trim() || loading}
          >
            Update
          </Button>
        </DialogActions>
      </Dialog>
    </>
  );
};

export default SavedFilters;
