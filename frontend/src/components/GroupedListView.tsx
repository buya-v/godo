import React, { useState, useEffect, useCallback } from 'react';
import {
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
  Box,
  IconButton,
  Tooltip,
  CircularProgress,
  Collapse,
  Chip,
} from '@mui/material';
import {
  Edit,
  Delete,
  Visibility,
  ExpandMore,
  ExpandLess,
  FolderOpen,
  Folder,
} from '@mui/icons-material';
import PermissionGuard from './PermissionGuard';
import apiClient, { GroupData } from '../services/api';

export interface Column {
  id: string;
  label: string;
  minWidth?: number;
  align?: 'right' | 'left' | 'center';
  format?: (value: any) => React.ReactNode;
}

interface GroupedListViewProps<T> {
  title: string;
  columns: Column[];
  model: string;
  domain?: any[];
  groupBy: string;
  groupByLabel?: string;
  // Field type of groupBy. read_group answers False for an empty group of any
  // type, so only a boolean field's False means "No".
  groupByType?: string;
  onEdit?: (record: T) => void;
  onDelete?: (record: T) => void;
  onView?: (record: T) => void;
  emptyMessage?: string;
}

interface GroupState {
  expanded: boolean;
  loading: boolean;
  records: any[];
  loaded: boolean;
}

// A stable empty domain. A `domain = []` default created a new array on every
// render, and the load effect depends on `domain`, so a caller that omitted it
// reloaded the groups on every render -- an endless loading/re-render loop in
// which the table only flickered into view. ModelView passes a memoized domain
// and was unaffected; any caller relying on the default was not.
const NO_DOMAIN: NonNullable<GroupedListViewProps<unknown>['domain']> = [];

