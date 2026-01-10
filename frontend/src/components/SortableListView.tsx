import React, { useState, useCallback } from 'react';
import {
  DndContext,
  closestCenter,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
  DragEndEvent,
} from '@dnd-kit/core';
import {
  arrayMove,
  SortableContext,
  sortableKeyboardCoordinates,
  verticalListSortingStrategy,
} from '@dnd-kit/sortable';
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
  CircularProgress,
  Switch,
  FormControlLabel,
  Alert,
} from '@mui/material';
import { Edit, Delete, Visibility, DragIndicator, SwapVert } from '@mui/icons-material';
import { useSortable } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import apiClient from '../services/api';
import PermissionGuard from './PermissionGuard';
import FavoriteButton from './FavoriteButton';

export interface SortableColumn {
  id: string;
  label: string;
  minWidth?: number;
  align?: 'right' | 'left' | 'center';
  format?: (value: any) => React.ReactNode;
}

interface SortableListViewProps<T> {
  title: string;
  columns: SortableColumn[];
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
  model: string; // Model name (required for reorder API)
  sequenceField?: string; // Field to use for ordering (default: 'sequence')
  onReorder?: (newOrder: T[]) => void; // Called after successful reorder
  enableFavorites?: boolean;
}

// Sortable row component
interface SortableRowProps {
  id: number;
  children: React.ReactNode;
  disabled?: boolean;
  selected?: boolean;
}

const SortableRow: React.FC<SortableRowProps> = ({ id, children, disabled = false, selected = false }) => {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id, disabled });

  const style: React.CSSProperties = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.5 : 1,
    backgroundColor: isDragging ? 'rgba(25, 118, 210, 0.08)' : undefined,
  };

  return (
    <TableRow
      ref={setNodeRef}
      style={style}
      hover
      selected={selected}
    >
      <TableCell padding="none" sx={{ width: 48 }}>
        <IconButton
          size="small"
          {...attributes}
          {...listeners}
          disabled={disabled}
          sx={{
            cursor: disabled ? 'default' : 'grab',
            '&:active': { cursor: 'grabbing' },
            opacity: disabled ? 0.3 : 0.5,
            '&:hover': { opacity: disabled ? 0.3 : 1 },
          }}
        >
          <DragIndicator fontSize="small" />
        </IconButton>
      </TableCell>
      {children}
    </TableRow>
  );
};

