import React, { useCallback, useEffect, useState } from 'react';
import {
  Box,
  Button,
  Typography,
  List,
  ListItem,
  ListItemText,
  TextField,
  Divider,
  Alert,
  CircularProgress,
} from '@mui/material';
import apiClient, { MailMessageRecord, MailFollowerRecord, Many2oneValue } from '../services/api';
import { subscribe } from '../services/bus';

interface ChatterProps {
  model: string;
  recordId: number;
}

// The stored body is HTML (message_post wraps the plain text in a <p>). Show
// its text only: never inject the markup, so a body can never add elements or
// scripts to the page.
const htmlToText = (body?: string | null): string => {
  if (!body) return '';
  const parsed = new DOMParser().parseFromString(body, 'text/html');
  return parsed.body.textContent || '';
};

const partnerName = (value?: Many2oneValue): string => {
  return Array.isArray(value) ? value[1] : '';
};

const partnerId = (value?: Many2oneValue): number | null => {
  return Array.isArray(value) ? value[0] : null;
};

const Chatter: React.FC<ChatterProps> = ({ model, recordId }) => {
  const [messages, setMessages] = useState<MailMessageRecord[]>([]);
  const [followers, setFollowers] = useState<MailFollowerRecord[]>([]);
  const [currentPartnerId, setCurrentPartnerId] = useState<number | null>(null);
  const [loading, setLoading] = useState(true);
  const [posting, setPosting] = useState(false);
  const [body, setBody] = useState('');
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      // Read over JSON-RPC: its search_read returns a many2one as [id, name],
      // which the author and follower names need. The REST search_read returns
      // the bare id.
      const [messageRecords, followerRecords] = await Promise.all([
        apiClient.callModelMethod<MailMessageRecord[]>(
          'mail.message',
          'search_read',
          [[['model', '=', model], ['res_id', '=', recordId]]],
          {
            fields: ['id', 'model', 'res_id', 'body', 'message_type', 'author_id', 'date'],
            order: 'id desc',
            limit: 100,
          },
        ),
        apiClient.callModelMethod<MailFollowerRecord[]>(
          'mail.followers',
          'search_read',
          [[['res_model', '=', model], ['res_id', '=', recordId]]],
          { fields: ['id', 'res_model', 'res_id', 'partner_id'], order: 'id asc' },
        ),
      ]);
      setMessages(messageRecords || []);
      setFollowers(followerRecords || []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load messages');
      setMessages([]);
      setFollowers([]);
    } finally {
      setLoading(false);
    }
  }, [model, recordId]);

  useEffect(() => {
    void load();
  }, [load]);

  // Live updates: a notification for this exact record reloads the thread, so a
  // message posted in another tab appears here without a reload. Notifications
  // for other records are ignored.
  useEffect(() => {
    return subscribe((event) => {
      const message = event.message;
      if (message && message.model === model && message.res_id === recordId) {
        void load();
      }
    });
  }, [load, model, recordId]);

  // The current user's partner decides whether the button follows or
  // unfollows. A failed lookup (or no signed-in partner) hides it.
  useEffect(() => {
    let active = true;
    apiClient
      .getCurrentUserPartnerId()
      .then((id) => {
        if (active) setCurrentPartnerId(id);
      })
      .catch(() => {
        if (active) setCurrentPartnerId(null);
      });
    return () => {
      active = false;
    };
  }, []);

  const handlePost = async () => {
    const trimmed = body.trim();
    if (!trimmed) return;
    setPosting(true);
    setError(null);
    try {
      await apiClient.callModelMethod(model, 'message_post', [[recordId]], {
        body: trimmed,
        message_type: 'comment',
        subtype_xmlid: 'mail.mt_comment',
      });
      setBody('');
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to post message');
    } finally {
      setPosting(false);
    }
  };

  const isFollowing =
    currentPartnerId !== null &&
    followers.some((follower) => partnerId(follower.partner_id) === currentPartnerId);

  const handleFollowToggle = async () => {
    if (currentPartnerId === null) return;
    setError(null);
    try {
      const method = isFollowing ? 'message_unsubscribe' : 'message_subscribe';
      await apiClient.callModelMethod(model, method, [[recordId]], {
        partner_ids: [currentPartnerId],
      });
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update followers');
    }
  };

  return (
    <Box sx={{ mt: 3 }}>
      <Typography variant="h6" sx={{ mb: 1 }}>
        Messages
      </Typography>

      {error && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1, mb: 2 }}>
        <TextField
          multiline
          minRows={2}
          size="small"
          placeholder="Write a message…"
          value={body}
          onChange={(event) => setBody(event.target.value)}
          inputProps={{ 'data-testid': 'chatter-composer-input' }}
        />
        <Box>
          <Button
            variant="contained"
            size="small"
            data-testid="chatter-post-button"
            onClick={handlePost}
            disabled={posting || body.trim() === ''}
          >
            {posting ? 'Posting…' : 'Post'}
          </Button>
        </Box>
      </Box>

      {loading ? (
        <Box sx={{ display: 'flex', justifyContent: 'center', py: 2 }}>
          <CircularProgress size={24} />
        </Box>
      ) : messages.length === 0 ? (
        <Typography variant="body2" color="text.secondary">
          No messages
        </Typography>
      ) : (
        <List dense disablePadding>
          {messages.map((message) => (
            <ListItem key={message.id} divider alignItems="flex-start" data-testid="chatter-message">
              <ListItemText
                primary={partnerName(message.author_id)}
                secondaryTypographyProps={{ component: 'div' }}
                secondary={
                  <>
                    <Typography component="span" variant="caption" color="text.secondary">
                      {message.date}
                    </Typography>
                    <Typography component="p" variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>
                      {htmlToText(message.body)}
                    </Typography>
                  </>
                }
              />
            </ListItem>
          ))}
        </List>
      )}

      <Divider sx={{ my: 2 }} />

      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: 1 }}>
        <Typography variant="subtitle1">
          Followers{followers.length > 0 ? ` (${followers.length})` : ''}
        </Typography>
        {currentPartnerId !== null && (
          <Button
            size="small"
            variant="outlined"
            data-testid="chatter-follow-button"
            onClick={handleFollowToggle}
          >
            {isFollowing ? 'Unfollow' : 'Follow'}
          </Button>
        )}
      </Box>
      {followers.length === 0 ? (
        <Typography variant="body2" color="text.secondary">
          No followers
        </Typography>
      ) : (
        <List dense disablePadding>
          {followers.map((follower) => (
            <ListItem key={follower.id} disablePadding>
              <ListItemText primary={partnerName(follower.partner_id)} />
            </ListItem>
          ))}
        </List>
      )}
    </Box>
  );
};

export default Chatter;
