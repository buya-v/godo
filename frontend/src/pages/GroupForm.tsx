import React, { useState, useEffect } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import LoadingSpinner from '../components/LoadingSpinner';
import {
  Box,
  Typography,
  Button,
  TextField,
} from '@mui/material';
import { Save as SaveIcon, Cancel as CancelIcon } from '@mui/icons-material';

interface Group {
  id: number;
  name: string;
  comment?: string;
}

const GroupForm: React.FC = () => {
  const navigate = useNavigate();
  const { id } = useParams<{ id: string }>();
  const isEdit = Boolean(id);
  const [_group, setGroup] = useState<Group | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [formData, setFormData] = useState({
    name: '',
    comment: '',
  });

  useEffect(() => {
    if (isEdit && id) {
      loadGroup();
    }
  }, [id, isEdit]);

  const loadGroup = async () => {
    try {
      setLoading(true);
      setError(null);
      const response = await apiClient.read<Group>('res.groups', parseInt(id!));
      const data = response.record;
      setGroup(data);
      setFormData({
        name: data.name || '',
        comment: data.comment || '',
      });
    } catch (err: any) {
      setError(err.message || 'Failed to load group');
    } finally {
      setLoading(false);
    }
  };

  const handleSave = async () => {
    try {
      setSaving(true);
      setError(null);

      if (!formData.name.trim()) {
        setError('Name is required');
        return;
      }

      const data: any = {
        name: formData.name.trim(),
        // category_id is not sent: godo has no ir.module.category model for it
        // to reference, res.groups does not register the field, and this form
        // never rendered an input for it -- so it could only ever transmit null
        // into a field the write path silently discards.
        comment: formData.comment.trim() || null,
      };

      if (isEdit && id) {
        await apiClient.update('res.groups', parseInt(id), data);
      } else {
        await apiClient.create('res.groups', data);
      }

      navigate('/groups');
    } catch (err: any) {
      setError(err.message || 'Failed to save group');
    } finally {
      setSaving(false);
    }
  };

  const handleCancel = () => {
    navigate('/groups');
  };

  if (loading) {
    return <LoadingSpinner />;
  }

  return (
    <Box sx={{ p: 3 }}>
      <Typography variant="h4" sx={{ mb: 3 }}>
        {isEdit ? 'Edit Group' : 'Create Group'}
      </Typography>

      {error && <ErrorAlert error={error} onClose={() => setError(null)} />}

      <Box sx={{ maxWidth: 800 }}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          <TextField
            label="Name"
            value={formData.name}
            onChange={(e) => setFormData({ ...formData, name: e.target.value })}
            required
            fullWidth
            error={!formData.name.trim() && formData.name !== ''}
            helperText={!formData.name.trim() && formData.name !== '' ? 'Name is required' : ''}
          />
          <TextField
            label="Comment"
            value={formData.comment}
            onChange={(e) => setFormData({ ...formData, comment: e.target.value })}
            multiline
            rows={4}
            fullWidth
          />
          <Box sx={{ display: 'flex', gap: 2, justifyContent: 'flex-end', mt: 2 }}>
            <Button
              variant="outlined"
              startIcon={<CancelIcon />}
              onClick={handleCancel}
              disabled={saving}
            >
              Cancel
            </Button>
            <Button
              variant="contained"
              startIcon={<SaveIcon />}
              onClick={handleSave}
              disabled={saving || !formData.name.trim()}
            >
              {saving ? 'Saving...' : 'Save'}
            </Button>
          </Box>
        </Box>
      </Box>
    </Box>
  );
};

export default GroupForm;

