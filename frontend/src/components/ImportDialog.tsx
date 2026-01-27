import React, { useState, useRef } from 'react';
import {
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Button,
  Box,
  Typography,
  LinearProgress,
  Alert,
  List,
  ListItem,
  ListItemIcon,
  ListItemText,
  Chip,
} from '@mui/material';
import {
  CloudUpload,
  CheckCircle,
  Error as ErrorIcon,
  Description,
  Warning,
} from '@mui/icons-material';
import apiClient, { ImportResponse } from '../services/api';
import { locale } from '../i18n/locale';

interface ImportDialogProps {
  open: boolean;
  onClose: () => void;
  model: string;
  modelDisplayName?: string;
  onImportComplete?: () => void;
}

const ImportDialog: React.FC<ImportDialogProps> = ({
  open,
  onClose,
  model,
  modelDisplayName,
  onImportComplete,
}) => {
  const [file, setFile] = useState<File | null>(null);
  const [importing, setImporting] = useState(false);
  const [result, setResult] = useState<ImportResponse | null>(null);
  const [error, setError] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const handleFileSelect = (event: React.ChangeEvent<HTMLInputElement>) => {
    const selectedFile = event.target.files?.[0];
    if (selectedFile) {
      if (!selectedFile.name.toLowerCase().endsWith('.csv')) {
        setError('Please select a CSV file');
        return;
      }
      setFile(selectedFile);
      setError(null);
      setResult(null);
    }
  };

  const handleDragOver = (event: React.DragEvent) => {
    event.preventDefault();
    event.stopPropagation();
  };

  const handleDrop = (event: React.DragEvent) => {
    event.preventDefault();
    event.stopPropagation();

    const droppedFile = event.dataTransfer.files?.[0];
    if (droppedFile) {
      if (!droppedFile.name.toLowerCase().endsWith('.csv')) {
        setError('Please drop a CSV file');
        return;
      }
      setFile(droppedFile);
      setError(null);
      setResult(null);
    }
  };

  const handleImport = async () => {
    if (!file) return;

    setImporting(true);
    setError(null);
    setResult(null);

    try {
      const response = await apiClient.importCSV(model, file);
      setResult(response);

      if (response.imported > 0 && onImportComplete) {
        onImportComplete();
      }
    } catch (err: any) {
      setError(err.message || 'Import failed');
    } finally {
      setImporting(false);
    }
  };

  const handleClose = () => {
    setFile(null);
    setResult(null);
    setError(null);
    onClose();
  };

  const handleDownloadTemplate = async () => {
    try {
      // Export with no records to get just the headers
      const blob = await apiClient.export(model, { limit: 0 });
      const url = window.URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = `${model}_template.csv`;
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      window.URL.revokeObjectURL(url);
    } catch (err: any) {
      setError(`Failed to download template: ${err.message}`);
    }
  };

  const displayName = modelDisplayName || model.replace(/\./g, ' ').replace(/\b\w/g, l => l.toUpperCase());

  return (
    <Dialog open={open} onClose={handleClose} maxWidth="sm" fullWidth>
      <DialogTitle>Import {displayName}</DialogTitle>
      <DialogContent>
        <Box sx={{ mt: 1 }}>
          {/* Instructions */}
          <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
            Upload a CSV file to import records. The first row should contain column headers
            matching the field names.
          </Typography>

          {/* Download template link */}
          <Button
            size="small"
            startIcon={<Description />}
            onClick={handleDownloadTemplate}
            sx={{ mb: 2 }}
          >
            Download CSV Template
          </Button>

          {/* Drop zone */}
          {!result && (
            <Box
              onDragOver={handleDragOver}
              onDrop={handleDrop}
              onClick={() => fileInputRef.current?.click()}
              sx={{
                border: '2px dashed',
                borderColor: file ? 'primary.main' : 'grey.400',
                borderRadius: 2,
                p: 4,
                textAlign: 'center',
                cursor: 'pointer',
                bgcolor: file ? 'primary.light' : 'grey.50',
                '&:hover': {
                  borderColor: 'primary.main',
                  bgcolor: 'primary.light',
                },
                transition: 'all 0.2s',
              }}
            >
              <input
                ref={fileInputRef}
                type="file"
                accept=".csv"
                onChange={handleFileSelect}
                style={{ display: 'none' }}
              />
              <CloudUpload sx={{ fontSize: 48, color: file ? 'primary.main' : 'grey.500', mb: 1 }} />
              {file ? (
                <>
                  <Typography variant="body1" fontWeight="medium">
                    {file.name}
                  </Typography>
                  <Typography variant="body2" color="text.secondary">
                    {locale.formatNumber(file.size / 1024, { minimumFractionDigits: 1, maximumFractionDigits: 1 })} KB
                  </Typography>
                </>
              ) : (
                <>
                  <Typography variant="body1">
                    Drop CSV file here or click to browse
                  </Typography>
                  <Typography variant="body2" color="text.secondary">
                    Supports .csv files
                  </Typography>
                </>
              )}
            </Box>
          )}

          {/* Progress */}
          {importing && (
            <Box sx={{ mt: 2 }}>
              <LinearProgress />
              <Typography variant="body2" color="text.secondary" sx={{ mt: 1, textAlign: 'center' }}>
                Importing records...
              </Typography>
            </Box>
          )}

          {/* Error */}
          {error && (
            <Alert severity="error" sx={{ mt: 2 }}>
              {error}
            </Alert>
          )}

          {/* Result */}
          {result && (
            <Box sx={{ mt: 2 }}>
              <Alert
                severity={result.failed === 0 ? 'success' : result.imported > 0 ? 'warning' : 'error'}
                sx={{ mb: 2 }}
              >
                {result.failed === 0
                  ? `Successfully imported ${result.imported} record${result.imported !== 1 ? 's' : ''}`
                  : result.imported > 0
                  ? `Imported ${result.imported} of ${result.total_rows} records (${result.failed} failed)`
                  : `Import failed: ${result.failed} error${result.failed !== 1 ? 's' : ''}`}
              </Alert>

              {/* Stats */}
              <Box sx={{ display: 'flex', gap: 1, mb: 2, flexWrap: 'wrap' }}>
                <Chip
                  icon={<CheckCircle />}
                  label={`${result.imported} imported`}
                  color="success"
                  size="small"
                />
                {result.failed > 0 && (
                  <Chip
                    icon={<ErrorIcon />}
                    label={`${result.failed} failed`}
                    color="error"
                    size="small"
                  />
                )}
              </Box>

              {/* Errors list */}
              {result.errors && result.errors.length > 0 && (
                <Box>
                  <Typography variant="subtitle2" color="error" sx={{ mb: 1 }}>
                    Import Errors:
                  </Typography>
                  <List dense sx={{ bgcolor: 'error.light', borderRadius: 1, maxHeight: 150, overflow: 'auto' }}>
                    {result.errors.map((err, idx) => (
                      <ListItem key={idx}>
                        <ListItemIcon sx={{ minWidth: 32 }}>
                          <Warning fontSize="small" color="error" />
                        </ListItemIcon>
                        <ListItemText
                          primary={err}
                          primaryTypographyProps={{ variant: 'body2' }}
                        />
                      </ListItem>
                    ))}
                  </List>
                  {result.more_errors && (
                    <Typography variant="caption" color="text.secondary">
                      ... and {result.more_errors} more errors
                    </Typography>
                  )}
                </Box>
              )}

              {/* Parse errors */}
              {result.parse_errors && result.parse_errors.length > 0 && (
                <Box sx={{ mt: 2 }}>
                  <Typography variant="subtitle2" color="warning.main" sx={{ mb: 1 }}>
                    Parse Warnings:
                  </Typography>
                  <List dense sx={{ bgcolor: 'warning.light', borderRadius: 1, maxHeight: 100, overflow: 'auto' }}>
                    {result.parse_errors.map((err, idx) => (
                      <ListItem key={idx}>
                        <ListItemIcon sx={{ minWidth: 32 }}>
                          <Warning fontSize="small" color="warning" />
                        </ListItemIcon>
                        <ListItemText
                          primary={err}
                          primaryTypographyProps={{ variant: 'body2' }}
                        />
                      </ListItem>
                    ))}
                  </List>
                </Box>
              )}
            </Box>
          )}
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={handleClose}>
          {result ? 'Close' : 'Cancel'}
        </Button>
        {!result && (
          <Button
            variant="contained"
            onClick={handleImport}
            disabled={!file || importing}
            startIcon={<CloudUpload />}
          >
            Import
          </Button>
        )}
        {result && result.imported > 0 && (
          <Button
            variant="contained"
            onClick={handleClose}
          >
            Done
          </Button>
        )}
      </DialogActions>
    </Dialog>
  );
};

export default ImportDialog;
