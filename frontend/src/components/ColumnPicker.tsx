import React, { useState, useEffect } from 'react';
import {
  Button,
  Menu,
  MenuItem,
  Checkbox,
  ListItemText,
  Divider,
  Box,
  CircularProgress,
  Typography,
} from '@mui/material';
import { ViewColumn } from '@mui/icons-material';
import apiClient, { ViewField } from '../services/api';

interface ColumnPickerProps {
  model: string;
  viewType?: string;
  fields: ViewField[];
  onColumnsChange: (visibleFields: string[]) => void;
  disabled?: boolean;
}

const ColumnPicker: React.FC<ColumnPickerProps> = ({
  model,
  viewType = 'list',
  fields,
  onColumnsChange,
  disabled = false,
}) => {
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [saving, setSaving] = useState(false);
  const [localVisibility, setLocalVisibility] = useState<Record<string, boolean>>({});
  const [hasChanges, setHasChanges] = useState(false);

  // Initialize local visibility from fields
  useEffect(() => {
    const visibility: Record<string, boolean> = {};
    fields.forEach(field => {
      if (field.optional !== null && field.optional !== undefined) {
        visibility[field.name] = field.visible;
      }
    });
    setLocalVisibility(visibility);
    setHasChanges(false);
  }, [fields]);

  const optionalFields = fields.filter(f => f.optional !== null && f.optional !== undefined);
  const hasOptionalFields = optionalFields.length > 0;

  const handleOpen = (event: React.MouseEvent<HTMLElement>) => {
    setAnchorEl(event.currentTarget);
  };

  const handleClose = () => {
    setAnchorEl(null);
  };

  const handleToggle = (fieldName: string) => {
    setLocalVisibility(prev => {
      const newVisibility = {
        ...prev,
        [fieldName]: !prev[fieldName],
      };
      setHasChanges(true);
      return newVisibility;
    });
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      // Collect all visible optional fields
      const visibleFields = Object.entries(localVisibility)
        .filter(([_, isVisible]) => isVisible)
        .map(([fieldName]) => fieldName);

      await apiClient.saveViewPreferences(model, viewType, visibleFields);
      onColumnsChange(visibleFields);
      setHasChanges(false);
      handleClose();
    } catch (error) {
      console.error('Failed to save column preferences:', error);
    } finally {
      setSaving(false);
    }
  };

  const handleReset = async () => {
    setSaving(true);
    try {
      await apiClient.resetViewPreferences(model, viewType);
      // Reset to defaults based on optional attribute
      const visibility: Record<string, boolean> = {};
      optionalFields.forEach(field => {
        visibility[field.name] = field.optional === 'show';
      });
      setLocalVisibility(visibility);

      // Notify parent of the change
      const visibleFields = Object.entries(visibility)
        .filter(([_, isVisible]) => isVisible)
        .map(([fieldName]) => fieldName);
      onColumnsChange(visibleFields);
      setHasChanges(false);
    } catch (error) {
      console.error('Failed to reset column preferences:', error);
    } finally {
      setSaving(false);
    }
  };

  if (!hasOptionalFields) {
    return null;
  }

  return (
    <>
      <Button
        variant="outlined"
        size="small"
        startIcon={<ViewColumn />}
        onClick={handleOpen}
        disabled={disabled || saving}
        sx={{ minWidth: { xs: 'auto', sm: 100 } }}
      >
        <Box component="span" sx={{ display: { xs: 'none', sm: 'inline' } }}>
          Columns
        </Box>
      </Button>
      <Menu
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={handleClose}
        PaperProps={{
          sx: { minWidth: 220, maxHeight: 400 },
        }}
      >
        <Box sx={{ px: 2, py: 1 }}>
          <Typography variant="subtitle2" color="text.secondary">
            Optional Columns
          </Typography>
        </Box>
        <Divider />
        {optionalFields.map((field) => (
          <MenuItem
            key={field.name}
            onClick={() => handleToggle(field.name)}
            dense
          >
            <Checkbox
              checked={localVisibility[field.name] ?? false}
              disableRipple
              size="small"
            />
            <ListItemText primary={field.label || field.name} />
          </MenuItem>
        ))}
        <Divider />
        <Box sx={{ display: 'flex', gap: 1, p: 1, justifyContent: 'flex-end' }}>
          <Button
            size="small"
            onClick={handleReset}
            disabled={saving}
          >
            Reset
          </Button>
          <Button
            size="small"
            variant="contained"
            onClick={handleSave}
            disabled={saving || !hasChanges}
            startIcon={saving ? <CircularProgress size={16} /> : null}
          >
            Save
          </Button>
        </Box>
      </Menu>
    </>
  );
};

export default ColumnPicker;
