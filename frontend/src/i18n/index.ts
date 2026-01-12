/**
 * Internationalization (i18n) support for godo
 */

// Get API base URL from environment
const API_BASE_URL = (import.meta as any).env?.VITE_API_BASE_URL || '/api/v1';

export type LanguageCode = string;

export interface Translations {
  [key: string]: string;
}

class I18nManager {
  private currentLang: LanguageCode = 'en_US';
  private translations: Map<LanguageCode, Translations> = new Map();
  private fallbackLang: LanguageCode = 'en_US';

  /**
   * Set the current language
   */
  setLanguage(lang: LanguageCode) {
    this.currentLang = lang;
    // Update URL with lang parameter
    if (typeof window !== 'undefined') {
      const url = new URL(window.location.href);
      url.searchParams.set('lang', lang);
      window.history.pushState({}, '', url.toString());
    }
    // Store in localStorage
    if (typeof window !== 'undefined') {
      localStorage.setItem('godo_lang', lang);
    }
  }

  /**
   * Get the current language
   * Priority: URL > User Profile > localStorage > default
   */
  getLanguage(): LanguageCode {
    // Try to get from URL first (highest priority)
    if (typeof window !== 'undefined') {
      const urlParams = new URLSearchParams(window.location.search);
      const langFromUrl = urlParams.get('lang');
      if (langFromUrl) {
        this.currentLang = langFromUrl;
        return langFromUrl;
      }
    }
    
    // Try to get from user profile (stored in localStorage as auth_user)
    if (typeof window !== 'undefined') {
      try {
        const userString = localStorage.getItem('auth_user');
        if (userString) {
          const user = JSON.parse(userString);
          if (user?.lang) {
            this.currentLang = user.lang;
            return user.lang;
          }
        }
      } catch (e) {
        // Silently fail if user data is invalid
      }
    }
    
    // Try to get from localStorage (legacy support)
    if (typeof window !== 'undefined') {
      const langFromStorage = localStorage.getItem('godo_lang');
      if (langFromStorage) {
        this.currentLang = langFromStorage;
        return langFromStorage;
      }
    }
    
    return this.currentLang;
  }

  /**
   * Load translations for a language
   */
  async loadTranslations(lang: LanguageCode): Promise<void> {
    try {
      // Fetch translations from API
      const response = await fetch(`${API_BASE_URL}/i18n/${lang}`);
      if (!response.ok) {
        // Silently fail - translations are optional
        // Only log if it's not a 500 error (which indicates a real problem)
        if (response.status >= 500) {
          console.warn(`Failed to load translations for ${lang}: HTTP ${response.status}`);
        }
        // Set empty translations on failure
        this.translations.set(lang, {});
        return;
      }
      
      const data = await response.json();
      
      // Store translations
      if (data.translations) {
        this.translations.set(lang, data.translations);
      } else {
        this.translations.set(lang, {});
      }
      
      // Store locale information if available
      if (data.locale && typeof window !== 'undefined') {
        localStorage.setItem(`godo_locale_${lang}`, JSON.stringify(data.locale));
      }
    } catch (error) {
      // Silently fail - translations are optional
      // Set empty translations on error
      this.translations.set(lang, {});
      // Only log network errors, not CORS or other fetch errors
      if (error instanceof TypeError && error.message.includes('fetch')) {
        // This is likely a network/CORS error, which is expected in some cases
        return;
      }
      // For other errors, log quietly
      console.warn(`Error loading translations for ${lang}`, error);
    }
  }

  /**
   * Add translations manually
   */
  addTranslations(lang: LanguageCode, translations: Translations) {
    const existing = this.translations.get(lang) || {};
    this.translations.set(lang, { ...existing, ...translations });
  }

  /**
   * Translate a key
   */
  t(key: string, params?: Record<string, string | number>): string {
    const lang = this.getLanguage();
    const translations = this.translations.get(lang) || {};
    
    // Try current language first
    let translation = translations[key];
    
    // Fallback to default language if not found
    if (!translation && lang !== this.fallbackLang) {
      const fallbackTranslations = this.translations.get(this.fallbackLang) || {};
      translation = fallbackTranslations[key];
    }
    
    // If still not found, return the key itself
    if (!translation) {
      translation = key;
    }
    
    // Replace parameters in translation
    if (params) {
      Object.entries(params).forEach(([paramKey, paramValue]) => {
        translation = translation.replace(`{${paramKey}}`, String(paramValue));
      });
    }
    
    return translation;
  }

  /**
   * Get all available languages
   */
  async getAvailableLanguages(): Promise<LanguageCode[]> {
    try {
      const response = await fetch('/api/v1/i18n/languages');
      if (!response.ok) {
        // Silently return default language on failure
        return [this.fallbackLang];
      }
      
      const data = await response.json();
      // Handle null languages array (backend returns {"languages":null} when empty)
      if (data.languages && Array.isArray(data.languages) && data.languages.length > 0) {
        return data.languages;
      }
      return [this.fallbackLang];
    } catch (error) {
      // Silently return default language on error
      // Only log network errors, not CORS or other fetch errors
      if (error instanceof TypeError && error.message.includes('fetch')) {
        // This is likely a network/CORS error, which is expected in some cases
        return [this.fallbackLang];
      }
      // For other errors, log quietly
      console.warn('Error fetching available languages:', error);
      return [this.fallbackLang];
    }
  }

  /**
   * Initialize i18n (load current language translations)
   */
  async init() {
    const lang = this.getLanguage();
    await this.loadTranslations(lang);
  }
}

// Export singleton instance
export const i18n = new I18nManager();

// Initialize on module load
if (typeof window !== 'undefined') {
  i18n.init();
}