function SortableListView<T extends { id: number }>({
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
  sequenceField = 'sequence',
  onReorder,
  enableFavorites = false,
}: SortableListViewProps<T>) {
  const [items, setItems] = useState<T[]>(data);
  const [reorderEnabled, setReorderEnabled] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [hasChanges, setHasChanges] = useState(false);

  // Update items when data changes
  React.useEffect(() => {
    setItems(data);
    setHasChanges(false);
  }, [data]);

  const sensors = useSensors(
    useSensor(PointerSensor, {
      activationConstraint: {
        distance: 8, // 8px movement required to start drag
      },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    })
  );

  const handleDragEnd = useCallback((event: DragEndEvent) => {
    const { active, over } = event;

    if (over && active.id !== over.id) {
      setItems((items) => {
        const oldIndex = items.findIndex((item) => item.id === active.id);
        const newIndex = items.findIndex((item) => item.id === over.id);
        const newItems = arrayMove(items, oldIndex, newIndex);
        setHasChanges(true);
        return newItems;
      });
    }
  }, []);

  const handleSaveOrder = async () => {
    setSaving(true);
    setError(null);

    try {
      const recordIds = items.map((item) => item.id);
      await apiClient.reorder(model, recordIds, { sequenceField });
      setHasChanges(false);
      onReorder?.(items);
    } catch (err: any) {
      setError(err.message || 'Failed to save order');
    } finally {
      setSaving(false);
    }
  };

  const handleCancelChanges = () => {
    setItems(data);
    setHasChanges(false);
  };

  const handleChangePage = (_event: unknown, newPage: number) => {
    onPageChange?.(newPage);
  };

  const handleChangeRowsPerPage = (event: React.ChangeEvent<HTMLInputElement>) => {
    onRowsPerPageChange?.(parseInt(event.target.value, 10));
  };

  return (
    <Paper sx={{ width: '100%', overflow: 'hidden' }}>
      <Box sx={{ p: 2, display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 1 }}>
        <Typography variant="h6" component="div">
          {title}
        </Typography>
        <Box sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>
          <Tooltip title={reorderEnabled ? 'Disable reorder mode' : 'Enable reorder mode'}>
            <FormControlLabel
              control={
                <Switch
                  size="small"
                  checked={reorderEnabled}
                  onChange={(e) => {
                    setReorderEnabled(e.target.checked);
                    if (!e.target.checked) {
                      handleCancelChanges();
                    }
                  }}
                  disabled={loading || saving}
                />
              }
              label={
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
                  <SwapVert fontSize="small" />
                  <Box component="span" sx={{ display: { xs: 'none', sm: 'inline' }, fontSize: '0.875rem' }}>
                    Reorder
                  </Box>
                </Box>
              }
            />
          </Tooltip>
          {hasChanges && (
            <>
              <Button
                variant="contained"
                size="small"
                onClick={handleSaveOrder}
                disabled={saving}
                startIcon={saving ? <CircularProgress size={16} /> : undefined}
              >
                Save Order
              </Button>
              <Button
                variant="outlined"
                size="small"
                onClick={handleCancelChanges}
                disabled={saving}
              >
                Cancel
              </Button>
            </>
          )}
        </Box>
      </Box>

      {error && (
        <Alert severity="error" onClose={() => setError(null)} sx={{ mx: 2, mb: 2 }}>
          {error}
        </Alert>
      )}

      <DndContext
        sensors={sensors}
        collisionDetection={closestCenter}
        onDragEnd={handleDragEnd}
      >
        <TableContainer sx={{ maxHeight: 440 }}>
          <Table stickyHeader>
            <TableHead>
              <TableRow>
                {reorderEnabled && (
                  <TableCell padding="none" sx={{ width: 48 }}>
                    <Tooltip title="Drag to reorder">
                      <DragIndicator fontSize="small" sx={{ opacity: 0.5, ml: 1 }} />
                    </Tooltip>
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
                {(onEdit || onDelete || onView || enableFavorites) && (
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
                    colSpan={columns.length + (reorderEnabled ? 1 : 0) + (onEdit || onDelete || onView || enableFavorites ? 1 : 0)}
                    align="center"
                  >
                    <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'center', py: 2 }}>
                      <CircularProgress size={24} sx={{ mr: 2 }} />
                      <Typography>Loading...</Typography>
                    </Box>
                  </TableCell>
                </TableRow>
              ) : items.length === 0 ? (
                <TableRow>
                  <TableCell
                    colSpan={columns.length + (reorderEnabled ? 1 : 0) + (onEdit || onDelete || onView || enableFavorites ? 1 : 0)}
                    align="center"
                  >
                    <Typography color="text.secondary">{emptyMessage}</Typography>
                  </TableCell>
                </TableRow>
              ) : reorderEnabled ? (
                <SortableContext
                  items={items.map((item) => item.id)}
                  strategy={verticalListSortingStrategy}
                >
                  {items.map((row) => (
                    <SortableRow key={row.id} id={row.id} disabled={saving}>
                      {columns.map((column) => {
                        const value = (row as any)[column.id];
                        return (
                          <TableCell key={column.id} align={column.align}>
                            {column.format ? column.format(value) : (value ?? '-')}
                          </TableCell>
                        );
                      })}
                      {(onEdit || onDelete || onView || enableFavorites) && (
                        <TableCell align="right">
                          <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
                            {enableFavorites && (
                              <FavoriteButton model={model} recordId={row.id} size="small" />
                            )}
                            {onView && (
                              <PermissionGuard model={model} permission="read" showError={false}>
                                <Tooltip title="View">
                                  <IconButton size="small" onClick={() => onView(row)}>
                                    <Visibility fontSize="small" />
                                  </IconButton>
                                </Tooltip>
                              </PermissionGuard>
                            )}
                            {onEdit && (
                              <PermissionGuard model={model} permission="write" showError={false}>
                                <Tooltip title="Edit">
                                  <IconButton size="small" onClick={() => onEdit(row)}>
                                    <Edit fontSize="small" />
                                  </IconButton>
                                </Tooltip>
                              </PermissionGuard>
                            )}
                            {onDelete && (
                              <PermissionGuard model={model} permission="unlink" showError={false}>
                                <Tooltip title="Delete">
                                  <IconButton size="small" onClick={() => onDelete(row)} color="error">
                                    <Delete fontSize="small" />
                                  </IconButton>
                                </Tooltip>
                              </PermissionGuard>
                            )}
                          </Box>
                        </TableCell>
                      )}
                    </SortableRow>
                  ))}
                </SortableContext>
              ) : (
                items.map((row) => (
                  <TableRow key={row.id} hover>
                    {columns.map((column) => {
                      const value = (row as any)[column.id];
                      return (
                        <TableCell key={column.id} align={column.align}>
                          {column.format ? column.format(value) : (value ?? '-')}
                        </TableCell>
                      );
                    })}
                    {(onEdit || onDelete || onView || enableFavorites) && (
                      <TableCell align="right">
                        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
                          {enableFavorites && (
                            <FavoriteButton model={model} recordId={row.id} size="small" />
                          )}
                          {onView && (
                            <PermissionGuard model={model} permission="read" showError={false}>
                              <Tooltip title="View">
                                <IconButton size="small" onClick={() => onView(row)}>
                                  <Visibility fontSize="small" />
                                </IconButton>
                              </Tooltip>
                            </PermissionGuard>
                          )}
                          {onEdit && (
                            <PermissionGuard model={model} permission="write" showError={false}>
                              <Tooltip title="Edit">
                                <IconButton size="small" onClick={() => onEdit(row)}>
                                  <Edit fontSize="small" />
                                </IconButton>
                              </Tooltip>
                            </PermissionGuard>
                          )}
                          {onDelete && (
                            <PermissionGuard model={model} permission="unlink" showError={false}>
                              <Tooltip title="Delete">
                                <IconButton size="small" onClick={() => onDelete(row)} color="error">
                                  <Delete fontSize="small" />
                                </IconButton>
                              </Tooltip>
                            </PermissionGuard>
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
      </DndContext>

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

export default SortableListView;
