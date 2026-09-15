import { orDomain, normalizeDomain, andDomains } from './domain';
import type { Domain, DomainCondition } from '../types';

const a: DomainCondition = ['name', 'ilike', '%alpha%'];
const b: DomainCondition = ['email', 'ilike', '%alpha%'];
const c: DomainCondition = ['phone', 'ilike', '%alpha%'];

describe('orDomain', () => {
  it('leaves a single leaf bare', () => {
    expect(orDomain([a])).toEqual([a]);
  });

  it('prefixes one OR for two leaves', () => {
    expect(orDomain([a, b])).toEqual(['|', a, b]);
  });

  it('prefixes n-1 ORs for three leaves, i.e. the binary (a OR b) AND c shape', () => {
    expect(orDomain([a, b, c])).toEqual(['|', '|', a, b, c]);
  });

  it('returns an empty domain when there are no leaves', () => {
    expect(orDomain([])).toEqual([]);
  });
});

describe('normalizeDomain', () => {
  it('makes the implicit AND between two conditions explicit', () => {
    expect(normalizeDomain([['a', '=', 1], ['b', '=', 2]])).toEqual([
      '&',
      ['a', '=', 1],
      ['b', '=', 2],
    ]);
  });

  it('prepends one AND per missing operator for an implicit-AND list', () => {
    expect(normalizeDomain([['a', '=', 1], ['b', '=', 2], ['c', '=', 3]])).toEqual([
      '&',
      '&',
      ['a', '=', 1],
      ['b', '=', 2],
      ['c', '=', 3],
    ]);
  });

  it('turns a trailing implicit AND after a binary OR into an explicit expression', () => {
    expect(normalizeDomain(['|', a, b, c])).toEqual(['&', '|', a, b, c]);
  });

  it('leaves an already-normalized prefix expression unchanged', () => {
    const normalized: Domain = ['&', '|', '|', a, b, c, ['country_id', '=', 'US']];
    expect(normalizeDomain(normalized)).toEqual(normalized);
  });

  it('returns an empty domain for no conditions', () => {
    expect(normalizeDomain([])).toEqual([]);
  });
});

describe('andDomains', () => {
  const advanced: Domain = [
    ['name', 'ilike', '%acme%'],
    ['is_company', '=', true],
  ];

  it('ANDs an advanced domain with a normalized search domain', () => {
    expect(andDomains(advanced, orDomain([a, b, c]))).toEqual([
      '&',
      '&',
      ['name', 'ilike', '%acme%'],
      ['is_company', '=', true],
      '|',
      '|',
      a,
      b,
      c,
    ]);
  });

  it('returns just the search domain when there is no advanced domain', () => {
    expect(andDomains([], orDomain([a, b, c]))).toEqual(['|', '|', a, b, c]);
  });

  it('returns just the advanced domain when there is no search domain', () => {
    expect(andDomains(advanced, [])).toEqual(['&', ['name', 'ilike', '%acme%'], ['is_company', '=', true]]);
  });

  it('returns an empty domain when both sides are empty', () => {
    expect(andDomains([], [])).toEqual([]);
  });
});
