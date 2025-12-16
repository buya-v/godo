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
  TextField,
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

interface AccessRight {
  id: number;
  name: string;
  model: string;
  group: string;
  group_id: number;
  read: boolean;
  write: boolean;
  create: boolean;
  unlink: boolean;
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

const AccessRights: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [accessRights, setAccessRights] = useState<AccessRight[]>([]);
  const [groups, setGroups] = useState<Group[]>([]);
  const [models, setModels] = useState<Model[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<AccessRight | null>(null);
  const [formData, setFormData] = useState({
    name: '',
    model_id: '',
    group_id: '',
    read: false,
    write: false,
    create: false,
    unlink: false,
    active: true,
  });

  useEffect(() => {
    setError(null);
    dispatch(clearError());
  }, [dispatch]);

  useEffect(() => {
    loadData();
  }, []);

  const loadData = async () => {
    try {
      setLoading(true);
      setError(null);

      // Load access rights
      const rightsResponse = await apiClient.searchRead<AccessRight>('ir.model.access', {
        domain: [],
        fields: ['id', 'name', 'model_id', 'group_id', 'perm_read', 'perm_write', 'perm_create', 'perm_unlink', 'active'],
        limit: 1000,
      }).catch((err) => {
        // Don't log permission errors (expected for test user)
        const isPermissionError = err?.message?.includes('access denied') || 
                                  err?.message?.includes('permission');
        if (!isPermissionError) {
          console.error('Failed to load access rights:', err);
        }
        return { records: [], count: 0 };
      });

      // Load groups
      const groupsResponse = await apiClient.searchRead<Group>('res.groups', {
        domain: [],
        fields: ['id', 'name'],
        limit: 1000,
      }).catch((err) => {
        const isPermissionError = err?.message?.includes('access denied') || 
                                  err?.message?.includes('permission');
        if (!isPermissionError) {
          console.error('Failed to load groups:', err);
        }
        return { records: [], count: 0 };
      });

      // Load models
      const modelsResponse = await apiClient.searchRead<Model>('ir.model', {
        domain: [],
        fields: ['id', 'model', 'name'],
        limit: 1000,
      }).catch((err) => {
        const isPermissionError = err?.message?.includes('access denied') || 
                                  err?.message?.includes('permission');
        if (!isPermissionError) {
          console.error('Failed to load models:', err);
        }
        return { records: [], count: 0 };
      });

      // Process access rights to include model and group names
      const processedRights = await Promise.all(
        rightsResponse.records.map(async (right: any) => {
          const model = modelsResponse.records.find((m: any) => m.id === right.model_id?.[0] || m.id === right.model_id);
          const group = groupsResponse.records.find((g: any) => g.id === right.group_id?.[0] || g.id === right.group_id);
          
          return {
            id: right.id,
            name: right.name,
            model: model?.model || '',
            group: group?.name || '',
            group_id: right.group_id?.[0] || right.group_id || 0,
            read: right.perm_read || false,
            write: right.perm_write || false,
            create: right.perm_create || false,
            unlink: right.perm_unlink || false,
            active: right.active !== false,
          };
        })
      );

      setAccessRights(processedRights);
      setGroups(groupsResponse.records.map((g: any) => ({ id: g.id, name: g.name })));
      setModels(modelsResponse.records.map((m: any) => ({ id: m.id, model: m.model, name: m.name })));
    } catch (err: any) {
      setError(err.message || 'Failed to load access rights');
    } finally {
      setLoading(false);
    }
  };

  const handleOpenDialog = (right?: AccessRight) => {
    if (right) {
      setEditing(right);
      setFormData({
        name: right.name,
        model_id: models.find(m => m.model === right.model)?.id.toString() || '',
        group_id: right.group_id.toString(),
        read: right.read,
        write: right.write,
        create: right.create,
        unlink: right.unlink,
        active: right.active,
      });
    } else {
      setEditing(null);
      setFormData({
        name: '',
        model_id: '',
        group_id: '',
        read: false,
        write: false,
        create: false,
        unlink: false,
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

      const data = {
        name: formData.name || `access_${model.model}_${groups.find(g => g.id.toString() === formData.group_id)?.name || ''}`,
        model_id: parseInt(formData.model_id),
        group_id: formData.group_id ? parseInt(formData.group_id) : null,
        perm_read: formData.read,
        perm_write: formData.write,
        perm_create: formData.create,
        perm_unlink: formData.unlink,
        active: formData.active,
      };

      if (editing) {
        await apiClient.update('ir.model.access', editing.id, data);
      } else {
        await apiClient.create('ir.model.access', data);
      }

      handleCloseDialog();
      loadData();
    } catch (err: any) {
      setError(err.message || 'Failed to save access right');
    } finally {
      setLoading(false);
    }
  };

  const handleDelete = async (id: number) => {
    if (!window.confirm('Are you sure you want to delete this access right?')) {
      return;
    }

    try {
      setLoading(true);
      setError(null);
      await apiClient.delete('ir.model.access', id);
      loadData();
    } catch (err: any) {
      setError(err.message || 'Failed to delete access right');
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

  if (loading && accessRights.length === 0) {
    return <LoadingSpinner />;
  }

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar sx={{ display: 'flex', justifyContent: 'space-between' }}>
          <Typography variant="h6" component="div" sx={{ flexGrow: 1 }}>
            Access Rights
          </Typography>
          <Button
            color="inherit"
            onClick={handleMenuOpen}
            startIcon={<Avatar sx={{ width: 24, height: 24 }}>{user?.name?.[0] || 'U'}</Avatar>}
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
              {user?.name}
            </MenuItem>
            <MenuItem disabled>
              <Typography variant="body2" color="text.secondary">
                {user?.email || user?.login}
              </Typography>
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

      <Container maxWidth="lg" sx={{ mt: 4, mb: 4 }}>
        {(error || authError) && (
          <ErrorAlert 
            error={error || authError || null} 
            onClose={() => {
              setError(null);
              if (authError) dispatch(clearError());
            }} 
          />
        )}

        <Paper sx={{ p: 3 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 3 }}>
            <Typography variant="h4">Access Rights</Typography>
            <PermissionGuard model="ir.model.access" permission="create">
              <Button
                variant="contained"
                startIcon={<AddIcon />}
                onClick={() => handleOpenDialog()}
              >
                Add Access Right
              </Button>
            </PermissionGuard>
          </Box>

          <TableContainer component={Paper}>
        <Table>
          <TableHead>
            <TableRow>
              <TableCell>Name</TableCell>
              <TableCell>Model</TableCell>
              <TableCell>Group</TableCell>
              <TableCell align="center">Read</TableCell>
              <TableCell align="center">Write</TableCell>
              <TableCell align="center">Create</TableCell>
              <TableCell align="center">Delete</TableCell>
              <TableCell align="center">Active</TableCell>
              <TableCell align="center">Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {accessRights.map((right) => (
              <TableRow key={right.id}>
                <TableCell>{right.name}</TableCell>
                <TableCell>
                  <Chip label={right.model} size="small" />
                </TableCell>
                <TableCell>{right.group || 'All Users'}</TableCell>
                <TableCell align="center">
                  {right.read ? <Chip label="✓" color="success" size="small" /> : '-'}
                </TableCell>
                <TableCell align="center">
                  {right.write ? <Chip label="✓" color="success" size="small" /> : '-'}
                </TableCell>
                <TableCell align="center">
                  {right.create ? <Chip label="✓" color="success" size="small" /> : '-'}
                </TableCell>
                <TableCell align="center">
                  {right.unlink ? <Chip label="✓" color="success" size="small" /> : '-'}
                </TableCell>
                <TableCell align="center">
                  {right.active ? <Chip label="Active" color="success" size="small" /> : <Chip label="Inactive" size="small" />}
                </TableCell>
                <TableCell align="center">
                  <PermissionGuard model="ir.model.access" permission="write" showError={false}>
                    <IconButton size="small" onClick={() => handleOpenDialog(right)}>
                      <EditIcon fontSize="small" />
                    </IconButton>
                  </PermissionGuard>
                  <PermissionGuard model="ir.model.access" permission="unlink" showError={false}>
                    <IconButton size="small" onClick={() => handleDelete(right.id)} color="error">
                      <DeleteIcon fontSize="small" />
                    </IconButton>
                  </PermissionGuard>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>

      <Dialog open={dialogOpen} onClose={handleCloseDialog} maxWidth="sm" fullWidth>
        <DialogTitle>{editing ? 'Edit Access Right' : 'Create Access Right'}</DialogTitle>
        <DialogContent>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, mt: 2 }}>
            <TextField
              label="Name"
              value={formData.name}
              onChange={(e) => setFormData({ ...formData, name: e.target.value })}
              fullWidth
            />
            <FormControl fullWidth>
              <InputLabel>Model</InputLabel>
              <Select
                value={formData.model_id}
                onChange={(e) => setFormData({ ...formData, model_id: e.target.value })}
                label="Model"
              >
                {models.map((model) => (
                  <MenuItem key={model.id} value={model.id.toString()}>
                    {model.model} - {model.name}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <FormControl fullWidth>
              <InputLabel>Group</InputLabel>
              <Select
                value={formData.group_id}
                onChange={(e) => setFormData({ ...formData, group_id: e.target.value })}
                label="Group"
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
              <Typography variant="subtitle2" sx={{ mb: 1 }}>Permissions</Typography>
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
                <Box sx={{ display: 'flex', alignItems: 'center' }}>
                  <Checkbox
                    checked={formData.unlink}
                    onChange={(e) => setFormData({ ...formData, unlink: e.target.checked })}
                  />
                  <Typography>Delete</Typography>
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
          <Button onClick={handleSave} variant="contained" startIcon={<SaveIcon />}>
            Save
          </Button>
        </DialogActions>
      </Dialog>
        </Paper>
      </Container>
    </Box>
  );
};

export default AccessRights;

