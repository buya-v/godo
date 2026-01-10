import React from 'react';
import { useLocation } from 'react-router-dom';
import ModelView from './ModelView';
import ModelForm from './ModelForm';

const DynamicModelRoute: React.FC = () => {
  const location = useLocation();

  // Parse the path: /ir/ui/menu -> modelPath: ir/ui/menu
  // /ir/ui/menu/1/edit -> modelPath: ir/ui/menu, id: 1, mode: edit
  // /ir/ui/menu/1 -> modelPath: ir/ui/menu, id: 1, mode: view (read-only)
  // /ir/ui/menu/new -> modelPath: ir/ui/menu, mode: new
  const pathParts = location.pathname.split('/').filter(p => p);

  // Check if it's an edit route (last two parts are id/edit)
  const isEdit = pathParts.length >= 3 && pathParts[pathParts.length - 1] === 'edit';
  // Check if it's a new route (last part is 'new')
  const isNew = pathParts.length >= 2 && pathParts[pathParts.length - 1] === 'new';
  // Check if it's a view route (last part is a numeric ID)
  const lastPart = pathParts[pathParts.length - 1];
  const isView = pathParts.length >= 2 && /^\d+$/.test(lastPart) && !isEdit;

  if (isEdit) {
    // Extract modelPath and id
    const id = pathParts[pathParts.length - 2];
    const modelPath = pathParts.slice(0, -2).join('/');
    return <ModelForm modelPath={modelPath} id={id} />;
  }

  if (isView) {
    // Extract modelPath and id for read-only view
    const id = pathParts[pathParts.length - 1];
    const modelPath = pathParts.slice(0, -1).join('/');
    return <ModelForm modelPath={modelPath} id={id} readOnly />;
  }

  if (isNew) {
    // Extract modelPath
    const modelPath = pathParts.slice(0, -1).join('/');
    return <ModelForm modelPath={modelPath} />;
  }

  // Otherwise it's a list view
  const modelPath = pathParts.join('/');
  return <ModelView modelPath={modelPath} />;
};

export default DynamicModelRoute;

