import React, { useState, useEffect } from 'react';
import {
  Box,
  Typography,
  Chip,
  TextField,
  Autocomplete,
  CircularProgress,
} from '@mui/material';
import { borderlessFieldSx } from '../theme/fieldStyles';
import apiClient from '../services/api';

interface Many2manyFieldProps {
  label: React.ReactNode;
  value: number[] | undefined;
  onChange: (value: number[]) => void;
  relation: string; // Related model name (e.g., "res.groups")
  readonly?: boolean;
  required?: boolean;
  displayField?: string; // Field to display (default: "name")
}

interface Option {
  id: number;
  name: string;
  [key: string]: any;
}

const Many2manyField: React.FC<Many2manyFieldProps> = ({
  label,
  value = [],
  onChange,
  relation,
  readonly = false,
  required = false,
  displayField = 'name',
}) => {
  const [options, setOptions] = useState<Option[]>([]);
  const [selectedOptions, setSelectedOptions] = useState<Option[]>([]);
  const [loading, setLoading] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');

  // Load selected records
  useEffect(() => {
    // Handle both array of IDs and Odoo command format
    let ids: number[] = [];
    if (Array.isArray(value)) {
      if (value.length > 0 && Array.isArray(value[0])) {
        // Odoo command format: [[6, 0, [1, 2, 3]]]
        const command = value[0];
        if (command[0] === 6 && Array.isArray(command[2])) {
          ids = command[2].map((id: any) => Number(id));
        }
      } else {
        // Simple array of IDs
        ids = value.map((id: any) => Number(id)).filter((id: number) => !isNaN(id) && id > 0);
      }
    }
    
    if (ids.length > 0) {
      loadSelectedRecords(ids);
    } else {
      setSelectedOptions([]);
    }
  }, [value, relation, displayField]);

  // Load options when searching
  useEffect(() => {
    if (searchQuery.length >= 2) {
      loadOptions(searchQuery);
    } else if (searchQuery.length === 0) {
      // Load initial options (first 20)
      loadOptions('');
    }
  }, [searchQuery, relation]);

  const loadSelectedRecords = async (ids: number[]) => {
    try {
      setLoading(true);
      // Use searchRead to fetch records by IDs
      const response = await apiClient.searchRead(relation, {
        domain: [['id', 'in', ids]],
        fields: ['id', displayField],
        limit: ids.length,
      });
      setSelectedOptions(response.records.map((r: any) => ({
        id: r.id,
        name: r[displayField] || String(r.id),
        ...r,
      })));
    } catch (error) {
      console.error('Failed to load selected records:', error);
      setSelectedOptions([]);
    } finally {
      setLoading(false);
    }
  };

  const loadOptions = async (query: string) => {
    try {
      setLoading(true);
      const domain: any[] = [];
      if (query) {
        domain.push([displayField, 'ilike', `%${query}%`]);
      }
      
      const response = await apiClient.searchRead(relation, {
        domain,
        fields: ['id', displayField],
        limit: 20,
      });

      const loadedOptions = response.records.map((r: any) => ({
        id: r.id,
        name: r[displayField] || String(r.id),
        ...r,
      }));

      // Merge with selected options to avoid duplicates
      const optionMap = new Map<number, Option>();
      selectedOptions.forEach(opt => optionMap.set(opt.id, opt));
      loadedOptions.forEach((opt: Option) => {
        if (!optionMap.has(opt.id)) {
          optionMap.set(opt.id, opt);
        }
      });

      setOptions(Array.from(optionMap.values()));
    } catch (error) {
      console.error('Failed to load options:', error);
    } finally {
      setLoading(false);
    }
  };

  const handleChange = (newValue: Option[]) => {
    setSelectedOptions(newValue);
    const ids = newValue.map(opt => opt.id);
    
    // Convert to Odoo-style command format: [[6, 0, [ids]]]
    const commands = [[6, 0, ids]];
    onChange(commands as any);
  };

  const handleDelete = (idToDelete: number) => {
    const newValue = selectedOptions.filter(opt => opt.id !== idToDelete);
    handleChange(newValue);
  };

  return (
    <Box sx={{ mt: 2, mb: 2 }}>
      <Typography variant="body2" fontWeight="medium" sx={{ mb: 1 }}>
        {label}
        {required && <span style={{ color: 'red' }}> *</span>}
      </Typography>

      {!readonly ? (
        <Autocomplete
          multiple
          options={options}
          getOptionLabel={(option) => option.name || String(option.id)}
          value={selectedOptions}
          onChange={(_, newValue) => handleChange(newValue)}
          onInputChange={(_, newInputValue) => setSearchQuery(newInputValue)}
          loading={loading}
          disabled={readonly}
          renderInput={(params) => (
            <TextField
              {...params}
              sx={borderlessFieldSx}
              placeholder={`Search ${relation}...`}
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
          renderTags={(value, getTagProps) =>
            value.map((option, index) => (
              <Chip
                {...getTagProps({ index })}
                key={option.id}
                label={option.name}
                onDelete={readonly ? undefined : () => handleDelete(option.id)}
              />
            ))
          }
          isOptionEqualToValue={(option, value) => option.id === value.id}
        />
      ) : (
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1, p: 1, border: '1px solid', borderColor: 'divider', borderRadius: 1 }}>
          {selectedOptions.length === 0 ? (
            <Typography variant="body2" color="text.secondary">
              No items selected
            </Typography>
          ) : (
            selectedOptions.map(option => (
              <Chip key={option.id} label={option.name} />
            ))
          )}
        </Box>
      )}
    </Box>
  );
};

export default Many2manyField;
