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
  Alert,
} from '@mui/material';
import {
  Logout,
  Person,
  Description as ReportIcon,
  Refresh as RefreshIcon,
  Info as InfoIcon,
  PictureAsPdf as PdfIcon,
  Code as HtmlIcon,
  TableChart as ExcelIcon,
} from '@mui/icons-material';

interface Report {
  id: number;
  name: string;
  model: string;
  report_type: string;
  report_name: string;
  multi: boolean;
  binding_model: string;
  binding_type: string;
  active: boolean;
}

const getReportTypeIcon = (type: string) => {
  switch (type) {
    case 'pdf':
      return <PdfIcon fontSize="small" color="error" />;
    case 'html':
      return <HtmlIcon fontSize="small" color="primary" />;
    case 'xlsx':
    case 'csv':
      return <ExcelIcon fontSize="small" color="success" />;
    default:
      return <ReportIcon fontSize="small" />;
  }
};

const Reports: React.FC = () => {
  const dispatch = useDispatch<AppDispatch>();
  const navigate = useNavigate();
  const { user, error: authError } = useSelector((state: RootState) => state.auth);
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [reports, setReports] = useState<Report[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');

  // Dialog state
  const [dialogOpen, setDialogOpen] = useState(false);
  const [selectedReport, setSelectedReport] = useState<Report | null>(null);

  useEffect(() => {
    setError(null);
    dispatch(clearError());
    loadReports();
  }, [dispatch]);

  const loadReports = async () => {
    try {
      setLoading(true);
      setError(null);
      const response = await apiClient.searchRead<Report>('ir.actions.report', {
        domain: [],
        fields: ['id', 'name', 'model', 'report_type', 'report_name', 'multi', 'binding_model', 'binding_type', 'active'],
        limit: 100,
      });
      setReports(response.records || []);
    } catch (err: any) {
      // No reports defined yet is not an error
      if (err.message?.includes('not found') || err.message?.includes('does not exist')) {
        setReports([]);
      } else {
        setError(err.message || 'Failed to load reports');
      }
    } finally {
      setLoading(false);
    }
  };

  const handleViewDetails = (report: Report) => {
    setSelectedReport(report);
    setDialogOpen(true);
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

  const filteredReports = reports.filter(r =>
    r.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
    r.model.toLowerCase().includes(searchQuery.toLowerCase())
  );

  return (
    <Box sx={{ flexGrow: 1 }}>
      <AppBar position="static">
        <Toolbar sx={{ display: 'flex', justifyContent: 'space-between' }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            <ReportIcon />
            <Typography variant="h6" component="div">
              Report Actions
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
            <Typography variant="h4">Report Actions</Typography>
            <Button
              variant="outlined"
              startIcon={<RefreshIcon />}
              onClick={loadReports}
            >
              Refresh
            </Button>
          </Box>

          <TextField
            fullWidth
            placeholder="Search reports..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            sx={{ mb: 3 }}
            size="small"
          />

          {loading && reports.length === 0 ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', p: 4 }}>
              <CircularProgress />
            </Box>
          ) : reports.length === 0 ? (
            <Alert severity="info">
              No report actions defined yet. Reports can be created programmatically or through module data files.
            </Alert>
          ) : (
            <TableContainer>
              <Table>
                <TableHead>
                  <TableRow>
                    <TableCell>Name</TableCell>
                    <TableCell>Model</TableCell>
                    <TableCell>Type</TableCell>
                    <TableCell>Multi</TableCell>
                    <TableCell>Binding</TableCell>
                    <TableCell>Status</TableCell>
                    <TableCell align="right">Actions</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {filteredReports.length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={7} align="center">
                        No reports match your search
                      </TableCell>
                    </TableRow>
                  ) : (
                    filteredReports.map((report) => (
                      <TableRow key={report.id} hover>
                        <TableCell>
                          <Typography fontWeight="medium">{report.name}</Typography>
                        </TableCell>
                        <TableCell>
                          <Chip label={report.model} size="small" variant="outlined" />
                        </TableCell>
                        <TableCell>
                          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                            {getReportTypeIcon(report.report_type || 'pdf')}
                            {/* report_type can be NULL: ir_actions_report does not require
                                it, and the backend defaults it to pdf when generating. Calling
                                toUpperCase() on null threw and took the whole page down -- one
                                untyped report and the Report Actions list rendered nothing. */}
                            <Typography variant="body2">{(report.report_type || 'pdf').toUpperCase()}</Typography>
                          </Box>
                        </TableCell>
                        <TableCell>
                          <Chip
                            label={report.multi ? 'Yes' : 'No'}
                            size="small"
                            color={report.multi ? 'primary' : 'default'}
                            variant="outlined"
                          />
                        </TableCell>
                        <TableCell>
                          {report.binding_model ? (
                            <Typography variant="body2">{report.binding_model}</Typography>
                          ) : (
                            <Typography variant="body2" color="text.secondary">-</Typography>
                          )}
                        </TableCell>
                        <TableCell>
                          <Chip
                            label={report.active ? 'Active' : 'Inactive'}
                            size="small"
                            color={report.active ? 'success' : 'default'}
                          />
                        </TableCell>
                        <TableCell align="right">
                          <Tooltip title="View Details">
                            <IconButton onClick={() => handleViewDetails(report)} size="small">
                              <InfoIcon fontSize="small" />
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
        <DialogTitle>Report Details</DialogTitle>
        <DialogContent>
          {selectedReport && (
            <Box sx={{ mt: 2 }}>
              <Typography variant="subtitle2" gutterBottom>Name</Typography>
              <Typography>{selectedReport.name}</Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Model</Typography>
              <Chip label={selectedReport.model} size="small" />

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Report Type</Typography>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                {getReportTypeIcon(selectedReport.report_type)}
                <Typography>{selectedReport.report_type.toUpperCase()}</Typography>
              </Box>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Report Name</Typography>
              <Typography fontFamily="monospace">{selectedReport.report_name || '(default)'}</Typography>

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Multi-Record</Typography>
              <Typography>{selectedReport.multi ? 'Yes - can print multiple records' : 'No - single record only'}</Typography>

              {selectedReport.binding_model && (
                <>
                  <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Binding</Typography>
                  <Typography>
                    Model: {selectedReport.binding_model} | Type: {selectedReport.binding_type}
                  </Typography>
                </>
              )}

              <Typography variant="subtitle2" gutterBottom sx={{ mt: 2 }}>Status</Typography>
              <Chip
                label={selectedReport.active ? 'Active' : 'Inactive'}
                color={selectedReport.active ? 'success' : 'default'}
              />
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

export default Reports;
