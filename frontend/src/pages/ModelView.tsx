import React, { useState, useEffect, useMemo, useCallback, useRef, lazy, Suspense } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import {
  Box,
  Button,
  CircularProgress,
  Paper,
  Typography,
  Alert,
  ToggleButtonGroup,
  ToggleButton,
  Tooltip,
  TextField,
  InputAdornment,
  IconButton,
  Chip,
  Menu,
  MenuItem,
  ListItemIcon,
  ListItemText,
  Divider,
} from '@mui/material';
import {
  Add as AddIcon,
  ViewList,
  BarChart,
  ViewKanban,
  TableChart,
  CalendarMonth,
  Search as SearchIcon,
  Clear as ClearIcon,
  FilterList as FilterListIcon,
  GroupWork as GroupWorkIcon,
  Check as CheckIcon,
  Upload as UploadIcon,
} from '@mui/icons-material';
import apiClient, { MenuItem as ApiMenuItem, ViewField } from '../services/api';
import ListView from '../components/ListView';
import GroupedListView from '../components/GroupedListView';
import AdvancedSearchDialog from '../components/AdvancedSearchDialog';
import ImportDialog from '../components/ImportDialog';
import KeyboardShortcutsDialog from '../components/KeyboardShortcutsDialog';
import { useKeyboardShortcuts, getListViewShortcuts, useCommonShortcuts } from '../hooks/useKeyboardShortcuts';
import { readListState, usePersistListState } from '../hooks/useListStatePersistence';

// Lazy load heavy view components to reduce initial bundle size
// These bring in large dependencies: Recharts (~200KB), dnd-kit (~50KB)
const GraphView = lazy(() => import('../views/graph/GraphView'));
const KanbanView = lazy(() => import('../views/kanban/KanbanView'));
const PivotView = lazy(() => import('../views/pivot/PivotView'));
const CalendarView = lazy(() => import('../views/calendar/CalendarView'));

// Loading fallback for lazy-loaded views
const ViewLoader = () => (
  <Box display="flex" justifyContent="center" alignItems="center" minHeight="300px">
    <CircularProgress />
  </Box>
);

type ViewType = 'list' | 'kanban' | 'graph' | 'pivot' | 'calendar';

// The view types the toolbar can switch between, in display order. `form` and
// `gantt` are valid window-action modes but are not toggles in this client.
const VIEW_TOGGLES: Array<{ value: ViewType; label: string; icon: React.ReactElement }> = [
  { value: 'list', label: 'List View', icon: <ViewList /> },
  { value: 'kanban', label: 'Kanban View', icon: <ViewKanban /> },
  { value: 'graph', label: 'Graph View', icon: <BarChart /> },
  { value: 'pivot', label: 'Pivot Table', icon: <TableChart /> },
  { value: 'calendar', label: 'Calendar View', icon: <CalendarMonth /> },
];

interface ActWindowViewMode {
  id: number;
  view_mode?: string | null;
}

const isViewType = (value: unknown): value is ViewType =>
  typeof value === 'string' && VIEW_TOGGLES.some((toggle) => toggle.value === value);

// The reference's view switcher offers only the modes its window action names.
// A model can carry more than one act_window record; a deep link has no action
// context, so the union of those records' view_mode is the widest set the model
// actually advertises. A model with no act_window falls back to list only.
const parseViewModes = (viewMode: string | null | undefined): ViewType[] => {
  const modes = (viewMode ?? '').split(',').map((mode) => mode.trim());
  const offered = VIEW_TOGGLES.map((toggle) => toggle.value).filter((type) => modes.includes(type));
  return offered.length > 0 ? offered : ['list'];
};

// The reference opens a window action on the first mode its view_mode names,
// in the order the action declares them (not the toolbar's display order), so
// "kanban,list,form" opens kanban even though list renders first in the
// switcher. Non-toggle modes (form, gantt) and unknown modes are skipped.
const firstToggleableMode = (viewMode: string | null | undefined): ViewType | null => {
  const modes = (viewMode ?? '').split(',').map((mode) => mode.trim());
  return modes.find(isViewType) ?? null;
};

interface ModelViewProps {
  modelPath: string;
}

// Action state passed from menu navigation
interface ActionState {
  actionId?: number;
  domain?: any[];
  viewMode?: string;
  limit?: number;
  actionName?: string;
}

