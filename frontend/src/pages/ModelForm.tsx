import React, { useState, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { Box, CircularProgress, Paper, Typography, Alert } from '@mui/material';
import apiClient from '../services/api';
import FormView from '../components/FormView';

interface ModelFormProps {
  modelPath: string;
  id?: string;
}

const ModelForm: React.FC<ModelFormProps> = ({ modelPath: modelPathProp, id: idProp }) => {
  const navigate = useNavigate();
  const modelPath = modelPathProp || '';
  const id = idProp;
  
  // Convert path back to model name (e.g., "ir/ui/menu" -> "ir.ui.menu")
  const model = modelPath.replace(/\//g, '.');
  const recordId = id ? parseInt(id, 10) : undefined;
  const isNew = !recordId;
  
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [fields, setFields] = useState<Array<{ name: string; label: string; type: string; required?: boolean; relation?: string }>>([]);
  const [initialValues, setInitialValues] = useState<Record<string, any>>({});

  useEffect(() => {
    if (model) {
      if (isNew) {
        loadModelFields();
      } else {
        loadRecord();
      }
    }
  }, [model, recordId]);

  const loadModelFields = async () => {
    if (!model) return;
    
    try {
      setLoading(true);
      setError(null);
      
      // For now, we'll create an empty form
      // In a full implementation, you'd fetch model metadata
      setFields([]);
      setInitialValues({});
    } catch (err: any) {
      setError(err?.message || 'Failed to load model fields');
    } finally {
      setLoading(false);
    }
  };

  const loadRecord = async () => {
    if (!model || !recordId) return;
    
    try {
      setLoading(true);
      setError(null);
      
      const record: any = await apiClient.read(model, recordId);
      
      // Generate fields from record keys
      const fieldNames = Object.keys(record).filter(key => key !== 'id');
      const generatedFields = fieldNames.map(field => ({
        name: field,
        label: field.replace(/_/g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase()),
        type: inferFieldType(record[field]) as any,
        required: false,
      }));
      
      setFields(generatedFields);
      setInitialValues(record);
    } catch (err: any) {
      setError(err?.message || 'Failed to load record');
    } finally {
      setLoading(false);
    }
  };

  const inferFieldType = (value: any): string => {
    if (value === null || value === undefined) return 'text';
    if (typeof value === 'boolean') return 'boolean';
    if (typeof value === 'number') return 'number';
    if (Array.isArray(value)) {
      // Could be many2many or one2many
      return 'text'; // Simplified - would need more logic
    }
    if (typeof value === 'string') {
      // Check if it's a date
      if (/^\d{4}-\d{2}-\d{2}/.test(value)) return 'date';
      if (/^\d{4}-\d{2}-\d{2}T/.test(value)) return 'datetime';
    }
    return 'text';
  };

  const handleSubmit = async (values: Record<string, any>) => {
    try {
      setLoading(true);
      setError(null);
      
      if (isNew) {
        await apiClient.create(model, values);
      } else {
        await apiClient.update(model, recordId!, values);
      }
      
      navigate(`/${modelPath}`);
    } catch (err: any) {
      setError(err?.message || 'Failed to save record');
    } finally {
      setLoading(false);
    }
  };

  const handleCancel = () => {
    navigate(`/${modelPath}`);
  };

  if (loading && fields.length === 0 && Object.keys(initialValues).length === 0) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center" minHeight="400px">
        <CircularProgress />
      </Box>
    );
  }

  return (
    <Box sx={{ p: 3 }}>
      <Typography variant="h5" component="h1" sx={{ mb: 3 }}>
        {isNew ? 'New' : 'Edit'} {model.replace(/\./g, ' ').replace(/\b\w/g, (l: string) => l.toUpperCase())}
      </Typography>

      {error && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <Paper sx={{ p: 3 }}>
        <FormView
          title=""
          fields={fields as any}
          initialValues={initialValues}
          onSubmit={handleSubmit}
          onCancel={handleCancel}
          loading={loading}
        />
      </Paper>
    </Box>
  );
};

export default ModelForm;
