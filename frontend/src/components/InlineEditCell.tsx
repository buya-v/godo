import React, { useState, useEffect, useRef, useCallback } from 'react';
import {
  TextField,
  Select,
  MenuItem,
  Checkbox,
  Box,
  IconButton,
  CircularProgress,
  ClickAwayListener,
  Tooltip,
  FormControl,
} from '@mui/material';
import { Check, Close, Edit } from '@mui/icons-material';
import { locale } from '../i18n/locale';

export interface InlineEditCellProps {
  value: any;
  field: string;
  type: string; // char, integer, float, boolean, selection, date, datetime, many2one, text
  options?: Array<{ value: any; label: string }>; // For selection fields
  readonly?: boolean;
  required?: boolean;
  onSave: (field: string, value: any) => Promise<void>;
  formatDisplay?: (value: any) => React.ReactNode;
  align?: 'left' | 'center' | 'right';
}

const InlineEditCell: React.FC<InlineEditCellProps> = ({
  value,
  field,
  type,
  options = [],
  readonly = false,
  required = false,
  onSave,
  formatDisplay,
  align = 'left',
}) => {
  const [isEditing, setIsEditing] = useState(false);
  const [editValue, setEditValue] = useState<any>(value);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  // Update editValue when value prop changes
  useEffect(() => {
    setEditValue(value);
  }, [value]);

  // Focus input when entering edit mode
  useEffect(() => {
    if (isEditing && inputRef.current) {
      inputRef.current.focus();
      // Select all text for text inputs
      if (type === 'char' || type === 'text' || type === 'integer' || type === 'float') {
        inputRef.current.select();
      }
    }
  }, [isEditing, type]);

  const handleStartEdit = useCallback(() => {
    if (readonly) return;
    setIsEditing(true);
    setEditValue(value);
    setError(null);
  }, [readonly, value]);

  const handleCancel = useCallback(() => {
    setIsEditing(false);
    setEditValue(value);
    setError(null);
  }, [value]);

  const handleSave = useCallback(async () => {
    // Validate required fields
    if (required && (editValue === null || editValue === undefined || editValue === '')) {
      setError('This field is required');
      return;
    }

    // Don't save if value hasn't changed
    if (editValue === value) {
      setIsEditing(false);
      return;
    }

    setSaving(true);
    setError(null);

    try {
      await onSave(field, editValue);
      setIsEditing(false);
    } catch (err: any) {
      setError(err.message || 'Failed to save');
    } finally {
      setSaving(false);
    }
  }, [editValue, value, field, required, onSave]);

  const handleKeyDown = useCallback((e: React.KeyboardEvent) => {
    if (e.key === 'Enter' && type !== 'text') {
      e.preventDefault();
      handleSave();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      handleCancel();
    }
  }, [type, handleSave, handleCancel]);

  // Handle boolean toggle immediately
  const handleBooleanToggle = useCallback(async () => {
    if (readonly || saving) return;

    setSaving(true);
    setError(null);

    try {
      await onSave(field, !value);
    } catch (err: any) {
      setError(err.message || 'Failed to save');
    } finally {
      setSaving(false);
    }
  }, [readonly, saving, value, field, onSave]);

  // Render display value
  const renderDisplayValue = () => {
    if (formatDisplay) {
      return formatDisplay(value);
    }

    if (value === null || value === undefined) {
      return <span style={{ color: '#999' }}>-</span>;
    }

    switch (type) {
      case 'boolean':
        return (
          <Checkbox
            checked={!!value}
            onChange={handleBooleanToggle}
            disabled={readonly || saving}
            size="small"
            sx={{ p: 0 }}
          />
        );
      case 'selection':
        {
          const option = options.find(o => o.value === value);
          return option?.label || value;
        }
      case 'date':
        return value ? locale.formatDate(value, 'short') : '-';
      case 'datetime':
        return value ? locale.formatDateTime(value, 'medium') : '-';
      case 'many2one':
        // Many2one values are typically [id, name] tuples
        if (Array.isArray(value)) {
          return value[1] || '-';
        }
        return value || '-';
      default:
        return String(value);
    }
  };

  // Render edit input based on type
  const renderEditInput = () => {
    const commonProps = {
      size: 'small' as const,
      fullWidth: true,
      error: !!error,
      disabled: saving,
      onKeyDown: handleKeyDown,
    };

    switch (type) {
      case 'boolean':
        // Boolean is handled inline, no edit mode needed
        return null;

      case 'selection':
        return (
          <FormControl fullWidth size="small">
            <Select
              value={editValue ?? ''}
              onChange={(e) => setEditValue(e.target.value)}
              {...commonProps}
              autoFocus
            >
              {!required && (
                <MenuItem value="">
                  <em>None</em>
                </MenuItem>
              )}
              {options.map((option) => (
                <MenuItem key={option.value} value={option.value}>
                  {option.label}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
        );

      case 'integer':
        return (
          <TextField
            {...commonProps}
            inputRef={inputRef}
            type="number"
            value={editValue ?? ''}
            onChange={(e) => setEditValue(e.target.value ? parseInt(e.target.value, 10) : null)}
            inputProps={{ step: 1 }}
          />
        );

      case 'float':
        return (
          <TextField
            {...commonProps}
            inputRef={inputRef}
            type="number"
            value={editValue ?? ''}
            onChange={(e) => setEditValue(e.target.value ? parseFloat(e.target.value) : null)}
            inputProps={{ step: 0.01 }}
          />
        );

      case 'date':
        return (
          <TextField
            {...commonProps}
            inputRef={inputRef}
            type="date"
            value={editValue ? editValue.split('T')[0] : ''}
            onChange={(e) => setEditValue(e.target.value || null)}
            InputLabelProps={{ shrink: true }}
          />
        );

      case 'datetime':
        return (
          <TextField
            {...commonProps}
            inputRef={inputRef}
            type="datetime-local"
            value={editValue ? editValue.slice(0, 16) : ''}
            onChange={(e) => setEditValue(e.target.value ? new Date(e.target.value).toISOString() : null)}
            InputLabelProps={{ shrink: true }}
          />
        );

      case 'text':
        return (
          <TextField
            {...commonProps}
            inputRef={inputRef}
            multiline
            rows={2}
            value={editValue ?? ''}
            onChange={(e) => setEditValue(e.target.value)}
          />
        );

      case 'char':
      default:
        return (
          <TextField
            {...commonProps}
            inputRef={inputRef}
            value={editValue ?? ''}
            onChange={(e) => setEditValue(e.target.value)}
          />
        );
    }
  };

  // Boolean fields are always inline (no edit mode)
  if (type === 'boolean') {
    return (
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: align }}>
        {saving ? (
          <CircularProgress size={20} />
        ) : (
          <Checkbox
            checked={!!value}
            onChange={handleBooleanToggle}
            disabled={readonly}
            size="small"
            sx={{ p: 0 }}
          />
        )}
      </Box>
    );
  }

  // Readonly cells just display the value
  if (readonly) {
    return (
      <Box sx={{ textAlign: align }}>
        {renderDisplayValue()}
      </Box>
    );
  }

  // Editing mode
  if (isEditing) {
    return (
      <ClickAwayListener onClickAway={handleCancel}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, minWidth: 150 }}>
          {renderEditInput()}
          <Box sx={{ display: 'flex', flexDirection: 'column' }}>
            <IconButton
              size="small"
              onClick={handleSave}
              disabled={saving}
              color="primary"
              sx={{ p: 0.25 }}
            >
              {saving ? <CircularProgress size={16} /> : <Check fontSize="small" />}
            </IconButton>
            <IconButton
              size="small"
              onClick={handleCancel}
              disabled={saving}
              sx={{ p: 0.25 }}
            >
              <Close fontSize="small" />
            </IconButton>
          </Box>
        </Box>
      </ClickAwayListener>
    );
  }

  // Display mode with edit trigger
  return (
    <Tooltip title="Click to edit" placement="top" enterDelay={500}>
      <Box
        onClick={handleStartEdit}
        sx={{
          cursor: 'pointer',
          textAlign: align,
          minHeight: 24,
          display: 'flex',
          alignItems: 'center',
          justifyContent: align === 'right' ? 'flex-end' : align === 'center' ? 'center' : 'flex-start',
          '&:hover': {
            backgroundColor: 'action.hover',
            borderRadius: 1,
          },
          '&:hover .edit-icon': {
            opacity: 1,
          },
          px: 0.5,
          py: 0.25,
          mx: -0.5,
          my: -0.25,
        }}
      >
        <span style={{ flex: 1 }}>{renderDisplayValue()}</span>
        <Edit
          className="edit-icon"
          fontSize="small"
          sx={{
            opacity: 0,
            ml: 0.5,
            fontSize: 14,
            color: 'action.active',
            transition: 'opacity 0.2s',
          }}
        />
      </Box>
    </Tooltip>
  );
};

export default InlineEditCell;
