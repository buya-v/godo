import React, { useState, useEffect } from 'react';
import {
  IconButton,
  Menu,
  MenuItem,
  ListItemIcon,
  ListItemText,
  Typography,
} from '@mui/material';
import LanguageIcon from '@mui/icons-material/Language';
import CheckIcon from '@mui/icons-material/Check';
import { i18n } from '../i18n';

interface Language {
  code: string;
  name: string;
  nativeName?: string;
}

const LANGUAGES: Language[] = [
  { code: 'en_US', name: 'English', nativeName: 'English' },
  { code: 'en_GB', name: 'English (UK)', nativeName: 'English (UK)' },
  { code: 'fr_FR', name: 'French', nativeName: 'Français' },
  { code: 'de_DE', name: 'German', nativeName: 'Deutsch' },
  { code: 'es_ES', name: 'Spanish', nativeName: 'Español' },
];

interface LanguageSwitcherProps {
  size?: 'small' | 'medium' | 'large';
}

export const LanguageSwitcher: React.FC<LanguageSwitcherProps> = ({ size = 'medium' }) => {
  const [anchorEl, setAnchorEl] = useState<null | HTMLElement>(null);
  const [currentLang, setCurrentLang] = useState<string>('en_US');
  const [availableLanguages, setAvailableLanguages] = useState<Language[]>(LANGUAGES);

  useEffect(() => {
    // Get current language
    const lang = i18n.getLanguage();
    setCurrentLang(lang);

    // Load available languages from API (fail silently if API is unavailable)
    i18n.getAvailableLanguages()
      .then((langs) => {
        // Merge with default languages, keeping API languages first
        const apiLanguages = langs
          .map((code) => {
            const lang = LANGUAGES.find((l) => l.code === code);
            return lang || { code, name: code, nativeName: code };
          })
          .filter((lang) => lang !== undefined) as Language[];

        // Combine API languages with default languages, removing duplicates
        const allLanguages = [
          ...apiLanguages,
          ...LANGUAGES.filter((l) => !apiLanguages.some((al) => al.code === l.code)),
        ];
        setAvailableLanguages(allLanguages);
      })
      .catch(() => {
        // Silently use default languages if API fails
        setAvailableLanguages(LANGUAGES);
      });
  }, []);

  const handleClick = (event: React.MouseEvent<HTMLElement>) => {
    setAnchorEl(event.currentTarget);
  };

  const handleClose = () => {
    setAnchorEl(null);
  };

  const handleLanguageChange = async (langCode: string) => {
    if (langCode === currentLang) {
      handleClose();
      return;
    }

    // Set language in i18n manager
    i18n.setLanguage(langCode);

    // Load translations for the new language
    await i18n.loadTranslations(langCode);

    // Update current language
    setCurrentLang(langCode);

    // Reload the page to apply language changes
    window.location.reload();

    handleClose();
  };

  const currentLanguage = availableLanguages.find((l) => l.code === currentLang) || LANGUAGES[0];

  return (
    <>
      <IconButton
        color="inherit"
        onClick={handleClick}
        aria-label="switch language"
        aria-controls={anchorEl ? 'language-menu' : undefined}
        aria-haspopup="true"
        aria-expanded={anchorEl ? 'true' : undefined}
        size={size}
      >
        <LanguageIcon />
      </IconButton>
      <Menu
        id="language-menu"
        anchorEl={anchorEl}
        open={Boolean(anchorEl)}
        onClose={handleClose}
        anchorOrigin={{
          vertical: 'bottom',
          horizontal: 'right',
        }}
        transformOrigin={{
          vertical: 'top',
          horizontal: 'right',
        }}
      >
        {availableLanguages.map((language) => (
          <MenuItem
            key={language.code}
            onClick={() => handleLanguageChange(language.code)}
            selected={language.code === currentLang}
          >
            <ListItemIcon>
              {language.code === currentLang && <CheckIcon fontSize="small" />}
            </ListItemIcon>
            <ListItemText
              primary={language.nativeName || language.name}
              secondary={language.code !== currentLang ? language.name : undefined}
            />
          </MenuItem>
        ))}
      </Menu>
    </>
  );
};

export default LanguageSwitcher;
