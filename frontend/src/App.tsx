import React from 'react';
import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom';
import { ThemeProvider, createTheme } from '@mui/material/styles';
import CssBaseline from '@mui/material/CssBaseline';
import { Box } from '@mui/material';
import Login from './pages/Login';
import Home from './pages/Home';
import UserForm from './pages/UserForm';
import Partners from './pages/Partners';
import PartnerForm from './pages/PartnerForm';
import Companies from './pages/Companies';
import CompanyForm from './pages/CompanyForm';
import AccessRights from './pages/AccessRights';
import RecordRules from './pages/RecordRules';
import Groups from './pages/Groups';
import GroupForm from './pages/GroupForm';
import Navigation from './components/Navigation';
import ProtectedRoute from './components/ProtectedRoute';

const theme = createTheme({
  palette: {
    mode: 'light',
    primary: {
      main: '#1976d2',
    },
    secondary: {
      main: '#dc004e',
    },
  },
});

const App: React.FC = () => {
  return (
    <ThemeProvider theme={theme}>
      <CssBaseline />
      <BrowserRouter>
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route
            path="/*"
            element={
              <ProtectedRoute>
                <Box sx={{ display: 'flex' }}>
                  <Navigation />
                  <Box component="main" sx={{ flexGrow: 1, p: 0 }}>
                    <Routes>
                      <Route path="/" element={<Home />} />
                      <Route path="/users/new" element={<UserForm />} />
                      <Route path="/users/:id/edit" element={<UserForm />} />
                      <Route path="/partners" element={<Partners />} />
                      <Route path="/partners/new" element={<PartnerForm />} />
                      <Route path="/partners/:id/edit" element={<PartnerForm />} />
                      <Route path="/companies" element={<Companies />} />
                      <Route path="/companies/new" element={<CompanyForm />} />
                      <Route path="/companies/:id/edit" element={<CompanyForm />} />
                      <Route path="/access-rights" element={<AccessRights />} />
                      <Route path="/record-rules" element={<RecordRules />} />
                      <Route path="/groups" element={<Groups />} />
                      <Route path="/groups/new" element={<GroupForm />} />
                      <Route path="/groups/:id/edit" element={<GroupForm />} />
                      <Route path="*" element={<Navigate to="/" replace />} />
                    </Routes>
                  </Box>
                </Box>
              </ProtectedRoute>
            }
          />
        </Routes>
      </BrowserRouter>
    </ThemeProvider>
  );
};

export default App;