interface ModelViewContentProps extends ModelViewProps {
  listStatePath: string;
}

const ModelViewContent: React.FC<ModelViewContentProps> = ({ modelPath: modelPathProp, listStatePath }) => {
  const navigate = useNavigate();
  const location = useLocation();
  const modelPath = modelPathProp || '';

  // Get action state from navigation (menu clicks pass domain here)
  const actionState = location.state as ActionState | null;

  // Convert path back to model name (e.g., "ir/ui/menu" -> "ir.ui.menu")
  const model = modelPath.replace(/\//g, '.');

  const [data, setData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  // Re-open the list with the search, filters and page the user left. The
  // state is read once on mount (browser Back remounts this route) and written
  // back when the route unmounts, so opening a record and going Back restores
  // the list.
  const [restoredListState] = useState(() => readListState(listStatePath));
  const [page, setPage] = useState(restoredListState?.page ?? 0);
  const [rowsPerPage, setRowsPerPage] = useState(restoredListState?.rowsPerPage ?? 25);
  const [totalCount, setTotalCount] = useState(0);
  const [columns, setColumns] = useState<Array<{ id: string; label: string; minWidth?: number }>>([]);
  // The view type comes from the URL (?view=...) so a reload keeps it, then
  // from the state remembered for this route so Back onto the list keeps it.
  // When neither applies and the navigation came from a menu action, open on
  // the first toggle-able mode of that action's view_mode, mirroring the
  // reference (ACT-002). A plain deep link carries no action and stays on the
  // list. All choices are coerced to what the model's window action offers once
  // that is known.
  const urlViewType = new URLSearchParams(location.search).get('view');
  const [viewType, setViewType] = useState<ViewType>(() => {
    const requested = urlViewType ?? restoredListState?.viewType;
    if (isViewType(requested)) return requested;
    if (actionState?.viewMode) {
      return firstToggleableMode(actionState.viewMode) ?? 'list';
    }
    return 'list';
  });
  // undefined = the model's window action is still resolving, null = the model
  // has no act_window action at all.
  const [fetchedViewModes, setFetchedViewModes] = useState<string | null | undefined>(undefined);
  const [viewFields, setViewFields] = useState<ViewField[]>([]);
  // False until the list-view definition request has settled (resolved or
  // rejected). While it is pending we must not derive columns from record keys:
  // records can arrive first and would otherwise repaint the headers until the
  // arch lands (VIEW-001).
  const [viewDefinitionSettled, setViewDefinitionSettled] = useState(false);
  // date_start from the calendar arch; drives CalendarView without guessing.
  const [calendarDateField, setCalendarDateField] = useState<string>('');
  const [visibleColumnNames, setVisibleColumnNames] = useState<Set<string>>(new Set());
  const [modelDisplayName, setModelDisplayName] = useState<string>('');
  const [sortBy, setSortBy] = useState<string>('id');
  const [sortDirection, setSortDirection] = useState<'asc' | 'desc'>('desc');

  // Search state
  const [searchText, setSearchText] = useState<string>(restoredListState?.searchQuery ?? '');
  const [searchDomain, setSearchDomain] = useState<any[]>(restoredListState?.advancedDomain ?? []);
  const [advancedSearchOpen, setAdvancedSearchOpen] = useState(false);
  const searchTimeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  usePersistListState(listStatePath, () => ({
    searchQuery: searchText,
    advancedDomain: searchDomain,
    page,
    rowsPerPage,
    viewType,
  }));

  // Grouping state
  const [groupBy, setGroupBy] = useState<string | null>(null);
  const [groupMenuAnchor, setGroupMenuAnchor] = useState<null | HTMLElement>(null);

  // Import dialog state
  const [importDialogOpen, setImportDialogOpen] = useState(false);

  // Keyboard shortcuts help dialog
  const [shortcutsDialogOpen, setShortcutsDialogOpen] = useState(false);

  // Determine a good grouping field for kanban based on available columns
  // Must be before any conditional returns to satisfy React hooks rules
  const kanbanGroupField = useMemo(() => {
    // Try common grouping fields
    const possibleFields = ['type', 'state', 'status', 'category', 'stage', 'is_company', 'active'];
    for (const field of possibleFields) {
      if (columns.some(c => c.id === field)) {
        return field;
      }
    }
    // Fall back to first boolean or selection field if available
    return columns.find(c => c.id.startsWith('is_') || c.id.endsWith('_type'))?.id || 'active';
  }, [columns]);

  // Memoize props to prevent unnecessary re-renders
  // Must be before any conditional returns to satisfy React hooks rules
  const kanbanContext = useMemo(() => ({
    group_by_field: kanbanGroupField,
    title_field: 'name',
  }), [kanbanGroupField]);
  const graphContext = useMemo(() => ({ chart_type: 'bar' }), []);
  const pivotContext = useMemo(() => ({}), []);
  const calendarContext = useMemo(() => ({ date_field: calendarDateField || undefined }), [calendarDateField]);

  // Compute groupable fields (selection-like fields that make sense for grouping)
  const groupableFields = useMemo(() => {
    // Common grouping fields that usually make sense
    const preferredFields = ['type', 'state', 'status', 'category', 'stage', 'is_company', 'active', 'company_id', 'user_id', 'partner_id', 'parent_id'];
    const available: Array<{ id: string; label: string }> = [];

    columns.forEach((col) => {
      // Include preferred fields and boolean fields
      if (preferredFields.includes(col.id) || col.id.startsWith('is_') || col.id.endsWith('_type') || col.id.endsWith('_id')) {
        available.push({ id: col.id, label: col.label });
      }
    });

    // Sort preferred fields first
    available.sort((a, b) => {
      const aIdx = preferredFields.indexOf(a.id);
      const bIdx = preferredFields.indexOf(b.id);
      if (aIdx !== -1 && bIdx !== -1) return aIdx - bIdx;
      if (aIdx !== -1) return -1;
      if (bIdx !== -1) return 1;
      return a.label.localeCompare(b.label);
    });

    return available;
  }, [columns]);

  // Compute effective domain by combining action domain with user search domain
  const effectiveDomain = useMemo(() => {
    const actionDomain = actionState?.domain || [];
    // Combine action domain with search domain (both must match - AND logic)
    return [...actionDomain, ...searchDomain];
  }, [actionState?.domain, searchDomain]);

  // Search input ref for focus
  const searchInputRef = useRef<HTMLInputElement>(null);

  // Load model info for display name
  useEffect(() => {
    const loadModelInfo = async () => {
      if (!model) return;
      try {
        const info = await apiClient.getModelInfo(model);
        setModelDisplayName(info.name);
      } catch (err) {
        // Fall back to formatted model name
        setModelDisplayName(model.replace(/\./g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase()));
      }
    };
    loadModelInfo();
  }, [model]);

  // Load view definition for optional columns
  useEffect(() => {
    const loadViewDefinition = async () => {
      if (!model) return;
      setViewDefinitionSettled(false);
      try {
        const viewDef = await apiClient.getViewDefinition(model, 'list');
        setViewFields(viewDef.fields);
        // Initialize visible columns based on view definition
        const visible = new Set<string>();
        viewDef.fields.forEach((f: ViewField) => {
          if (f.visible) {
            visible.add(f.name);
          }
        });
        setVisibleColumnNames(visible);

        // The arch is authoritative for columns whenever it is available, even
        // if records already produced a fallback set (VIEW-001).
        if (viewDef.fields.length > 0) {
          setColumns(viewDef.fields.map(field => ({
            id: field.name,
            label: field.label || field.name.replace(/_/g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase()),
            minWidth: 150,
          })));
        }
      } catch (err) {
        // View definition not available - use all columns
        console.log('View definition not available, using default columns');
      } finally {
        setViewDefinitionSettled(true);
      }
    };
    loadViewDefinition();
  }, [model]);

  // Load the calendar arch once the calendar view is opened, to learn its
  // date_start field (VIEW-003).
  useEffect(() => {
    if (viewType !== 'calendar' || !model) return;
    let cancelled = false;
    const loadCalendarDefinition = async () => {
      try {
        const viewDef = await apiClient.getViewDefinition(model, 'calendar');
        if (!cancelled && viewDef.date_field) {
          setCalendarDateField(viewDef.date_field);
        }
      } catch (err) {
        // No calendar arch: CalendarView falls back to its default date field.
        console.log('Calendar view definition not available');
      }
    };
    loadCalendarDefinition();
    return () => { cancelled = true; };
  }, [viewType, model]);

  // Learn which view types the model's window action advertises, so the
  // toolbar only offers those. A menu navigation already carries the action's
  // view_mode (actionState); a deep link or reload does not, so ask
  // ir.actions.act_window for the model's action(s) (ACT-002). Reading that
  // model needs the settings group (as in the reference, whose client loads
  // actions through its own route), so for everyone else fall back to the
  // actions the menu tree carries for this model.
  const actionViewMode = actionState?.viewMode;
  useEffect(() => {
    if (actionViewMode || !model) {
      setFetchedViewModes(actionViewMode ? undefined : null);
      return;
    }
    let cancelled = false;
    setFetchedViewModes(undefined);
    const joinModes = (modes: Array<string | null | undefined>): string | null =>
      modes.filter((mode): mode is string => typeof mode === 'string' && mode.trim() !== '').join(',') || null;
    const menuActionModes = (items: ApiMenuItem[] | undefined): Array<string | undefined> =>
      (items ?? []).flatMap((item) => [
        ...(item.action?.res_model === model ? [item.action.view_mode] : []),
        ...menuActionModes(item.children),
      ]);
    apiClient
      .searchRead<ActWindowViewMode>('ir.actions.act_window', {
        domain: [['res_model', '=', model]],
        fields: ['view_mode'],
        limit: 100,
      })
      .then((response) => joinModes((response?.records ?? []).map((record) => record?.view_mode)))
      .catch(() =>
        apiClient.getMenus().then((response) => joinModes(menuActionModes(response?.menus)))
      )
      .then((modes) => {
        if (!cancelled) setFetchedViewModes(modes);
      })
      .catch(() => {
        // Neither source answered: keep every toggle rather than hide views
        // the model may well offer.
        if (!cancelled) setFetchedViewModes(VIEW_TOGGLES.map((toggle) => toggle.value).join(','));
      });
    return () => { cancelled = true; };
  }, [actionViewMode, model]);

  const availableViewTypes = useMemo<ViewType[] | null>(() => {
    if (actionViewMode) return parseViewModes(actionViewMode);
    if (fetchedViewModes === undefined) return null;
    return parseViewModes(fetchedViewModes);
  }, [actionViewMode, fetchedViewModes]);

  // Drop a URL/stored view the model's action does not offer. Wait until the
  // action is known so a reload of ?view=kanban is not reset while the lookup
  // is still in flight.
  useEffect(() => {
    if (!availableViewTypes) return;
    if (!availableViewTypes.includes(viewType)) {
      setViewType(availableViewTypes.includes('list') ? 'list' : availableViewTypes[0]);
    }
  }, [availableViewTypes, viewType]);

  // Fall back to deriving columns from the first record only once the view
  // request has settled with no arch. With an arch present it is authoritative:
  // deriving headers from record keys drops arch-only fields and relabels
  // columns to the response shape (VIEW-001). While the request is pending we
  // render no derived columns, so records arriving first cannot flash the
  // record-key headers.
  useEffect(() => {
    if (!viewDefinitionSettled || viewFields.length > 0 || data.length === 0) {
      return;
    }
    const fieldNames = Object.keys(data[0]).filter((key) => key !== 'id');
    setColumns(fieldNames.map((field) => ({
      id: field,
      label: field.replace(/_/g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase()),
      minWidth: 150,
    })));
    setVisibleColumnNames(new Set(fieldNames));
  }, [viewDefinitionSettled, viewFields, data]);

  // Handle column visibility changes from ColumnPicker
  const handleColumnsChange = useCallback((visibleFields: string[]) => {
    setVisibleColumnNames(new Set(visibleFields));
  }, []);

  useEffect(() => {
    if (model) {
      loadData();
    }
  }, [model, page, rowsPerPage, sortBy, sortDirection, effectiveDomain]);

  const loadData = async () => {
    if (!model) return;

    try {
      setLoading(true);
      setError(null);

      // Build order string (e.g., "name asc" or "create_date desc")
      const order = sortBy ? `${sortBy} ${sortDirection}` : undefined;

      const response = await apiClient.searchRead<any>(model, {
        domain: effectiveDomain,
        fields: [], // Empty means get all fields
        limit: rowsPerPage,
        offset: page * rowsPerPage,
        order,
      });
      
      setData(response.records || []);
      setTotalCount(response.count || response.records?.length || 0);
    } catch (err: any) {
      const errorMessage = err?.message || 'Failed to load records';
      setError(errorMessage);
      setData([]);
      setTotalCount(0);
    } finally {
      setLoading(false);
    }
  };

  const handleEdit = (record: any) => {
    navigate(`/${modelPath}/${record.id}/edit`);
  };

  const handleDelete = async (record: any) => {
    if (window.confirm(`Are you sure you want to delete this record?`)) {
      try {
        await apiClient.delete(model, record.id);
        loadData();
      } catch (err: any) {
        setError(err?.message || 'Failed to delete record');
      }
    }
  };

  const handleView = (record: any) => {
    navigate(`/${modelPath}/${record.id}`);
  };

  const handleNew = useCallback(() => {
    navigate(`/${modelPath}/new`);
  }, [navigate, modelPath]);

  // Keyboard shortcuts - common app-wide shortcuts
  useCommonShortcuts(() => setShortcutsDialogOpen(true));

  // List view specific shortcuts
  const listShortcuts = useMemo(() => getListViewShortcuts({
    onNew: handleNew,
    onSearch: () => searchInputRef.current?.focus(),
    onRefresh: loadData,
    onNextPage: () => {
      if ((page + 1) * rowsPerPage < totalCount) {
        setPage(page + 1);
      }
    },
    onPrevPage: () => {
      if (page > 0) {
        setPage(page - 1);
      }
    },
    onEscape: () => {
      setSearchText('');
      setSearchDomain([]);
      setAdvancedSearchOpen(false);
      setImportDialogOpen(false);
      setShortcutsDialogOpen(false);
    },
  }), [handleNew, loadData, page, rowsPerPage, totalCount]);

  useKeyboardShortcuts(listShortcuts);

  // Handle sort change
  const handleSortChange = useCallback((column: string, direction: 'asc' | 'desc') => {
    setSortBy(column);
    setSortDirection(direction);
    setPage(0); // Reset to first page when sorting changes
  }, []);

  // Handle quick search with debouncing
  const handleSearchTextChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
    const value = e.target.value;
    setSearchText(value);

    // Clear existing timeout
    if (searchTimeoutRef.current) {
      clearTimeout(searchTimeoutRef.current);
    }

    // Debounce search
    searchTimeoutRef.current = setTimeout(() => {
      if (value.trim()) {
        // Build a simple ilike domain for common searchable fields
        const searchableFields = ['name', 'display_name', 'email', 'phone', 'reference', 'code'];
        const availableSearchFields = searchableFields.filter(f =>
          columns.some(c => c.id === f)
        );

        if (availableSearchFields.length > 0) {
          // Create OR domain: ['|', ['name', 'ilike', value], ['email', 'ilike', value]]
          const domain: any[] = [];
          if (availableSearchFields.length > 1) {
            // Add OR operators for multiple fields
            for (let i = 0; i < availableSearchFields.length - 1; i++) {
              domain.push('|');
            }
          }
          availableSearchFields.forEach(field => {
            domain.push([field, 'ilike', value.trim()]);
          });
          setSearchDomain(domain);
        } else {
          // Fall back to searching 'name' field
          setSearchDomain([['name', 'ilike', value.trim()]]);
        }
      } else {
        setSearchDomain([]);
      }
      setPage(0);
    }, 300);
  }, [columns]);

  // Handle advanced search domain apply
  const handleAdvancedSearchApply = useCallback((domain: any[]) => {
    setSearchDomain(domain);
    setSearchText(''); // Clear quick search when advanced filter is applied
    setPage(0);
  }, []);

  // Switch the displayed view and mirror it in the URL so a reload or a full
  // navigation back to the list reopens the same view (ACT-002).
  const handleViewTypeChange = useCallback((nextView: ViewType | null) => {
    if (!nextView || nextView === viewType) return;
    setViewType(nextView);
    const params = new URLSearchParams(location.search);
    if (nextView === 'list') {
      params.delete('view');
    } else {
      params.set('view', nextView);
    }
    const search = params.toString();
    navigate(
      { pathname: location.pathname, search: search ? `?${search}` : '' },
      { replace: true, state: location.state }
    );
  }, [viewType, location.pathname, location.search, location.state, navigate]);

  // Clear all filters

  const handleRemoveFilter = useCallback((index: number) => {
    setSearchDomain(prev => {
      const newDomain = [...prev];
      newDomain.splice(index, 1);
      return newDomain.filter((item, i) => {
        if (typeof item !== 'string') return true;
        const hasPrev = i > 0 && typeof newDomain[i-1] !== 'string';
        const hasNext = i < newDomain.length - 1 && typeof newDomain[i+1] !== 'string';
        return hasPrev || hasNext;
      });
    });
    setPage(0);
  }, []);

  const handleClearFilters = useCallback(() => {
    setSearchText('');
    setSearchDomain([]);
    setPage(0);
  }, []);

  // Get searchable fields for advanced search dialog

  const fieldLabels = useMemo(() => {
    const labels: Record<string, string> = {};
    columns.forEach(c => {
      labels[c.id] = c.label;
    });
    return labels;
  }, [columns]);

  const searchableFieldsForDialog = useMemo(() => {
    return columns.map(col => ({
      name: col.id,
      label: col.label,
      type: 'text', // Default to text, could be enhanced with actual field types
    }));
  }, [columns]);

  // Filter columns based on visibility from view definition and add editable/type info
  const filteredColumns = useMemo(() => {
    // Build a map of viewField info by name
    const viewFieldMap = new Map(viewFields.map(f => [f.name, f]));

    // Helper to determine if a field is editable
    const isFieldEditable = (fieldId: string): boolean => {
      // ID is never editable
      if (fieldId === 'id') return false;
      // create_date, write_date are not editable
      if (fieldId === 'create_date' || fieldId === 'write_date') return false;
      // Check if viewField says readonly
      const vf = viewFieldMap.get(fieldId);
      if (vf?.readonly) return false;
      // Default to editable for basic types
      const type = vf?.type || inferTypeFromValue(fieldId);
      return ['char', 'text', 'integer', 'float', 'boolean', 'date', 'datetime', 'selection'].includes(type);
    };

    // Helper to infer type from field name (fallback)
    const inferTypeFromValue = (fieldId: string): string => {
      if (fieldId.endsWith('_id')) return 'many2one';
      if (fieldId.endsWith('_ids')) return 'many2many';
      if (fieldId.includes('date')) return 'date';
      if (fieldId.includes('time')) return 'datetime';
      if (fieldId === 'active' || fieldId.startsWith('is_') || fieldId.startsWith('has_')) return 'boolean';
      if (fieldId === 'sequence' || fieldId.endsWith('_count') || fieldId === 'quantity') return 'integer';
      if (fieldId.includes('price') || fieldId.includes('amount') || fieldId.includes('cost')) return 'float';
      return 'char';
    };

    // Enhance columns with editable and type info
    const enhanceColumn = (col: { id: string; label: string; minWidth?: number }) => {
      const vf = viewFieldMap.get(col.id);
      const type = vf?.type || inferTypeFromValue(col.id);
      return {
        ...col,
        editable: isFieldEditable(col.id),
        type,
        required: vf?.required,
      };
    };

    // If no view definition, show all columns with inferred types
    if (viewFields.length === 0) {
      return columns.map(enhanceColumn);
    }

    // Get all field names defined in the view
    const viewFieldNames = new Set(viewFields.map(f => f.name));

    // Get non-optional fields (always show)
    const alwaysVisible = viewFields
      .filter(f => f.optional === null || f.optional === undefined)
      .map(f => f.name);

    return columns.filter(col => {
      // First, column must be defined in view definition
      if (!viewFieldNames.has(col.id)) return false;
      // Always show non-optional fields from view definition
      if (alwaysVisible.includes(col.id)) return true;
      // Show optional fields based on user preference
      return visibleColumnNames.has(col.id);
    }).map(enhanceColumn);
  }, [columns, viewFields, visibleColumnNames]);

  if (loading && data.length === 0) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center" minHeight="400px">
        <CircularProgress />
      </Box>
    );
  }

  if (error && data.length === 0) {
    return (
      <Paper sx={{ p: 3, m: 2 }}>
        <Alert severity="error">{error}</Alert>
        <Button onClick={loadData} sx={{ mt: 2 }}>
          Retry
        </Button>
      </Paper>
    );
  }

  return (
    <Box sx={{ p: 3 }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
          <Typography variant="h5" component="h1">
            {modelDisplayName || model.replace(/\./g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase())}
          </Typography>
          <ToggleButtonGroup
            value={viewType}
            exclusive
            onChange={(_, newView) => handleViewTypeChange(newView)}
            size="small"
          >
            {(availableViewTypes ?? [viewType]).map((type) => {
              const toggle = VIEW_TOGGLES.find((candidate) => candidate.value === type)!;
              return (
                <ToggleButton key={type} value={type}>
                  <Tooltip title={toggle.label}>{toggle.icon}</Tooltip>
                </ToggleButton>
              );
            })}
          </ToggleButtonGroup>
        </Box>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
          <TextField
            inputRef={searchInputRef}
            size="small"
            placeholder="Search... (/)"
            value={searchText}
            onChange={handleSearchTextChange}
            InputProps={{
              startAdornment: (
                <InputAdornment position="start">
                  <SearchIcon color="action" />
                </InputAdornment>
              ),
              endAdornment: searchText && (
                <InputAdornment position="end">
                  <IconButton size="small" onClick={() => { setSearchText(''); setSearchDomain([]); setPage(0); }}>
                    <ClearIcon fontSize="small" />
                  </IconButton>
                </InputAdornment>
              ),
            }}
            sx={{ width: 220 }}
          />
          <Tooltip title="Advanced Search">
            <IconButton onClick={() => setAdvancedSearchOpen(true)} color={searchDomain.length > 0 && !searchText ? 'primary' : 'default'}>
              <FilterListIcon />
            </IconButton>
          </Tooltip>
          {viewType === 'list' && groupableFields.length > 0 && (
            <>
              <Tooltip title="Group By">
                <IconButton
                  onClick={(e) => setGroupMenuAnchor(e.currentTarget)}
                  color={groupBy ? 'primary' : 'default'}
                >
                  <GroupWorkIcon />
                </IconButton>
              </Tooltip>
              <Menu
                anchorEl={groupMenuAnchor}
                open={Boolean(groupMenuAnchor)}
                onClose={() => setGroupMenuAnchor(null)}
              >
                <MenuItem
                  onClick={() => { setGroupBy(null); setGroupMenuAnchor(null); }}
                  selected={!groupBy}
                >
                  <ListItemIcon>
                    {!groupBy && <CheckIcon fontSize="small" />}
                  </ListItemIcon>
                  <ListItemText>No Grouping</ListItemText>
                </MenuItem>
                <Divider />
                {groupableFields.map((field) => (
                  <MenuItem
                    key={field.id}
                    onClick={() => { setGroupBy(field.id); setGroupMenuAnchor(null); }}
                    selected={groupBy === field.id}
                  >
                    <ListItemIcon>
                      {groupBy === field.id && <CheckIcon fontSize="small" />}
                    </ListItemIcon>
                    <ListItemText>{field.label}</ListItemText>
                  </MenuItem>
                ))}
              </Menu>
            </>
          )}
          <Tooltip title="Import from CSV">
            <IconButton onClick={() => setImportDialogOpen(true)}>
              <UploadIcon />
            </IconButton>
          </Tooltip>
          <Button
            variant="contained"
            startIcon={<AddIcon />}
            onClick={handleNew}
          >
            New
          </Button>
        </Box>
      </Box>

      {/* Active filter and grouping indicators */}
      {(actionState?.domain?.length || searchDomain.length > 0 || groupBy) && (
        <Box sx={{ mb: 2, display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
          {actionState?.domain && actionState.domain.length > 0 && (
            <>
              <Typography variant="body2" color="text.secondary">
                View filter:
              </Typography>
              <Chip
                label={actionState.actionName || `${actionState.domain.filter(Array.isArray).length} condition(s)`}
                size="small"
                color="info"
                variant="outlined"
              />
            </>
          )}
          {searchDomain.length > 0 && (
            <>
              <Typography variant="body2" color="text.secondary" sx={{ ml: actionState?.domain?.length ? 2 : 0 }}>
                Search filters:
              </Typography>
              <Chip
                label={searchText ? `Search: "${searchText}"` : `${searchDomain.filter(Array.isArray).length} condition(s)`}
                size="small"
                onDelete={handleClearFilters}
                color="primary"
                variant="outlined"
              />
            </>
          )}
          {groupBy && (
            <>
              <Typography variant="body2" color="text.secondary" sx={{ ml: searchDomain.length > 0 || actionState?.domain?.length ? 2 : 0 }}>
                Grouped by:
              </Typography>
              <Chip
                icon={<GroupWorkIcon />}
                label={groupableFields.find(f => f.id === groupBy)?.label || groupBy}
                size="small"
                onDelete={() => setGroupBy(null)}
                color="secondary"
                variant="outlined"
              />
            </>
          )}
        </Box>
      )}

      {error && (
        <Alert severity="warning" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      {/* Render view based on viewType */}
      {viewType === 'list' && !groupBy && (
        <ListView
          title=""
          columns={filteredColumns}
          data={data}
          loading={loading}
          page={page}
          rowsPerPage={rowsPerPage}
          totalCount={totalCount}
          onPageChange={(newPage) => setPage(newPage)}
          onRowsPerPageChange={(newRowsPerPage) => {
            setRowsPerPage(newRowsPerPage);
            setPage(0);
          }}
          onEdit={handleEdit}
          onDelete={handleDelete}
          onView={handleView}
          model={model}
          viewFields={viewFields}
          onColumnsChange={handleColumnsChange}
          sortBy={sortBy}
          sortDirection={sortDirection}
          onSortChange={handleSortChange}
          enableInlineEdit={true}
          onDataChange={loadData}
          activeDomain={searchDomain}
          onRemoveFilter={handleRemoveFilter}
          onClearFilters={handleClearFilters}
          fieldLabels={fieldLabels}
        />
      )}

      {viewType === 'list' && groupBy && (
        <GroupedListView
          title=""
          columns={filteredColumns}
          model={model}
          domain={effectiveDomain}
          groupBy={groupBy}
          groupByLabel={groupableFields.find(f => f.id === groupBy)?.label}
          groupByType={viewFields.find(f => f.name === groupBy)?.type}
          onEdit={handleEdit}
          onDelete={handleDelete}
          onView={handleView}
        />
      )}

      {viewType === 'kanban' && (
        <Suspense fallback={<ViewLoader />}>
          <KanbanView
            model={model}
            domain={effectiveDomain}
            context={kanbanContext}
          />
        </Suspense>
      )}

      {viewType === 'graph' && (
        <Suspense fallback={<ViewLoader />}>
          <GraphView
            model={model}
            domain={effectiveDomain}
            context={graphContext}
          />
        </Suspense>
      )}

      {viewType === 'pivot' && (
        <Suspense fallback={<ViewLoader />}>
          <PivotView
            model={model}
            domain={effectiveDomain}
            context={pivotContext}
          />
        </Suspense>
      )}

      {viewType === 'calendar' && (
        <Suspense fallback={<ViewLoader />}>
          <CalendarView
            model={model}
            domain={effectiveDomain}
            context={calendarContext}
          />
        </Suspense>
      )}

      {/* Advanced Search Dialog */}
      <AdvancedSearchDialog
        open={advancedSearchOpen}
        onClose={() => setAdvancedSearchOpen(false)}
        onApply={handleAdvancedSearchApply}
        fields={searchableFieldsForDialog}
        currentDomain={searchDomain}
      />

      {/* Import Dialog */}
      <ImportDialog
        open={importDialogOpen}
        onClose={() => setImportDialogOpen(false)}
        model={model}
        modelDisplayName={modelDisplayName}
        onImportComplete={loadData}
      />

      {/* Keyboard Shortcuts Help Dialog */}
      <KeyboardShortcutsDialog
        open={shortcutsDialogOpen}
        onClose={() => setShortcutsDialogOpen(false)}
      />
    </Box>
  );
};

// Key the list on the route so navigating between two model lists remounts it:
// the previous list's state is flushed to its own route key on unmount and the
// new list starts from whatever that route last stored (ACT-002).
const ModelView: React.FC<ModelViewProps> = ({ modelPath }) => {
  const { pathname } = useLocation();
  return <ModelViewContent key={pathname} modelPath={modelPath} listStatePath={pathname} />;
};

export default ModelView;
