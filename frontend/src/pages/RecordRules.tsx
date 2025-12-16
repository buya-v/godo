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
  Checkbox,
  FormControlLabel,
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
import DomainBuilder from '../components/DomainBuilder';
import ThemeToggle from '../components/ThemeToggle';

interface RecordRule {
  id: number;
  name: string;
  model: string;
  model_id: number;
  domain: string;
  groups: string[];
  groups_ids: number[];
  active: boolean;
  global: boolean;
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

const RecordRules: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [recordRules, setRecordRules] = useState<RecordRule[]>([]);
  const [groups, setGroups] = useState<Group[]>([]);
  const [models, setModels] = useState<Model[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<RecordRule | null>(null);
  const [formData, setFormData] = useState({
    name: '',
    model_id: '',
    domain: '[]',
    groups_ids: [] as number[],
    active: true,
    global: false,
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

      // Load record rules
      const rulesResponse = await apiClient.searchRead<any>('ir.rule', {
        domain: [],
        fields: ['id', 'name', 'model_id', 'domain', 'groups_ids', 'active', 'global'],
        limit: 1000,
      }).catch((err) => {
        const isPermissionError = err?.message?.includes('access denied') || 
                                  err?.message?.includes('permission');
        if (!isPermissionError) {
          console.error('Failed to load record rules:', err);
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

      // Process record rules
      const processedRules = await Promise.all(
        rulesResponse.records.map(async (rule: any) => {
          const model = modelsResponse.records.find((m: any) => m.id === rule.model_id?.[0] || m.id === rule.model_id);
          
          // Parse groups_ids - can be array or PostgreSQL array string
          let groupsIds: number[] = [];
          let groupNames: string[] = [];
          
          if (rule.groups_ids) {
            if (Array.isArray(rule.groups_ids)) {
              groupsIds = rule.groups_ids;
            } else if (typeof rule.groups_ids === 'string' && rule.groups_ids.startsWith('{')) {
              // PostgreSQL array format: {1,2,3}
              const idsStr = rule.groups_ids.slice(1, -1);
              groupsIds = idsStr.split(',').map((id: string) => parseInt(id.trim())).filter((id: number) => !isNaN(id));
            }
            
            // Get group names
            groupNames = groupsIds
              .map((gid: number) => {
                const group = groupsResponse.records.find((g: any) => g.id === gid);
                return group?.name || '';
              })
              .filter((name: string) => name !== '');
          }
          
          return {
            id: rule.id,
            name: rule.name,
            model: model?.model || '',
            model_id: rule.model_id?.[0] || rule.model_id || 0,
            domain: rule.domain || '[]',
            groups: groupNames,
            groups_ids: groupsIds,
            active: rule.active !== false,
            global: rule.global || false,
          };
        })
      );

      setRecordRules(processedRules);
      setGroups(groupsResponse.records.map((g: any) => ({ id: g.id, name: g.name })));
      setModels(modelsResponse.records.map((m: any) => ({ id: m.id, model: m.model, name: m.name })));
    } catch (err: any) {
      setError(err.message || 'Failed to load record rules');
    } finally {
      setLoading(false);
    }
  };

  const handleOpenDialog = (rule?: RecordRule) => {
    if (rule) {
      setEditing(rule);
      setFormData({
        name: rule.name,
        model_id: models.find(m => m.model === rule.model)?.id.toString() || '',
        domain: rule.domain || '[]',
        groups_ids: rule.groups_ids || [],
        active: rule.active,
        global: rule.global,
      });
    } else {
      setEditing(null);
      setFormData({
        name: '',
        model_id: '',
        domain: '[]',
        groups_ids: [],
        active: true,
        global: false,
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

      // Validate domain JSON
      let domainValue = formData.domain;
      try {
        JSON.parse(domainValue);
      } catch (e) {
        setError('Invalid domain format. Please enter valid JSON.');
        return;
      }

      const data: any = {
        name: formData.name || `rule_${model.model}`,
        model_id: parseInt(formData.model_id),
        domain: domainValue,
        active: formData.active,
        global: formData.global,
      };

      // Convert groups_ids array to PostgreSQL array string format: {1,2,3}
      // Only include groups_ids if not global
      if (!formData.global) {
        if (formData.groups_ids.length > 0) {
          data.groups_ids = `{${formData.groups_ids.join(',')}}`;
        } else {
          data.groups_ids = null; // Empty array becomes null
        }
      }

      if (editing) {
        await apiClient.update('ir.rule', editing.id, data);
      } else {
        await apiClient.create('ir.rule', data);
      }

      handleCloseDialog();
      loadData();
    } catch (err: any) {
      setError(err.message || 'Failed to save record rule');
    } finally {
      setLoading(false);
    }
  };

  const handleDelete = async (id: number) => {
    if (!window.confirm('Are you sure you want to delete this record rule?')) {
      return;
    }

    try {
      setLoading(true);
      setError(null);
      await apiClient.delete('ir.rule', id);
      loadData();
    } catch (err: any) {
      setError(err.message || 'Failed to delete record rule');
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

  if (loading && recordRules.length === 0) {
    return <LoadingSpinner />;
  }

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar sx={{ display: 'flex', justifyContent: 'space-between' }}>
          <Typography variant="h6" component="div" sx={{ flexGrow: 1 }}>
            Record Rules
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
            <Typography variant="h4">Record Rules</Typography>
            <PermissionGuard model="ir.rule" permission="create">
              <Button
                variant="contained"
                startIcon={<AddIcon />}
                onClick={() => handleOpenDialog()}
              >
                Add Record Rule
              </Button>
            </PermissionGuard>
          </Box>

          <TableContainer component={Paper}>
        <Table>
          <TableHead>
            <TableRow>
              <TableCell>Name</TableCell>
              <TableCell>Model</TableCell>
              <TableCell>Domain</TableCell>
              <TableCell>Groups</TableCell>
              <TableCell align="center">Global</TableCell>
              <TableCell align="center">Active</TableCell>
              <TableCell align="center">Actions</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {recordRules.map((rule) => (
              <TableRow key={rule.id}>
                <TableCell>{rule.name}</TableCell>
                <TableCell>
                  <Chip label={rule.model} size="small" />
                </TableCell>
                <TableCell>
                  <Typography variant="body2" sx={{ fontFamily: 'monospace', fontSize: '0.75rem' }}>
                    {rule.domain.length > 50 ? `${rule.domain.substring(0, 50)}...` : rule.domain}
                  </Typography>
                </TableCell>
                <TableCell>
                  {rule.global ? (
                    <Chip label="All Users" color="primary" size="small" />
                  ) : rule.groups.length > 0 ? (
                    <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap' }}>
                      {rule.groups.map((group, idx) => (
                        <Chip key={idx} label={group} size="small" />
                      ))}
                    </Box>
                  ) : (
                    <Typography variant="body2" color="text.secondary">No groups</Typography>
                  )}
                </TableCell>
                <TableCell align="center">
                  {rule.global ? (
                    <Chip label="Yes" color="primary" size="small" />
                  ) : (
                    <Chip label="No" size="small" />
                  )}
                </TableCell>
                <TableCell align="center">
                  {rule.active ? (
                    <Chip label="Active" color="success" size="small" />
                  ) : (
                    <Chip label="Inactive" size="small" />
                  )}
                </TableCell>
                <TableCell align="center">
                  <PermissionGuard model="ir.rule" permission="write" showError={false}>
                    <IconButton size="small" onClick={() => handleOpenDialog(rule)}>
                      <EditIcon fontSize="small" />
                    </IconButton>
                  </PermissionGuard>
                  <PermissionGuard model="ir.rule" permission="unlink" showError={false}>
                    <IconButton size="small" onClick={() => handleDelete(rule.id)} color="error">
                      <DeleteIcon fontSize="small" />
                    </IconButton>
                  </PermissionGuard>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>

      <Dialog open={dialogOpen} onClose={handleCloseDialog} maxWidth="md" fullWidth>
        <DialogTitle>{editing ? 'Edit Record Rule' : 'Create Record Rule'}</DialogTitle>
        <DialogContent>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, mt: 2 }}>
            <TextField
              label="Name"
              value={formData.name}
              onChange={(e) => setFormData({ ...formData, name: e.target.value })}
              fullWidth
              required
            />
            <FormControl fullWidth required>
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
            
            <Box>
              <Typography variant="subtitle2" sx={{ mb: 1 }}>Domain</Typography>
              <DomainBuilder
                value={formData.domain}
                onChange={(domain) => setFormData({ ...formData, domain })}
              />
            </Box>

            <FormControlLabel
              control={
                <Checkbox
                  checked={formData.global}
                  onChange={(e) => setFormData({ ...formData, global: e.target.checked, groups_ids: e.target.checked ? [] : formData.groups_ids })}
                />
              }
              label="Global (applies to all users)"
            />

            {!formData.global && (
              <FormControl fullWidth>
                <InputLabel>Groups</InputLabel>
                <Select
                  multiple
                  value={formData.groups_ids}
                  onChange={(e) => setFormData({ ...formData, groups_ids: e.target.value as number[] })}
                  label="Groups"
                  renderValue={(selected) => (
                    <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
                      {(selected as number[]).map((groupId) => {
                        const group = groups.find(g => g.id === groupId);
                        return group ? (
                          <Chip key={groupId} label={group.name} size="small" />
                        ) : null;
                      })}
                    </Box>
                  )}
                >
                  {groups.map((group) => (
                    <MenuItem key={group.id} value={group.id}>
                      {group.name}
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
            )}

            <FormControlLabel
              control={
                <Checkbox
                  checked={formData.active}
                  onChange={(e) => setFormData({ ...formData, active: e.target.checked })}
                />
              }
              label="Active"
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={handleCloseDialog} startIcon={<CancelIcon />}>
            Cancel
          </Button>
          <Button onClick={handleSave} variant="contained" startIcon={<SaveIcon />} disabled={loading}>
            Save
          </Button>
        </DialogActions>
      </Dialog>
        </Paper>
      </Container>
    </Box>
  );
};

export default RecordRules;
