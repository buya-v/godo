/**
 * Locale utilities for formatting dates, times, numbers, and currency
 */

export interface LocaleInfo {
  code: string;
  language: string;
  country: string;
  dateFormat: string;
  timeFormat: string;
  dateTimeFormat: string;
  decimalPoint: string;
  thousandsSep: string;
  currency: string;
}

export type DateFormatStyle = 'short' | 'medium' | 'long' | 'full';
export type TimeFormatStyle = 'short' | 'medium' | 'long';

class LocaleManager {
  private currentLocale: LocaleInfo | null = null;
  private localeCache: Map<string, LocaleInfo> = new Map();

  /**
   * Get locale information for a language code
   */
  async getLocale(lang: string): Promise<LocaleInfo> {
    // Check cache first
    if (this.localeCache.has(lang)) {
      return this.localeCache.get(lang)!;
    }

    try {
      const response = await fetch(`/api/v1/i18n/locale/${lang}`);
      if (!response.ok) {
        // Fallback to default
        return this.getDefaultLocale(lang);
      }

      const locale = await response.json();
      this.localeCache.set(lang, locale);
      return locale;
    } catch (error) {
      console.error(`Failed to load locale for ${lang}:`, error);
      return this.getDefaultLocale(lang);
    }
  }

  /**
   * Get default locale information
   */
  private getDefaultLocale(lang: string): LocaleInfo {
    // Parse language code (e.g., en_US -> en, US)
    const parts = lang.split('_');
    const language = parts[0];
    const country = parts[1] || language.toUpperCase();

    // Default locale data based on language
    const defaults: Record<string, Partial<LocaleInfo>> = {
      'en_US': {
        dateFormat: 'MM/DD/YYYY',
        timeFormat: 'hh:mm A',
        dateTimeFormat: 'MM/DD/YYYY hh:mm A',
        decimalPoint: '.',
        thousandsSep: ',',
        currency: 'USD',
      },
      'en_GB': {
        dateFormat: 'DD/MM/YYYY',
        timeFormat: 'HH:mm',
        dateTimeFormat: 'DD/MM/YYYY HH:mm',
        decimalPoint: '.',
        thousandsSep: ',',
        currency: 'GBP',
      },
      'fr_FR': {
        dateFormat: 'DD/MM/YYYY',
        timeFormat: 'HH:mm',
        dateTimeFormat: 'DD/MM/YYYY HH:mm',
        decimalPoint: ',',
        thousandsSep: ' ',
        currency: 'EUR',
      },
      'de_DE': {
        dateFormat: 'DD.MM.YYYY',
        timeFormat: 'HH:mm',
        dateTimeFormat: 'DD.MM.YYYY HH:mm',
        decimalPoint: ',',
        thousandsSep: '.',
        currency: 'EUR',
      },
      'es_ES': {
        dateFormat: 'DD/MM/YYYY',
        timeFormat: 'HH:mm',
        dateTimeFormat: 'DD/MM/YYYY HH:mm',
        decimalPoint: ',',
        thousandsSep: '.',
        currency: 'EUR',
      },
      'it_IT': {
        dateFormat: 'DD/MM/YYYY',
        timeFormat: 'HH:mm',
        dateTimeFormat: 'DD/MM/YYYY HH:mm',
        decimalPoint: ',',
        thousandsSep: '.',
        currency: 'EUR',
      },
      'pt_BR': {
        dateFormat: 'DD/MM/YYYY',
        timeFormat: 'HH:mm',
        dateTimeFormat: 'DD/MM/YYYY HH:mm',
        decimalPoint: ',',
        thousandsSep: '.',
        currency: 'BRL',
      },
      'ja_JP': {
        dateFormat: 'YYYY/MM/DD',
        timeFormat: 'HH:mm',
        dateTimeFormat: 'YYYY/MM/DD HH:mm',
        decimalPoint: '.',
        thousandsSep: ',',
        currency: 'JPY',
      },
      'zh_CN': {
        dateFormat: 'YYYY-MM-DD',
        timeFormat: 'HH:mm',
        dateTimeFormat: 'YYYY-MM-DD HH:mm',
        decimalPoint: '.',
        thousandsSep: ',',
        currency: 'CNY',
      },
      'nl_NL': {
        dateFormat: 'DD-MM-YYYY',
        timeFormat: 'HH:mm',
        dateTimeFormat: 'DD-MM-YYYY HH:mm',
        decimalPoint: ',',
        thousandsSep: '.',
        currency: 'EUR',
      },
      'ru_RU': {
        dateFormat: 'DD.MM.YYYY',
        timeFormat: 'HH:mm',
        dateTimeFormat: 'DD.MM.YYYY HH:mm',
        decimalPoint: ',',
        thousandsSep: ' ',
        currency: 'RUB',
      },
    };

    const defaultData = defaults[lang] || defaults['en_US'] || {
      dateFormat: 'DD/MM/YYYY',
      timeFormat: 'HH:mm',
      dateTimeFormat: 'DD/MM/YYYY HH:mm',
      decimalPoint: '.',
      thousandsSep: ',',
      currency: 'USD',
    };

    return {
      code: lang,
      language,
      country,
      ...defaultData,
    } as LocaleInfo;
  }

