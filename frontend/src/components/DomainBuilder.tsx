import React, { useState, useEffect } from 'react';
import {
  Box,
  TextField,
  Button,
  Paper,
  Typography,
  IconButton,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  Chip,
  Accordion,
  AccordionSummary,
  AccordionDetails,
} from '@mui/material';
import {
  Add as AddIcon,
  Delete as DeleteIcon,
  ExpandMore as ExpandMoreIcon,
} from '@mui/icons-material';
import type { Domain, DomainLogicalOperator, DomainCondition as ApiDomainCondition } from '../types';

interface DomainCondition {
  field: string;
  operator: string;
  value: string;
}

interface DomainBuilderProps {
  value: string;
  onChange: (domain: string) => void;
  fields?: string[]; // Optional list of field names for the selected model
}

const operators = [
  { value: '=', label: 'Equal (=)' },
  { value: '!=', label: 'Not Equal (!=)' },
  { value: '>', label: 'Greater Than (>)' },
  { value: '>=', label: 'Greater or Equal (>=)' },
  { value: '<', label: 'Less Than (<)' },
  { value: '<=', label: 'Less or Equal (<=)' },
  { value: 'like', label: 'Like' },
  { value: 'ilike', label: 'Case-insensitive Like' },
  { value: 'in', label: 'In' },
  { value: 'not in', label: 'Not In' },
];

