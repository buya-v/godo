import React, { useState, useEffect, useCallback, useMemo } from 'react';
import {
  Box,
  Paper,
  Typography,
  Card,
  CardContent,
  IconButton,
  Chip,
  CircularProgress,
  Button,
  Menu,
  MenuItem,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  TextField,
} from '@mui/material';
import {
  Edit,
  Delete,
  Visibility,
  MoreVert,
  Add,
  DragIndicator,
} from '@mui/icons-material';
import apiClient from '../../services/api';

interface KanbanViewProps {
  model: string;
  viewId?: number;
  domain?: any[];
  context?: { [key: string]: any };
}

interface KanbanCard {
  id: number;
  [key: string]: any;
}

interface KanbanColumn {
  id: string;
  title: string;
  cards: KanbanCard[];
}

const KanbanView: React.FC<KanbanViewProps> = ({ model, domain = [], context = {} }) => {
  const [columns, setColumns] = useState<KanbanColumn[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [draggedCard, setDraggedCard] = useState<{ card: KanbanCard; sourceColumn: string } | null>(null);
  const [dragOverColumn, setDragOverColumn] = useState<string | null>(null);
  const [cardMenuAnchor, setCardMenuAnchor] = useState<{ el: HTMLElement; card: KanbanCard; column: string } | null>(null);
  const [editDialogOpen, setEditDialogOpen] = useState(false);
  const [editingCard, setEditingCard] = useState<KanbanCard | null>(null);
  const [editValue, setEditValue] = useState<string>('');

  // Default state field - can be configured via context
  // Every in-tree caller passes group_by_field (ModelView computes it from the
  // list view's real columns, Partners sends is_company, Products sends type),
  // and none passes state_field -- so reading state_field alone meant the board
  // always asked for a 'state' field that most models do not declare. That went
  // unnoticed while a read silently dropped an undeclared field: the column came
  // back missing and every record fell into the default column, so the board
  // looked like it worked and the parent's grouping field was dead. ORM-002d
  // makes such a read an error, which surfaced it. Honour the prop the callers
  // actually send, keeping state_field as a fallback for any external caller.
  const stateField = context.group_by_field || context.state_field || 'state';
  const titleField = context.title_field || 'name';

  // Memoize defaultStates to prevent re-renders
  const defaultStates = useMemo(() =>
    context.states || ['draft', 'in_progress', 'done'],
    [context.states]
  );

  // Memoize fields array to prevent re-renders
  const fieldsToFetch = useMemo(() =>
    ['id', titleField, stateField, ...(context.fields || [])],
    [titleField, stateField, context.fields]
  );

  // Stringify domain for stable dependency comparison
  const domainKey = useMemo(() => JSON.stringify(domain), [domain]);

  // Load records
  const loadRecords = useCallback(async () => {
    try {
      setLoading(true);
      setError(null);

      const response = await apiClient.searchRead<any>(model, {
        domain: domain,
        fields: fieldsToFetch,
        limit: 1000, // Load more records for kanban
      });

      // Group records by state
      const grouped: { [key: string]: KanbanCard[] } = {};
      defaultStates.forEach((state: string) => {
        grouped[state] = [];
      });

      response.records.forEach((record: any) => {
        const state = record[stateField] || defaultStates[0];
        if (!grouped[state]) {
          grouped[state] = [];
        }
        grouped[state].push(record);
      });

      // Create columns
      const newColumns: KanbanColumn[] = defaultStates.map((state: string) => ({
        id: state,
        title: state.charAt(0).toUpperCase() + state.slice(1).replace(/_/g, ' '),
        cards: grouped[state] || [],
      }));

      setColumns(newColumns);
    } catch (err: any) {
      setError(err?.message || 'Failed to load records');
      console.error('Failed to load kanban records:', err);
    } finally {
      setLoading(false);
    }
  }, [model, domainKey, stateField, titleField, defaultStates, fieldsToFetch]);

  useEffect(() => {
    loadRecords();
  }, [loadRecords]);

  // Drag and drop handlers
  const handleDragStart = (e: React.DragEvent, card: KanbanCard, columnId: string) => {
    setDraggedCard({ card, sourceColumn: columnId });
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/html', '');
  };

  const handleDragOver = (e: React.DragEvent, columnId: string) => {
    e.preventDefault();
    e.dataTransfer.dropEffect = 'move';
    if (dragOverColumn !== columnId) {
      setDragOverColumn(columnId);
    }
  };

  const handleDragLeave = (e: React.DragEvent) => {
    if (!e.currentTarget.contains(e.relatedTarget as Node | null)) {
      setDragOverColumn(null);
    }
  };

  const handleDrop = async (e: React.DragEvent, targetColumnId: string) => {
    e.preventDefault();
    setDragOverColumn(null);
    
    if (!draggedCard || draggedCard.sourceColumn === targetColumnId) {
      setDraggedCard(null);
      return;
    }

    const activeDrag = draggedCard;

    try {
      // Move immediately so the UI does not wait for the network request.
      setColumns(prevColumns =>
        prevColumns.map(col => {
          if (col.id === activeDrag.sourceColumn) {
            return {
              ...col,
              cards: col.cards.filter(c => c.id !== activeDrag.card.id),
            };
          }
          if (col.id === targetColumnId) {
            return {
              ...col,
              cards: [...col.cards, { ...activeDrag.card, [stateField]: targetColumnId }],
            };
          }
          return col;
        })
      );

      setDraggedCard(null);

      await apiClient.update(model, activeDrag.card.id, {
        [stateField]: targetColumnId,
      });
    } catch (err: any) {
      setError(err?.message || 'Failed to update card');
      // Reload on error
      loadRecords();
    }
  };

  const handleDragEnd = () => {
    setDraggedCard(null);
    setDragOverColumn(null);
  };

  // Card actions
  const handleCardMenuOpen = (e: React.MouseEvent<HTMLElement>, card: KanbanCard, columnId: string) => {
    setCardMenuAnchor({ el: e.currentTarget, card, column: columnId });
  };

  const handleCardMenuClose = () => {
    setCardMenuAnchor(null);
  };

  const handleEdit = (card: KanbanCard) => {
    setEditingCard(card);
    setEditValue(card[titleField] || '');
    setEditDialogOpen(true);
    handleCardMenuClose();
  };

  const handleDelete = async (card: KanbanCard) => {
    if (window.confirm(`Are you sure you want to delete this record?`)) {
      try {
        await apiClient.delete(model, card.id);
        loadRecords();
      } catch (err: any) {
        setError(err?.message || 'Failed to delete record');
      }
    }
    handleCardMenuClose();
  };

  const handleView = (card: KanbanCard) => {
    // Navigate to edit page
    window.location.href = `/${model.replace('.', '/')}/${card.id}/edit`;
    handleCardMenuClose();
  };

  const handleSaveEdit = async () => {
    if (!editingCard) return;

    try {
      await apiClient.update(model, editingCard.id, {
        [titleField]: editValue,
      });
      setEditDialogOpen(false);
      setEditingCard(null);
      loadRecords();
    } catch (err: any) {
      setError(err?.message || 'Failed to update record');
    }
  };

  if (loading) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center" minHeight="400px">
        <CircularProgress />
      </Box>
    );
  }

  if (error) {
    return (
      <Paper sx={{ p: 3 }}>
        <Typography color="error">{error}</Typography>
        <Button onClick={loadRecords} sx={{ mt: 2 }}>
          Retry
        </Button>
      </Paper>
    );
  }

  return (
    <Box sx={{ p: 2, height: 'calc(100vh - 100px)', overflow: 'auto' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Typography variant="h5">Kanban Board</Typography>
        <Button
          variant="contained"
          startIcon={<Add />}
          onClick={() => {
            window.location.href = `/${model.replace('.', '/')}/new`;
          }}
        >
          Create
        </Button>
      </Box>

      <Box
        sx={{
          display: 'grid',
          gridAutoFlow: 'column',
          gridAutoColumns: 'minmax(280px, 1fr)',
          gap: 2.5,
          overflowX: 'auto',
          alignItems: 'start',
          pb: 2,
          scrollSnapType: 'x proximity',
        }}
      >
        {columns.map((column) => (
          <Paper
            key={column.id}
            sx={{
              minWidth: 0,
              maxWidth: 380,
              bgcolor: dragOverColumn === column.id ? 'action.hover' : 'grey.50',
              p: 2,
              display: 'flex',
              flexDirection: 'column',
              minHeight: 180,
              borderRadius: 3,
              boxShadow: '0 4px 18px rgba(15, 23, 42, 0.06)',
              scrollSnapAlign: 'start',
              transition: (theme) => theme.transitions.create(
                ['background-color', 'box-shadow', 'transform'],
                { duration: theme.transitions.duration.shorter },
              ),
              ...(dragOverColumn === column.id && {
                boxShadow: '0 10px 28px rgba(15, 23, 42, 0.12)',
                transform: 'translateY(-2px)',
              }),
            }}
            elevation={0}
            onDragOver={(e) => handleDragOver(e, column.id)}
            onDragLeave={handleDragLeave}
            onDrop={(e) => handleDrop(e, column.id)}
          >
            <Typography variant="h6" sx={{ mb: 2, fontWeight: 'bold' }}>
              {column.title} ({column.cards.length})
            </Typography>

            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1, minHeight: 100 }}>
              {column.cards.map((card) => (
                <Card
                  key={card.id}
                  draggable
                  onDragStart={(e) => handleDragStart(e, card, column.id)}
                  onDragEnd={handleDragEnd}
                  sx={{
                    cursor: 'grab',
                    border: 0,
                    borderRadius: 2,
                    boxShadow: '0 3px 12px rgba(15, 23, 42, 0.08)',
                    opacity: draggedCard?.card.id === card.id ? 0.55 : 1,
                    transform: draggedCard?.card.id === card.id ? 'scale(0.98)' : 'none',
                    transition: (theme) => theme.transitions.create(
                      ['box-shadow', 'opacity', 'transform'],
                      { duration: theme.transitions.duration.shorter },
                    ),
                    '&:active': {
                      cursor: 'grabbing',
                    },
                    '&:hover': {
                      boxShadow: '0 8px 22px rgba(15, 23, 42, 0.14)',
                      transform: 'translateY(-2px)',
                    },
                  }}
                >
                  <CardContent sx={{ p: 1.5, '&:last-child': { pb: 1.5 } }}>
                    <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
                      <Box sx={{ flexGrow: 1, minWidth: 0 }}>
                        <Typography
                          variant="body2"
                          sx={{
                            fontWeight: 'medium',
                            mb: 0.5,
                            wordBreak: 'break-word',
                          }}
                        >
                          {card[titleField] || `#${card.id}`}
                        </Typography>
                        {card.id && (
                          <Chip
                            label={`#${card.id}`}
                            size="small"
                            variant="outlined"
                            sx={{ height: 20, fontSize: '0.7rem' }}
                          />
                        )}
                        <Typography
                          variant="caption"
                          color="text.secondary"
                          sx={{ display: 'block', mt: 0.75 }}
                        >
                          {column.title}
                        </Typography>
                      </Box>
                      <IconButton
                        size="small"
                        onClick={(e) => handleCardMenuOpen(e, card, column.id)}
                        sx={{ ml: 0.5 }}
                      >
                        <MoreVert fontSize="small" />
                      </IconButton>
                    </Box>
                    <Box sx={{ display: 'flex', alignItems: 'center', mt: 1, opacity: 0.6 }}>
                      <DragIndicator fontSize="small" sx={{ mr: 0.5 }} />
                      <Typography variant="caption" color="text.secondary">
                        Drag to move
                      </Typography>
                    </Box>
                  </CardContent>
                </Card>
              ))}
              {column.cards.length === 0 && (
                <Box
                  sx={{
                    p: 3,
                    textAlign: 'center',
                    color: 'text.secondary',
                    bgcolor: 'action.hover',
                    borderRadius: 2,
                    transition: (theme) => theme.transitions.create('background-color'),
                  }}
                >
                  <Typography variant="body2">Drop cards here</Typography>
                </Box>
              )}
            </Box>
          </Paper>
        ))}
      </Box>

      {/* Card Actions Menu */}
      <Menu
        anchorEl={cardMenuAnchor?.el}
        open={!!cardMenuAnchor}
        onClose={handleCardMenuClose}
      >
        <MenuItem onClick={() => cardMenuAnchor && handleView(cardMenuAnchor.card)}>
          <Visibility fontSize="small" sx={{ mr: 1 }} />
          View
        </MenuItem>
        <MenuItem onClick={() => cardMenuAnchor && handleEdit(cardMenuAnchor.card)}>
          <Edit fontSize="small" sx={{ mr: 1 }} />
          Edit
        </MenuItem>
        <MenuItem
          onClick={() => cardMenuAnchor && handleDelete(cardMenuAnchor.card)}
          sx={{ color: 'error.main' }}
        >
          <Delete fontSize="small" sx={{ mr: 1 }} />
          Delete
        </MenuItem>
      </Menu>

      {/* Edit Dialog */}
      <Dialog open={editDialogOpen} onClose={() => setEditDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>Edit {titleField}</DialogTitle>
        <DialogContent>
          <TextField
            fullWidth
            label={titleField}
            value={editValue}
            onChange={(e) => setEditValue(e.target.value)}
            sx={{ mt: 1 }}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditDialogOpen(false)}>Cancel</Button>
          <Button onClick={handleSaveEdit} variant="contained">
            Save
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  );
};

export default KanbanView;
