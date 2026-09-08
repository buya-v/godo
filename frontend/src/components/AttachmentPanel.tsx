import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Box,
  Button,
  Typography,
  List,
  ListItem,
  ListItemText,
  IconButton,
  Tooltip,
  CircularProgress,
  Alert,
} from '@mui/material';
import {
  AttachFile as AttachFileIcon,
  Delete as DeleteIcon,
  Download as DownloadIcon,
} from '@mui/icons-material';
import apiClient, { AttachmentRecord } from '../services/api';

interface AttachmentPanelProps {
  model: string;
  recordId: number;
}

const AttachmentPanel: React.FC<AttachmentPanelProps> = ({ model, recordId }) => {
  const [attachments, setAttachments] = useState<AttachmentRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const response = await apiClient.listAttachments(model, recordId);
      setAttachments(response.records || []);
    } catch (err: any) {
      setError(err?.message || 'Failed to load attachments');
      setAttachments([]);
    } finally {
      setLoading(false);
    }
  }, [model, recordId]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleFileChange = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) return;

    setUploading(true);
    setError(null);
    try {
      await apiClient.uploadAttachment(model, recordId, file);
      await load();
    } catch (err: any) {
      setError(err?.message || 'Failed to upload attachment');
    } finally {
      setUploading(false);
      if (fileInputRef.current) {
        fileInputRef.current.value = '';
      }
    }
  };

  const handleDownload = async (attachment: AttachmentRecord) => {
    setError(null);
    try {
      const blob = await apiClient.downloadAttachment(attachment.id);
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement('a');
      anchor.href = url;
      anchor.download = attachment.name || 'attachment';
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (err: any) {
      setError(err?.message || 'Failed to download attachment');
    }
  };

  const handleDelete = async (attachment: AttachmentRecord) => {
    setError(null);
    try {
      await apiClient.deleteAttachment(attachment.id);
      await load();
    } catch (err: any) {
      setError(err?.message || 'Failed to delete attachment');
    }
  };

  const formatSize = (bytes?: number): string => {
    if (bytes === undefined || bytes === null) return '';
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  };

  return (
    <Box sx={{ mt: 3 }}>
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 1 }}>
        <Typography variant="h6">Attachments</Typography>
        <Button
          variant="outlined"
          size="small"
          startIcon={<AttachFileIcon />}
          onClick={() => fileInputRef.current?.click()}
          disabled={uploading}
        >
          {uploading ? 'Uploading…' : 'Attach file'}
        </Button>
        <input
          ref={fileInputRef}
          type="file"
          data-testid="attachment-file-input"
          style={{ display: 'none' }}
          onChange={handleFileChange}
        />
      </Box>

      {error && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      {loading ? (
        <Box sx={{ display: 'flex', justifyContent: 'center', py: 2 }}>
          <CircularProgress size={24} />
        </Box>
      ) : attachments.length === 0 ? (
        <Typography variant="body2" color="text.secondary">
          No attachments
        </Typography>
      ) : (
        <List dense disablePadding>
          {attachments.map((attachment) => (
            <ListItem
              key={attachment.id}
              divider
              secondaryAction={
                <>
                  <Tooltip title="Download">
                    <IconButton
                      edge="end"
                      aria-label={`Download ${attachment.name}`}
                      onClick={() => handleDownload(attachment)}
                    >
                      <DownloadIcon />
                    </IconButton>
                  </Tooltip>
                  <Tooltip title="Delete">
                    <IconButton
                      edge="end"
                      aria-label={`Delete ${attachment.name}`}
                      onClick={() => handleDelete(attachment)}
                    >
                      <DeleteIcon />
                    </IconButton>
                  </Tooltip>
                </>
              }
            >
              <ListItemText
                primary={attachment.name}
                secondary={[
                  formatSize(attachment.file_size),
                  attachment.mimetype,
                ].filter(Boolean).join(' · ')}
              />
            </ListItem>
          ))}
        </List>
      )}
    </Box>
  );
};

export default AttachmentPanel;
