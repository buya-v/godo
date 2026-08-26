/**
 * Unit tests for I18nManager
 * @vitest-environment jsdom
 */
import { describe, it, expect, beforeEach, vi, afterEach } from 'vitest';

// Set up localStorage mock before importing i18n
const localStorageData: Record<string, string> = {};
const localStorageMock = {
  getItem: vi.fn((key: string) => localStorageData[key] || null),
  setItem: vi.fn((key: string, value: string) => { localStorageData[key] = value; }),
  removeItem: vi.fn((key: string) => { delete localStorageData[key]; }),
  clear: vi.fn(() => { Object.keys(localStorageData).forEach(key => delete localStorageData[key]); }),
  length: 0,
  key: vi.fn((_index: number) => null),
};

Object.defineProperty(window, 'localStorage', {
  value: localStorageMock,
  writable: true,
  configurable: true,
});

// Mock fetch
const mockFetch = vi.fn();
vi.stubGlobal('fetch', mockFetch);

// Now import the module
import { i18n } from './index';

describe('I18nManager', () => {
  beforeEach(() => {
    mockFetch.mockReset();
    // Clear localStorage mock data
    Object.keys(localStorageData).forEach(key => delete localStorageData[key]);
    localStorageMock.getItem.mockClear();
    localStorageMock.setItem.mockClear();
    // Clear URL params
    const url = new URL(window.location.href);
    url.searchParams.delete('lang');
    window.history.replaceState({}, '', url.toString());
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  describe('getLanguage', () => {
    it('returns default language when nothing is set', () => {
      const lang = i18n.getLanguage();
      expect(lang).toBeTruthy();
    });

    it('returns language from localStorage', () => {
      localStorageData['godo_lang'] = 'fr_FR';
      const lang = i18n.getLanguage();
      expect(lang).toBe('fr_FR');
    });

    it('returns language from user profile in localStorage', () => {
      localStorageData['auth_user'] = JSON.stringify({ lang: 'de_DE' });
      const lang = i18n.getLanguage();
      expect(lang).toBe('de_DE');
    });
  });

  describe('setLanguage', () => {
    it('stores language in localStorage', () => {
      i18n.setLanguage('es_ES');
      expect(localStorageData['godo_lang']).toBe('es_ES');
    });

    it('updates URL with language parameter', () => {
      i18n.setLanguage('it_IT');
      const urlParams = new URLSearchParams(window.location.search);
      expect(urlParams.get('lang')).toBe('it_IT');
    });
  });

  describe('t (translate)', () => {
    beforeEach(() => {
      // Add some test translations
      i18n.addTranslations('en_US', {
        'hello': 'Hello',
        'greeting': 'Hello, {name}!',
        'count': 'You have {count} items',
      });
      i18n.setLanguage('en_US');
    });

    it('returns translation for existing key', () => {
      const result = i18n.t('hello');
      expect(result).toBe('Hello');
    });

    it('returns key when translation not found', () => {
      const result = i18n.t('unknown_key');
      expect(result).toBe('unknown_key');
    });

    it('replaces parameters in translation', () => {
      const result = i18n.t('greeting', { name: 'World' });
      expect(result).toBe('Hello, World!');
    });

    it('replaces numeric parameters', () => {
      const result = i18n.t('count', { count: 5 });
      expect(result).toBe('You have 5 items');
    });

    it('handles multiple parameters', () => {
      i18n.addTranslations('en_US', {
        'message': '{user} sent {count} messages to {recipient}',
      });
      const result = i18n.t('message', { user: 'Alice', count: 3, recipient: 'Bob' });
      expect(result).toBe('Alice sent 3 messages to Bob');
    });
  });

  describe('addTranslations', () => {
    it('adds new translations', () => {
      i18n.addTranslations('test_lang', {
        'key1': 'value1',
        'key2': 'value2',
      });
      i18n.setLanguage('test_lang');
      expect(i18n.t('key1')).toBe('value1');
      expect(i18n.t('key2')).toBe('value2');
    });

    it('merges with existing translations', () => {
      i18n.addTranslations('merge_test', {
        'existing': 'original',
      });
      i18n.addTranslations('merge_test', {
        'new': 'added',
      });
      i18n.setLanguage('merge_test');
      expect(i18n.t('existing')).toBe('original');
      expect(i18n.t('new')).toBe('added');
    });

    it('overwrites duplicate keys', () => {
      i18n.addTranslations('overwrite_test', {
        'key': 'original',
      });
      i18n.addTranslations('overwrite_test', {
        'key': 'updated',
      });
      i18n.setLanguage('overwrite_test');
      expect(i18n.t('key')).toBe('updated');
    });
  });

  describe('loadTranslations', () => {
    it('loads translations from API', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          translations: {
            'api_key': 'API Value',
          },
          locale: {
            code: 'en_US',
            currency: 'USD',
          },
        }),
      });

      await i18n.loadTranslations('en_US');
      i18n.setLanguage('en_US');
      expect(i18n.t('api_key')).toBe('API Value');
    });

    it('handles API error gracefully', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 500,
      });

      // Should not throw
      await expect(i18n.loadTranslations('error_lang')).resolves.not.toThrow();
    });

    it('handles network error gracefully', async () => {
      mockFetch.mockRejectedValueOnce(new TypeError('fetch failed'));

      // Should not throw
      await expect(i18n.loadTranslations('network_error')).resolves.not.toThrow();
    });

    it('sets empty translations on failure', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 404,
      });

      await i18n.loadTranslations('missing_lang');
      i18n.setLanguage('missing_lang');
      // Should return key when no translations
      expect(i18n.t('any_key')).toBe('any_key');
    });
  });

  describe('getAvailableLanguages', () => {
    it('returns languages from API', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          languages: ['en_US', 'fr_FR', 'de_DE'],
        }),
      });

      const languages = await i18n.getAvailableLanguages();
      expect(languages).toContain('en_US');
      expect(languages).toContain('fr_FR');
      expect(languages).toContain('de_DE');
    });

    it('returns default language on API error', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 500,
      });

      const languages = await i18n.getAvailableLanguages();
      expect(languages).toContain('en_US');
    });

    it('handles null languages array', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          languages: null,
        }),
      });

      const languages = await i18n.getAvailableLanguages();
      expect(languages).toContain('en_US');
    });

    it('handles empty languages array', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          languages: [],
        }),
      });

      const languages = await i18n.getAvailableLanguages();
      expect(languages).toContain('en_US');
    });
  });

  describe('candidate language fallback', () => {
    beforeEach(() => {
      i18n.clear();
    });

    it('falls back to base language when regional language translation is missing', () => {
      // fr has the translation, but fr_CA does not
      i18n.addTranslations('fr', {
        'save': 'Enregistrer',
      });
      i18n.setLanguage('fr_CA');
      expect(i18n.t('save')).toBe('Enregistrer');
    });

    it('falls back to default fallback language (en_US) when neither regional nor base is found', () => {
      i18n.addTranslations('en_US', {
        'cancel': 'Cancel',
      });
      i18n.setLanguage('de_DE');
      expect(i18n.t('cancel')).toBe('Cancel');
    });

    it('prefers exact regional match over base language and default fallback', () => {
      i18n.addTranslations('en_US', { 'color': 'Color' });
      i18n.addTranslations('en', { 'color': 'Color' });
      i18n.addTranslations('en_GB', { 'color': 'Colour' });

      i18n.setLanguage('en_GB');
      expect(i18n.t('color')).toBe('Colour');
    });
  });

  describe('tRecord (record field translations)', () => {
    beforeEach(() => {
      i18n.clear();
    });

    it('translates specific record when record translation exists', () => {
      i18n.addRecordTranslations('fr_FR', 'product.product,name', {
        '1': 'Ordinateur portable',
        '2': 'Souris sans fil',
      });
      i18n.setLanguage('fr_FR');

      expect(i18n.tRecord('product.product', 'name', 1, 'Laptop')).toBe('Ordinateur portable');
      expect(i18n.tRecord('product.product', 'name', 2, 'Mouse')).toBe('Souris sans fil');
    });

    it('supports dot-separated model.field notation in record translation', () => {
      i18n.addRecordTranslations('es_ES', 'res.partner.name', {
        '10': 'Acme España',
      });
      i18n.setLanguage('es_ES');

      expect(i18n.tRecord('res.partner', 'name', 10, 'Acme Spain')).toBe('Acme España');
    });

    it('falls back to base language record translation', () => {
      i18n.addRecordTranslations('fr', 'product.product,name', {
        '5': 'Bureau',
      });
      i18n.setLanguage('fr_BE');

      expect(i18n.tRecord('product.product', 'name', 5, 'Desk')).toBe('Bureau');
    });

    it('falls back to model-level translation when record-specific translation is not found', () => {
      i18n.addTranslations('fr_FR', {
        'product.product,name': 'Nom du produit',
      });
      i18n.setLanguage('fr_FR');

      // resId 99 has no record-specific translation
      expect(i18n.tRecord('product.product', 'name', 99, 'Fallback Desk')).toBe('Nom du produit');
    });

    it('returns provided fallback value when neither record nor model translation exists', () => {
      i18n.setLanguage('fr_FR');
      expect(i18n.tRecord('product.product', 'name', 999, 'Default Product Name')).toBe('Default Product Name');
    });
  });
});

