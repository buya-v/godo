import React, { useState, useEffect, useCallback, useMemo } from 'react';
import {
  Box,
  Paper,
  Typography,
  IconButton,
  Button,
  Tooltip,
  CircularProgress,
  Chip,
} from '@mui/material';
import {
  ChevronLeft,
  ChevronRight,
  Today,
  ZoomIn,
  ZoomOut,
  Add,
} from '@mui/icons-material';
import {
  format as dateFnsFormat,
  addDays,
  addWeeks,
  addMonths,
  startOfMonth,
  eachDayOfInterval,
  eachWeekOfInterval,
  differenceInDays,
  isWithinInterval,
  parseISO,
  isToday,
  isBefore,
} from 'date-fns';
import apiClient from '../../services/api';
import { locale } from '../../i18n/locale';

interface GanttViewProps {
  model: string;
  viewId?: number;
  domain?: any[];
  context?: Record<string, any>;
}

interface GanttTask {
  id: number;
  [key: string]: any;
}

type ZoomLevel = 'day' | 'week' | 'month';

const GanttView: React.FC<GanttViewProps> = ({ model, domain = [], context = {} }) => {
  const [tasks, setTasks] = useState<GanttTask[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [startDate, setStartDate] = useState<Date>(() => startOfMonth(new Date()));
  const [zoomLevel, setZoomLevel] = useState<ZoomLevel>('week');

  // Field configuration from context
  const titleField = context.title_field || 'name';
  const startDateField = context.start_date_field || 'start_date';
  const endDateField = context.end_date_field || 'end_date';
  const progressField = context.progress_field || 'progress';
  const colorField = context.color_field || 'color';

  // Calculate end date based on zoom level
  const endDate = useMemo(() => {
    switch (zoomLevel) {
      case 'day':
        return addDays(startDate, 30);
      case 'week':
        return addWeeks(startDate, 12);
      case 'month':
        return addMonths(startDate, 6);
      default:
        return addWeeks(startDate, 12);
    }
  }, [startDate, zoomLevel]);

  // Generate timeline columns
  const timelineColumns = useMemo(() => {
    switch (zoomLevel) {
      case 'day':
        return eachDayOfInterval({ start: startDate, end: endDate });
      case 'week':
        return eachWeekOfInterval({ start: startDate, end: endDate });
      case 'month':
        const months: Date[] = [];
        let current = startOfMonth(startDate);
        while (isBefore(current, endDate)) {
          months.push(current);
          current = addMonths(current, 1);
        }
        return months;
      default:
        return eachWeekOfInterval({ start: startDate, end: endDate });
    }
  }, [startDate, endDate, zoomLevel]);

  // Column width based on zoom level
  const columnWidth = useMemo(() => {
    switch (zoomLevel) {
      case 'day':
        return 40;
      case 'week':
        return 100;
      case 'month':
        return 150;
      default:
        return 100;
    }
  }, [zoomLevel]);

  // Load tasks
  const loadTasks = useCallback(async () => {
    try {
      setLoading(true);
      setError(null);

      const response = await apiClient.searchRead<any>(model, {
        domain,
        fields: ['id', titleField, startDateField, endDateField, progressField, colorField, ...(context.fields || [])],
        limit: 200,
        order: `${startDateField} asc`,
      });

      setTasks(response.records);
    } catch (err: any) {
      setError(err?.message || 'Failed to load tasks');
      console.error('Failed to load Gantt tasks:', err);
    } finally {
      setLoading(false);
    }
  }, [model, domain, titleField, startDateField, endDateField, progressField, colorField, context.fields]);

  useEffect(() => {
    loadTasks();
  }, [loadTasks]);

  // Navigation handlers
  const handlePrevious = () => {
    switch (zoomLevel) {
      case 'day':
        setStartDate(addDays(startDate, -14));
        break;
      case 'week':
        setStartDate(addWeeks(startDate, -4));
        break;
      case 'month':
        setStartDate(addMonths(startDate, -2));
        break;
    }
  };

  const handleNext = () => {
    switch (zoomLevel) {
      case 'day':
        setStartDate(addDays(startDate, 14));
        break;
      case 'week':
        setStartDate(addWeeks(startDate, 4));
        break;
      case 'month':
        setStartDate(addMonths(startDate, 2));
        break;
    }
  };

  const handleToday = () => {
    setStartDate(startOfMonth(new Date()));
  };

  const handleZoomIn = () => {
    if (zoomLevel === 'month') setZoomLevel('week');
    else if (zoomLevel === 'week') setZoomLevel('day');
  };

  const handleZoomOut = () => {
    if (zoomLevel === 'day') setZoomLevel('week');
    else if (zoomLevel === 'week') setZoomLevel('month');
  };

  // Calculate task bar position and width
  const getTaskBarStyle = (task: GanttTask) => {
    const taskStart = task[startDateField] ? parseISO(task[startDateField]) : null;
    const taskEnd = task[endDateField] ? parseISO(task[endDateField]) : taskStart;

    if (!taskStart) return null;

    const totalDays = differenceInDays(endDate, startDate) || 1;
    const startOffset = Math.max(0, differenceInDays(taskStart, startDate));
    const duration = taskEnd ? Math.max(1, differenceInDays(taskEnd, taskStart) + 1) : 1;

    // Calculate percentages
    const left = (startOffset / totalDays) * 100;
    const width = (duration / totalDays) * 100;

    // Don't show if completely outside viewport
    if (left > 100 || left + width < 0) return null;

    return {
      left: `${Math.max(0, left)}%`,
      width: `${Math.min(100 - Math.max(0, left), width)}%`,
    };
  };

  // Get color for task
  const getTaskColor = (task: GanttTask): string => {
    if (task[colorField]) {
      // Convert numeric color index to actual color
      const colors = [
        '#1976d2', // blue
        '#388e3c', // green
        '#f57c00', // orange
        '#d32f2f', // red
        '#7b1fa2', // purple
        '#00796b', // teal
        '#c2185b', // pink
        '#5d4037', // brown
      ];
      const index = typeof task[colorField] === 'number' ? task[colorField] % colors.length : 0;
      return colors[index];
    }
    return '#1976d2';
  };

  // Format column header
  const formatColumnHeader = (date: Date) => {
    switch (zoomLevel) {
      case 'day':
        return dateFnsFormat(date, 'd');
      case 'week':
        return `W${dateFnsFormat(date, 'w')}`;
      case 'month':
        return dateFnsFormat(date, 'MMM yyyy');
    }
  };

  // Handle task click
  const handleTaskClick = (task: GanttTask) => {
    window.location.href = `/${model.replace('.', '/')}/${task.id}/edit`;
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
      {/* Header Controls */}
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
          <IconButton onClick={handlePrevious} size="small">
            <ChevronLeft />
          </IconButton>
          <Typography variant="h6" sx={{ minWidth: 200, textAlign: 'center' }}>
            {locale.formatDate(startDate, 'long').split(',')[0]} - {locale.formatDate(endDate, 'medium')}
          </Typography>
          <IconButton onClick={handleNext} size="small">
            <ChevronRight />
          </IconButton>
          <IconButton onClick={handleToday} size="small">
            <Today />
          </IconButton>
        </Box>

        <Box sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>
          <Tooltip title="Zoom out">
            <span>
              <IconButton onClick={handleZoomOut} size="small" disabled={zoomLevel === 'month'}>
                <ZoomOut />
              </IconButton>
            </span>
          </Tooltip>
          <Chip label={zoomLevel.toUpperCase()} size="small" />
          <Tooltip title="Zoom in">
            <span>
              <IconButton onClick={handleZoomIn} size="small" disabled={zoomLevel === 'day'}>
                <ZoomIn />
              </IconButton>
            </span>
          </Tooltip>
          <Button
            variant="contained"
            startIcon={<Add />}
            size="small"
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

      {/* Gantt Chart */}
      <Paper sx={{ overflow: 'auto' }}>
        <Box sx={{ display: 'flex', minWidth: 'fit-content' }}>
          {/* Task List Column */}
          <Box
            sx={{
              minWidth: 250,
              maxWidth: 250,
              borderRight: 1,
              borderColor: 'divider',
              position: 'sticky',
              left: 0,
              bgcolor: 'background.paper',
              zIndex: 2,
            }}
          >
            {/* Header */}
            <Box
              sx={{
                p: 1.5,
                borderBottom: 1,
                borderColor: 'divider',
                bgcolor: 'grey.100',
                fontWeight: 'bold',
                height: 50,
                display: 'flex',
                alignItems: 'center',
              }}
            >
              <Typography variant="subtitle2">Task Name</Typography>
            </Box>

            {/* Task List */}
            {tasks.map((task, index) => (
              <Box
                key={task.id}
                sx={{
                  p: 1,
                  borderBottom: 1,
                  borderColor: 'divider',
                  height: 50,
                  display: 'flex',
                  alignItems: 'center',
                  cursor: 'pointer',
                  '&:hover': { bgcolor: 'action.hover' },
                  bgcolor: index % 2 === 0 ? 'background.paper' : 'grey.50',
                }}
                onClick={() => handleTaskClick(task)}
              >
                <Typography
                  variant="body2"
                  sx={{
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                    whiteSpace: 'nowrap',
                  }}
                >
                  {task[titleField] || `#${task.id}`}
                </Typography>
              </Box>
            ))}

            {tasks.length === 0 && (
              <Box sx={{ p: 2, textAlign: 'center' }}>
                <Typography variant="body2" color="text.secondary">
                  No tasks found
                </Typography>
              </Box>
            )}
          </Box>

          {/* Timeline Area */}
          <Box sx={{ flexGrow: 1, position: 'relative' }}>
            {/* Timeline Header */}
            <Box
              sx={{
                display: 'flex',
                borderBottom: 1,
                borderColor: 'divider',
                bgcolor: 'grey.100',
                height: 50,
              }}
            >
              {timelineColumns.map((date, idx) => (
                <Box
                  key={idx}
                  sx={{
                    minWidth: columnWidth,
                    width: columnWidth,
                    borderRight: 1,
                    borderColor: 'divider',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    bgcolor: isToday(date) ? 'primary.light' : 'grey.100',
                  }}
                >
                  <Typography variant="caption" fontWeight={isToday(date) ? 'bold' : 'normal'}>
                    {formatColumnHeader(date)}
                  </Typography>
                </Box>
              ))}
            </Box>

            {/* Task Bars */}
            <Box sx={{ position: 'relative' }}>
              {tasks.map((task, index) => {
                const barStyle = getTaskBarStyle(task);
                const progress = task[progressField] || 0;
                const color = getTaskColor(task);

                return (
                  <Box
                    key={task.id}
                    sx={{
                      height: 50,
                      borderBottom: 1,
                      borderColor: 'divider',
                      position: 'relative',
                      bgcolor: index % 2 === 0 ? 'background.paper' : 'grey.50',
                    }}
                  >
                    {/* Grid lines */}
                    <Box sx={{ display: 'flex', height: '100%', position: 'absolute', width: '100%' }}>
                      {timelineColumns.map((date, idx) => (
                        <Box
                          key={idx}
                          sx={{
                            minWidth: columnWidth,
                            width: columnWidth,
                            borderRight: 1,
                            borderColor: 'divider',
                            bgcolor: isToday(date) ? 'rgba(25, 118, 210, 0.08)' : 'transparent',
                          }}
                        />
                      ))}
                    </Box>

                    {/* Task Bar */}
                    {barStyle && (
                      <Tooltip
                        title={
                          <Box>
                            <Typography variant="body2">{task[titleField]}</Typography>
                            {task[startDateField] && (
                              <Typography variant="caption">
                                Start: {locale.formatDate(parseISO(task[startDateField]), 'short')}
                              </Typography>
                            )}
                            {task[endDateField] && (
                              <Typography variant="caption" display="block">
                                End: {locale.formatDate(parseISO(task[endDateField]), 'short')}
                              </Typography>
                            )}
                            {progress > 0 && (
                              <Typography variant="caption" display="block">
                                Progress: {progress}%
                              </Typography>
                            )}
                          </Box>
                        }
                      >
                        <Box
                          sx={{
                            position: 'absolute',
                            top: 10,
                            height: 30,
                            borderRadius: 1,
                            bgcolor: color,
                            cursor: 'pointer',
                            display: 'flex',
                            alignItems: 'center',
                            px: 1,
                            boxShadow: 1,
                            overflow: 'hidden',
                            ...barStyle,
                            '&:hover': {
                              boxShadow: 3,
                              filter: 'brightness(1.1)',
                            },
                          }}
                          onClick={() => handleTaskClick(task)}
                        >
                          {/* Progress indicator */}
                          {progress > 0 && (
                            <Box
                              sx={{
                                position: 'absolute',
                                left: 0,
                                top: 0,
                                height: '100%',
                                width: `${progress}%`,
                                bgcolor: 'rgba(255, 255, 255, 0.3)',
                                borderRadius: 1,
                              }}
                            />
                          )}
                          <Typography
                            variant="caption"
                            sx={{
                              color: 'white',
                              fontWeight: 500,
                              overflow: 'hidden',
                              textOverflow: 'ellipsis',
                              whiteSpace: 'nowrap',
                              zIndex: 1,
                            }}
                          >
                            {task[titleField]}
                          </Typography>
                        </Box>
                      </Tooltip>
                    )}
                  </Box>
                );
              })}
            </Box>

            {/* Today marker */}
            {isWithinInterval(new Date(), { start: startDate, end: endDate }) && (
              <Box
                sx={{
                  position: 'absolute',
                  top: 0,
                  bottom: 0,
                  width: 2,
                  bgcolor: 'error.main',
                  zIndex: 1,
                  left: `${(differenceInDays(new Date(), startDate) / differenceInDays(endDate, startDate)) * 100}%`,
                }}
              />
            )}
          </Box>
        </Box>
      </Paper>

      {/* Legend */}
      <Box sx={{ mt: 2, display: 'flex', gap: 2, alignItems: 'center' }}>
        <Typography variant="caption" color="text.secondary">
          Total: {tasks.length} tasks
        </Typography>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
          <Box sx={{ width: 12, height: 12, bgcolor: 'error.main', borderRadius: 0.5 }} />
          <Typography variant="caption" color="text.secondary">
            Today
          </Typography>
        </Box>
      </Box>
    </Box>
  );
};

export default GanttView;
