import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { logRequest, logResponse, logError } from './apiDebug';

describe('apiDebug', () => {
  let consoleGroupSpy: ReturnType<typeof vi.spyOn>;
  let consoleGroupEndSpy: ReturnType<typeof vi.spyOn>;
  let consoleLogSpy: ReturnType<typeof vi.spyOn>;
  let consoleErrorSpy: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    consoleGroupSpy = vi.spyOn(console, 'group').mockImplementation(() => {});
    consoleGroupEndSpy = vi.spyOn(console, 'groupEnd').mockImplementation(() => {});
    consoleLogSpy = vi.spyOn(console, 'log').mockImplementation(() => {});
    consoleErrorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  describe('logRequest', () => {
    it('should log request without data', () => {
      logRequest('GET', '/api/users');

      expect(consoleGroupSpy).toHaveBeenCalledWith(expect.stringContaining('GET /api/users'));
      expect(consoleGroupEndSpy).toHaveBeenCalled();
    });

    it('should log request with data', () => {
      const data = { name: 'Test' };
      logRequest('POST', '/api/users', data);

      expect(consoleGroupSpy).toHaveBeenCalledWith(expect.stringContaining('POST /api/users'));
      expect(consoleLogSpy).toHaveBeenCalledWith('Request data:', data);
      expect(consoleGroupEndSpy).toHaveBeenCalled();
    });
  });

  describe('logResponse', () => {
    it('should log successful response', () => {
      const response = { id: 1, name: 'Test' };
      logResponse('GET', '/api/users/1', response);

      expect(consoleGroupSpy).toHaveBeenCalledWith(expect.stringContaining('GET /api/users/1'));
      expect(consoleGroupSpy).toHaveBeenCalledWith(expect.stringContaining('Success'));
      expect(consoleLogSpy).toHaveBeenCalledWith('Response:', response);
      expect(consoleGroupEndSpy).toHaveBeenCalled();
    });
  });

  describe('logError', () => {
    it('should log error with message', () => {
      const error = { message: 'Not found' };
      logError('GET', '/api/users/999', error);

      expect(consoleGroupSpy).toHaveBeenCalledWith(expect.stringContaining('GET /api/users/999'));
      expect(consoleGroupSpy).toHaveBeenCalledWith(expect.stringContaining('Error'));
      expect(consoleErrorSpy).toHaveBeenCalledWith('Error details:', error);
      expect(consoleErrorSpy).toHaveBeenCalledWith('Error message:', 'Not found');
      expect(consoleGroupEndSpy).toHaveBeenCalled();
    });

    it('should log error with response', () => {
      const error = { response: { status: 500 } };
      logError('POST', '/api/users', error);

      expect(consoleErrorSpy).toHaveBeenCalledWith('Error details:', error);
      expect(consoleErrorSpy).toHaveBeenCalledWith('Response:', { status: 500 });
    });

    it('should handle error without message or response', () => {
      const error = { code: 'NETWORK_ERROR' };
      logError('GET', '/api/users', error);

      expect(consoleErrorSpy).toHaveBeenCalledWith('Error details:', error);
      expect(consoleErrorSpy).not.toHaveBeenCalledWith('Error message:', expect.anything());
      expect(consoleErrorSpy).not.toHaveBeenCalledWith('Response:', expect.anything());
    });
  });
});