function GroupedListView<T extends { id: number }>({
  title,
  columns,
  model,
  domain = NO_DOMAIN,
  groupBy,
  groupByLabel,
  groupByType,
  onEdit,
  onDelete,
  onView,
  emptyMessage = 'No records found',
}: GroupedListViewProps<T>) {
  const [groups, setGroups] = useState<GroupData[]>([]);
  const [groupStates, setGroupStates] = useState<Record<string, GroupState>>({});
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Format group value for display. read_group answers a many2one key as Odoo's
  // [id, display_name] pair and an empty group of any type as False.
  const formatGroupValue = (value: any): string => {
    if (value === null || value === undefined) {
      return '(None)';
    }
    if (Array.isArray(value)) {
      return String(value[1] || value[0]);
    }
    if (typeof value === 'boolean') {
      if (groupByType === 'boolean') {
        return value ? 'Yes' : 'No';
      }
      return value ? 'Yes' : '(None)';
    }
    return String(value);
  };

  // Generate a unique key for a group
  const getGroupKey = (group: GroupData): string => {
    const value = group[groupBy];
    return `${groupBy}:${value === null ? '__null__' : value}`;
  };

  // Load groups
  useEffect(() => {
    const loadGroups = async () => {
      setLoading(true);
      setError(null);

      try {
        const response = await apiClient.readGroup(model, {
          domain,
          group_by: [groupBy],
          aggregates: { id: 'count' },
        });

        setGroups(response.groups || []);

        // Initialize group states
        const states: Record<string, GroupState> = {};
        (response.groups || []).forEach((group) => {
          const key = getGroupKey(group);
          states[key] = {
            expanded: false,
            loading: false,
            records: [],
            loaded: false,
          };
        });
        setGroupStates(states);
      } catch (err: any) {
        setError(err?.message || 'Failed to load groups');
      } finally {
        setLoading(false);
      }
    };

    loadGroups();
  }, [model, domain, groupBy]);

  // Toggle group expansion
  const toggleGroup = useCallback(async (group: GroupData) => {
    const key = getGroupKey(group);
    const currentState = groupStates[key];

    if (!currentState) return;

    // If collapsing, just collapse
    if (currentState.expanded) {
      setGroupStates((prev) => ({
        ...prev,
        [key]: { ...prev[key], expanded: false },
      }));
      return;
    }

    // If expanding and already loaded, just expand
    if (currentState.loaded) {
      setGroupStates((prev) => ({
        ...prev,
        [key]: { ...prev[key], expanded: true },
      }));
      return;
    }

    // Need to load records for this group
    setGroupStates((prev) => ({
      ...prev,
      [key]: { ...prev[key], expanded: true, loading: true },
    }));

    try {
      // Fetch this group's records with the __domain read_group returns for
      // it -- the caller's domain AND the group predicate, with a many2one key
      // already reduced to its id. Fall back to building it for servers that
      // do not send one.
      const groupValue = group[groupBy];
      const groupDomain = Array.isArray(group.__domain)
        ? group.__domain
        : [...domain, [groupBy, '=', Array.isArray(groupValue) ? groupValue[0] : groupValue]];

      const response = await apiClient.searchRead<T>(model, {
        domain: groupDomain,
        fields: [],
        limit: 100,
      });

      setGroupStates((prev) => ({
        ...prev,
        [key]: {
          expanded: true,
          loading: false,
          records: response.records || [],
          loaded: true,
        },
      }));
    } catch (err: any) {
      console.error('Failed to load group records:', err);
      setGroupStates((prev) => ({
        ...prev,
        [key]: { ...prev[key], loading: false },
      }));
    }
  }, [groupStates, model, domain, groupBy]);

  // Expand all groups
  const expandAll = useCallback(async () => {
    for (const group of groups) {
      await toggleGroup(group);
    }
  }, [groups, toggleGroup]);

  // Collapse all groups
  const collapseAll = useCallback(() => {
    setGroupStates((prev) => {
      const newStates = { ...prev };
      Object.keys(newStates).forEach((key) => {
        newStates[key] = { ...newStates[key], expanded: false };
      });
      return newStates;
    });
  }, []);

  if (loading) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center" minHeight="200px">
        <CircularProgress />
      </Box>
    );
  }

  if (error) {
    return (
      <Paper sx={{ p: 3 }}>
        <Typography color="error">{error}</Typography>
      </Paper>
    );
  }

  if (groups.length === 0) {
    return (
      <Paper sx={{ p: 3 }}>
        <Typography color="text.secondary">{emptyMessage}</Typography>
      </Paper>
    );
  }

  const displayLabel = groupByLabel || groupBy.replace(/_/g, ' ').replace(/\b\w/g, (l) => l.toUpperCase());

  return (
    <Paper sx={{ width: '100%', overflow: 'hidden' }}>
      <Box sx={{ p: 2, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
          <Typography variant="h6" component="div">
            {title}
          </Typography>
          <Chip
            label={`Grouped by: ${displayLabel}`}
            size="small"
            color="primary"
            variant="outlined"
          />
        </Box>
        <Box sx={{ display: 'flex', gap: 1 }}>
          <Tooltip title="Expand All">
            <IconButton size="small" onClick={expandAll}>
              <FolderOpen />
            </IconButton>
          </Tooltip>
          <Tooltip title="Collapse All">
            <IconButton size="small" onClick={collapseAll}>
              <Folder />
            </IconButton>
          </Tooltip>
        </Box>
      </Box>

      <TableContainer sx={{ maxHeight: 600 }}>
        <Table stickyHeader aria-label="grouped table">
          <TableHead>
            <TableRow>
              <TableCell sx={{ width: 50 }} />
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
            {groups.map((group) => {
              const key = getGroupKey(group);
              const state = groupStates[key] || { expanded: false, loading: false, records: [], loaded: false };
              const groupValue = group[groupBy];
              const count = group.__count || group[`${groupBy}_count`] || group.count_id || group.id_count || 0;

              return (
                <React.Fragment key={key}>
                  {/* Group Header Row */}
                  <TableRow
                    hover
                    onClick={() => toggleGroup(group)}
                    sx={{
                      cursor: 'pointer',
                      bgcolor: 'action.hover',
                      '&:hover': { bgcolor: 'action.selected' },
                    }}
                  >
                    <TableCell>
                      <IconButton size="small">
                        {state.expanded ? <ExpandLess /> : <ExpandMore />}
                      </IconButton>
                    </TableCell>
                    <TableCell colSpan={columns.length + (onEdit || onDelete || onView ? 1 : 0)}>
                      <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
                        <Typography variant="subtitle1" fontWeight="bold">
                          {formatGroupValue(groupValue)}
                        </Typography>
                        <Chip
                          label={`${count} record${count !== 1 ? 's' : ''}`}
                          size="small"
                          variant="outlined"
                        />
                      </Box>
                    </TableCell>
                  </TableRow>

                  {/* Expanded Records */}
                  <TableRow>
                    <TableCell
                      sx={{ p: 0 }}
                      colSpan={columns.length + 2 + (onEdit || onDelete || onView ? 1 : 0)}
                    >
                      <Collapse in={state.expanded} timeout="auto" unmountOnExit>
                        {state.loading ? (
                          <Box sx={{ p: 2, display: 'flex', justifyContent: 'center' }}>
                            <CircularProgress size={24} />
                          </Box>
                        ) : state.records.length === 0 ? (
                          <Box sx={{ p: 2 }}>
                            <Typography color="text.secondary">No records in this group</Typography>
                          </Box>
                        ) : (
                          <Table size="small">
                            <TableBody>
                              {state.records.map((row) => (
                                <TableRow key={row.id} hover>
                                  <TableCell sx={{ width: 50 }} />
                                  {columns.map((column) => {
                                    const value = row[column.id];
                                    return (
                                      <TableCell key={column.id} align={column.align}>
                                        {column.format ? column.format(value) : value}
                                      </TableCell>
                                    );
                                  })}
                                  {(onEdit || onDelete || onView) && (
                                    <TableCell align="right">
                                      <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
                                        {onView && (
                                          <PermissionGuard model={model} permission="read" showError={false}>
                                            <Tooltip title="View">
                                              <IconButton size="small" onClick={(e) => { e.stopPropagation(); onView(row); }}>
                                                <Visibility fontSize="small" />
                                              </IconButton>
                                            </Tooltip>
                                          </PermissionGuard>
                                        )}
                                        {onEdit && (
                                          <PermissionGuard model={model} permission="write" showError={false}>
                                            <Tooltip title="Edit">
                                              <IconButton size="small" onClick={(e) => { e.stopPropagation(); onEdit(row); }}>
                                                <Edit fontSize="small" />
                                              </IconButton>
                                            </Tooltip>
                                          </PermissionGuard>
                                        )}
                                        {onDelete && (
                                          <PermissionGuard model={model} permission="unlink" showError={false}>
                                            <Tooltip title="Delete">
                                              <IconButton size="small" onClick={(e) => { e.stopPropagation(); onDelete(row); }} color="error">
                                                <Delete fontSize="small" />
                                              </IconButton>
                                            </Tooltip>
                                          </PermissionGuard>
                                        )}
                                      </Box>
                                    </TableCell>
                                  )}
                                </TableRow>
                              ))}
                            </TableBody>
                          </Table>
                        )}
                      </Collapse>
                    </TableCell>
                  </TableRow>
                </React.Fragment>
              );
            })}
          </TableBody>
        </Table>
      </TableContainer>

      <Box sx={{ p: 2, borderTop: 1, borderColor: 'divider' }}>
        <Typography variant="body2" color="text.secondary">
          {groups.length} group{groups.length !== 1 ? 's' : ''} |{' '}
          {groups.reduce((sum, g) => sum + (Number(g.__count) || Number(g[`${groupBy}_count`]) || Number(g.count_id) || Number(g.id_count) || 0), 0)} total records
        </Typography>
      </Box>
    </Paper>
  );
}

export default GroupedListView;
