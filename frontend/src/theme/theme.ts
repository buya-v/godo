import { createTheme, Theme } from '@mui/material/styles';

// RTL languages list
const RTL_LANGUAGES = ['ar', 'he', 'fa', 'ur', 'yi', 'ps', 'sd'];

// Check if language is RTL
export const isRTLLanguage = (language: string): boolean => {
  const langCode = language.split('_')[0].toLowerCase();
  return RTL_LANGUAGES.includes(langCode);
};

export interface ThemeOptions {
  mode: 'light' | 'dark';
  direction?: 'ltr' | 'rtl';
  language?: string;
}

export const createAppTheme = (modeOrOptions: 'light' | 'dark' | ThemeOptions): Theme => {
  // Handle both simple mode and full options
  let mode: 'light' | 'dark';
  let direction: 'ltr' | 'rtl' = 'ltr';

  if (typeof modeOrOptions === 'string') {
    mode = modeOrOptions;
  } else {
    mode = modeOrOptions.mode;
    if (modeOrOptions.direction) {
      direction = modeOrOptions.direction;
    } else if (modeOrOptions.language) {
      direction = isRTLLanguage(modeOrOptions.language) ? 'rtl' : 'ltr';
    }
  }

  return createTheme({
    direction,
    palette: {
      mode,
      primary: {
        main: mode === 'dark' ? '#90caf9' : '#1976d2',
      },
      secondary: {
        main: mode === 'dark' ? '#f48fb1' : '#dc004e',
      },
      background: {
        default: mode === 'dark' ? '#121212' : '#f5f5f5',
        paper: mode === 'dark' ? '#1e1e1e' : '#ffffff',
      },
    },
    components: {
      MuiPaper: {
        styleOverrides: {
          root: {
            backgroundImage: 'none', // Remove gradient in dark mode
          },
        },
      },
    },
  });
};

