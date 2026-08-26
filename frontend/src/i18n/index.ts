/**
 * Internationalization (i18n) support for godo
 */

import apiClient from '../services/api';
import { locale } from './locale';

export type LanguageCode = string;

export interface Translations {
  [key: string]: string;
}

export type RecordTranslations = Map<string, Record<string, string>>;

/**
 * Get candidate language codes in fallback order
 * e.g., 'fr_FR' -> ['fr_FR', 'fr', 'en_US']
 * e.g., 'fr' -> ['fr', 'fr_FR', 'en_US']
 * e.g., 'en_US' -> ['en_US']
 * e.g., 'en_GB' -> ['en_GB', 'en', 'en_US']
 */
export function getCandidateLanguages(lang: LanguageCode, fallbackLang: LanguageCode = 'en_US'): LanguageCode[] {
  if (!lang) {
    return [fallbackLang];
  }

  const candidates: LanguageCode[] = [lang];

  // Base language fallback (e.g. "fr_FR" -> "fr")
  if (lang.includes('_')) {
    const base = lang.split('_')[0];
    if (base && base !== lang && !candidates.includes(base)) {
      candidates.push(base);
    }
  } else {
    // If language code only (e.g. "fr"), try default locale for that language (e.g. "fr_FR")
    const commonLocales: Record<string, string> = {
      en: 'en_US',
      fr: 'fr_FR',
      de: 'de_DE',
      es: 'es_ES',
      it: 'it_IT',
      pt: 'pt_BR',
      zh: 'zh_CN',
      ja: 'ja_JP',
      nl: 'nl_NL',
      ru: 'ru_RU',
    };
    const regional = commonLocales[lang];
    if (regional && regional !== lang && !candidates.includes(regional)) {
      candidates.push(regional);
    }
  }

  // Default language fallback
  if (lang !== fallbackLang && !candidates.includes(fallbackLang)) {
    candidates.push(fallbackLang);
  }

  return candidates;
}

class I18nManager {
  private currentLang: LanguageCode = 'en_US';
  private translations: Map<LanguageCode, Translations> = new Map();
  private recordTranslations: Map<LanguageCode, RecordTranslations> = new Map();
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
      const data = await apiClient.getTranslations(lang);
      
      // Store translations
      if (data && data.translations) {
        this.translations.set(lang, data.translations);
      } else {
        this.translations.set(lang, {});
      }

      // Store record-specific translations
      if (data && data.recordTranslations) {
        const recMap: RecordTranslations = new Map();
        Object.entries(data.recordTranslations).forEach(([fieldKey, records]) => {
          recMap.set(fieldKey, records);
        });
        this.recordTranslations.set(lang, recMap);
      } else {
        this.recordTranslations.set(lang, new Map());
      }
      
      // Store locale information if available
      if (data && data.locale) {
        locale.setLocale(data.locale);
        if (typeof window !== 'undefined') {
          try {
            localStorage.setItem(`godo_locale_${lang}`, JSON.stringify(data.locale));
          } catch {
            // Ignore storage errors
          }
        }
      }
    } catch (error) {
      // Silently fail - translations are optional
      // Set empty translations on error
      this.translations.set(lang, {});
      this.recordTranslations.set(lang, new Map());
      // Only log unexpected errors
      if (error instanceof TypeError && error.message.includes('fetch')) {
        return;
      }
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
   * Add record translations manually
   */
  addRecordTranslations(lang: LanguageCode, modelField: string, records: Record<string, string>) {
    let recMap = this.recordTranslations.get(lang);
    if (!recMap) {
      recMap = new Map();
      this.recordTranslations.set(lang, recMap);
    }
    const existing = recMap.get(modelField) || {};
    recMap.set(modelField, { ...existing, ...records });
  }

  /**
   * Get record translations map for a language
   */
  getRecordTranslations(lang: LanguageCode): RecordTranslations | undefined {
    return this.recordTranslations.get(lang);
  }

  /**
   * Translate a key with candidate language fallback
   */
  t(key: string, params?: Record<string, string | number>, langOverride?: LanguageCode): string {
    const lang = langOverride || this.getLanguage();
    const candidates = getCandidateLanguages(lang, this.fallbackLang);
    
    let translation: string | undefined;

    // Search candidate languages in fallback order
    for (const candLang of candidates) {
      const transMap = this.translations.get(candLang);
      if (transMap && transMap[key] !== undefined && transMap[key] !== '') {
        translation = transMap[key];
        break;
      }
    }
    
    // If still not found, return the key itself
    if (translation === undefined) {
      translation = key;
    }
    
    // Replace parameters in translation
    if (params) {
      Object.entries(params).forEach(([paramKey, paramValue]) => {
        translation = translation!.replace(new RegExp(`\\{${paramKey}\\}`, 'g'), String(paramValue));
      });
    }
    
    return translation;
  }

  /**
   * Translate a record field (e.g. res.partner, name, resId=1) with candidate language fallback
   */
  tRecord(
    model: string,
    field: string,
    resId?: number | string | null,
    fallbackValue?: string,
    langOverride?: LanguageCode
  ): string {
    const lang = langOverride || this.getLanguage();
    const candidates = getCandidateLanguages(lang, this.fallbackLang);
    const commaKey = `${model},${field}`;
    const dotKey = `${model}.${field}`;

    // Step 1: Look for record-specific translation if resId is provided
    if (resId !== undefined && resId !== null && String(resId) !== '') {
      const resIdStr = String(resId);
      for (const candLang of candidates) {
        const recMap = this.recordTranslations.get(candLang);
        if (recMap) {
          const fieldMap = recMap.get(commaKey) || recMap.get(dotKey);
          if (fieldMap && fieldMap[resIdStr]) {
            return fieldMap[resIdStr];
          }
        }
      }
    }

    // Step 2: Look for model-level field translation
    for (const candLang of candidates) {
      const transMap = this.translations.get(candLang);
      if (transMap) {
        if (transMap[commaKey]) {
          return transMap[commaKey];
        }
        if (transMap[dotKey]) {
          return transMap[dotKey];
        }
      }
    }

    // Step 3: Return fallback value
    return fallbackValue !== undefined ? fallbackValue : '';
  }

  /**
   * Get all available languages
   */
  async getAvailableLanguages(): Promise<LanguageCode[]> {
    try {
      const data = await apiClient.getAvailableLanguages();
      // Handle null languages array (backend returns {"languages":null} when empty)
      if (data.languages && Array.isArray(data.languages) && data.languages.length > 0) {
        return data.languages;
      }
      return [this.fallbackLang];
    } catch (error) {
      // Silently return default language on error
      if (error instanceof TypeError && error.message.includes('fetch')) {
        return [this.fallbackLang];
      }
      console.warn('Error fetching available languages:', error);
      return [this.fallbackLang];
    }
  }

  /**
   * Reset translations cache (for tests)
   */
  clear() {
    this.translations.clear();
    this.recordTranslations.clear();
    this.currentLang = 'en_US';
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

