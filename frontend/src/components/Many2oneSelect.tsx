import React, { useState, useEffect, useCallback } from 'react';
import {
  Box,
  IconButton,
  Tooltip,
  CircularProgress,
  TextField,
  Autocomplete,
} from '@mui/material';
import { borderlessFieldSx } from '../theme/fieldStyles';
import { Add, OpenInNew, Refresh } from '@mui/icons-material';
import { useNavigate } from 'react-router-dom';
import apiClient from '../services/api';
import QuickCreateDialog, { QuickCreateField } from './QuickCreateDialog';

export interface Many2oneSelectProps {
  label: React.ReactNode;
  value: number | null;
  onChange: (value: number | null) => void;
  model: string; // Related model (e.g., 'res.partner')
  domain?: any[]; // Optional domain filter
  required?: boolean;
  disabled?: boolean;
  error?: boolean;
  helperText?: string;
  displayField?: string; // Field to display (default: 'name')
  // Quick create options
  enableQuickCreate?: boolean;
  quickCreateFields?: QuickCreateField[];
  // Link to related record
  enableOpenRecord?: boolean;
}

interface Option {
  id: number;
  name: string;
}

// Keep the default domain referentially stable; an inline `[]` default causes
// the option-loading callback/effect to fire on every parent render.
const EMPTY_DOMAIN: any[] = [];

const Many2oneSelect: React.FC<Many2oneSelectProps> = ({
  label,
  value,
  onChange,
  model,
  domain = EMPTY_DOMAIN,
  required = false,
  disabled = false,
  error = false,
  helperText,
  displayField = 'name',
  enableQuickCreate = true,
  quickCreateFields,
  enableOpenRecord = true,
}) => {
  const navigate = useNavigate();
  const [options, setOptions] = useState<Option[]>([]);
  const [loading, setLoading] = useState(false);
  const [quickCreateOpen, setQuickCreateOpen] = useState(false);
  const [inputValue, setInputValue] = useState('');

  // Load options
  const loadOptions = useCallback(async (searchTerm?: string) => {
    setLoading(true);
    try {
      const searchDomain = [...domain];
      if (searchTerm) {
        searchDomain.push([displayField, 'ilike', `%${searchTerm}%`]);
      }

      const response = await apiClient.searchRead<{ id: number; [key: string]: any }>(model, {
        domain: searchDomain,
        fields: ['id', displayField],
        limit: 50,
        order: displayField,
      });

      setOptions(response.records.map(r => ({
        id: r.id,
        name: String(r[displayField] || r.id),
      })));
    } catch (err) {
      console.error('Failed to load options:', err);
      setOptions([]);
    } finally {
      setLoading(false);
    }
  }, [model, domain, displayField]);

  // Load initial options and when value changes
  useEffect(() => {
    loadOptions();
  }, [loadOptions]);

  // Find current value's display name
  const selectedOption = options.find(o => o.id === value);

  // Handle quick create success
  const handleCreated = (id: number, displayName: string) => {
    // Add the new option to the list
    setOptions(prev => [...prev, { id, name: displayName }]);
    // Select the new option
    onChange(id);
  };

  // Handle open related record
  const handleOpenRecord = () => {
    if (value) {
      // Convert model to URL path (e.g., 'res.partner' -> '/res/partner/1/edit')
      const path = `/${model.replace(/\./g, '/')}/${value}/edit`;
      navigate(path);
    }
  };

  return (
    <Box sx={{ display: 'flex', alignItems: 'flex-start', gap: 0.5 }}>
      <Autocomplete
        sx={{ flex: 1 }}
        value={selectedOption || null}
        onChange={(_, newValue) => {
          onChange(newValue?.id || null);
        }}
        inputValue={inputValue}
        onInputChange={(_, newInputValue, reason) => {
          setInputValue(newInputValue);
          if (reason === 'input') {
            // Debounced search could be added here
            loadOptions(newInputValue);
          }
        }}
        options={options}
        getOptionLabel={(option) => option.name}
        isOptionEqualToValue={(option, val) => option.id === val.id}
        loading={loading}
        disabled={disabled}
        renderInput={(params) => (
          <TextField
            {...params}
            sx={borderlessFieldSx}
            label={label}
            required={required}
            error={error}
            helperText={helperText}
            size="small"
            InputProps={{
              ...params.InputProps,
              endAdornment: (
                <>
                  {loading ? <CircularProgress color="inherit" size={20} /> : null}
                  {params.InputProps.endAdornment}
                </>
              ),
            }}
          />
        )}
        renderOption={(props, option) => (
          <li {...props} key={option.id}>
            {option.name}
          </li>
        )}
        noOptionsText={
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            No options found
            {enableQuickCreate && (
              <IconButton
                size="small"
                onClick={(e) => {
                  e.stopPropagation();
                  setQuickCreateOpen(true);
                }}
              >
                <Add fontSize="small" />
              </IconButton>
            )}
          </Box>
        }
      />

      {/* Action buttons */}
      <Box sx={{ display: 'flex', pt: 0.5 }}>
        {enableQuickCreate && (
          <Tooltip title="Create new">
            <span>
              <IconButton
                size="small"
                aria-label="Create new"
                onClick={() => setQuickCreateOpen(true)}
                disabled={disabled}
              >
                <Add fontSize="small" />
              </IconButton>
            </span>
          </Tooltip>
        )}
        {enableOpenRecord && value && (
          <Tooltip title="Open record">
            <span>
              <IconButton
                size="small"
                aria-label="Open record"
                onClick={handleOpenRecord}
                disabled={disabled}
              >
                <OpenInNew fontSize="small" />
              </IconButton>
            </span>
          </Tooltip>
        )}
        <Tooltip title="Refresh options">
          <span>
            <IconButton
              size="small"
              aria-label="Refresh options"
              onClick={() => loadOptions()}
              disabled={disabled || loading}
            >
              <Refresh fontSize="small" />
            </IconButton>
          </span>
        </Tooltip>
      </Box>

      {/* Quick Create Dialog */}
      <QuickCreateDialog
        open={quickCreateOpen}
        onClose={() => setQuickCreateOpen(false)}
        onCreated={handleCreated}
        model={model}
        fields={quickCreateFields}
      />
    </Box>
  );
};

export default Many2oneSelect;
