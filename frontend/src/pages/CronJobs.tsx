import React, { useState, useEffect } from 'react';
import { useDispatch, useSelector } from 'react-redux';
import { useNavigate } from 'react-router-dom';
import { AppDispatch, RootState } from '../store/store';
import { logout, clearError } from '../store/slices/authSlice';
import apiClient from '../services/api';
import ErrorAlert from '../components/ErrorAlert';
import ThemeToggle from '../components/ThemeToggle';
import { locale } from '../i18n/locale';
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
  Alert,
} from '@mui/material';
import {
  Logout,
  Person,
  PlayArrow as RunIcon,
  Schedule as ScheduleIcon,
  Refresh as RefreshIcon,
  Info as InfoIcon,
} from '@mui/icons-material';

interface CronJob {
  id: number;
  name: string;
  model_name: string;
  code: string;
  interval_number: number;
  interval_type: string;
  nextcall: string;
  lastcall: string | null;
  numbercall: number;
  priority: number;
  active: boolean;
}

const CronJobs: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [cronJobs, setCronJobs] = useState<CronJob[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');
  const [runningJob, setRunningJob] = useState<number | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);

  // Dialog state
  const [dialogOpen, setDialogOpen] = useState(false);
  const [selectedJob, setSelectedJob] = useState<CronJob | null>(null);

  useEffect(() => {
    setError(null);
    dispatch(clearError());
    loadCronJobs();
  }, [dispatch]);

  const loadCronJobs = async () => {
    try {
      setLoading(true);
      setError(null);
      const response = await apiClient.customRequest<{ records: CronJob[]; count: number }>(
        '/cron',
        { method: 'GET' }
      );
      setCronJobs(response.records || []);
    } catch (err: any) {
      setError(err.message || 'Failed to load cron jobs');
    } finally {
      setLoading(false);
    }
  };

  const handleViewDetails = (job: CronJob) => {
    setSelectedJob(job);
    setDialogOpen(true);
  };

  const handleRunJob = async (job: CronJob) => {
    try {
      setRunningJob(job.id);
      setError(null);
      await apiClient.customRequest(`/cron/${job.id}/run`, { method: 'POST' });
      setSuccessMessage(`Job "${job.name}" triggered successfully`);
      setTimeout(() => setSuccessMessage(null), 3000);
      loadCronJobs();
    } catch (err: any) {
      setError(err.message || 'Failed to run job');
    } finally {
      setRunningJob(null);
    }
  };

  const formatInterval = (job: CronJob): string => {
    const unit = job.interval_type === 'minutes' ? 'min' : job.interval_type;
    return `Every ${job.interval_number} ${unit}`;
  };

  const formatDateTime = (dateStr: string | null): string => {
    if (!dateStr) return 'Never';
    try {
      return locale.formatDateTime(dateStr, 'medium');
    } catch {
      return dateStr;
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

  const filteredJobs = cronJobs.filter(j =>
    j.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
    j.model_name.toLowerCase().includes(searchQuery.toLowerCase())
  );

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar sx={{ display: 'flex', justifyContent: 'space-between' }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <ScheduleIcon />
            <Typography variant="h6" component="div">
              Scheduled Actions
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

        {successMessage && (
          <Alert severity="success" sx={{ mb: 2 }} onClose={() => setSuccessMessage(null)}>
            {successMessage}
          </Alert>
        )}

        <Paper sx={{ p: 3 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 3 }}>
            <Typography variant="h4">Scheduled Actions (Cron Jobs)</Typography>
            <Button
              variant="outlined"
              startIcon={<RefreshIcon />}
              onClick={loadCronJobs}
            >
              Refresh
            </Button>
          </Box>

          <TextField
            fullWidth
            placeholder="Search jobs..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            sx={{ mb: 3 }}
            size="small"
          />

          {loading && cronJobs.length === 0 ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', p: 4 }}>
              <CircularProgress />
            </Box>
          ) : (
            <TableContainer>
              <Table>
                <TableHead>
                  <TableRow>
                    <TableCell>Name</TableCell>
                    <TableCell>Model</TableCell>
                    <TableCell>Interval</TableCell>
                    <TableCell>Next Run</TableCell>
                    <TableCell>Last Run</TableCell>
                    <TableCell>Status</TableCell>
                    <TableCell align="right">Actions</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {filteredJobs.length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={7} align="center">
                        No cron jobs found
                      </TableCell>
                    </TableRow>
                  ) : (
                    filteredJobs.map((job) => (
                      <TableRow key={job.id} hover>
                        <TableCell>
                          <Typography fontWeight="medium">{job.name}</Typography>
                        </TableCell>
                        <TableCell>
                          <Chip label={job.model_name} size="small" variant="outlined" />
                        </TableCell>
                        <TableCell>{formatInterval(job)}</TableCell>
                        <TableCell>
                          <Typography variant="body2">
                            {formatDateTime(job.nextcall)}
                          </Typography>
                        </TableCell>
                        <TableCell>
                          <Typography variant="body2" color="text.secondary">
                            {formatDateTime(job.lastcall)}
                          </Typography>
                        </TableCell>
                        <TableCell>
                          <Chip
                            label={job.active ? 'Active' : 'Inactive'}
                            size="small"
                            color={job.active ? 'success' : 'default'}
                          />
                        </TableCell>
                        <TableCell align="right">
                          <Tooltip title="View Details">
                            <IconButton onClick={() => handleViewDetails(job)} size="small">
                              <InfoIcon fontSize="small" />
                            </IconButton>
                          </Tooltip>
                          <Tooltip title="Run Now">
                            <IconButton
                              onClick={() => handleRunJob(job)}
                              size="small"
                              color="primary"
                              disabled={runningJob === job.id}
                            >
                              {runningJob === job.id ? (
                                <CircularProgress size={18} />
                              ) : (
                                <RunIcon fontSize="small" />
                              )}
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
        <DialogTitle>Cron Job Details</DialogTitle>
        <DialogContent>
          {selectedJob && (
            <Box sx={{ mt: 2 }}>
              <Typography variant="subtitle2" gutterBottom>Name</Typography>
              <Typography>{selectedJob.name}</Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Model</Typography>
              <Chip label={selectedJob.model_name} size="small" />

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Method/Code</Typography>
              <Typography fontFamily="monospace">{selectedJob.code}</Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Interval</Typography>
              <Typography>{formatInterval(selectedJob)}</Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Number of Calls</Typography>
              <Typography>
                {selectedJob.numbercall === -1 ? 'Unlimited' : selectedJob.numbercall}
              </Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Priority</Typography>
              <Typography>{selectedJob.priority} (lower = higher priority)</Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Next Execution</Typography>
              <Typography>{formatDateTime(selectedJob.nextcall)}</Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Last Execution</Typography>
              <Typography>{formatDateTime(selectedJob.lastcall)}</Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Status</Typography>
              <Chip
                label={selectedJob.active ? 'Active' : 'Inactive'}
                color={selectedJob.active ? 'success' : 'default'}
              />
            </Box>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>Close</Button>
          {selectedJob && (
            <Button
              variant="contained"
              startIcon={<RunIcon />}
              onClick={() => {
                handleRunJob(selectedJob);
                setDialogOpen(false);
              }}
            >
              Run Now
            </Button>
          )}
        </DialogActions>
      </Dialog>
    </Box>
  );
};

export default CronJobs;
