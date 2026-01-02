import React, { useState, useEffect, useCallback } from 'react';
import {
  Box,
  Paper,
  Typography,
  IconButton,
  Button,
  Card,
  CardContent,
  Chip,
  CircularProgress,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  TextField,
  Menu,
  MenuItem,
  Tooltip,
} from '@mui/material';
import {
  ChevronLeft,
  ChevronRight,
  Today,
  Add,
  Edit,
  Delete,
  Visibility,
} from '@mui/icons-material';
import { format as dateFnsFormat, startOfMonth, endOfMonth, eachDayOfInterval, isSameMonth, isSameDay, addMonths, startOfWeek, endOfWeek, addDays, isToday, parseISO } from 'date-fns';
import apiClient from '../../services/api';
import { locale } from '../../i18n/locale';

interface CalendarViewProps {
  model: string;
  viewId?: number;
  domain?: any[];
  context?: Record<string, any>;
}

interface CalendarEvent {
  id: number;
  [key: string]: any;
}

type ViewMode = 'month' | 'week' | 'day';

const CalendarView: React.FC<CalendarViewProps> = ({ model, domain = [], context = {} }) => {
  const [currentDate, setCurrentDate] = useState(new Date());
  const [viewMode, setViewMode] = useState<ViewMode>('month');
  const [events, setEvents] = useState<CalendarEvent[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [selectedDate, setSelectedDate] = useState<Date | null>(null);
  const [selectedEvent, setSelectedEvent] = useState<CalendarEvent | null>(null);
  const [eventDialogOpen, setEventDialogOpen] = useState(false);
  const [eventMenuAnchor, setEventMenuAnchor] = useState<{ el: HTMLElement; event: CalendarEvent } | null>(null);

  // Default date field - can be configured via context
  const dateField = context.date_field || 'date';
  const titleField = context.title_field || 'name';
  const startDateField = context.start_date_field || 'start_date';
  const endDateField = context.end_date_field || 'end_date';

  // Load events
  const loadEvents = useCallback(async () => {
    try {
      setLoading(true);
      setError(null);

      // Calculate date range based on view mode
      let startDate: Date;
      let endDate: Date;

      if (viewMode === 'month') {
        startDate = startOfMonth(currentDate);
        endDate = endOfMonth(currentDate);
      } else if (viewMode === 'week') {
        startDate = startOfWeek(currentDate);
        endDate = endOfWeek(currentDate);
      } else {
        startDate = currentDate;
        endDate = currentDate;
      }

      // Build domain with date range (use ISO format for API)
      const eventDomain: any[] = [
        ...domain,
        [dateField, '>=', dateFnsFormat(startDate, 'yyyy-MM-dd')],
        [dateField, '<=', dateFnsFormat(endDate, 'yyyy-MM-dd')],
      ];

      const response = await apiClient.searchRead<any>(model, {
        domain: eventDomain,
        fields: ['id', titleField, dateField, startDateField, endDateField, ...(context.fields || [])],
        limit: 1000,
      });

      setEvents(response.records);
    } catch (err: any) {
      setError(err?.message || 'Failed to load events');
      console.error('Failed to load calendar events:', err);
    } finally {
      setLoading(false);
    }
  }, [model, domain, dateField, titleField, startDateField, endDateField, currentDate, viewMode, context.fields]);

  useEffect(() => {
    loadEvents();
  }, [loadEvents]);

  // Navigation
  const handlePrevious = () => {
    if (viewMode === 'month') {
      setCurrentDate(addMonths(currentDate, -1));
    } else if (viewMode === 'week') {
      setCurrentDate(addDays(currentDate, -7));
    } else {
      setCurrentDate(addDays(currentDate, -1));
    }
  };

  const handleNext = () => {
    if (viewMode === 'month') {
      setCurrentDate(addMonths(currentDate, 1));
    } else if (viewMode === 'week') {
      setCurrentDate(addDays(currentDate, 7));
    } else {
      setCurrentDate(addDays(currentDate, 1));
    }
  };

  const handleToday = () => {
    setCurrentDate(new Date());
  };

  // Get events for a specific date
  const getEventsForDate = (date: Date): CalendarEvent[] => {
    return events.filter(event => {
      const eventDate = event[dateField] || event[startDateField];
      if (!eventDate) return false;
      
      try {
        const parsedDate = typeof eventDate === 'string' ? parseISO(eventDate) : new Date(eventDate);
        return isSameDay(parsedDate, date);
      } catch {
        return false;
      }
    });
  };

  // Render month view
  const renderMonthView = () => {
    const monthStart = startOfMonth(currentDate);
    const monthEnd = endOfMonth(currentDate);
    const calendarStart = startOfWeek(monthStart);
    const calendarEnd = endOfWeek(monthEnd);
    const days = eachDayOfInterval({ start: calendarStart, end: calendarEnd });

    return (
      <Box>
        <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(7, 1fr)', gap: 1, mb: 1 }}>
          {['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'].map(day => (
            <Typography key={day} variant="body2" fontWeight="bold" textAlign="center" sx={{ p: 1 }}>
              {day}
            </Typography>
          ))}
        </Box>
        <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(7, 1fr)', gap: 1 }}>
          {days.map(day => {
            const dayEvents = getEventsForDate(day);
            const isCurrentMonth = isSameMonth(day, currentDate);
            const isCurrentDay = isToday(day);

            return (
              <Paper
                key={day.toISOString()}
                sx={{
                  p: 1,
                  minHeight: 100,
                  bgcolor: isCurrentMonth ? 'background.paper' : 'grey.50',
                  border: isCurrentDay ? 2 : 1,
                  borderColor: isCurrentDay ? 'primary.main' : 'divider',
                  cursor: 'pointer',
                  '&:hover': {
                  bgcolor: 'action.hover',
                  },
                }}
                onClick={() => {
                  setSelectedDate(day);
                  setEventDialogOpen(true);
                }}
              >
                <Typography
                  variant="body2"
                  sx={{
                    fontWeight: isCurrentDay ? 'bold' : 'normal',
                    color: isCurrentDay ? 'primary.main' : 'text.primary',
                    mb: 0.5,
                  }}
                >
                  {day.getDate()}
                </Typography>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
                  {dayEvents.slice(0, 3).map(event => (
                    <Chip
                      key={event.id}
                      label={event[titleField] || `#${event.id}`}
                      size="small"
                      onClick={(e) => {
                        e.stopPropagation();
                        setEventMenuAnchor({ el: e.currentTarget as HTMLElement, event });
                      }}
                      sx={{
                        fontSize: '0.7rem',
                        height: 20,
                        cursor: 'pointer',
                      }}
                    />
                  ))}
                  {dayEvents.length > 3 && (
                    <Typography variant="caption" color="text.secondary">
                      +{dayEvents.length - 3} more
                    </Typography>
                  )}
                </Box>
              </Paper>
            );
          })}
        </Box>
      </Box>
    );
  };

  // Render week view
  const renderWeekView = () => {
    const weekStart = startOfWeek(currentDate);
    const days = Array.from({ length: 7 }, (_, i) => addDays(weekStart, i));

    return (
      <Box>
        <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(7, 1fr)', gap: 1 }}>
          {days.map(day => {
            const dayEvents = getEventsForDate(day);
            const isCurrentDay = isToday(day);

            return (
              <Box key={day.toISOString()} sx={{ border: 1, borderColor: 'divider', borderRadius: 1, p: 1 }}>
                <Typography
                  variant="subtitle2"
                  sx={{
                    fontWeight: isCurrentDay ? 'bold' : 'normal',
                    color: isCurrentDay ? 'primary.main' : 'text.primary',
                    mb: 1,
                  }}
                >
                  {locale.formatDate(day, 'short')}
                </Typography>
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
                  {dayEvents.map(event => (
                    <Card
                      key={event.id}
                      sx={{
                        p: 0.5,
                        cursor: 'pointer',
                        '&:hover': { bgcolor: 'action.hover' },
                      }}
                      onClick={(e) => {
                        setEventMenuAnchor({ el: e.currentTarget as HTMLElement, event });
                      }}
                    >
                      <Typography variant="body2" fontSize="0.75rem">
                        {event[titleField] || `#${event.id}`}
                      </Typography>
                    </Card>
                  ))}
                </Box>
              </Box>
            );
          })}
        </Box>
      </Box>
    );
  };

  // Render day view
  const renderDayView = () => {
    const dayEvents = getEventsForDate(currentDate);
    const isCurrentDay = isToday(currentDate);

    return (
      <Box>
        <Paper sx={{ p: 2, mb: 2, bgcolor: isCurrentDay ? 'primary.light' : 'background.paper' }}>
          <Typography variant="h6">
            {locale.formatDate(currentDate, 'full')}
          </Typography>
        </Paper>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
          {dayEvents.length === 0 ? (
            <Typography variant="body2" color="text.secondary" textAlign="center" sx={{ py: 4 }}>
              No events for this day
            </Typography>
          ) : (
            dayEvents.map(event => (
              <Card
                key={event.id}
                sx={{
                  p: 2,
                  cursor: 'pointer',
                  '&:hover': { boxShadow: 3 },
                }}
                onClick={(e) => {
                  setEventMenuAnchor({ el: e.currentTarget as HTMLElement, event });
                }}
              >
                <Typography variant="h6">{event[titleField] || `#${event.id}`}</Typography>
                {event[dateField] && (
                  <Typography variant="body2" color="text.secondary">
                    {locale.formatDateTime(new Date(event[dateField]), 'medium')}
                  </Typography>
                )}
              </Card>
            ))
          )}
        </Box>
      </Box>
    );
  };

  // Event actions
  const handleEventMenuClose = () => {
    setEventMenuAnchor(null);
  };

  const handleView = (event: CalendarEvent) => {
    window.location.href = `/${model.replace('.', '/')}/${event.id}/edit`;
    handleEventMenuClose();
  };

  const handleEdit = (event: CalendarEvent) => {
    setSelectedEvent(event);
    setEventDialogOpen(true);
    handleEventMenuClose();
  };

  const handleDelete = async (event: CalendarEvent) => {
    if (window.confirm(`Are you sure you want to delete this event?`)) {
      try {
        await apiClient.delete(model, event.id);
        loadEvents();
      } catch (err: any) {
        setError(err?.message || 'Failed to delete event');
      }
    }
    handleEventMenuClose();
  };

  if (loading) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center" minHeight="400px">
        <CircularProgress />
      </Box>
    );
  }

  return (
    <Box sx={{ p: 2 }}>
      {/* Header */}
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
          <IconButton onClick={handlePrevious}>
            <ChevronLeft />
          </IconButton>
          <Typography variant="h5" sx={{ minWidth: 250, textAlign: 'center' }}>
            {viewMode === 'month' && locale.formatDate(currentDate, 'long').split(',')[0]} {/* Month and year */}
            {viewMode === 'week' && `${locale.formatDate(startOfWeek(currentDate), 'short')} - ${locale.formatDate(endOfWeek(currentDate), 'medium')}`}
            {viewMode === 'day' && locale.formatDate(currentDate, 'long')}
          </Typography>
          <IconButton onClick={handleNext}>
            <ChevronRight />
          </IconButton>
          <IconButton onClick={handleToday}>
            <Today />
          </IconButton>
        </Box>

        <Box sx={{ display: 'flex', gap: 1 }}>
          <Button
            variant={viewMode === 'month' ? 'contained' : 'outlined'}
            onClick={() => setViewMode('month')}
            size="small"
          >
            Month
          </Button>
          <Button
            variant={viewMode === 'week' ? 'contained' : 'outlined'}
            onClick={() => setViewMode('week')}
            size="small"
          >
            Week
          </Button>
          <Button
            variant={viewMode === 'day' ? 'contained' : 'outlined'}
            onClick={() => setViewMode('day')}
            size="small"
          >
            Day
          </Button>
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
      </Box>

      {error && (
        <Paper sx={{ p: 2, mb: 2, bgcolor: 'error.light' }}>
          <Typography color="error">{error}</Typography>
        </Paper>
      )}

      {/* Calendar Content */}
      <Paper sx={{ p: 2 }}>
        {viewMode === 'month' && renderMonthView()}
        {viewMode === 'week' && renderWeekView()}
        {viewMode === 'day' && renderDayView()}
      </Paper>

      {/* Event Actions Menu */}
      <Menu
        anchorEl={eventMenuAnchor?.el}
        open={!!eventMenuAnchor}
        onClose={handleEventMenuClose}
      >
        <MenuItem onClick={() => eventMenuAnchor && handleView(eventMenuAnchor.event)}>
          <Visibility fontSize="small" sx={{ mr: 1 }} />
          View
        </MenuItem>
        <MenuItem onClick={() => eventMenuAnchor && handleEdit(eventMenuAnchor.event)}>
          <Edit fontSize="small" sx={{ mr: 1 }} />
          Edit
        </MenuItem>
        <MenuItem
          onClick={() => eventMenuAnchor && handleDelete(eventMenuAnchor.event)}
          sx={{ color: 'error.main' }}
        >
          <Delete fontSize="small" sx={{ mr: 1 }} />
          Delete
        </MenuItem>
      </Menu>

      {/* Create/Edit Event Dialog */}
      <Dialog
        open={eventDialogOpen}
        onClose={() => {
          setEventDialogOpen(false);
          setSelectedDate(null);
          setSelectedEvent(null);
        }}
        maxWidth="sm"
        fullWidth
      >
        <DialogTitle>
          {selectedEvent ? 'Edit Event' : 'Create Event'}
        </DialogTitle>
        <DialogContent>
          <TextField
            fullWidth
            label="Date"
            type="date"
            value={selectedDate ? dateFnsFormat(selectedDate, 'yyyy-MM-dd') : dateFnsFormat(new Date(), 'yyyy-MM-dd')}
            onChange={(e) => setSelectedDate(new Date(e.target.value))}
            sx={{ mt: 1 }}
            InputLabelProps={{ shrink: true }}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => {
            setEventDialogOpen(false);
            setSelectedDate(null);
            setSelectedEvent(null);
          }}>
            Cancel
          </Button>
          <Button
            variant="contained"
            onClick={() => {
              const date = selectedDate || new Date();
              window.location.href = `/${model.replace('.', '/')}/new?${dateField}=${dateFnsFormat(date, 'yyyy-MM-dd')}`;
            }}
          >
            {selectedEvent ? 'Update' : 'Create'}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  );
};

export default CalendarView;
