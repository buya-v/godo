import React, { useState, useEffect } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { useNavigate } from 'react-router-dom';
import { AppDispatch, RootState } from '../store/store';
import { logout, clearError } from '../store/slices/authSlice';
import {
  Box,
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
  Checkbox,
  IconButton,
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  Chip,
  Container,
  AppBar,
  Toolbar,
  Avatar,
  Menu,
  ListItemIcon,
  Divider,
} from '@mui/material';
import {
  Edit as EditIcon,
  Delete as DeleteIcon,
  Add as AddIcon,
  Save as SaveIcon,
  Cancel as CancelIcon,
  Logout,
  Person,
} from '@mui/icons-material';
import apiClient from '../services/api';
import LoadingSpinner from '../components/LoadingSpinner';
import ErrorAlert from '../components/ErrorAlert';
import PermissionGuard from '../components/PermissionGuard';
import ThemeToggle from '../components/ThemeToggle';

interface FieldAccessRight {
  id: number;
  model: string;
  field_name: string;
  group: string;
  group_id: number;
  read: boolean;
  write: boolean;
  create: boolean;
  active: boolean;
}

interface Group {
  id: number;
  name: string;
}

interface Model {
  id: number;
  model: string;
  name: string;
}

interface ModelField {
  name: string;
  field_description?: string;
  ttype: string;
}

