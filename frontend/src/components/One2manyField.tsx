import React, { useState, useEffect } from 'react';
import {
  Box,
  Typography,
  Button,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  IconButton,
  Paper,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  TextField,
  CircularProgress,
} from '@mui/material';
import { borderlessFieldSx } from '../theme/fieldStyles';
import { Add, Edit, Delete } from '@mui/icons-material';
import { locale } from '../i18n/locale';

interface One2manyFieldProps {
  label: React.ReactNode;
  value: any[] | undefined;
  onChange: (value: any[]) => void;
  relation: string; // Related model name (e.g., "sale.order.line")
  fields: Array<{
    name: string;
    label: string;
    type: string;
    required?: boolean;
    options?: Array<{ value: any; label: string }>;
    defaultValue?: any;
  }>;
  readonly?: boolean;
  required?: boolean;
}

interface One2manyRecord {
  id?: number; // Temporary ID for new records (negative)
  _command?: number; // Command: 0=create, 1=update, 2=delete, 4=link, 5=unlink
  [key: string]: any;
}

const One2manyField: React.FC<One2manyFieldProps> = ({
  label,
  value = [],
  onChange,
  relation: _relation,
  fields,
  readonly = false,
  required = false,
}) => {
  const [records, setRecords] = useState<One2manyRecord[]>([]);
  const [editingIndex, setEditingIndex] = useState<number | null>(null);
  const [editDialogOpen, setEditDialogOpen] = useState(false);
  const [editValues, setEditValues] = useState<Record<string, any>>({});
  const [loading, setLoading] = useState(false);
  const [nextTempId, setNextTempId] = useState(-1);

  // Suppress unused variable warnings (used for future loading states)
  void _relation;
  void setLoading;

  // Initialize records from value
  useEffect(() => {
    if (value && Array.isArray(value)) {
      // Value is array of records (from read operation)
      setRecords(value.map((record, idx) => ({
        ...record,
        id: record.id || -(idx + 1), // Use negative IDs for new records
      })));
    }
  }, [value]);

  const handleAdd = () => {
    const newRecord: One2manyRecord = {
      id: nextTempId,
      _command: 0, // Create command
    };
    // Initialize with default values
    fields.forEach(field => {
      if (field.defaultValue !== undefined) {
        newRecord[field.name] = field.defaultValue;
      }
    });
    setRecords([...records, newRecord]);
    setNextTempId(nextTempId - 1);
    setEditingIndex(records.length);
    setEditValues(newRecord);
    setEditDialogOpen(true);
    updateParentValue([...records, newRecord]);
  };

  const handleEdit = (index: number) => {
    const record = records[index];
    setEditingIndex(index);
    setEditValues({ ...record });
    setEditDialogOpen(true);
  };

  const handleDelete = (index: number) => {
    const record = records[index];
    const newRecords = [...records];
    
    if (record.id && record.id > 0) {
      // Existing record - mark for deletion
      newRecords[index] = {
        ...record,
        _command: 2, // Delete command
        _deleted: true,
      };
    } else {
      // New record - just remove it
      newRecords.splice(index, 1);
    }
    
    setRecords(newRecords);
    updateParentValue(newRecords);
  };

  const handleSaveEdit = () => {
    if (editingIndex === null) return;

    const newRecords = [...records];
    const record = newRecords[editingIndex];

    if (record.id && record.id > 0) {
      // Existing record - mark for update
      newRecords[editingIndex] = {
        ...record,
        ...editValues,
        _command: 1, // Update command
      };
    } else {
      // New record - just update values
      newRecords[editingIndex] = {
        ...record,
        ...editValues,
        _command: 0, // Create command
      };
    }

    setRecords(newRecords);
    setEditDialogOpen(false);
    setEditingIndex(null);
    updateParentValue(newRecords);
  };

  const handleCancelEdit = () => {
    setEditDialogOpen(false);
    setEditingIndex(null);
    setEditValues({});
  };

  const updateParentValue = (newRecords: One2manyRecord[]) => {
    // Convert records to Odoo-style command format
    const commands: any[] = [];
    
    newRecords.forEach(record => {
      if (record._deleted) {
        // Deleted record
        if (record.id && record.id > 0) {
          commands.push([2, record.id]); // Delete command
        }
      } else if (record._command === 0) {
        // New record
        const values: Record<string, any> = {};
        fields.forEach(field => {
          if (record[field.name] !== undefined) {
            values[field.name] = record[field.name];
          }
        });
        commands.push([0, 0, values]); // Create command
      } else if (record._command === 1) {
        // Updated record
        const values: Record<string, any> = {};
        fields.forEach(field => {
          if (record[field.name] !== undefined && field.name !== 'id') {
            values[field.name] = record[field.name];
          }
        });
        commands.push([1, record.id, values]); // Update command
      } else if (record.id && record.id > 0 && !record._command) {
        // Existing record, no changes - link it
        commands.push([4, record.id]); // Link command
      }
    });

    onChange(commands);
  };

  // Filter out deleted records for display
  const visibleRecords = records.filter(r => !r._deleted);

  return (
    <Box sx={{ mt: 2, mb: 2 }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
        <Typography variant="body2" fontWeight="medium">
          {label}
          {required && <span style={{ color: 'red' }}> *</span>}
        </Typography>
        {!readonly && (
          <Button
            size="small"
            startIcon={<Add />}
            onClick={handleAdd}
            variant="outlined"
          >
            Add
          </Button>
        )}
      </Box>

      {visibleRecords.length === 0 ? (
        <Typography variant="body2" color="text.secondary" sx={{ py: 2, textAlign: 'center' }}>
          No records
        </Typography>
      ) : (
        <TableContainer component={Paper} variant="outlined" sx={{ borderColor: 'transparent', backgroundColor: 'action.hover', '&:hover': { borderColor: 'divider' }, '&:focus-within': { borderColor: 'primary.main' } }}>
          <Table size="small">
            <TableHead>
              <TableRow>
                {fields.map(field => (
                  <TableCell key={field.name}>{field.label}</TableCell>
                ))}
                {!readonly && <TableCell align="right">Actions</TableCell>}
              </TableRow>
            </TableHead>
            <TableBody>
              {visibleRecords.map((record, index) => (
                <TableRow key={record.id || index}>
                  {fields.map(field => (
                    <TableCell key={field.name}>
                      {formatFieldValue(record[field.name], field.type)}
                    </TableCell>
                  ))}
                  {!readonly && (
                    <TableCell align="right">
                      <IconButton size="small" onClick={() => handleEdit(index)}>
                        <Edit fontSize="small" />
                      </IconButton>
                      <IconButton size="small" onClick={() => handleDelete(index)} color="error">
                        <Delete fontSize="small" />
                      </IconButton>
                    </TableCell>
                  )}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      )}

      {/* Edit Dialog */}
      <Dialog open={editDialogOpen} onClose={handleCancelEdit} maxWidth="md" fullWidth>
        <DialogTitle>
          {editingIndex !== null && records[editingIndex]?.id && records[editingIndex].id! > 0
            ? 'Edit Record'
            : 'Add Record'}
        </DialogTitle>
        <DialogContent>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, mt: 1 }}>
            {fields.map(field => (
              <TextField
                key={field.name}
                sx={borderlessFieldSx}
                fullWidth
                label={field.label}
                type={getInputType(field.type)}
                value={editValues[field.name] || ''}
                onChange={(e) => {
                  const newValue = getTypedValue(e.target.value, field.type);
                  setEditValues({ ...editValues, [field.name]: newValue });
                }}
                required={field.required}
                disabled={readonly || loading}
                multiline={field.type === 'textarea'}
                rows={field.type === 'textarea' ? 4 : 1}
              />
            ))}
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={handleCancelEdit}>Cancel</Button>
          <Button onClick={handleSaveEdit} variant="contained" disabled={loading}>
            {loading ? <CircularProgress size={20} /> : 'Save'}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  );
};

// Helper functions
function formatFieldValue(value: unknown, type: string): string {
  if (value === null || value === undefined) return '-';

  switch (type) {
    case 'boolean':
      return value ? 'Yes' : 'No';
    case 'date':
      return value ? locale.formatDate(String(value), 'short') : '-';
    case 'datetime':
      return value ? locale.formatDateTime(String(value), 'medium') : '-';
    case 'float':
      return typeof value === 'number' ? locale.formatNumber(value) : String(value);
    case 'integer':
      return typeof value === 'number' ? locale.formatNumber(value, { maximumFractionDigits: 0 }) : String(value);
    default:
      return String(value);
  }
}

function getInputType(fieldType: string): string {
  switch (fieldType) {
    case 'integer':
    case 'float':
      return 'number';
    case 'date':
      return 'date';
    case 'datetime':
      return 'datetime-local';
    case 'email':
      return 'email';
    case 'url':
      return 'url';
    default:
      return 'text';
  }
}

function getTypedValue(value: string | boolean, fieldType: string): any {
  switch (fieldType) {
    case 'integer':
      return value ? parseInt(String(value), 10) : null;
    case 'float':
      return value ? parseFloat(String(value)) : null;
    case 'boolean':
      return value === 'true' || value === true;
    default:
      return value;
  }
}

export default One2manyField;
