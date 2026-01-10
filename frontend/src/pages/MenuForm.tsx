import React, { useState, useEffect } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import {
  Box,
  Typography,
  Button,
  Container,
  Paper,
  TextField,
  FormControlLabel,
  Checkbox,
  CircularProgress,
  AppBar,
  Toolbar,
  IconButton,
  Autocomplete,
} from '@mui/material';
import { ArrowBack as ArrowBackIcon, Save as SaveIcon, Menu as MenuIcon } from '@mui/icons-material';

interface MenuItem {
  id: number;
  name: string;
  parent_id?: number | null;
  sequence: number;
  action?: string;
  active?: boolean;
}

const MenuForm: React.FC = () => {
  const navigate = useNavigate();
  const { id } = useParams<{ id: string }>();
  const isEdit = id && id !== 'new';

  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [parentMenus, setParentMenus] = useState<MenuItem[]>([]);

  const [formData, setFormData] = useState({
    name: '',
    parent_id: null as number | null,
    sequence: 10,
    action: '',
    active: true,
  });

  useEffect(() => {
    loadParentMenus();
    if (isEdit) {
      loadMenu();
    }
  }, [id]);

  const loadParentMenus = async () => {
    try {
      const response = await apiClient.searchRead<MenuItem>('ir.ui.menu', {
        domain: isEdit ? [['id', '!=', parseInt(id!)]] : [],
        fields: ['id', 'name', 'sequence'],
        order: 'name asc',
        limit: 1000,
      });
      setParentMenus(response.records);
    } catch (err) {
      console.log('Failed to load parent menus');
    }
  };

  const loadMenu = async () => {
    try {
      setLoading(true);
      const response = await apiClient.read<MenuItem>('ir.ui.menu', parseInt(id!));
      const menu = response.record;
      setFormData({
        name: menu.name || '',
        parent_id: menu.parent_id || null,
        sequence: menu.sequence || 10,
        action: menu.action || '',
        active: menu.active !== false,
      });
    } catch (err: any) {
      setError(err.message || 'Failed to load menu');
    } finally {
      setLoading(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    if (!formData.name.trim()) {
      setError('Name is required');
      return;
    }

    try {
      setSaving(true);
      setError(null);

      const data = {
        name: formData.name.trim(),
        parent_id: formData.parent_id,
        sequence: formData.sequence,
        action: formData.action.trim() || null,
        active: formData.active,
      };

      if (isEdit) {
        await apiClient.update('ir.ui.menu', parseInt(id!), data);
      } else {
        await apiClient.create('ir.ui.menu', data);
      }

      navigate('/menus');
    } catch (err: any) {
      setError(err.message || 'Failed to save menu');
    } finally {
      setSaving(false);
    }
  };

  const handleBack = () => {
    navigate('/menus');
  };

  if (loading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '100vh' }}>
        <CircularProgress />
      </Box>
    );
  }

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar>
          <IconButton edge="start" color="inherit" onClick={handleBack} sx={{ mr: 2 }}>
            <ArrowBackIcon />
          </IconButton>
          <MenuIcon sx={{ mr: 1 }} />
          <Typography variant="h6" component="div" sx={{ flexGrow: 1 }}>
            {isEdit ? 'Edit Menu' : 'New Menu'}
          </Typography>
        </Toolbar>
      </AppBar>

      <Container maxWidth="md" sx={{ mt: 4, mb: 4 }}>
        {error && <ErrorAlert error={error} onClose={() => setError(null)} />}

        <Paper sx={{ p: 3 }}>
          <form onSubmit={handleSubmit}>
            <TextField
              fullWidth
              label="Name"
              value={formData.name}
              onChange={(e) => setFormData({ ...formData, name: e.target.value })}
              required
              sx={{ mb: 3 }}
            />

            <Autocomplete
              options={parentMenus}
              getOptionLabel={(option) => option.name}
              value={parentMenus.find(m => m.id === formData.parent_id) || null}
              onChange={(_, value) => setFormData({ ...formData, parent_id: value?.id || null })}
              renderInput={(params) => (
                <TextField {...params} label="Parent Menu" placeholder="Select parent menu (optional)" />
              )}
              sx={{ mb: 3 }}
            />

            <TextField
              fullWidth
              type="number"
              label="Sequence"
              value={formData.sequence}
              onChange={(e) => setFormData({ ...formData, sequence: parseInt(e.target.value) || 0 })}
              helperText="Lower numbers appear first"
              sx={{ mb: 3 }}
            />

            <TextField
              fullWidth
              label="Action"
              value={formData.action}
              onChange={(e) => setFormData({ ...formData, action: e.target.value })}
              placeholder="e.g., ir.actions.act_window,1"
              helperText="Action reference (type,id format)"
              sx={{ mb: 3 }}
            />

            <FormControlLabel
              control={
                <Checkbox
                  checked={formData.active}
                  onChange={(e) => setFormData({ ...formData, active: e.target.checked })}
                />
              }
              label="Active"
              sx={{ mb: 3 }}
            />

            <Box sx={{ display: 'flex', gap: 2, justifyContent: 'flex-end' }}>
              <Button variant="outlined" onClick={handleBack} disabled={saving}>
                Cancel
              </Button>
              <Button
                type="submit"
                variant="contained"
                startIcon={saving ? <CircularProgress size={20} /> : <SaveIcon />}
                disabled={saving}
              >
                {saving ? 'Saving...' : 'Save'}
              </Button>
            </Box>
          </form>
        </Paper>
      </Container>
    </Box>
  );
};

export default MenuForm;
