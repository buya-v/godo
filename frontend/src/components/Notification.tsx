import React from 'react';
import { Alert, AlertTitle, Snackbar } from '@mui/material';
import { CheckCircle, Error, Warning, Info } from '@mui/icons-material';

interface NotificationProps {
  message: string | null;
  type?: 'success' | 'error' | 'warning' | 'info';
  onClose: () => void;
  autoHideDuration?: number;
}

const Notification: React.FC<NotificationProps> = ({ 
  message, 
  type = 'info', 
  onClose, 
  autoHideDuration = 6000 
}) => {
  if (!message) return null;

  const getIcon = () => {
    switch (type) {
      case 'success':
        return <CheckCircle />;
      case 'error':
        return <Error />;
      case 'warning':
        return <Warning />;
      case 'info':
        return <Info />;
      default:
        return null;
    }
  };

  const getTitle = () => {
    switch (type) {
      case 'success':
        return 'Success';
      case 'error':
        return 'Error';
      case 'warning':
        return 'Warning';
      case 'info':
        return 'Info';
      default:
        return '';
    }
  };

  return (
    <Snackbar
      open={!!message}
      autoHideDuration={autoHideDuration}
      onClose={onClose}
      anchorOrigin={{ vertical: 'top', horizontal: 'center' }}
    >
      <Alert 
        onClose={onClose} 
        severity={type} 
        sx={{ width: '100%' }}
        icon={getIcon()}
      >
        <AlertTitle>{getTitle()}</AlertTitle>
        {message}
      </Alert>
    </Snackbar>
  );
};

export default Notification;

