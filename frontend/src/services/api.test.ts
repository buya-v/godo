/**
 * Unit tests for ApiClient i18n methods
 * @vitest-environment jsdom
 */
import { describe, it, expect, beforeEach, vi, afterEach } from 'vitest';
import apiClient from './api';

describe('ApiClient i18n methods', () => {
  const mockFetch = vi.fn();

  beforeEach(() => {
    mockFetch.mockReset();
    vi.stubGlobal('fetch', mockFetch);
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('getTranslations fetches translations for given language', async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        lang: 'fr_FR',
        translations: { hello: 'Bonjour' },
        recordTranslations: { 'product.product,name': { '1': 'Ordinateur' } },
        locale: { code: 'fr_FR', language: 'fr', country: 'FR', currency: 'EUR' },
      }),
    });

    const result = await apiClient.getTranslations('fr_FR');
    expect(result.lang).toBe('fr_FR');
    expect(result.translations.hello).toBe('Bonjour');
    expect(result.recordTranslations?.['product.product,name']['1']).toBe('Ordinateur');
    expect(result.locale.currency).toBe('EUR');
    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining('/i18n/fr_FR'),
      expect.anything()
    );
  });

  it('setTranslation posts translation payload', async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        message: 'Translation set successfully',
      }),
    });

    const result = await apiClient.setTranslation({
      name: 'product.product,name',
      res_id: 1,
      lang: 'fr_FR',
      value: 'Ordinateur',
    });

    expect(result.message).toBe('Translation set successfully');
    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining('/i18n/translation'),
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({
          name: 'product.product,name',
          res_id: 1,
          lang: 'fr_FR',
          value: 'Ordinateur',
        }),
      })
    );
  });

  it('getAvailableLanguages fetches language list', async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        languages: ['en_US', 'fr_FR', 'de_DE'],
      }),
    });

    const result = await apiClient.getAvailableLanguages();
    expect(result.languages).toEqual(['en_US', 'fr_FR', 'de_DE']);
  });

  it('getSupportedLocales fetches supported locales list', async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        locales: [
          { code: 'en_US', currency: 'USD' },
          { code: 'de_DE', currency: 'EUR' },
        ],
      }),
    });

    const result = await apiClient.getSupportedLocales();
    expect(result.locales).toHaveLength(2);
    expect(result.locales[0].code).toBe('en_US');
  });

  it('listTranslations sends query params for filtering and pagination', async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        translations: [{ id: 1, name: 'partner.name', lang: 'fr_FR', value: 'Nom' }],
        total: 1,
        limit: 10,
        offset: 0,
      }),
    });

    const result = await apiClient.listTranslations({
      lang: 'fr_FR',
      search: 'partner',
      limit: 10,
      offset: 0,
    });

    expect(result.translations).toHaveLength(1);
    expect(result.total).toBe(1);
    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining('/i18n/translations?lang=fr_FR&search=partner&limit=10&offset=0'),
      expect.anything()
    );
  });

  it('deleteTranslation calls DELETE on translation ID', async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        message: 'Translation deleted successfully',
      }),
    });

    const result = await apiClient.deleteTranslation(42);
    expect(result.message).toBe('Translation deleted successfully');
    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining('/i18n/translation/42'),
      expect.objectContaining({
        method: 'DELETE',
      })
    );
  });

  it('getLocale fetches locale for given language code', async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        code: 'ja_JP',
        language: 'ja',
        country: 'JP',
        currency: 'JPY',
      }),
    });

    const result = await apiClient.getLocale('ja_JP');
    expect(result.code).toBe('ja_JP');
    expect(result.currency).toBe('JPY');
    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining('/i18n/locale/ja_JP'),
      expect.anything()
    );
  });

  it('formatDate formats date via API', async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        date: '2024-03-15',
        formatted: '15/03/2024',
        locale: 'fr_FR',
      }),
    });

    const result = await apiClient.formatDate({ date: '2024-03-15', lang: 'fr_FR' });
    expect(result.formatted).toBe('15/03/2024');
    expect(mockFetch).toHaveBeenCalledWith(
      expect.stringContaining('/i18n/format/date?date=2024-03-15&lang=fr_FR'),
      expect.anything()
    );
  });

  it('formatTime formats time via API', async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        time: '14:30:00',
        formatted: '14:30',
        locale: 'fr_FR',
      }),
    });

    const result = await apiClient.formatTime({ time: '14:30:00', lang: 'fr_FR' });
    expect(result.formatted).toBe('14:30');
  });

  it('formatDateTime formats datetime via API', async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        datetime: '2024-03-15T14:30:00Z',
        formatted: '15/03/2024 14:30',
        locale: 'fr_FR',
      }),
    });

    const result = await apiClient.formatDateTime({ datetime: '2024-03-15T14:30:00Z', lang: 'fr_FR' });
    expect(result.formatted).toBe('15/03/2024 14:30');
  });

  it('formatNumber formats number with decimals via API', async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        number: '1234.567',
        formatted: '1 234,57',
        locale: 'fr_FR',
      }),
    });

    const result = await apiClient.formatNumber({ number: 1234.567, decimals: 2, lang: 'fr_FR' });
    expect(result.formatted).toBe('1 234,57');
  });

  it('formatCurrency formats currency amount via API', async () => {
    mockFetch.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        amount: '1234.56',
        formatted: '1 234,56 €',
        locale: 'fr_FR',
        currency: 'EUR',
      }),
    });

    const result = await apiClient.formatCurrency({ amount: 1234.56, lang: 'fr_FR' });
    expect(result.formatted).toBe('1 234,56 €');
    expect(result.currency).toBe('EUR');
  });
});