  /**
   * Convert language code to Intl locale format (en_US -> en-US)
   */
  private toIntlLocale(lang: string): string {
    return lang.replace('_', '-');
  }

  /**
   * Set current locale
   */
  setLocale(locale: LocaleInfo) {
    this.currentLocale = locale;
  }

  /**
   * Get current locale
   */
  async getCurrentLocale(): Promise<LocaleInfo> {
    if (this.currentLocale) {
      return this.currentLocale;
    }

    // Get from i18n manager
    const { i18n } = await import('./index');
    const lang = i18n.getLanguage();
    return this.getLocale(lang);
  }

  /**
   * Format a date according to locale (synchronous version)
   */
  formatDate(date: Date | string, style: DateFormatStyle = 'medium', lang?: string): string {
    const localeCode = lang || this.getCurrentLanguageSync();
    const dateObj = typeof date === 'string' ? new Date(date) : date;
    
    if (isNaN(dateObj.getTime())) {
      return ''; // Invalid date
    }

    const intlLocale = this.toIntlLocale(localeCode);
    
    const options: Intl.DateTimeFormatOptions = {
      ...this.getDateFormatOptions(style),
    };

    const formatter = new Intl.DateTimeFormat(intlLocale, options);
    return formatter.format(dateObj);
  }

  /**
   * Format a date according to locale (async version with locale loading)
   */
  async formatDateAsync(date: Date | string, style: DateFormatStyle = 'medium', lang?: string): Promise<string> {
    const locale = lang ? await this.getLocale(lang) : await this.getCurrentLocale();
    const dateObj = typeof date === 'string' ? new Date(date) : date;

    if (isNaN(dateObj.getTime())) {
      return ''; // Invalid date
    }

    const intlLocale = this.toIntlLocale(locale.code);
    
    const options: Intl.DateTimeFormatOptions = {
      ...this.getDateFormatOptions(style),
    };

    const formatter = new Intl.DateTimeFormat(intlLocale, options);
    return formatter.format(dateObj);
  }

  /**
   * Get date format options for a style
   */
  private getDateFormatOptions(style: DateFormatStyle): Intl.DateTimeFormatOptions {
    switch (style) {
      case 'short':
        return { year: 'numeric', month: 'numeric', day: 'numeric' };
      case 'medium':
        return { year: 'numeric', month: 'short', day: 'numeric' };
      case 'long':
        return { year: 'numeric', month: 'long', day: 'numeric' };
      case 'full':
        return { weekday: 'long', year: 'numeric', month: 'long', day: 'numeric' };
      default:
        return { year: 'numeric', month: 'short', day: 'numeric' };
    }
  }

  /**
   * Format a time according to locale (synchronous version)
   */
  formatTime(date: Date | string, style: TimeFormatStyle = 'short', lang?: string): string {
    const localeCode = lang || this.getCurrentLanguageSync();
    const dateObj = typeof date === 'string' ? new Date(date) : date;

    if (isNaN(dateObj.getTime())) {
      return ''; // Invalid date
    }

    const intlLocale = this.toIntlLocale(localeCode);
    
    const options: Intl.DateTimeFormatOptions = {
      ...this.getTimeFormatOptions(style, localeCode),
    };

    const formatter = new Intl.DateTimeFormat(intlLocale, options);
    return formatter.format(dateObj);
  }

