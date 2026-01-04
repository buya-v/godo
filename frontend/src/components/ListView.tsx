import React, { useState } from 'react';
import {
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TablePagination,
  Typography,
  Box,
  IconButton,
  Tooltip,
  Button,
  Menu,
  MenuItem,
  CircularProgress,
  Checkbox,
  Toolbar,
  Chip,
} from '@mui/material';
import { Edit, Delete, Visibility, FileDownload, GetApp, DeleteSweep, Edit as EditIcon } from '@mui/icons-material';
import PermissionGuard from './PermissionGuard';
import apiClient, { ViewField } from '../services/api';
import BulkUpdateDialog from './BulkUpdateDialog';
import ColumnPicker from './ColumnPicker';

export interface Column {
  id: string;
  label: string;
  minWidth?: number;
  align?: 'right' | 'left' | 'center';
  format?: (value: any) => React.ReactNode;
}

interface ListViewProps<T> {
  title: string;
  columns: Column[];
  data: T[];
  loading?: boolean;
  page?: number;
  rowsPerPage?: number;
  totalCount?: number;
  onPageChange?: (page: number) => void;
  onRowsPerPageChange?: (rowsPerPage: number) => void;
  onEdit?: (record: T) => void;
  onDelete?: (record: T) => void;
  onView?: (record: T) => void;
  emptyMessage?: string;
  model?: string; // Model name for permission checks
  exportDomain?: any[]; // Domain for export (optional, uses current view if not provided)
  exportFields?: string[]; // Fields to export (optional, uses all columns if not provided)
  onBulkDelete?: (ids: number[]) => Promise<void>; // Callback for bulk delete
  onBulkUpdate?: (ids: number[], values: Record<string, any>) => Promise<void>; // Callback for bulk update
  enableBulkOperations?: boolean; // Enable bulk operations (default: true if callbacks provided)
  fields?: Array<{ name: string; label: string; type: string; required?: boolean; options?: Array<{ value: any; label: string }> }>; // Fields for bulk update dialog
  viewFields?: ViewField[]; // Optional field definitions from view for column picker
  onColumnsChange?: (visibleFields: string[]) => void; // Called when column visibility changes
}

