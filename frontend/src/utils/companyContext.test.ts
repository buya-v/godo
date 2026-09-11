import { describe, it, expect } from 'vitest';
import { resolveEffectiveCompanyId } from './companyContext';

describe('resolveEffectiveCompanyId', () => {
  it('keeps a requested company that is in the membership set', () => {
    expect(resolveEffectiveCompanyId(20, 10, [10, 20])).toBe(20);
  });

  it('falls back to the default company when the requested one is not a membership', () => {
    // CoC (30) is out of membership {10, 20}; the middleware uses the default (10).
    expect(resolveEffectiveCompanyId(30, 10, [10, 20])).toBe(10);
  });

  it('uses the default company when no company was requested', () => {
    expect(resolveEffectiveCompanyId(undefined, 10, [10, 20])).toBe(10);
  });

  it('trusts the request for a user with no explicit memberships (superuser)', () => {
    expect(resolveEffectiveCompanyId(30, null, [])).toBe(30);
  });

  it('trusts the request when membership information is absent', () => {
    expect(resolveEffectiveCompanyId(30, 10, undefined)).toBe(30);
  });

  it('returns the default when the request is malformed (undefined)', () => {
    expect(resolveEffectiveCompanyId(undefined, 10, [10])).toBe(10);
  });

  it('returns undefined when nothing identifies a company', () => {
    expect(resolveEffectiveCompanyId(undefined, null, [])).toBeUndefined();
  });
});