  /**
   * Format a time according to locale (async version)
   */
  async formatTimeAsync(date: Date | string, style: TimeFormatStyle = 'short', lang?: string): Promise<string> {
    const locale = lang ? await this.getLocale(lang) : await this.getCurrentLocale();
    const dateObj = typeof date === 'string' ? new Date(date) : date;

    if (isNaN(dateObj.getTime())) {
      return ''; // Invalid date
    }

    const intlLocale = this.toIntlLocale(locale.code);
    
    const options: Intl.DateTimeFormatOptions = {
      ...this.getTimeFormatOptions(style, locale.code),
    };

    const formatter = new Intl.DateTimeFormat(intlLocale, options);
    return formatter.format(dateObj);
  }

  /**
   * Get time format options for a style
   */
  private getTimeFormatOptions(style: TimeFormatStyle, lang: string): Intl.DateTimeFormatOptions {
    // Detect if locale uses 12-hour format (US, Canada, etc.)
    const use12Hour = lang.startsWith('en_US') || lang.startsWith('en_CA');
    
    const base: Intl.DateTimeFormatOptions = {
      hour: 'numeric',
      minute: '2-digit',
      hour12: use12Hour,
    };

    switch (style) {
      case 'short':
        return base;
      case 'medium':
        return { ...base, second: '2-digit' };
      case 'long':
        return { ...base, second: '2-digit', timeZoneName: 'short' };
      default:
        return base;
    }
  }

  /**
   * Format a date and time according to locale (synchronous version)
   */
  formatDateTime(date: Date | string, style: DateFormatStyle = 'medium', lang?: string): string {
    const localeCode = lang || this.getCurrentLanguageSync();
    const dateObj = typeof date === 'string' ? new Date(date) : date;

    if (isNaN(dateObj.getTime())) {
      return ''; // Invalid date
    }

    const intlLocale = this.toIntlLocale(localeCode);
    
    const dateOptions = this.getDateFormatOptions(style);
    const timeOptions = this.getTimeFormatOptions('short', localeCode);
    
    const options: Intl.DateTimeFormatOptions = {
      ...dateOptions,
      ...timeOptions,
    };

    const formatter = new Intl.DateTimeFormat(intlLocale, options);
    return formatter.format(dateObj);
  }

  /**
   * Format a date and time according to locale (async version)
   */
  async formatDateTimeAsync(date: Date | string, style: DateFormatStyle = 'medium', lang?: string): Promise<string> {
    const locale = lang ? await this.getLocale(lang) : await this.getCurrentLocale();
    const dateObj = typeof date === 'string' ? new Date(date) : date;

    if (isNaN(dateObj.getTime())) {
      return ''; // Invalid date
    }

    const intlLocale = this.toIntlLocale(locale.code);
    
    const dateOptions = this.getDateFormatOptions(style);
    const timeOptions = this.getTimeFormatOptions('short', locale.code);
    
    const options: Intl.DateTimeFormatOptions = {
      ...dateOptions,
      ...timeOptions,
    };

    const formatter = new Intl.DateTimeFormat(intlLocale, options);
    return formatter.format(dateObj);
  }

  /**
   * Format a number according to locale (synchronous version)
   */
  formatNumber(num: number, options?: Intl.NumberFormatOptions, lang?: string): string {
    const localeCode = lang || this.getCurrentLanguageSync();
    const intlLocale = this.toIntlLocale(localeCode);

    const defaultOptions: Intl.NumberFormatOptions = {
      minimumFractionDigits: 0,
      maximumFractionDigits: 2,
    };

    const formatter = new Intl.NumberFormat(intlLocale, { ...defaultOptions, ...options });
    return formatter.format(num);
  }

  /**
   * Format a number according to locale (async version)
   */
  async formatNumberAsync(num: number, decimals: number = 2, lang?: string): Promise<string> {
    const locale = lang ? await this.getLocale(lang) : await this.getCurrentLocale();

    const formatter = new Intl.NumberFormat(this.toIntlLocale(locale.code), {
      minimumFractionDigits: decimals,
      maximumFractionDigits: decimals,
    });

    return formatter.format(num);
  }

