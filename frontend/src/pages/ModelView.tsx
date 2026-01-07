import React, { useState, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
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
} from '@mui/material';
import {
  Add as AddIcon,
  ViewList,
  BarChart,
  ViewKanban,
  TableChart,
} from '@mui/icons-material';
import apiClient from '../services/api';
import ListView from '../components/ListView';
import GraphView from '../views/graph/GraphView';
import KanbanView from '../views/kanban/KanbanView';
import PivotView from '../views/pivot/PivotView';

type ViewType = 'list' | 'kanban' | 'graph' | 'pivot';

interface ModelViewProps {
  modelPath: string;
}

const ModelView: React.FC<ModelViewProps> = ({ modelPath: modelPathProp }) => {
  const navigate = useNavigate();
  const modelPath = modelPathProp || '';
  
  // Convert path back to model name (e.g., "ir/ui/menu" -> "ir.ui.menu")
  const model = modelPath.replace(/\//g, '.');
  
  const [data, setData] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(25);
  const [totalCount, setTotalCount] = useState(0);
  const [columns, setColumns] = useState<Array<{ id: string; label: string; minWidth?: number }>>([]);
  const [viewType, setViewType] = useState<ViewType>('list');

  useEffect(() => {
    if (model) {
      loadData();
    }
  }, [model, page, rowsPerPage]);

  const loadData = async () => {
    if (!model) return;
    
    try {
      setLoading(true);
      setError(null);
      
      const response = await apiClient.searchRead<any>(model, {
        domain: [],
        fields: [], // Empty means get all fields
        limit: rowsPerPage,
        offset: page * rowsPerPage,
      });
      
      setData(response.records || []);
      setTotalCount(response.count || response.records?.length || 0);
      
      // Generate columns from first record
      if (response.records && response.records.length > 0) {
        const firstRecord = response.records[0];
        const fieldNames = Object.keys(firstRecord).filter(key => key !== 'id');
        const generatedColumns = fieldNames.map(field => ({
          id: field,
          label: field.replace(/_/g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase()),
          minWidth: 150,
        }));
        setColumns(generatedColumns);
      }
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
    navigate(`/${modelPath}/${record.id}/edit`);
  };

  const handleNew = () => {
    navigate(`/${modelPath}/new`);
  };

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

  // Determine a good grouping field for kanban based on available columns
  const getKanbanGroupField = () => {
    // Try common grouping fields
    const possibleFields = ['type', 'state', 'status', 'category', 'stage', 'is_company', 'active'];
    for (const field of possibleFields) {
      if (columns.some(c => c.id === field)) {
        return field;
      }
    }
    // Fall back to first boolean or selection field if available
    return columns.find(c => c.id.startsWith('is_') || c.id.endsWith('_type'))?.id || 'active';
  };

  return (
    <Box sx={{ p: 3 }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
          <Typography variant="h5" component="h1">
            {model.replace(/\./g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase())}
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
          startIcon={<AddIcon />}
          onClick={handleNew}
        >
          New
        </Button>
      </Box>

      {error && (
        <Alert severity="warning" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      {/* Render view based on viewType */}
      {viewType === 'list' && (
        <ListView
          title=""
          columns={columns}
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
        />
      )}

      {viewType === 'kanban' && (
        <KanbanView
          model={model}
          domain={[]}
          context={{
            group_by_field: getKanbanGroupField(),
            title_field: 'name',
          }}
        />
      )}

      {viewType === 'graph' && (
        <GraphView
          model={model}
          domain={[]}
          context={{
            chart_type: 'bar',
          }}
        />
      )}

      {viewType === 'pivot' && (
        <PivotView
          model={model}
          domain={[]}
          context={{}}
        />
      )}
    </Box>
  );
};

export default ModelView;
