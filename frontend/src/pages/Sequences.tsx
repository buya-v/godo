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
  Tooltip,
} from '@mui/material';
import {
  Logout,
  Person,
  Edit as EditIcon,
  PlayArrow as PlayIcon,
  FormatListNumbered as SequenceIcon,
  Refresh as RefreshIcon,
} from '@mui/icons-material';

interface Sequence {
  id: number;
  name: string;
  code: string;
  prefix: string;
  suffix: string;
  padding: number;
  number_next: number;
  number_increment: number;
  use_date_range: boolean;
  active: boolean;
  company_id?: number;
}

const Sequences: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [sequences, setSequences] = useState<Sequence[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');

  // Dialog state
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingSequence, setEditingSequence] = useState<Sequence | null>(null);

  // Generated number preview
  const [previewNumber, setPreviewNumber] = useState<string | null>(null);
  const [previewCode, setPreviewCode] = useState<string | null>(null);

  useEffect(() => {
    setError(null);
    dispatch(clearError());
    loadSequences();
  }, [dispatch]);

  const loadSequences = async () => {
    try {
      setLoading(true);
      setError(null);
      const response = await apiClient.customRequest<{ records: Sequence[]; count: number }>(
        '/sequence',
        { method: 'GET' }
      );
      setSequences(response.records || []);
    } catch (err: any) {
      setError(err.message || 'Failed to load sequences');
    } finally {
      setLoading(false);
    }
  };

  const handleEdit = (seq: Sequence) => {
    setEditingSequence(seq);
    setDialogOpen(true);
  };

  const handleGetNext = async (code: string) => {
    try {
      const response = await apiClient.customRequest<{ code: string; number: string }>(
        `/sequence/${encodeURIComponent(code)}/next`,
        { method: 'POST' }
      );
      setPreviewNumber(response.number);
      setPreviewCode(code);
      // Refresh the list to show updated next number
      loadSequences();
    } catch (err: any) {
      setError(err.message || 'Failed to get next number');
    }
  };

  const formatExample = (seq: Sequence): string => {
    const paddedNum = String(seq.number_next).padStart(seq.padding, '0');
    return `${seq.prefix}${paddedNum}${seq.suffix}`;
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

  const filteredSequences = sequences.filter(s =>
    s.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
    s.code.toLowerCase().includes(searchQuery.toLowerCase())
  );

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar sx={{ display: 'flex', justifyContent: 'space-between' }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <SequenceIcon />
            <Typography variant="h6" component="div">
              Number Sequences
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

        {previewNumber && (
          <Paper sx={{ p: 2, mb: 2, bgcolor: 'success.light', color: 'success.contrastText' }}>
            <Typography>
              Generated number for <strong>{previewCode}</strong>: <Chip label={previewNumber} color="success" />
            </Typography>
          </Paper>
        )}

        <Paper sx={{ p: 3 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 3 }}>
            <Typography variant="h4">Number Sequences</Typography>
            <Button
              variant="outlined"
              startIcon={<RefreshIcon />}
              onClick={loadSequences}
            >
              Refresh
            </Button>
          </Box>

          <TextField
            fullWidth
            placeholder="Search sequences..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            sx={{ mb: 3 }}
            size="small"
          />

          {loading && sequences.length === 0 ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', p: 4 }}>
              <CircularProgress />
            </Box>
          ) : (
            <TableContainer>
              <Table>
                <TableHead>
                  <TableRow>
                    <TableCell>Name</TableCell>
                    <TableCell>Code</TableCell>
                    <TableCell>Format</TableCell>
                    <TableCell>Next Number</TableCell>
                    <TableCell>Example</TableCell>
                    <TableCell>Status</TableCell>
                    <TableCell align="right">Actions</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {filteredSequences.length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={7} align="center">
                        No sequences found
                      </TableCell>
                    </TableRow>
                  ) : (
                    filteredSequences.map((seq) => (
                      <TableRow key={seq.id} hover>
                        <TableCell>{seq.name}</TableCell>
                        <TableCell>
                          <Chip label={seq.code} size="small" variant="outlined" />
                        </TableCell>
                        <TableCell>
                          <Typography variant="body2" color="text.secondary">
                            {seq.prefix}{'[N]'}{seq.suffix} (pad: {seq.padding})
                          </Typography>
                        </TableCell>
                        <TableCell>{seq.number_next}</TableCell>
                        <TableCell>
                          <Chip label={formatExample(seq)} size="small" color="primary" variant="outlined" />
                        </TableCell>
                        <TableCell>
                          <Chip
                            label={seq.active ? 'Active' : 'Inactive'}
                            size="small"
                            color={seq.active ? 'success' : 'default'}
                          />
                        </TableCell>
                        <TableCell align="right">
                          <Tooltip title="Get Next Number">
                            <IconButton onClick={() => handleGetNext(seq.code)} size="small" color="primary">
                              <PlayIcon fontSize="small" />
                            </IconButton>
                          </Tooltip>
                          <Tooltip title="Edit">
                            <IconButton onClick={() => handleEdit(seq)} size="small">
                              <EditIcon fontSize="small" />
                            </IconButton>
                          </Tooltip>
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
        <DialogTitle>Sequence Details</DialogTitle>
        <DialogContent>
          {editingSequence && (
            <Box sx={{ mt: 2 }}>
              <Typography variant="subtitle2" gutterBottom>Name</Typography>
              <Typography>{editingSequence.name}</Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Code</Typography>
              <Typography>{editingSequence.code}</Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Format</Typography>
              <Typography>
                Prefix: <Chip label={editingSequence.prefix || '(none)'} size="small" /> |
                Suffix: <Chip label={editingSequence.suffix || '(none)'} size="small" /> |
                Padding: {editingSequence.padding}
              </Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Next Number</Typography>
              <Typography>{editingSequence.number_next}</Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Increment</Typography>
              <Typography>{editingSequence.number_increment}</Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Example Output</Typography>
              <Chip label={formatExample(editingSequence)} color="primary" />
            </Box>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>Close</Button>
        </DialogActions>
      </Dialog>
    </Box>
  );
};

export default Sequences;
