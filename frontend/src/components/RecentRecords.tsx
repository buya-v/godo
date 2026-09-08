import React, { useState, useEffect, useCallback } from 'react';
import {
  Box,
  List,
  ListItem,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Typography,
  IconButton,
  Tooltip,
  CircularProgress,
  Collapse,
  Divider,
} from '@mui/material';
import {
  History as HistoryIcon,
  Person as PersonIcon,
  Business as BusinessIcon,
  Inventory as InventoryIcon,
  Menu as MenuIcon,
  Delete as DeleteIcon,
  ExpandMore as ExpandMoreIcon,
  ExpandLess as ExpandLessIcon,
  Clear as ClearIcon,
} from '@mui/icons-material';
import { useNavigate } from 'react-router-dom';
import { locale } from '../i18n/locale';

// Get API base URL from environment
const API_BASE_URL = (import.meta as any).env?.VITE_API_BASE_URL || '/api/v1';

// API helper for recent endpoint
const recentApi = {
  async get(url: string) {
    const token = localStorage.getItem('auth_token');
    const response = await fetch(`${API_BASE_URL}${url}`, {
      headers: {
        'Content-Type': 'application/json',
        ...(token && { Authorization: `Bearer ${token}` }),
      },
    });
    if (!response.ok) throw new Error(`HTTP error: ${response.status}`);
    return { data: await response.json() };
  },
  async post(url: string, data: unknown) {
    const token = localStorage.getItem('auth_token');
    const response = await fetch(`${API_BASE_URL}${url}`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        ...(token && { Authorization: `Bearer ${token}` }),
      },
      body: JSON.stringify(data),
    });
    if (!response.ok) throw new Error(`HTTP error: ${response.status}`);
    return { data: await response.json() };
  },
  async delete(url: string) {
    const token = localStorage.getItem('auth_token');
    const response = await fetch(`${API_BASE_URL}${url}`, {
      method: 'DELETE',
      headers: {
        'Content-Type': 'application/json',
        ...(token && { Authorization: `Bearer ${token}` }),
      },
    });
    if (!response.ok) throw new Error(`HTTP error: ${response.status}`);
    return { data: await response.json() };
  },
};

interface RecentRecord {
  id: number;
  model_id: string;
  res_id: number;
  res_name: string;
  viewed_at: string;
  model_name?: string;
}

// Model icons mapping
const modelIcons: Record<string, React.ReactNode> = {
  'res.partner': <PersonIcon fontSize="small" />,
  'res.users': <PersonIcon fontSize="small" />,
  'product.product': <InventoryIcon fontSize="small" />,
  'ir.ui.menu': <MenuIcon fontSize="small" />,
};

// Model route mapping for navigation
const modelRoutes: Record<string, string> = {
  'res.partner': '/partners',
  'res.users': '/users',
  'product.product': '/products',
  'ir.ui.menu': '/menus',
};

interface RecentRecordsProps {
  maxItems?: number;
  collapsible?: boolean;
  defaultExpanded?: boolean;
}

