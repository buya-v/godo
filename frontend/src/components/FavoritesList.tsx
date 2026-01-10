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
  Star as StarIcon,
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
import apiClient, { Favorite } from '../services/api';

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
  'res.groups': '/groups',
  'res.company': '/companies',
};

interface FavoritesListProps {
  maxItems?: number;
  collapsible?: boolean;
  defaultExpanded?: boolean;
}

export const FavoritesList: React.FC<FavoritesListProps> = ({
  maxItems = 20,
  collapsible = true,
  defaultExpanded = false,
}) => {
  const [favorites, setFavorites] = useState<Favorite[]>([]);
  const [loading, setLoading] = useState(false);
  const [expanded, setExpanded] = useState(defaultExpanded);
  const navigate = useNavigate();

  const loadFavorites = useCallback(async () => {
    setLoading(true);
    try {
      const response = await apiClient.getFavorites({ limit: maxItems });
      setFavorites(response.favorites || []);
    } catch (error) {
      console.error('Failed to load favorites:', error);
      setFavorites([]);
    } finally {
      setLoading(false);
    }
  }, [maxItems]);

  useEffect(() => {
    loadFavorites();
  }, [loadFavorites]);

  const handleFavoriteClick = (favorite: Favorite) => {
    const route = modelRoutes[favorite.res_model];
    if (route) {
      navigate(`${route}/${favorite.res_id}/edit`);
    } else {
      // Fallback to dynamic model route
      const modelPath = favorite.res_model.replace(/\./g, '/');
      navigate(`/${modelPath}/${favorite.res_id}/edit`);
    }
  };

  const handleRemoveFavorite = async (e: React.MouseEvent, favorite: Favorite) => {
    e.stopPropagation();
    try {
      await apiClient.removeFavorite(favorite.res_model, favorite.res_id);
      setFavorites((prev) => prev.filter((f) => f.id !== favorite.id));
    } catch (error) {
      console.error('Failed to remove favorite:', error);
    }
  };

  const handleClearAll = async () => {
    // Remove all favorites one by one
    try {
      for (const favorite of favorites) {
        await apiClient.removeFavorite(favorite.res_model, favorite.res_id);
      }
      setFavorites([]);
    } catch (error) {
      console.error('Failed to clear favorites:', error);
    }
  };

  const formatTime = (dateStr: string) => {
    const date = new Date(dateStr);
    const now = new Date();
    const diffMs = now.getTime() - date.getTime();
    const diffMins = Math.floor(diffMs / 60000);
    const diffHours = Math.floor(diffMs / 3600000);
    const diffDays = Math.floor(diffMs / 86400000);

    if (diffMins < 1) return 'Just now';
    if (diffMins < 60) return `${diffMins}m ago`;
    if (diffHours < 24) return `${diffHours}h ago`;
    if (diffDays < 7) return `${diffDays}d ago`;
    return date.toLocaleDateString();
  };

  const getDisplayName = (favorite: Favorite) => {
    return favorite.res_name || `#${favorite.res_id}`;
  };

  function renderContent() {
    if (loading) {
      return (
        <Box sx={{ display: 'flex', justifyContent: 'center', p: 2 }}>
          <CircularProgress size={20} />
        </Box>
      );
    }

    if (favorites.length === 0) {
      return (
        <Box sx={{ p: 2, textAlign: 'center' }}>
          <Typography variant="body2" color="text.secondary">
            No favorites yet
          </Typography>
          <Typography variant="caption" color="text.secondary">
            Click the star icon on any record to add it here
          </Typography>
        </Box>
      );
    }

    return (
      <List dense disablePadding>
        {favorites.map((favorite) => (
          <ListItem
            key={favorite.id}
            disablePadding
            secondaryAction={
              <IconButton
                edge="end"
                size="small"
                onClick={(e) => handleRemoveFavorite(e, favorite)}
                sx={{ opacity: 0, '&:hover': { opacity: 1 } }}
              >
                <DeleteIcon fontSize="small" />
              </IconButton>
            }
            sx={{
              '&:hover .MuiIconButton-root': { opacity: 0.5 },
            }}
          >
            <ListItemButton onClick={() => handleFavoriteClick(favorite)} dense>
              <ListItemIcon sx={{ minWidth: 32 }}>
                {modelIcons[favorite.res_model] || <BusinessIcon fontSize="small" />}
              </ListItemIcon>
              <ListItemText
                primary={getDisplayName(favorite)}
                secondary={
                  <Box component="span" sx={{ display: 'flex', justifyContent: 'space-between' }}>
                    <Typography variant="caption" color="text.secondary">
                      {favorite.model_name || favorite.res_model}
                    </Typography>
                    <Typography variant="caption" color="text.secondary">
                      {formatTime(favorite.created_at)}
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

  if (!collapsible) {
    return (
      <Box>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', px: 2, py: 1 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <StarIcon fontSize="small" sx={{ color: 'warning.main' }} />
            <Typography variant="subtitle2">Favorites</Typography>
          </Box>
          {favorites.length > 0 && (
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

  return (
    <Box>
      <ListItemButton onClick={() => setExpanded(!expanded)} dense>
        <ListItemIcon sx={{ minWidth: 32 }}>
          <StarIcon fontSize="small" sx={{ color: favorites.length > 0 ? 'warning.main' : 'action.disabled' }} />
        </ListItemIcon>
        <ListItemText
          primary="Favorites"
          primaryTypographyProps={{ variant: 'body2' }}
        />
        {favorites.length > 0 && (
          <Typography variant="caption" color="text.secondary" sx={{ mr: 1 }}>
            {favorites.length}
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

export default FavoritesList;