function ListView<T extends { id: number }>({
  title,
  columns,
  data,
  loading = false,
  page = 0,
  rowsPerPage = 10,
  totalCount,
  onPageChange,
  onRowsPerPageChange,
  onEdit,
  onDelete,
  onView,
  emptyMessage = 'No records found',
  model,
  exportDomain,
  exportFields,
  onBulkDelete,
  onBulkUpdate,
  enableBulkOperations = !!(onBulkDelete || onBulkUpdate),
  fields = [],
  viewFields = [],
  onColumnsChange,
}: ListViewProps<T>) {
  const [exportAnchorEl, setExportAnchorEl] = useState<null | HTMLElement>(null);
  const [exporting, setExporting] = useState(false);
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set());
  const [bulkDeleting, setBulkDeleting] = useState(false);
  const [bulkUpdating, setBulkUpdating] = useState(false);
  const [bulkUpdateDialogOpen, setBulkUpdateDialogOpen] = useState(false);

  const handleChangePage = (_event: unknown, newPage: number) => {
    onPageChange?.(newPage);
  };

  const handleChangeRowsPerPage = (event: React.ChangeEvent<HTMLInputElement>) => {
    onRowsPerPageChange?.(parseInt(event.target.value, 10));
  };

  const handleExportClick = (event: React.MouseEvent<HTMLElement>) => {
    setExportAnchorEl(event.currentTarget);
  };

  const handleExportClose = () => {
    setExportAnchorEl(null);
  };

  const handleExportCSV = async () => {
    if (!model) {
      console.error('Model name required for export');
      return;
    }

    handleExportClose();
    setExporting(true);

    try {
      // Determine fields to export
      const fields = exportFields || columns.map(col => col.id);
      
      // Export using API
      const blob = await apiClient.export(model, {
        domain: exportDomain,
        fields: fields,
        limit: 10000, // Large limit for exports
      });

      // Create download link
      const url = window.URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      // Use ISO date format for filename (YYYY-MM-DD)
      const today = new Date();
      const dateStr = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, '0')}-${String(today.getDate()).padStart(2, '0')}`;
      link.download = `${model}_export_${dateStr}.csv`;
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      window.URL.revokeObjectURL(url);
    } catch (error: any) {
      console.error('Export failed:', error);
      alert(`Export failed: ${error.message || 'Unknown error'}`);
    } finally {
      setExporting(false);
    }
  };

  // Bulk operations
  const handleSelectAll = (event: React.ChangeEvent<HTMLInputElement>) => {
    if (event.target.checked) {
      setSelectedIds(new Set(data.map(row => row.id)));
    } else {
      setSelectedIds(new Set());
    }
  };

  const handleSelectRow = (id: number) => {
    setSelectedIds(prev => {
      const newSet = new Set(prev);
      if (newSet.has(id)) {
        newSet.delete(id);
      } else {
        newSet.add(id);
      }
      return newSet;
    });
  };

  const handleBulkDelete = async () => {
    if (!onBulkDelete || selectedIds.size === 0) return;

    const ids = Array.from(selectedIds);
    const confirmed = window.confirm(
      `Are you sure you want to delete ${ids.length} record${ids.length > 1 ? 's' : ''}?`
    );

    if (!confirmed) return;

    setBulkDeleting(true);
    try {
      await onBulkDelete(ids);
      setSelectedIds(new Set());
    } catch (error: any) {
      console.error('Bulk delete failed:', error);
      alert(`Bulk delete failed: ${error.message || 'Unknown error'}`);
    } finally {
      setBulkDeleting(false);
    }
  };

  const handleBulkUpdate = async (values: Record<string, any>) => {
    if (!onBulkUpdate || selectedIds.size === 0) return;

    const ids = Array.from(selectedIds);
    setBulkUpdating(true);
    try {
      await onBulkUpdate(ids, values);
      setSelectedIds(new Set());
      setBulkUpdateDialogOpen(false);
    } catch (error: any) {
      console.error('Bulk update failed:', error);
      throw error; // Let dialog handle the error
    } finally {
      setBulkUpdating(false);
    }
  };

  const isSelected = (id: number) => selectedIds.has(id);
  const selectedCount = selectedIds.size;
  const isAllSelected = data.length > 0 && selectedCount === data.length;
  const isIndeterminate = selectedCount > 0 && selectedCount < data.length;

  return (
    <Paper sx={{ width: '100%', overflow: 'hidden' }}>
      <Box sx={{ p: 2, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h6" component="div">
          {title}
        </Typography>
        {model && (
          <Box sx={{ display: 'flex', gap: 1 }}>
            {/* Column Picker - only show if viewFields has optional fields */}
            {viewFields.length > 0 && viewFields.some(f => f.optional !== null && f.optional !== undefined) && onColumnsChange && (
              <ColumnPicker
                model={model}
                viewType="list"
                fields={viewFields}
                onColumnsChange={onColumnsChange}
                disabled={loading}
              />
            )}
            <Button
              variant="outlined"
              size="small"
              startIcon={exporting ? <CircularProgress size={16} /> : <FileDownload />}
              onClick={handleExportClick}
              disabled={exporting || loading}
              sx={{ minWidth: { xs: 'auto', sm: 100 } }}
            >
              <Box component="span" sx={{ display: { xs: 'none', sm: 'inline' } }}>Export</Box>
            </Button>
            <Menu
              anchorEl={exportAnchorEl}
              open={Boolean(exportAnchorEl)}
              onClose={handleExportClose}
            >
              <MenuItem onClick={handleExportCSV} disabled={exporting}>
                <GetApp sx={{ mr: 1 }} fontSize="small" />
                Export as CSV
              </MenuItem>
            </Menu>
          </Box>
        )}
      </Box>
      
      {/* Bulk operations toolbar */}
      {enableBulkOperations && selectedCount > 0 && (
        <Toolbar
          sx={{
            pl: { xs: 1, sm: 2 },
            pr: { xs: 1, sm: 1 },
            bgcolor: 'primary.light',
            color: 'primary.contrastText',
            flexWrap: { xs: 'wrap', sm: 'nowrap' },
            gap: { xs: 1, sm: 0 },
          }}
        >
          <Chip
            label={`${selectedCount} selected`}
            color="primary"
            variant="outlined"
            sx={{ mr: 2, color: 'inherit', borderColor: 'currentColor' }}
          />
          {onBulkUpdate && (
            <Button
              variant="contained"
              color="primary"
              size="small"
              startIcon={bulkUpdating ? <CircularProgress size={16} /> : <EditIcon />}
              onClick={() => setBulkUpdateDialogOpen(true)}
              disabled={bulkUpdating || loading}
              sx={{ mr: 1 }}
            >
              Update Selected
            </Button>
          )}
          {onBulkDelete && (
            <Button
              variant="contained"
              color="error"
              size="small"
              startIcon={bulkDeleting ? <CircularProgress size={16} /> : <DeleteSweep />}
              onClick={handleBulkDelete}
              disabled={bulkDeleting || loading}
              sx={{ mr: 1 }}
            >
              Delete Selected
            </Button>
          )}
          <Box sx={{ flexGrow: 1 }} />
          <IconButton
            size="small"
            onClick={() => setSelectedIds(new Set())}
            sx={{ color: 'inherit' }}
          >
            <Typography variant="body2">Clear</Typography>
          </IconButton>
        </Toolbar>
      )}
      <TableContainer 
        sx={{ 
          maxHeight: 440,
          overflowX: 'auto', // Enable horizontal scroll on mobile
        }}
      >
        <Table 
          stickyHeader 
          aria-label="sticky table"
          sx={{
            minWidth: 650, // Minimum width for table
          }}
        >
          <TableHead>
            <TableRow>
              {enableBulkOperations && (
                <TableCell padding="checkbox">
                  <Checkbox
                    indeterminate={isIndeterminate}
                    checked={isAllSelected}
                    onChange={handleSelectAll}
                    disabled={loading || data.length === 0}
                  />
                </TableCell>
              )}
              {columns.map((column) => (
                <TableCell
                  key={column.id}
                  align={column.align}
                  style={{ minWidth: column.minWidth }}
                >
                  {column.label}
                </TableCell>
              ))}
              {(onEdit || onDelete || onView) && (
                <TableCell align="right" style={{ minWidth: 120 }}>
                  Actions
                </TableCell>
              )}
            </TableRow>
          </TableHead>
          <TableBody>
            {loading ? (
              <TableRow>
                <TableCell 
                  colSpan={
                    columns.length + 
                    (enableBulkOperations ? 1 : 0) + 
                    (onEdit || onDelete || onView ? 1 : 0)
                  } 
                  align="center"
                >
                  <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'center', py: 2 }}>
                    <CircularProgress size={24} sx={{ mr: 2 }} />
                    <Typography>Loading...</Typography>
                  </Box>
                </TableCell>
              </TableRow>
            ) : data.length === 0 ? (
              <TableRow>
                <TableCell 
                  colSpan={
                    columns.length + 
                    (enableBulkOperations ? 1 : 0) + 
                    (onEdit || onDelete || onView ? 1 : 0)
                  } 
                  align="center"
                >
                  <Typography color="text.secondary">{emptyMessage}</Typography>
                </TableCell>
              </TableRow>
            ) : (
              data.map((row) => (
                <TableRow 
                  hover 
                  role="checkbox" 
                  tabIndex={-1} 
                  key={row.id}
                  selected={isSelected(row.id)}
                >
                  {enableBulkOperations && (
                    <TableCell padding="checkbox">
                      <Checkbox
                        checked={isSelected(row.id)}
                        onChange={() => handleSelectRow(row.id)}
                      />
                    </TableCell>
                  )}
                  {columns.map((column) => {
                    const value = (row as any)[column.id];
                    return (
                      <TableCell key={column.id} align={column.align}>
                        {column.format ? column.format(value) : value}
                      </TableCell>
                    );
                  })}
                  {(onEdit || onDelete || onView) && (
                    <TableCell align="right">
                      <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
                        {onView && model && (
                          <PermissionGuard model={model} permission="read" showError={false}>
                            <Tooltip title="View">
                              <IconButton size="small" onClick={() => onView(row)}>
                                <Visibility fontSize="small" />
                              </IconButton>
                            </Tooltip>
                          </PermissionGuard>
                        )}
                        {onEdit && model && (
                          <PermissionGuard model={model} permission="write" showError={false}>
                            <Tooltip title="Edit">
                              <IconButton size="small" onClick={() => onEdit(row)}>
                                <Edit fontSize="small" />
                              </IconButton>
                            </Tooltip>
                          </PermissionGuard>
                        )}
                        {onDelete && model && (
                          <PermissionGuard model={model} permission="unlink" showError={false}>
                            <Tooltip title="Delete">
                              <IconButton size="small" onClick={() => onDelete(row)} color="error">
                                <Delete fontSize="small" />
                              </IconButton>
                            </Tooltip>
                          </PermissionGuard>
                        )}
                        {(!model || (!onView && !onEdit && !onDelete)) && (
                          <>
                            {onView && (
                              <Tooltip title="View">
                                <IconButton size="small" onClick={() => onView(row)}>
                                  <Visibility fontSize="small" />
                                </IconButton>
                              </Tooltip>
                            )}
                            {onEdit && (
                              <Tooltip title="Edit">
                                <IconButton size="small" onClick={() => onEdit(row)}>
                                  <Edit fontSize="small" />
                                </IconButton>
                              </Tooltip>
                            )}
                            {onDelete && (
                              <Tooltip title="Delete">
                                <IconButton size="small" onClick={() => onDelete(row)} color="error">
                                  <Delete fontSize="small" />
                                </IconButton>
                              </Tooltip>
                            )}
                          </>
                        )}
                      </Box>
                    </TableCell>
                  )}
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </TableContainer>
      
      {/* Bulk Update Dialog */}
      {onBulkUpdate && fields.length > 0 && (
        <BulkUpdateDialog
          open={bulkUpdateDialogOpen}
          onClose={() => setBulkUpdateDialogOpen(false)}
          onConfirm={handleBulkUpdate}
          fields={fields}
          selectedCount={selectedIds.size}
          model={model}
        />
      )}
      
      {totalCount !== undefined && (
        <TablePagination
          rowsPerPageOptions={[10, 25, 50, 100]}
          component="div"
          count={totalCount}
          rowsPerPage={rowsPerPage}
          page={page}
          onPageChange={handleChangePage}
          onRowsPerPageChange={handleChangeRowsPerPage}
        />
      )}
    </Paper>
  );
}

export default ListView;