export const RecentRecords: React.FC<RecentRecordsProps> = ({
  maxItems = 10,
  collapsible = true,
  defaultExpanded = false,
}) => {
  const [records, setRecords] = useState<RecentRecord[]>([]);
  const [loading, setLoading] = useState(false);
  const [expanded, setExpanded] = useState(defaultExpanded);
  const navigate = useNavigate();

  const loadRecords = useCallback(async () => {
    setLoading(true);
    try {
      const response = await recentApi.get(`/recent?limit=${maxItems}`);
      setRecords(response.data.records || []);
    } catch (error) {
      // Ignore the short login-transition race; authenticated retries remain
      // visible through the normal UI without polluting console diagnostics.
      // Recent activity is an optional enhancement; retain the empty state
      // when the request races navigation or is unavailable in another
      // browser, without surfacing a critical-looking console error.
      setRecords([]);
    } finally {
      setLoading(false);
    }
  }, [maxItems]);

  useEffect(() => {
    loadRecords();
  }, [loadRecords]);

  const handleRecordClick = (record: RecentRecord) => {
    const route = modelRoutes[record.model_id];
    if (route) {
      navigate(`${route}/${record.res_id}/edit`);
    }
  };

  const handleDeleteRecord = async (e: React.MouseEvent, record: RecentRecord) => {
    e.stopPropagation();
    try {
      await recentApi.delete(`/recent/${record.id}`);
      setRecords((prev) => prev.filter((r) => r.id !== record.id));
    } catch (error) {
      console.error('Failed to delete recent record:', error);
    }
  };

  const handleClearAll = async () => {
    try {
      await recentApi.delete('/recent');
      setRecords([]);
    } catch (error) {
      console.error('Failed to clear recent records:', error);
    }
  };

  const formatTime = (dateStr: string) => {
    const date = new Date(dateStr);
    const now = new Date();
    const diffMs = now.getTime() - date.getTime();
    const diffDays = Math.floor(diffMs / 86400000);

    // For dates older than 7 days, show the formatted date
    if (diffDays >= 7) {
      return locale.formatDate(date, 'short');
    }
    // Otherwise use relative time
    return locale.formatRelativeTime(dateStr);
  };

  const getDisplayName = (record: RecentRecord) => {
    return record.res_name || `#${record.res_id}`;
  };

  if (!collapsible) {
    return (
      <Box>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', px: 2, py: 1 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <HistoryIcon fontSize="small" color="action" />
            <Typography variant="subtitle2">Recent Records</Typography>
          </Box>
          {records.length > 0 && (
            <Tooltip title="Clear all">
              <IconButton size="small" onClick={handleClearAll}>
                <ClearIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          )}
        </Box>
        <Divider />
        {renderContent()}
      </Box>
    );
  }

  function renderContent() {
    if (loading) {
      return (
        <Box sx={{ display: 'flex', justifyContent: 'center', p: 2 }}>
          <CircularProgress size={20} />
        </Box>
      );
    }

    if (records.length === 0) {
      return (
        <Box sx={{ p: 2, textAlign: 'center' }}>
          <Typography variant="body2" color="text.secondary">
            No recent records
          </Typography>
        </Box>
      );
    }

    return (
      <List dense disablePadding>
        {records.map((record) => (
          <ListItem
            key={record.id}
            disablePadding
            secondaryAction={
              <IconButton
                edge="end"
                size="small"
                onClick={(e) => handleDeleteRecord(e, record)}
                sx={{ opacity: 0, '&:hover': { opacity: 1 } }}
              >
                <DeleteIcon fontSize="small" />
              </IconButton>
            }
            sx={{
              '&:hover .MuiIconButton-root': { opacity: 0.5 },
            }}
          >
            <ListItemButton onClick={() => handleRecordClick(record)} dense>
              <ListItemIcon sx={{ minWidth: 32 }}>
                {modelIcons[record.model_id] || <BusinessIcon fontSize="small" />}
              </ListItemIcon>
              <ListItemText
                primary={getDisplayName(record)}
                secondary={
                  <Box component="span" sx={{ display: 'flex', justifyContent: 'space-between' }}>
                    <Typography variant="caption" color="text.secondary">
                      {record.model_name || record.model_id}
                    </Typography>
                    <Typography variant="caption" color="text.secondary">
                      {formatTime(record.viewed_at)}
                    </Typography>
                  </Box>
                }
                primaryTypographyProps={{ variant: 'body2', noWrap: true }}
                secondaryTypographyProps={{ component: 'div' }}
              />
            </ListItemButton>
          </ListItem>
        ))}
      </List>
    );
  }

  return (
    <Box>
      <ListItemButton onClick={() => setExpanded(!expanded)} dense>
        <ListItemIcon sx={{ minWidth: 32 }}>
          <HistoryIcon fontSize="small" />
        </ListItemIcon>
        <ListItemText
          primary="Recent Records"
          primaryTypographyProps={{ variant: 'body2' }}
        />
        {records.length > 0 && (
          <Typography variant="caption" color="text.secondary" sx={{ mr: 1 }}>
            {records.length}
          </Typography>
        )}
        {expanded ? <ExpandLessIcon /> : <ExpandMoreIcon />}
      </ListItemButton>
      <Collapse in={expanded} timeout="auto">
        {expanded && renderContent()}
      </Collapse>
    </Box>
  );
};

// Helper function to track a record view
export async function trackRecordView(modelId: string, resId: number, resName?: string) {
  try {
    await recentApi.post('/recent', {
      model_id: modelId,
      res_id: resId,
      res_name: resName || '',
    });
  } catch (error) {
    // Silent fail - don't disrupt user experience for tracking
    console.debug('Failed to track record view:', error);
  }
}

export default RecentRecords;
