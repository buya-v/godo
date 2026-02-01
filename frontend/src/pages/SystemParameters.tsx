import React, { useState, useEffect } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { useNavigate } from 'react-router-dom';
import { AppDispatch, RootState } from '../store/store';
import { logout, clearError } from '../store/slices/authSlice';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import ThemeToggle from '../components/ThemeToggle';
import {
  Box,
  Typography,
  Button,
  Container,
  Paper,
  AppBar,
  Toolbar,
  Avatar,
  Menu,
  MenuItem,
  ListItemIcon,
  Divider,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  IconButton,
  TextField,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  CircularProgress,
  Chip,
} from '@mui/material';
import {
  Add as AddIcon,
  Logout,
  Person,
  Edit as EditIcon,
  Delete as DeleteIcon,
  Settings as SettingsIcon,
} from '@mui/icons-material';

interface Parameter {
  key: string;
  value: string;
}

const SystemParameters: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [parameters, setParameters] = useState<Parameter[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');

  // Dialog state
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingParam, setEditingParam] = useState<Parameter | null>(null);
  const [paramKey, setParamKey] = useState('');
  const [paramValue, setParamValue] = useState('');

  useEffect(() => {
    setError(null);
    dispatch(clearError());
    loadParameters();
  }, [dispatch]);

  const loadParameters = async () => {
    try {
      setLoading(true);
      setError(null);
      const response = await apiClient.customRequest<{ records: Parameter[]; count: number }>(
        '/config_parameter',
        { method: 'GET' }
      );
      setParameters(response.records || []);
    } catch (err: any) {
      setError(err.message || 'Failed to load parameters');
    } finally {
      setLoading(false);
    }
  };

  const handleCreate = () => {
    setEditingParam(null);
    setParamKey('');
    setParamValue('');
    setDialogOpen(true);
  };

  const handleEdit = (param: Parameter) => {
    setEditingParam(param);
    setParamKey(param.key);
    setParamValue(param.value);
    setDialogOpen(true);
  };

  const handleSave = async () => {
    try {
      setLoading(true);
      await apiClient.customRequest('/config_parameter', {
        method: 'POST',
        body: JSON.stringify({ key: paramKey, value: paramValue }),
      });
      setDialogOpen(false);
      loadParameters();
    } catch (err: any) {
      setError(err.message || 'Failed to save parameter');
    } finally {
      setLoading(false);
    }
  };

  const handleDelete = async (param: Parameter) => {
    if (!window.confirm(`Are you sure you want to delete "${param.key}"?`)) {
      return;
    }
    try {
      setLoading(true);
      await apiClient.customRequest(`/config_parameter/${encodeURIComponent(param.key)}`, {
        method: 'DELETE',
      });
      loadParameters();
    } catch (err: any) {
      setError(err.message || 'Failed to delete parameter');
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

  const filteredParameters = parameters.filter(p =>
    p.key.toLowerCase().includes(searchQuery.toLowerCase()) ||
    p.value.toLowerCase().includes(searchQuery.toLowerCase())
  );

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar sx={{ display: 'flex', justifyContent: 'space-between' }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <SettingsIcon />
            <Typography variant="h6" component="div">
              System Parameters
            </Typography>
          </Box>
          <Box sx={{ display: 'flex', alignItems: 'center' }}>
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
              <Divider />
              <MenuItem onClick={handleLogout}>
                <ListItemIcon>
                  <Logout fontSize="small" />
                </ListItemIcon>
                Logout
              </MenuItem>
            </Menu>
            <ThemeToggle />
          </Box>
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
            <Typography variant="h4">System Parameters</Typography>
            <Button
              variant="contained"
              startIcon={<AddIcon />}
              onClick={handleCreate}
            >
              Add Parameter
            </Button>
          </Box>

          <TextField
            fullWidth
            placeholder="Search parameters..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            sx={{ mb: 3 }}
            size="small"
          />

          {loading && parameters.length === 0 ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', p: 4 }}>
              <CircularProgress />
            </Box>
          ) : (
            <TableContainer>
              <Table>
                <TableHead>
                  <TableRow>
                    <TableCell>Key</TableCell>
                    <TableCell>Value</TableCell>
                    <TableCell align="right">Actions</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {filteredParameters.length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={3} align="center">
                        No parameters found
                      </TableCell>
                    </TableRow>
                  ) : (
                    filteredParameters.map((param) => (
                      <TableRow key={param.key} hover>
                        <TableCell>
                          <Chip label={param.key} size="small" variant="outlined" />
                        </TableCell>
                        <TableCell>
                          <Typography
                            sx={{
                              maxWidth: 400,
                              overflow: 'hidden',
                              textOverflow: 'ellipsis',
                              whiteSpace: 'nowrap',
                            }}
                          >
                            {param.value || '(empty)'}
                          </Typography>
                        </TableCell>
                        <TableCell align="right">
                          <IconButton onClick={() => handleEdit(param)} size="small">
                            <EditIcon fontSize="small" />
                          </IconButton>
                          <IconButton onClick={() => handleDelete(param)} size="small" color="error">
                            <DeleteIcon fontSize="small" />
                          </IconButton>
                        </TableCell>
                      </TableRow>
                    ))
                  )}
                </TableBody>
              </Table>
            </TableContainer>
          )}
        </Paper>
      </Container>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{editingParam ? 'Edit Parameter' : 'Add Parameter'}</DialogTitle>
        <DialogContent>
          <TextField
            autoFocus
            margin="dense"
            label="Key"
            fullWidth
            value={paramKey}
            onChange={(e) => setParamKey(e.target.value)}
            disabled={!!editingParam}
            helperText="Example: web.base.url"
            sx={{ mb: 2 }}
          />
          <TextField
            margin="dense"
            label="Value"
            fullWidth
            multiline
            rows={3}
            value={paramValue}
            onChange={(e) => setParamValue(e.target.value)}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>Cancel</Button>
          <Button onClick={handleSave} variant="contained" disabled={!paramKey}>
            Save
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  );
};

export default SystemParameters;
