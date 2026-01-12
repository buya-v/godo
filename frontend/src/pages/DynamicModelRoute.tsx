import React, { useEffect } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import ModelView from './ModelView';
import ModelForm from './ModelForm';

// Models that have dedicated pages should redirect there
const SPECIAL_MODEL_ROUTES: { [key: string]: string } = {
  'ir/module/module': '/apps',
};

const DynamicModelRoute: React.FC = () => {
  const location = useLocation();
  const navigate = useNavigate();

  // Parse the path: /ir/ui/menu -> modelPath: ir/ui/menu
  // /ir/ui/menu/1/edit -> modelPath: ir/ui/menu, id: 1, mode: edit
  // /ir/ui/menu/1 -> modelPath: ir/ui/menu, id: 1, mode: view (read-only)
  // /ir/ui/menu/new -> modelPath: ir/ui/menu, mode: new
  const pathParts = location.pathname.split('/').filter(p => p);
  const modelPath = pathParts.join('/');

  // Redirect special models to their dedicated pages
  useEffect(() => {
    const specialRoute = SPECIAL_MODEL_ROUTES[modelPath];
    if (specialRoute) {
      navigate(specialRoute, { replace: true });
    }
  }, [modelPath, navigate]);

  // If this is a special model, don't render anything while redirecting
  if (SPECIAL_MODEL_ROUTES[modelPath]) {
    return null;
  }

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
    const editModelPath = pathParts.slice(0, -2).join('/');
    return <ModelForm modelPath={editModelPath} id={id} />;
  }

  if (isView) {
    // Extract modelPath and id for read-only view
    const id = pathParts[pathParts.length - 1];
    const viewModelPath = pathParts.slice(0, -1).join('/');
    return <ModelForm modelPath={viewModelPath} id={id} readOnly />;
  }

  if (isNew) {
    // Extract modelPath
    const newModelPath = pathParts.slice(0, -1).join('/');
    return <ModelForm modelPath={newModelPath} />;
  }

  // Otherwise it's a list view
  return <ModelView modelPath={modelPath} />;
};

export default DynamicModelRoute;

