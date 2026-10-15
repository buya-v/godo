import { describe, it, expect, vi, afterEach } from 'vitest';
import evalModifier, { evalModifierResult } from './evalModifier';

describe('evalModifier', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('evaluates field == literal', () => {
    expect(evalModifier("state == 'draft'", { state: 'draft' })).toBe(true);
    expect(evalModifier("state == 'draft'", { state: 'posted' })).toBe(false);
  });

  it('evaluates field != literal', () => {
    expect(evalModifier("state != 'draft'", { state: 'draft' })).toBe(false);
    expect(evalModifier("state != 'draft'", { state: 'posted' })).toBe(true);
  });

  it('evaluates field in a tuple', () => {
    expect(evalModifier("state in ('draft', 'sent')", { state: 'draft' })).toBe(true);
    expect(evalModifier("state in ('draft', 'sent')", { state: 'sent' })).toBe(true);
    expect(evalModifier("state in ('draft', 'sent')", { state: 'posted' })).toBe(false);
  });

  it('evaluates field in a list', () => {
    expect(evalModifier("state in ['draft', 'sent']", { state: 'sent' })).toBe(true);
    expect(evalModifier("state in ['draft', 'sent']", { state: 'posted' })).toBe(false);
  });

  it('evaluates field not in a tuple or list', () => {
    expect(evalModifier("state not in ('draft', 'sent')", { state: 'posted' })).toBe(true);
    expect(evalModifier("state not in ('draft', 'sent')", { state: 'draft' })).toBe(false);
    expect(evalModifier("state not in ['draft', 'sent']", { state: 'posted' })).toBe(true);
  });

  it('evaluates and / or / not', () => {
    const values = { state: 'draft', active: true };
    expect(evalModifier("state == 'draft' and active", values)).toBe(true);
    expect(evalModifier("state == 'posted' and active", values)).toBe(false);
    expect(evalModifier("state == 'posted' or active", values)).toBe(true);
    expect(evalModifier('not active', values)).toBe(false);
    expect(evalModifier('not active', { active: false })).toBe(true);
  });

  it('evaluates parentheses to override precedence', () => {
    const values = { a: true, b: false, c: false };
    // and binds tighter than or: a or (b and c) === true
    expect(evalModifier('a or (b and c)', values)).toBe(true);
    expect(evalModifier('(a or b) and c', values)).toBe(false);
  });

  it('treats a bare field name as a truthiness test', () => {
    expect(evalModifier('active', { active: true })).toBe(true);
    expect(evalModifier('active', { active: false })).toBe(false);
    expect(evalModifier('count', { count: 0 })).toBe(false);
    expect(evalModifier('state', { state: 'draft' })).toBe(true);
    expect(evalModifier('missing', {})).toBe(false);
  });

  it('evaluates True / False / 1 / 0 literals', () => {
    expect(evalModifier('True', {})).toBe(true);
    expect(evalModifier('False', {})).toBe(false);
    expect(evalModifier('1', {})).toBe(true);
    expect(evalModifier('0', {})).toBe(false);
  });

  it('fails closed (hidden) and logs once for an unparseable expression', () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    const expression = 'state [[ draft'; // unbalanced brackets + stray tokens

    expect(evalModifier(expression, { state: 'draft' })).toBe(true);
    expect(evalModifier(expression, { state: 'draft' })).toBe(true);

    expect(warn).toHaveBeenCalledTimes(1);
    expect(warn.mock.calls[0][0]).toContain(expression);
  });

  describe('evalModifierResult', () => {
    it('absent or empty expression is visible and parsed (not a failure)', () => {
      expect(evalModifierResult(undefined, {})).toEqual({ hidden: false, parsed: true });
      expect(evalModifierResult('', {})).toEqual({ hidden: false, parsed: true });
      expect(evalModifierResult('   ', {})).toEqual({ hidden: false, parsed: true });
    });

    it('parsed expression returns its value with parsed true', () => {
      expect(evalModifierResult("state == 'draft'", { state: 'draft' })).toEqual({ hidden: true, parsed: true });
      expect(evalModifierResult("state == 'draft'", { state: 'posted' })).toEqual({ hidden: false, parsed: true });
    });

    it('expression outside the supported subset is hidden and not parsed', () => {
      const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
      // Arithmetic comparison: the parser leaves `>` unconsumed and throws.
      expect(evalModifierResult('amount > 100', { amount: 500 })).toEqual({ hidden: true, parsed: false });
      expect(evalModifierResult('amount > 100', { amount: 5 })).toEqual({ hidden: true, parsed: false });
      expect(warn).toHaveBeenCalled();
    });

    it('tokenizer failure (unknown character) is hidden and not parsed', () => {
      vi.spyOn(console, 'warn').mockImplementation(() => {});
      expect(evalModifierResult('state == $x', {})).toEqual({ hidden: true, parsed: false });
    });
  });
});
