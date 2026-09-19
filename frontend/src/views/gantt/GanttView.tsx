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
  depend_on_ids?: number[] | [number, string][]; // Can be array of IDs or array of [id, name] tuples
  [key: string]: any;
}

interface DependencyArrow {
  fromTaskId: number;
  toTaskId: number;
  fromIndex: number;
  toIndex: number;
}

type ZoomLevel = 'day' | 'week' | 'month';

const GanttView: React.FC<GanttViewProps> = ({ model, domain = [], context = {} }) => {
  const [tasks, setTasks] = useState<GanttTask[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [startDate, setStartDate] = useState<Date>(() => startOfMonth(new Date()));
  const [zoomLevel, setZoomLevel] = useState<ZoomLevel>('week');

  // Field configuration from context. APP-PROJ-001e: project.task no longer
  // declares date_start or progress (the pinned reference has neither), so the
  // godo-only gantt maps its start bar to create_date and only shows progress
  // when a context names a field that still exists.
  const titleField = context.title_field || 'name';
  const startDateField = context.start_date_field || 'create_date';
  const endDateField = context.end_date_field || 'date_end';
  const progressField = context.progress_field || '';
  const colorField = context.color_field || 'color';
  const dependencyField = context.dependency_field || 'depend_on_ids';
  const showDependencies = context.show_dependencies !== false; // Default true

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
        {
          const months: Date[] = [];
          let current = startOfMonth(startDate);
          while (isBefore(current, endDate)) {
            months.push(current);
            current = addMonths(current, 1);
          }
          return months;
        }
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

      const fields = ['id', titleField, startDateField, endDateField, colorField];
      if (progressField) {
        fields.push(progressField);
      }
      if (showDependencies) {
        fields.push(dependencyField);
      }
      if (context.fields) {
        fields.push(...context.fields);
      }

      const response = await apiClient.searchRead<GanttTask>(model, {
        domain,
        fields,
        limit: 200,
        order: `${startDateField} asc`,
      });

      setTasks(response.records);
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Failed to load tasks';
      setError(message);
      console.error('Failed to load Gantt tasks:', err);
    } finally {
      setLoading(false);
    }
  }, [model, domain, titleField, startDateField, endDateField, progressField, colorField, dependencyField, showDependencies, context.fields]);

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

  // Calculate dependency arrows
  const dependencyArrows = useMemo((): DependencyArrow[] => {
    if (!showDependencies) return [];

    const arrows: DependencyArrow[] = [];
    const taskIndexMap = new Map<number, number>();

    // Build task index map
    tasks.forEach((task, index) => {
      taskIndexMap.set(task.id, index);
    });

    // Find dependencies
    tasks.forEach((task, toIndex) => {
      const deps = task[dependencyField];
      if (!deps || !Array.isArray(deps)) return;

      deps.forEach((dep: number | [number, string]) => {
        // Handle both [id, name] tuples and plain IDs
        const depId = Array.isArray(dep) ? dep[0] : dep;
        const fromIndex = taskIndexMap.get(depId);

        if (fromIndex !== undefined && fromIndex !== toIndex) {
          arrows.push({
            fromTaskId: depId,
            toTaskId: task.id,
            fromIndex,
            toIndex,
          });
        }
      });
    });

    return arrows;
  }, [tasks, dependencyField, showDependencies]);

  // Get task bar horizontal position as percentage
  const getTaskBarPosition = (task: GanttTask): { left: number; right: number } | null => {
    const taskStart = task[startDateField] ? parseISO(task[startDateField]) : null;
    const taskEnd = task[endDateField] ? parseISO(task[endDateField]) : taskStart;

    if (!taskStart) return null;

    const totalDays = differenceInDays(endDate, startDate) || 1;
    const startOffset = differenceInDays(taskStart, startDate);
    const duration = taskEnd ? Math.max(1, differenceInDays(taskEnd, taskStart) + 1) : 1;

    const left = (startOffset / totalDays) * 100;
    const right = ((startOffset + duration) / totalDays) * 100;

    return { left, right };
  };

  // Generate SVG path for dependency arrow
  const generateArrowPath = (arrow: DependencyArrow): string | null => {
    const fromTask = tasks[arrow.fromIndex];
    const toTask = tasks[arrow.toIndex];

    if (!fromTask || !toTask) return null;

    const fromPos = getTaskBarPosition(fromTask);
    const toPos = getTaskBarPosition(toTask);

    if (!fromPos || !toPos) return null;

    // Row height and vertical positions
    const rowHeight = 50;
    const fromY = arrow.fromIndex * rowHeight + rowHeight / 2;
    const toY = arrow.toIndex * rowHeight + rowHeight / 2;

    // X positions (percentage to pixels - we'll use viewBox percentages)
    const fromX = Math.min(100, Math.max(0, fromPos.right));
    const toX = Math.min(100, Math.max(0, toPos.left));

    // Calculate control points for curved arrow
    const midX = (fromX + toX) / 2;

    // Generate path
    if (arrow.fromIndex < arrow.toIndex) {
      // Arrow goes down
      return `M ${fromX} ${fromY} C ${midX} ${fromY}, ${midX} ${toY}, ${toX} ${toY}`;
    } else {
      // Arrow goes up
      return `M ${fromX} ${fromY} C ${midX} ${fromY}, ${midX} ${toY}, ${toX} ${toY}`;
    }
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

            {/* Dependency Arrows SVG Overlay */}
            {showDependencies && dependencyArrows.length > 0 && (
              <svg
                style={{
                  position: 'absolute',
                  top: 50, // Below header
                  left: 0,
                  width: '100%',
                  height: tasks.length * 50,
                  pointerEvents: 'none',
                  zIndex: 3,
                }}
                viewBox={`0 0 100 ${tasks.length * 50}`}
                preserveAspectRatio="none"
              >
                <defs>
                  <marker
                    id="arrowhead"
                    markerWidth="10"
                    markerHeight="7"
                    refX="9"
                    refY="3.5"
                    orient="auto"
                  >
                    <polygon
                      points="0 0, 10 3.5, 0 7"
                      fill="#666"
                    />
                  </marker>
                </defs>
                {dependencyArrows.map((arrow, idx) => {
                  const path = generateArrowPath(arrow);
                  if (!path) return null;

                  return (
                    <path
                      key={`${arrow.fromTaskId}-${arrow.toTaskId}-${idx}`}
                      d={path}
                      fill="none"
                      stroke="#666"
                      strokeWidth="0.3"
                      markerEnd="url(#arrowhead)"
                      opacity={0.7}
                    />
                  );
                })}
              </svg>
            )}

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
      <Box sx={{ mt: 2, display: 'flex', gap: 2, alignItems: 'center', flexWrap: 'wrap' }}>
        <Typography variant="caption" color="text.secondary">
          Total: {tasks.length} tasks
        </Typography>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
          <Box sx={{ width: 12, height: 12, bgcolor: 'error.main', borderRadius: 0.5 }} />
          <Typography variant="caption" color="text.secondary">
            Today
          </Typography>
        </Box>
        {showDependencies && dependencyArrows.length > 0 && (
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5 }}>
            <svg width="20" height="12">
              <line x1="0" y1="6" x2="15" y2="6" stroke="#666" strokeWidth="2" />
              <polygon points="15,3 20,6 15,9" fill="#666" />
            </svg>
            <Typography variant="caption" color="text.secondary">
              Dependency ({dependencyArrows.length})
            </Typography>
          </Box>
        )}
      </Box>
    </Box>
  );
};

export default GanttView;