  /**
   * Format a currency amount according to locale (synchronous version)
   */
  formatCurrency(amount: number, currency?: string, lang?: string): string {
    const localeCode = lang || this.getCurrentLanguageSync();
    const intlLocale = this.toIntlLocale(localeCode);
    
    // Get currency from locale if not provided
    let currencyCode = currency;
    if (!currencyCode) {
      const localeInfo = this.localeCache.get(localeCode);
      currencyCode = localeInfo?.currency || 'USD';
    }

    const formatter = new Intl.NumberFormat(intlLocale, {
      style: 'currency',
      currency: currencyCode,
    });

    return formatter.format(amount);
  }

  /**
   * Format a currency amount according to locale (async version)
   */
  async formatCurrencyAsync(amount: number, lang?: string): Promise<string> {
    const locale = lang ? await this.getLocale(lang) : await this.getCurrentLocale();

    const formatter = new Intl.NumberFormat(this.toIntlLocale(locale.code), {
      style: 'currency',
      currency: locale.currency,
    });

    return formatter.format(amount);
  }

  /**
   * Format relative time (e.g., "2 hours ago", "in 3 days")
   */
  formatRelativeTime(date: Date | string, lang?: string): string {
    const localeCode = lang || this.getCurrentLanguageSync();
    const intlLocale = this.toIntlLocale(localeCode);
    const dateObj = typeof date === 'string' ? new Date(date) : date;
    const now = new Date();

    if (isNaN(dateObj.getTime())) {
      return ''; // Invalid date
    }

    const diffMs = dateObj.getTime() - now.getTime();
    const diffSeconds = Math.floor(diffMs / 1000);
    const diffMinutes = Math.floor(diffSeconds / 60);
    const diffHours = Math.floor(diffMinutes / 60);
    const diffDays = Math.floor(diffHours / 24);

    // Use Intl.RelativeTimeFormat if available
    if (typeof Intl.RelativeTimeFormat !== 'undefined') {
      const rtf = new Intl.RelativeTimeFormat(intlLocale, { numeric: 'auto' });
      
      if (Math.abs(diffDays) >= 1) {
        return rtf.format(diffDays, 'day');
      } else if (Math.abs(diffHours) >= 1) {
        return rtf.format(diffHours, 'hour');
      } else if (Math.abs(diffMinutes) >= 1) {
        return rtf.format(diffMinutes, 'minute');
      } else {
        return rtf.format(diffSeconds, 'second');
      }
    }

    // Fallback to simple English formatting
    if (Math.abs(diffDays) >= 1) {
      return diffDays > 0 ? `in ${diffDays} day${diffDays !== 1 ? 's' : ''}` : `${Math.abs(diffDays)} day${Math.abs(diffDays) !== 1 ? 's' : ''} ago`;
    } else if (Math.abs(diffHours) >= 1) {
      return diffHours > 0 ? `in ${diffHours} hour${diffHours !== 1 ? 's' : ''}` : `${Math.abs(diffHours)} hour${Math.abs(diffHours) !== 1 ? 's' : ''} ago`;
    } else if (Math.abs(diffMinutes) >= 1) {
      return diffMinutes > 0 ? `in ${diffMinutes} minute${diffMinutes !== 1 ? 's' : ''}` : `${Math.abs(diffMinutes)} minute${Math.abs(diffMinutes) !== 1 ? 's' : ''} ago`;
    } else {
      return 'just now';
    }
  }

  /**
   * Get current language synchronously (from i18n manager)
   */
  private getCurrentLanguageSync(): string {
    try {
      // Try to get from i18n manager synchronously
      if (typeof window !== 'undefined') {
        // Check URL first
        const urlParams = new URLSearchParams(window.location.search);
        const langFromUrl = urlParams.get('lang');
        if (langFromUrl) {
          return langFromUrl;
        }

        // Check localStorage
        try {
          const userString = localStorage.getItem('auth_user');
          if (userString) {
            const user = JSON.parse(userString);
            if (user?.lang) {
              return user.lang;
            }
          }
        } catch (e) {
          // Ignore
        }

        const langFromStorage = localStorage.getItem('godo_lang');
        if (langFromStorage) {
          return langFromStorage;
        }
      }
    } catch (e) {
      // Ignore errors
    }

    return 'en_US'; // Default fallback
  }
}

// Export singleton instance
export const locale = new LocaleManager();

