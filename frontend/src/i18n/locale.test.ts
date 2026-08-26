/**
 * Unit tests for locale utilities
 */
import { describe, it, expect, beforeEach } from 'vitest';
import { locale, LocaleInfo } from './locale';

describe('LocaleManager', () => {
  describe('formatDate', () => {
    const testDate = new Date('2024-03-15T10:30:00Z');

    it('formats date in short style for en_US', () => {
      const result = locale.formatDate(testDate, 'short', 'en_US');
      // Intl.DateTimeFormat uses system locale-aware formatting
      expect(result).toBeTruthy();
      expect(result).toContain('2024');
    });

    it('formats date in medium style for en_US', () => {
      const result = locale.formatDate(testDate, 'medium', 'en_US');
      expect(result).toBeTruthy();
      expect(result).toContain('2024');
    });

    it('formats date in long style for en_US', () => {
      const result = locale.formatDate(testDate, 'long', 'en_US');
      expect(result).toBeTruthy();
      expect(result).toContain('2024');
      expect(result).toContain('March');
    });

    it('formats date in full style for en_US', () => {
      const result = locale.formatDate(testDate, 'full', 'en_US');
      expect(result).toBeTruthy();
      expect(result).toContain('2024');
      expect(result).toContain('March');
      expect(result).toContain('Friday');
    });

    it('formats date string input', () => {
      const result = locale.formatDate('2024-03-15', 'short', 'en_US');
      expect(result).toBeTruthy();
      expect(result).toContain('2024');
    });

    it('returns empty string for invalid date', () => {
      const result = locale.formatDate('invalid', 'short', 'en_US');
      expect(result).toBe('');
    });

    it('formats date for different locales', () => {
      const frResult = locale.formatDate(testDate, 'short', 'fr_FR');
      const deResult = locale.formatDate(testDate, 'short', 'de_DE');

      expect(frResult).toBeTruthy();
      expect(deResult).toBeTruthy();
      // Both should contain the year
      expect(frResult).toContain('2024');
      expect(deResult).toContain('2024');
    });
  });

  describe('formatTime', () => {
    const testDate = new Date('2024-03-15T14:30:00Z');

    it('formats time in short style', () => {
      const result = locale.formatTime(testDate, 'short', 'en_US');
      expect(result).toBeTruthy();
      // Should contain hour and minute
      expect(result).toMatch(/\d{1,2}:\d{2}/);
    });

    it('formats time in medium style (with seconds)', () => {
      const result = locale.formatTime(testDate, 'medium', 'en_US');
      expect(result).toBeTruthy();
    });

    it('formats time in long style (with timezone)', () => {
      const result = locale.formatTime(testDate, 'long', 'en_US');
      expect(result).toBeTruthy();
    });

    it('returns empty string for invalid time', () => {
      const result = locale.formatTime('invalid', 'short', 'en_US');
      expect(result).toBe('');
    });

    it('formats time string input', () => {
      const result = locale.formatTime('2024-03-15T14:30:00Z', 'short', 'en_US');
      expect(result).toBeTruthy();
      expect(result).toMatch(/\d{1,2}:\d{2}/);
    });
  });

  describe('formatDateTime', () => {
    const testDate = new Date('2024-03-15T14:30:00Z');

    it('formats datetime in medium style', () => {
      const result = locale.formatDateTime(testDate, 'medium', 'en_US');
      expect(result).toBeTruthy();
      expect(result).toContain('2024');
      expect(result).toMatch(/\d{1,2}:\d{2}/);
    });

    it('returns empty string for invalid datetime', () => {
      const result = locale.formatDateTime('invalid', 'medium', 'en_US');
      expect(result).toBe('');
    });
  });

  describe('formatNumber', () => {
    it('formats integer numbers', () => {
      const result = locale.formatNumber(1234567, {}, 'en_US');
      expect(result).toBe('1,234,567');
    });

    it('formats decimal numbers with default decimals', () => {
      const result = locale.formatNumber(1234.567, {}, 'en_US');
      expect(result).toBe('1,234.57'); // Rounded to 2 decimals by default
    });

    it('formats numbers with custom decimal places', () => {
      const result = locale.formatNumber(1234.5, { minimumFractionDigits: 3, maximumFractionDigits: 3 }, 'en_US');
      expect(result).toBe('1,234.500');
    });

    it('formats numbers for different locales', () => {
      const frResult = locale.formatNumber(1234.56, { minimumFractionDigits: 2, maximumFractionDigits: 2 }, 'fr_FR');
      const deResult = locale.formatNumber(1234.56, { minimumFractionDigits: 2, maximumFractionDigits: 2 }, 'de_DE');

      // French uses non-breaking space as thousands separator and comma for decimal
      expect(frResult).toMatch(/1.234,56|1 234,56/);
      // German uses period as thousands separator and comma for decimal
      expect(deResult).toMatch(/1.234,56|1 234,56/);
    });

    it('formats zero', () => {
      const result = locale.formatNumber(0, {}, 'en_US');
      expect(result).toBe('0');
    });

    it('formats negative numbers', () => {
      const result = locale.formatNumber(-1234.56, {}, 'en_US');
      expect(result).toContain('-');
      expect(result).toContain('1,234');
    });
  });

  describe('formatCurrency', () => {
    it('formats USD currency', () => {
      const result = locale.formatCurrency(1234.56, 'USD', 'en_US');
      expect(result).toContain('$');
      expect(result).toContain('1,234');
    });

    it('formats EUR currency', () => {
      const result = locale.formatCurrency(1234.56, 'EUR', 'de_DE');
      expect(result).toContain('€');
    });

    it('formats GBP currency', () => {
      const result = locale.formatCurrency(1234.56, 'GBP', 'en_GB');
      expect(result).toContain('£');
    });

    it('formats negative currency', () => {
      const result = locale.formatCurrency(-1234.56, 'USD', 'en_US');
      expect(result).toContain('$');
      expect(result).toMatch(/-|−|\(/); // Different locales show negative differently
    });

    it('formats zero currency', () => {
      const result = locale.formatCurrency(0, 'USD', 'en_US');
      expect(result).toContain('$');
      expect(result).toContain('0');
    });
  });

  describe('formatRelativeTime', () => {
    it('formats time in the past (seconds)', () => {
      const pastDate = new Date(Date.now() - 30 * 1000); // 30 seconds ago
      const result = locale.formatRelativeTime(pastDate, 'en_US');
      expect(result).toBeTruthy();
      // Should be something like "30 seconds ago" or "just now"
    });

    it('formats time in the past (minutes)', () => {
      const pastDate = new Date(Date.now() - 5 * 60 * 1000); // 5 minutes ago
      const result = locale.formatRelativeTime(pastDate, 'en_US');
      expect(result).toBeTruthy();
      // Should be something like "5 minutes ago" or "yesterday" depending on implementation
      expect(result.toLowerCase()).toMatch(/minute|ago|yesterday/);
    });

    it('formats time in the past (hours)', () => {
      const pastDate = new Date(Date.now() - 3 * 60 * 60 * 1000); // 3 hours ago
      const result = locale.formatRelativeTime(pastDate, 'en_US');
      expect(result).toBeTruthy();
      // Should be something like "3 hours ago" or "yesterday" depending on implementation
      expect(result.toLowerCase()).toMatch(/hour|ago|yesterday/);
    });

    it('formats time in the past (days)', () => {
      const pastDate = new Date(Date.now() - 2 * 24 * 60 * 60 * 1000); // 2 days ago
      const result = locale.formatRelativeTime(pastDate, 'en_US');
      expect(result).toBeTruthy();
      expect(result.toLowerCase()).toContain('day');
    });

    it('formats time in the future', () => {
      const futureDate = new Date(Date.now() + 2 * 24 * 60 * 60 * 1000); // 2 days from now
      const result = locale.formatRelativeTime(futureDate, 'en_US');
      expect(result).toBeTruthy();
      expect(result.toLowerCase()).toMatch(/in|day/);
    });

    it('returns empty string for invalid date', () => {
      const result = locale.formatRelativeTime('invalid', 'en_US');
      expect(result).toBe('');
    });
  });

  describe('getLocale', () => {
    it('returns locale info for known locale', async () => {
      // This will use the default locale since we're not fetching from API
      const info = await locale.getLocale('en_US');
      expect(info).toBeDefined();
      expect(info.code).toBe('en_US');
      expect(info.currency).toBe('USD');
    });

    it('returns default locale for unknown locale', async () => {
      const info = await locale.getLocale('unknown_XX');
      expect(info).toBeDefined();
      expect(info.code).toBe('unknown_XX');
    });
  });

  describe('default locales', () => {
    it('has correct en_US defaults', async () => {
      const info = await locale.getLocale('en_US');
      expect(info.dateFormat).toBe('MM/DD/YYYY');
      expect(info.decimalPoint).toBe('.');
      expect(info.thousandsSep).toBe(',');
      expect(info.currency).toBe('USD');
    });

    it('has correct en_GB defaults', async () => {
      const info = await locale.getLocale('en_GB');
      expect(info.dateFormat).toBe('DD/MM/YYYY');
      expect(info.currency).toBe('GBP');
    });

    it('has correct fr_FR defaults', async () => {
      const info = await locale.getLocale('fr_FR');
      expect(info.decimalPoint).toBe(',');
      expect(info.thousandsSep).toBe(' ');
      expect(info.currency).toBe('EUR');
    });

    it('has correct de_DE defaults', async () => {
      const info = await locale.getLocale('de_DE');
      expect(info.dateFormat).toBe('DD.MM.YYYY');
      expect(info.decimalPoint).toBe(',');
      expect(info.thousandsSep).toBe('.');
      expect(info.currency).toBe('EUR');
    });

    it('has correct es_ES defaults', async () => {
      const info = await locale.getLocale('es_ES');
      expect(info.decimalPoint).toBe(',');
      expect(info.currency).toBe('EUR');
    });

    it('has correct it_IT defaults', async () => {
      const info = await locale.getLocale('it_IT');
      expect(info.decimalPoint).toBe(',');
      expect(info.currency).toBe('EUR');
    });
  });

  describe('getSupportedLocales', () => {
    it('returns supported locales list', async () => {
      const locales = await locale.getSupportedLocales();
      expect(locales.length).toBeGreaterThan(0);
      const enUS = locales.find(l => l.code === 'en_US');
      expect(enUS).toBeDefined();
      expect(enUS?.currency).toBe('USD');
    });
  });

  describe('getLocaleSync', () => {
    it('returns default locale synchronously', () => {
      const info = locale.getLocaleSync('en_US');
      expect(info).toBeDefined();
      expect(info.code).toBe('en_US');
      expect(info.currency).toBe('USD');
    });

    it('returns cached locale synchronously after getLocale', async () => {
      await locale.getLocale('de_DE');
      const info = locale.getLocaleSync('de_DE');
      expect(info.code).toBe('de_DE');
      expect(info.currency).toBe('EUR');
    });
  });

  describe('API-based formatting methods', () => {
    beforeEach(() => {
      locale.clearCache();
    });

    it('formatDateViaAPI calls API endpoint and returns formatted date', async () => {
      const fetchSpy = vi.spyOn(global, 'fetch').mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          date: '2024-03-15',
          formatted: '15/03/2024',
          locale: 'fr_FR',
        }),
      } as Response);

      const result = await locale.formatDateViaAPI('2024-03-15', 'fr_FR');
      expect(result).toBe('15/03/2024');
      expect(fetchSpy).toHaveBeenCalled();
      fetchSpy.mockRestore();
    });

    it('formatTimeViaAPI calls API endpoint and returns formatted time', async () => {
      const fetchSpy = vi.spyOn(global, 'fetch').mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          time: '14:30:00',
          formatted: '14:30',
          locale: 'fr_FR',
        }),
      } as Response);

      const result = await locale.formatTimeViaAPI('14:30:00', 'fr_FR');
      expect(result).toBe('14:30');
      fetchSpy.mockRestore();
    });

    it('formatDateTimeViaAPI calls API endpoint and returns formatted datetime', async () => {
      const fetchSpy = vi.spyOn(global, 'fetch').mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          datetime: '2024-03-15T14:30:00Z',
          formatted: '15/03/2024 14:30',
          locale: 'fr_FR',
        }),
      } as Response);

      const result = await locale.formatDateTimeViaAPI('2024-03-15T14:30:00Z', 'fr_FR');
      expect(result).toBe('15/03/2024 14:30');
      fetchSpy.mockRestore();
    });

    it('formatNumberViaAPI calls API endpoint and returns formatted number', async () => {
      const fetchSpy = vi.spyOn(global, 'fetch').mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          number: '1234.56',
          formatted: '1 234,56',
          locale: 'fr_FR',
        }),
      } as Response);

      const result = await locale.formatNumberViaAPI(1234.56, 2, 'fr_FR');
      expect(result).toBe('1 234,56');
      fetchSpy.mockRestore();
    });

    it('formatCurrencyViaAPI calls API endpoint and returns formatted currency', async () => {
      const fetchSpy = vi.spyOn(global, 'fetch').mockResolvedValueOnce({
        ok: true,
        json: async () => ({
          amount: '1234.56',
          formatted: '1 234,56 €',
          locale: 'fr_FR',
          currency: 'EUR',
        }),
      } as Response);

      const result = await locale.formatCurrencyViaAPI(1234.56, 'fr_FR');
      expect(result).toBe('1 234,56 €');
      fetchSpy.mockRestore();
    });
  });
});
