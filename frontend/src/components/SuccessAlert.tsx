import React from 'react';
import Notification from './Notification';

interface SuccessAlertProps {
  message: string | null;
  onClose: () => void;
}

const SuccessAlert: React.FC<SuccessAlertProps> = ({ message, onClose }) => {
  return <Notification message={message} type="success" onClose={onClose} />;
};

export default SuccessAlert;