const DomainBuilder: React.FC<DomainBuilderProps> = ({ value, onChange, fields = [] }) => {
  const [conditions, setConditions] = useState<DomainCondition[]>([]);
  const [logicalOp, setLogicalOp] = useState<'&' | '|'>('&');
  const [textMode, setTextMode] = useState(false);
  const [textValue, setTextValue] = useState(value);

  // Parse domain from JSON string
  useEffect(() => {
    try {
      const domain = JSON.parse(value || '[]');
      if (Array.isArray(domain) && domain.length > 0) {
        // Check if it's a simple condition list or has logical operators
        const hasLogicalOps = domain.some((item) => item === '&' || item === '|');
        
        if (hasLogicalOps) {
          // Extract logical operator (first one found)
          const firstOp = domain.find((item) => item === '&' || item === '|');
          if (firstOp) {
            setLogicalOp(firstOp as '&' | '|');
          }
          
          // Extract conditions (skip logical operators)
          const parsedConditions: DomainCondition[] = [];
          for (let i = 0; i < domain.length; i++) {
            const item = domain[i];
            if (item === '&' || item === '|') {
              continue;
            }
            if (Array.isArray(item) && item.length >= 3) {
              parsedConditions.push({
                field: String(item[0] || ''),
                operator: String(item[1] || '='),
                value: String(item[2] || ''),
              });
            }
          }
          setConditions(parsedConditions);
        } else {
          // Simple condition list
          const parsedConditions: DomainCondition[] = [];
          for (const item of domain) {
            if (Array.isArray(item) && item.length >= 3) {
              parsedConditions.push({
                field: String(item[0] || ''),
                operator: String(item[1] || '='),
                value: String(item[2] || ''),
              });
            }
          }
          setConditions(parsedConditions);
        }
      } else {
        setConditions([]);
      }
    } catch (e) {
      // Invalid JSON, keep current conditions
      console.error('Failed to parse domain:', e);
    }
  }, [value]);

  // Update text value when conditions change. The reference writes operators in
  // prefix notation, so the n - 1 operators go first and the conditions follow.
  useEffect(() => {
    if (!textMode && conditions.length > 0) {
      const operators: DomainLogicalOperator[] = [];
      for (let i = 1; i < conditions.length; i += 1) {
        operators.push(logicalOp);
      }
      const leaves: ApiDomainCondition[] = conditions.map((condition) => [
        condition.field,
        condition.operator as ApiDomainCondition[1],
        condition.value,
      ]);
      const domain: Domain = [...operators, ...leaves];

      const domainStr = JSON.stringify(domain);
      setTextValue(domainStr);
      onChange(domainStr);
    }
  }, [conditions, logicalOp, textMode, onChange]);

  const handleAddCondition = () => {
    setConditions([
      ...conditions,
      { field: fields[0] || '', operator: '=', value: '' },
    ]);
  };

  const handleRemoveCondition = (index: number) => {
    setConditions(conditions.filter((_, i) => i !== index));
  };

  const handleConditionChange = (index: number, field: keyof DomainCondition, newValue: string) => {
    const updated = [...conditions];
    updated[index] = { ...updated[index], [field]: newValue };
    setConditions(updated);
  };

  const handleTextChange = (newText: string) => {
    setTextValue(newText);
    try {
      // Validate JSON
      JSON.parse(newText);
      onChange(newText);
    } catch (e) {
      // Invalid JSON, but allow editing
    }
  };

  return (
    <Box>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Typography variant="subtitle2">Domain Expression</Typography>
        <Button
          size="small"
          onClick={() => setTextMode(!textMode)}
          variant="outlined"
        >
          {textMode ? 'Visual Mode' : 'Text Mode'}
        </Button>
      </Box>

      {textMode ? (
        <TextField
          fullWidth
          multiline
          rows={4}
          value={textValue}
          onChange={(e) => handleTextChange(e.target.value)}
          placeholder='[["field", "=", "value"]]'
          sx={{ fontFamily: 'monospace' }}
          helperText="Enter domain as JSON array. Example: [['name', '=', 'test']] or [['|', ['field1', '=', 'val1'], ['field2', '=', 'val2']]]"
        />
      ) : (
        <Paper variant="outlined" sx={{ p: 2 }}>
          {conditions.length === 0 ? (
            <Box sx={{ textAlign: 'center', py: 2 }}>
              <Typography variant="body2" color="text.secondary">
                No conditions. Click "Add Condition" to start building the domain.
              </Typography>
            </Box>
          ) : (
            <>
              {conditions.length > 1 && (
                <Box sx={{ mb: 2 }}>
                  <FormControl size="small" sx={{ minWidth: 120 }}>
                    <InputLabel>Logical Operator</InputLabel>
                    <Select
                      value={logicalOp}
                      onChange={(e) => setLogicalOp(e.target.value as '&' | '|')}
                      label="Logical Operator"
                    >
                      <MenuItem value="&">AND (&)</MenuItem>
                      <MenuItem value="|">OR (|)</MenuItem>
                    </Select>
                  </FormControl>
                  <Typography variant="caption" sx={{ ml: 2, color: 'text.secondary' }}>
                    {logicalOp === '&' ? 'All conditions must be true' : 'At least one condition must be true'}
                  </Typography>
                </Box>
              )}

              {conditions.map((condition, index) => (
                <Box
                  key={index}
                  sx={{
                    display: 'flex',
                    gap: 1,
                    alignItems: 'flex-start',
                    mb: 2,
                    p: 1,
                    border: '1px solid',
                    borderColor: 'divider',
                    borderRadius: 1,
                  }}
                >
                  {index > 0 && (
                    <Chip
                      label={logicalOp === '&' ? 'AND' : 'OR'}
                      size="small"
                      sx={{ alignSelf: 'center' }}
                    />
                  )}
                  <FormControl size="small" sx={{ minWidth: 150, flex: 1 }}>
                    <InputLabel>Field</InputLabel>
                    <Select
                      value={condition.field}
                      onChange={(e) => handleConditionChange(index, 'field', e.target.value)}
                      label="Field"
                    >
                      {fields.length > 0 ? (
                        fields.map((field) => (
                          <MenuItem key={field} value={field}>
                            {field}
                          </MenuItem>
                        ))
                      ) : (
                        <MenuItem value={condition.field}>{condition.field || 'Enter field name'}</MenuItem>
                      )}
                    </Select>
                  </FormControl>
                  {fields.length === 0 && (
                    <TextField
                      size="small"
                      placeholder="field_name"
                      value={condition.field}
                      onChange={(e) => handleConditionChange(index, 'field', e.target.value)}
                      sx={{ flex: 1 }}
                    />
                  )}
                  <FormControl size="small" sx={{ minWidth: 150 }}>
                    <InputLabel>Operator</InputLabel>
                    <Select
                      value={condition.operator}
                      onChange={(e) => handleConditionChange(index, 'operator', e.target.value)}
                      label="Operator"
                    >
                      {operators.map((op) => (
                        <MenuItem key={op.value} value={op.value}>
                          {op.label}
                        </MenuItem>
                      ))}
                    </Select>
                  </FormControl>
                  <TextField
                    size="small"
                    placeholder="value"
                    value={condition.value}
                    onChange={(e) => handleConditionChange(index, 'value', e.target.value)}
                    sx={{ flex: 1 }}
                  />
                  <IconButton
                    size="small"
                    onClick={() => handleRemoveCondition(index)}
                    color="error"
                  >
                    <DeleteIcon fontSize="small" />
                  </IconButton>
                </Box>
              ))}
            </>
          )}

          <Button
            startIcon={<AddIcon />}
            onClick={handleAddCondition}
            variant="outlined"
            size="small"
            sx={{ mt: 1 }}
          >
            Add Condition
          </Button>

          {conditions.length > 0 && (
            <Accordion sx={{ mt: 2 }}>
              <AccordionSummary expandIcon={<ExpandMoreIcon />}>
                <Typography variant="caption">Generated Domain (JSON)</Typography>
              </AccordionSummary>
              <AccordionDetails>
                <TextField
                  fullWidth
                  multiline
                  rows={3}
                  value={textValue}
                  onChange={(e) => handleTextChange(e.target.value)}
                  sx={{ fontFamily: 'monospace', fontSize: '0.75rem' }}
                />
              </AccordionDetails>
            </Accordion>
          )}
        </Paper>
      )}
    </Box>
  );
};

export default DomainBuilder;

