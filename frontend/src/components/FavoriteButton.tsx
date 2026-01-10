import React, { useState, useEffect, useCallback } from 'react';
import { IconButton, Tooltip, CircularProgress } from '@mui/material';
import { Star, StarBorder } from '@mui/icons-material';
import apiClient from '../services/api';

interface FavoriteButtonProps {
  model: string;
  recordId: number;
  size?: 'small' | 'medium' | 'large';
  initialFavorite?: boolean;
  onToggle?: (isFavorite: boolean) => void;
}

const FavoriteButton: React.FC<FavoriteButtonProps> = ({
  model,
  recordId,
  size = 'small',
  initialFavorite,
  onToggle,
}) => {
  const [isFavorite, setIsFavorite] = useState<boolean>(initialFavorite ?? false);
  const [loading, setLoading] = useState<boolean>(initialFavorite === undefined);

  // Check favorite status on mount if not provided
  useEffect(() => {
    if (initialFavorite !== undefined) {
      setIsFavorite(initialFavorite);
      return;
    }

    const checkStatus = async () => {
      try {
        const response = await apiClient.checkFavorite(model, recordId);
        setIsFavorite(response.is_favorite);
      } catch (err) {
        console.error('Failed to check favorite status:', err);
      } finally {
        setLoading(false);
      }
    };

    checkStatus();
  }, [model, recordId, initialFavorite]);

  const handleToggle = useCallback(async (e: React.MouseEvent) => {
    e.stopPropagation(); // Prevent row click events in list view
    e.preventDefault();

    setLoading(true);
    try {
      if (isFavorite) {
        await apiClient.removeFavorite(model, recordId);
        setIsFavorite(false);
        onToggle?.(false);
      } else {
        await apiClient.addFavorite(model, recordId);
        setIsFavorite(true);
        onToggle?.(true);
      }
    } catch (err) {
      console.error('Failed to toggle favorite:', err);
    } finally {
      setLoading(false);
    }
  }, [model, recordId, isFavorite, onToggle]);

  if (loading) {
    return (
      <IconButton size={size} disabled>
        <CircularProgress size={size === 'small' ? 16 : size === 'medium' ? 20 : 24} />
      </IconButton>
    );
  }

  return (
    <Tooltip title={isFavorite ? 'Remove from favorites' : 'Add to favorites'}>
      <IconButton
        size={size}
        onClick={handleToggle}
        sx={{
          color: isFavorite ? 'warning.main' : 'action.disabled',
          '&:hover': {
            color: isFavorite ? 'warning.dark' : 'warning.light',
          },
        }}
      >
        {isFavorite ? <Star /> : <StarBorder />}
      </IconButton>
    </Tooltip>
  );
};

export default FavoriteButton;
