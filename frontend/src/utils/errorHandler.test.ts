import { describe, it, expect } from 'vitest';
import { isExpectedError, handleApiError, isNetworkError } from './errorHandler';

describe('errorHandler', () => {
  describe('isExpectedError', () => {
    it('should return false for empty input', () => {
      expect(isExpectedError('')).toBe(false);
    });

    it('should return true for access denied errors', () => {
      expect(isExpectedError('Access denied')).toBe(true);
      expect(isExpectedError('ACCESS DENIED')).toBe(true);
      expect(isExpectedError('access denied for user')).toBe(true);
    });

    it('should return true for permission errors', () => {
      expect(isExpectedError('Permission denied')).toBe(true);
      expect(isExpectedError('No permission to access')).toBe(true);
    });

    it('should return true for does not exist errors', () => {
      expect(isExpectedError('Record does not exist')).toBe(true);
      expect(isExpectedError('User does not exist')).toBe(true);
    });

    it('should return true for relation errors', () => {
      expect(isExpectedError('relation "test" does not exist')).toBe(true);
    });

    it('should return true for product_product errors', () => {
      expect(isExpectedError('product_product table not found')).toBe(true);
    });

    it('should return true for table not found errors', () => {
      expect(isExpectedError('table "users" not found')).toBe(true);
    });

    it('should return true for model not found errors', () => {
      expect(isExpectedError('model res.partner not found')).toBe(true);
    });

    it('should return true for 404 errors', () => {
      expect(isExpectedError('Error 404: Not Found')).toBe(true);
      expect(isExpectedError('404')).toBe(true);
    });

    it('should return false for unexpected errors', () => {
      expect(isExpectedError('Internal server error')).toBe(false);
      expect(isExpectedError('Connection refused')).toBe(false);
      expect(isExpectedError('Something went wrong')).toBe(false);
    });
  });

  describe('handleApiError', () => {
    it('should handle Error instances', () => {
      const error = new Error('Test error message');
      expect(handleApiError(error)).toBe('Test error message');
    });

    it('should handle string errors', () => {
      expect(handleApiError('Direct error string')).toBe('Direct error string');
    });

    it('should handle objects with error property', () => {
      const error = { error: 'Object error message' };
      expect(handleApiError(error)).toBe('Object error message');
    });

    it('should return default message for unknown error types', () => {
      expect(handleApiError(null)).toBe('An unexpected error occurred');
      expect(handleApiError(undefined)).toBe('An unexpected error occurred');
      expect(handleApiError(123)).toBe('An unexpected error occurred');
      expect(handleApiError({})).toBe('An unexpected error occurred');
    });
  });

  describe('isNetworkError', () => {
    it('should return true for fetch errors', () => {
      const error = { message: 'Failed to fetch' };
      expect(isNetworkError(error)).toBe(true);
    });

    it('should return true for network errors', () => {
      const error = { message: 'network error' };
      expect(isNetworkError(error)).toBe(true);
    });

    it('should return true for TypeError', () => {
      const error = { name: 'TypeError' };
      expect(isNetworkError(error)).toBe(true);
    });

    it('should return false for other errors', () => {
      const error = { message: 'Internal server error' };
      expect(isNetworkError(error)).toBe(false);
    });

    it('should handle missing message property', () => {
      const error = {};
      expect(isNetworkError(error)).toBe(false);
    });
  });
});
