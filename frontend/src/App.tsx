import React, { Suspense, lazy, useState, useEffect } from 'react';
import { BrowserRouter, Routes, Route } from 'react-router-dom';
import { useSelector } from 'react-redux';
import CssBaseline from '@mui/material/CssBaseline';
import { Box, CircularProgress } from '@mui/material';
import ThemeProviderWrapper from './components/ThemeProviderWrapper';
import ErrorBoundary from './components/ErrorBoundary';
import DynamicNavigation from './components/DynamicNavigation';
import ProtectedRoute from './components/ProtectedRoute';
import CommandPalette from './components/CommandPalette'; // Assuming CommandPalette is in this path
import { RootState } from './store/store';

// Eager load critical pages (login, home)
import Login from './pages/Login';
import Home from './pages/Home';

// Lazy load all other pages for code splitting
const UserForm = lazy(() => import('./pages/UserForm'));
const Partners = lazy(() => import('./pages/Partners'));
const PartnerForm = lazy(() => import('./pages/PartnerForm'));
const Products = lazy(() => import('./pages/Products'));
const ProductForm = lazy(() => import('./pages/ProductForm'));
const Companies = lazy(() => import('./pages/Companies'));
const CompanyForm = lazy(() => import('./pages/CompanyForm'));
const AccessRights = lazy(() => import('./pages/AccessRights'));
const FieldAccessRights = lazy(() => import('./pages/FieldAccessRights'));
const RecordRules = lazy(() => import('./pages/RecordRules'));
const Groups = lazy(() => import('./pages/Groups'));
const GroupForm = lazy(() => import('./pages/GroupForm'));
const Apps = lazy(() => import('./pages/Apps'));
const Menus = lazy(() => import('./pages/Menus'));
const MenuForm = lazy(() => import('./pages/MenuForm'));
const SystemParameters = lazy(() => import('./pages/SystemParameters'));
const Sequences = lazy(() => import('./pages/Sequences'));
const CronJobs = lazy(() => import('./pages/CronJobs'));
const Reports = lazy(() => import('./pages/Reports'));
const Translations = lazy(() => import('./pages/Translations'));
const DynamicModelRoute = lazy(() => import('./pages/DynamicModelRoute'));

const DRAWER_WIDTH = 240;
const COLLAPSED_DRAWER_WIDTH = 64;

// Loading fallback component
const PageLoader = () => (
  <Box
    display="flex"
    justifyContent="center"
    alignItems="center"
    minHeight="200px"
  >
    <CircularProgress />
  </Box>
);

const AuthenticatedAppLayout: React.FC = () => {
  const sidebarOpen = useSelector((state: RootState) => state.ui?.sidebarOpen ?? true);
  const currentDrawerWidth = sidebarOpen ? DRAWER_WIDTH : COLLAPSED_DRAWER_WIDTH;

  return (
    <Box sx={{ display: 'flex', flexDirection: 'row', minHeight: '100vh' }}>
      <DynamicNavigation variant="permanent" />
      <Box
        component="main"
        sx={{
          flexGrow: 1,
          p: { xs: 1, sm: 2 },
          pt: { xs: 7, sm: 2 }, // Extra top padding on mobile for menu button
          width: { xs: '100%', sm: `calc(100% - ${currentDrawerWidth}px)` },
          minHeight: '100vh',
          transition: (theme) =>
            theme.transitions.create(['margin', 'width'], {
              easing: theme.transitions.easing.sharp,
              duration: theme.transitions.duration.enteringScreen,
            }),
        }}
      >
        <ErrorBoundary>
          <Suspense fallback={<PageLoader />}>
            <Routes>
              <Route path="/" element={<Home />} />
              <Route path="/users/new" element={<UserForm />} />
              <Route path="/users/:id/edit" element={<UserForm />} />
              <Route path="/partners" element={<Partners />} />
              <Route path="/partners/new" element={<PartnerForm />} />
              <Route path="/partners/:id/edit" element={<PartnerForm />} />
              <Route path="/products" element={<Products />} />
              <Route path="/products/new" element={<ProductForm />} />
              <Route path="/products/:id/edit" element={<ProductForm />} />
              <Route path="/companies" element={<Companies />} />
              <Route path="/companies/new" element={<CompanyForm />} />
              <Route path="/companies/:id/edit" element={<CompanyForm />} />
              <Route path="/access-rights" element={<AccessRights />} />
              <Route path="/field-access-rights" element={<FieldAccessRights />} />
              <Route path="/record-rules" element={<RecordRules />} />
              <Route path="/groups" element={<Groups />} />
              <Route path="/groups/new" element={<GroupForm />} />
              <Route path="/groups/:id/edit" element={<GroupForm />} />
              <Route path="/apps" element={<Apps />} />
              <Route path="/menus" element={<Menus />} />
              <Route path="/menus/new" element={<MenuForm />} />
              <Route path="/menus/:id/edit" element={<MenuForm />} />
              {/* Technical administration routes */}
              <Route path="/system-parameters" element={<SystemParameters />} />
              <Route path="/sequences" element={<Sequences />} />
              <Route path="/cron-jobs" element={<CronJobs />} />
              <Route path="/reports" element={<Reports />} />
              <Route path="/translations" element={<Translations />} />
              {/* Dynamic model routes - must be before catch-all */}
              {/* Handle paths like /ir/ui/menu or /ir/ui/menu/1/edit */}
              <Route path="*" element={<DynamicModelRoute />} />
            </Routes>
          </Suspense>
        </ErrorBoundary>
      </Box>
    </Box>
  );
};

const App: React.FC = () => {
  const [commandPaletteOpen, setCommandPaletteOpen] = useState(false);

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'k' && event.ctrlKey) {
        event.preventDefault();
        setCommandPaletteOpen(!commandPaletteOpen);
      }
    };

    window.addEventListener('keydown', handleKeyDown);

    return () => {
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [commandPaletteOpen]);

  return (
    <ThemeProviderWrapper>
      <CssBaseline />
      <ErrorBoundary>
        <BrowserRouter>
          <Routes>
            <Route path="/login" element={<Login />} />
            <Route
              path="/*"
              element={
                <ProtectedRoute>
                  <AuthenticatedAppLayout />
                </ProtectedRoute>
              }
            />
          </Routes>
        </BrowserRouter>
      </ErrorBoundary>
      {commandPaletteOpen && <CommandPalette />}
    </ThemeProviderWrapper>
  );
};

export default App;