const FieldAccessRights: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [fieldAccessRights, setFieldAccessRights] = useState<FieldAccessRight[]>([]);
  const [groups, setGroups] = useState<Group[]>([]);
  const [models, setModels] = useState<Model[]>([]);
  const [modelFields, setModelFields] = useState<ModelField[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<FieldAccessRight | null>(null);
  const [formData, setFormData] = useState({
    model_id: '',
    field_name: '',
    group_id: '',
    read: false,
    write: false,
    create: false,
    active: true,
  });

  useEffect(() => {
    setError(null);
    dispatch(clearError());
  }, [dispatch]);

  useEffect(() => {
    loadData();
  }, []);

  useEffect(() => {
    // Load fields for selected model
    if (formData.model_id) {
      loadModelFields(parseInt(formData.model_id));
    } else {
      setModelFields([]);
    }
  }, [formData.model_id]);

  const loadData = async () => {
    try {
      setLoading(true);
      setError(null);

      // Load field access rights
      const rightsResponse = await apiClient.searchRead<any>('ir.model.fields.access', {
        domain: [],
        fields: ['id', 'model_id', 'field_name', 'group_id', 'perm_read', 'perm_write', 'perm_create', 'active'],
        limit: 1000,
      }).catch((_err) => {
        // Handle expected errors silently
        return { records: [], count: 0 };
      });

      // Load groups
      const groupsResponse = await apiClient.searchRead<Group>('res.groups', {
        domain: [],
        fields: ['id', 'name'],
        limit: 1000,
      }).catch((_err) => {
        // Handle expected errors silently
        return { records: [], count: 0 };
      });

      // Load models
      const modelsResponse = await apiClient.searchRead<Model>('ir.model', {
        domain: [],
        fields: ['id', 'model', 'name'],
        limit: 1000,
      }).catch((_err) => {
        // Handle expected errors silently
        return { records: [], count: 0 };
      });

      // Process field access rights to include model and group names
      const processedRights = await Promise.all(
        rightsResponse.records.map(async (right: any) => {
          const model = modelsResponse.records.find((m: any) => m.id === right.model_id?.[0] || m.id === right.model_id);
          const group = groupsResponse.records.find((g: any) => g.id === right.group_id?.[0] || right.group_id);
          
          return {
            id: right.id,
            model: model?.model || '',
            field_name: right.field_name || '',
            group: group?.name || '',
            group_id: right.group_id?.[0] || right.group_id || 0,
            read: right.perm_read || false,
            write: right.perm_write || false,
            create: right.perm_create || false,
            active: right.active !== false,
          };
        })
      );

      setFieldAccessRights(processedRights);
      setGroups(groupsResponse.records.map((g: any) => ({ id: g.id, name: g.name })));
      setModels(modelsResponse.records.map((m: any) => ({ id: m.id, model: m.model, name: m.name })));
    } catch (err: any) {
      setError(err.message || 'Failed to load field access rights');
    } finally {
      setLoading(false);
    }
  };

  const loadModelFields = async (modelId: number) => {
    try {
      const model = models.find(m => m.id === modelId);
      if (!model) return;

      const response = await apiClient.searchRead<ModelField>('ir.model.fields', {
        domain: [['model_id', '=', modelId]],
        fields: ['name', 'field_description', 'ttype'],
        limit: 1000,
      }).catch(() => ({ records: [], count: 0 }));

      setModelFields(response.records);
    } catch (_err) {
      // Handle expected errors silently - apiClient already handles logging
      setModelFields([]);
    }
  };

  const handleOpenDialog = (right?: FieldAccessRight) => {
    if (right) {
      setEditing(right);
      const model = models.find(m => m.model === right.model);
      setFormData({
        model_id: model?.id.toString() || '',
        field_name: right.field_name,
        group_id: right.group_id.toString(),
        read: right.read,
        write: right.write,
        create: right.create,
        active: right.active,
      });
    } else {
      setEditing(null);
      setFormData({
        model_id: '',
        field_name: '',
        group_id: '',
        read: false,
        write: false,
        create: false,
        active: true,
      });
    }
    setDialogOpen(true);
  };

  const handleCloseDialog = () => {
    setDialogOpen(false);
    setEditing(null);
  };

  const handleSave = async () => {
    try {
      setLoading(true);
      setError(null);

      const model = models.find(m => m.id.toString() === formData.model_id);
      if (!model) {
        setError('Please select a model');
        return;
      }

      if (!formData.field_name) {
        setError('Please select a field');
        return;
      }

      const data = {
        model_id: parseInt(formData.model_id),
        field_name: formData.field_name,
        group_id: formData.group_id ? parseInt(formData.group_id) : null,
        perm_read: formData.read,
        perm_write: formData.write,
        perm_create: formData.create,
        active: formData.active,
      };

      if (editing) {
        await apiClient.update('ir.model.fields.access', editing.id, data);
      } else {
        await apiClient.create('ir.model.fields.access', data);
      }

      handleCloseDialog();
      loadData();
    } catch (err: any) {
      setError(err.message || 'Failed to save field access right');
    } finally {
      setLoading(false);
    }
  };

  const handleDelete = async (id: number) => {
    if (!window.confirm('Are you sure you want to delete this field access right?')) {
      return;
    }

    try {
      setLoading(true);
      setError(null);
      await apiClient.delete('ir.model.fields.access', id);
      loadData();
    } catch (err: any) {
      setError(err.message || 'Failed to delete field access right');
    } finally {
      setLoading(false);
    }
  };

  const handleMenuOpen = (event: React.MouseEvent<HTMLElement>) => {
    setAnchorEl(event.currentTarget);
  };

  const handleMenuClose = () => {
    setAnchorEl(null);
  };

  const handleLogout = async () => {
    handleMenuClose();
    await dispatch(logout());
    navigate('/login');
  };

  if (loading && fieldAccessRights.length === 0) {
    return <LoadingSpinner />;
  }

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar sx={{ display: 'flex', justifyContent: 'space-between' }}>
          <Typography variant="h6" component="div" sx={{ flexGrow: 1 }}>
            Field Access Rights
          </Typography>
          <Button
            color="inherit"
            onClick={handleMenuOpen}
            startIcon={<Avatar sx={{ width: 24, height: 24 }}>
              {user?.name?.charAt(0).toUpperCase()}
            </Avatar>}
          >
            {user?.name || 'User'}
          </Button>
          <Menu
            anchorEl={anchorEl}
            open={Boolean(anchorEl)}
            onClose={handleMenuClose}
          >
            <MenuItem disabled>
              <ListItemIcon>
                <Person fontSize="small" />
              </ListItemIcon>
              {user?.name || 'User'}
            </MenuItem>
            <Divider />
            <MenuItem onClick={handleLogout}>
              <ListItemIcon>
                <Logout fontSize="small" />
              </ListItemIcon>
              Logout
            </MenuItem>
          </Menu>
          <ThemeToggle />
        </Toolbar>
      </AppBar>

      <Container maxWidth="xl" sx={{ mt: 4, mb: 4 }}>
        <PermissionGuard permission="read" model="ir.model.fields.access">
          {(error || authError) && <ErrorAlert error={error || authError || ''} onClose={() => {setError(null); dispatch(clearError());}} />}

          <Box sx={{ display: 'flex', justifyContent: 'space-between', mb: 2 }}>
            <Typography variant="h4" component="h1">
              Field Access Rights
            </Typography>
            <PermissionGuard permission="create" model="ir.model.fields.access">
              <Button
                variant="contained"
                startIcon={<AddIcon />}
                onClick={() => handleOpenDialog()}
              >
                Add Field Access Right
              </Button>
            </PermissionGuard>
          </Box>

          <Paper>
            <TableContainer>
              <Table>
                <TableHead>
                  <TableRow>
                    <TableCell>Model</TableCell>
                    <TableCell>Field</TableCell>
                    <TableCell>Group</TableCell>
                    <TableCell align="center">Read</TableCell>
                    <TableCell align="center">Write</TableCell>
                    <TableCell align="center">Create</TableCell>
                    <TableCell align="center">Active</TableCell>
                    <TableCell align="right">Actions</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {fieldAccessRights.length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={8} align="center">
                        <Typography variant="body2" color="text.secondary">
                          No field access rights found
                        </Typography>
                      </TableCell>
                    </TableRow>
                  ) : (
                    fieldAccessRights.map((right) => (
                      <TableRow key={right.id}>
                        <TableCell>{right.model}</TableCell>
                        <TableCell>
                          <Chip label={right.field_name} size="small" />
                        </TableCell>
                        <TableCell>{right.group || 'All Users'}</TableCell>
                        <TableCell align="center">
                          <Checkbox checked={right.read} disabled />
                        </TableCell>
                        <TableCell align="center">
                          <Checkbox checked={right.write} disabled />
                        </TableCell>
                        <TableCell align="center">
                          <Checkbox checked={right.create} disabled />
                        </TableCell>
                        <TableCell align="center">
                          <Chip
                            label={right.active ? 'Active' : 'Inactive'}
                            color={right.active ? 'success' : 'default'}
                            size="small"
                          />
                        </TableCell>
                        <TableCell align="right">
                          <PermissionGuard permission="write" model="ir.model.fields.access">
                            <IconButton
                              size="small"
                              onClick={() => handleOpenDialog(right)}
                              color="primary"
                            >
                              <EditIcon fontSize="small" />
                            </IconButton>
                            <IconButton
                              size="small"
                              onClick={() => handleDelete(right.id)}
                              color="error"
                            >
                              <DeleteIcon fontSize="small" />
                            </IconButton>
                          </PermissionGuard>
                        </TableCell>
                      </TableRow>
                    ))
                  )}
                </TableBody>
              </Table>
            </TableContainer>
          </Paper>

          <Dialog open={dialogOpen} onClose={handleCloseDialog} maxWidth="sm" fullWidth>
            <DialogTitle>
              {editing ? 'Edit Field Access Right' : 'Add Field Access Right'}
            </DialogTitle>
            <DialogContent>
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, mt: 1 }}>
                <FormControl fullWidth>
                  <InputLabel>Model</InputLabel>
                  <Select
                    value={formData.model_id}
                    label="Model"
                    onChange={(e) => setFormData({ ...formData, model_id: e.target.value })}
                  >
                    {models.map((model) => (
                      <MenuItem key={model.id} value={model.id.toString()}>
                        {model.name} ({model.model})
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>

                <FormControl fullWidth disabled={!formData.model_id}>
                  <InputLabel>Field</InputLabel>
                  <Select
                    value={formData.field_name}
                    label="Field"
                    onChange={(e) => setFormData({ ...formData, field_name: e.target.value })}
                  >
                    {modelFields.map((field) => (
                      <MenuItem key={field.name} value={field.name}>
                        {field.name} ({field.ttype})
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>

                <FormControl fullWidth>
                  <InputLabel>Group</InputLabel>
                  <Select
                    value={formData.group_id}
                    label="Group"
                    onChange={(e) => setFormData({ ...formData, group_id: e.target.value })}
                  >
                    <MenuItem value="">All Users</MenuItem>
                    {groups.map((group) => (
                      <MenuItem key={group.id} value={group.id.toString()}>
                        {group.name}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>

                <Box>
                  <Typography variant="subtitle2" gutterBottom>
                    Permissions
                  </Typography>
                  <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
                    <Box sx={{ display: 'flex', alignItems: 'center' }}>
                      <Checkbox
                        checked={formData.read}
                        onChange={(e) => setFormData({ ...formData, read: e.target.checked })}
                      />
                      <Typography>Read</Typography>
                    </Box>
                    <Box sx={{ display: 'flex', alignItems: 'center' }}>
                      <Checkbox
                        checked={formData.write}
                        onChange={(e) => setFormData({ ...formData, write: e.target.checked })}
                      />
                      <Typography>Write</Typography>
                    </Box>
                    <Box sx={{ display: 'flex', alignItems: 'center' }}>
                      <Checkbox
                        checked={formData.create}
                        onChange={(e) => setFormData({ ...formData, create: e.target.checked })}
                      />
                      <Typography>Create</Typography>
                    </Box>
                  </Box>
                </Box>

                <Box sx={{ display: 'flex', alignItems: 'center' }}>
                  <Checkbox
                    checked={formData.active}
                    onChange={(e) => setFormData({ ...formData, active: e.target.checked })}
                  />
                  <Typography>Active</Typography>
                </Box>
              </Box>
            </DialogContent>
            <DialogActions>
              <Button onClick={handleCloseDialog} startIcon={<CancelIcon />}>
                Cancel
              </Button>
              <Button
                onClick={handleSave}
                variant="contained"
                startIcon={<SaveIcon />}
                disabled={loading}
              >
                Save
              </Button>
            </DialogActions>
          </Dialog>
        </PermissionGuard>
      </Container>
    </Box>
  );
};

export default FieldAccessRights;

