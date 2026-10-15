/**
 * Evaluate the subset of Odoo's view modifier language that godo's arches use.
 *
 * Supported forms: field == 'x', field != 'x', field in ('a', 'b'),
 * field not in ('a', 'b') (tuples or lists), and / or / not, parentheses,
 * bare field names (truthy) and the literals True / False / 1 / 0.
 *
 * Fails closed: anything it cannot parse is reported as hidden with
 * parsed === false (see evalModifierResult), logging the expression once so a
 * malformed arch does not spam the console. Callers should surface the
 * parse failure to the viewer rather than silently omitting the field.
 */

type TokenType =
  | 'ident'
  | 'string'
  | 'number'
  | 'op'
  | 'lparen'
  | 'rparen'
  | 'lbracket'
  | 'rbracket'
  | 'comma'
  | 'eof';

interface Token {
  type: TokenType;
  value: string;
}

const loggedInvalidExpressions = new Set<string>();

const isIdentStart = (ch: string): boolean => /[A-Za-z_]/.test(ch);
const isIdentPart = (ch: string): boolean => /[A-Za-z0-9_.]/.test(ch);

function tokenize(input: string): Token[] | null {
  const tokens: Token[] = [];
  let i = 0;

  while (i < input.length) {
    const ch = input[i];

    if (/\s/.test(ch)) {
      i += 1;
      continue;
    }

    if (ch === '(') {
      tokens.push({ type: 'lparen', value: ch });
      i += 1;
      continue;
    }
    if (ch === ')') {
      tokens.push({ type: 'rparen', value: ch });
      i += 1;
      continue;
    }
    if (ch === '[') {
      tokens.push({ type: 'lbracket', value: ch });
      i += 1;
      continue;
    }
    if (ch === ']') {
      tokens.push({ type: 'rbracket', value: ch });
      i += 1;
      continue;
    }
    if (ch === ',') {
      tokens.push({ type: 'comma', value: ch });
      i += 1;
      continue;
    }

    if (ch === "'" || ch === '"') {
      const quote = ch;
      let value = '';
      i += 1;
      let closed = false;
      while (i < input.length) {
        const c = input[i];
        if (c === '\\' && i + 1 < input.length) {
          value += input[i + 1];
          i += 2;
          continue;
        }
        if (c === quote) {
          closed = true;
          i += 1;
          break;
        }
        value += c;
        i += 1;
      }
      if (!closed) return null;
      tokens.push({ type: 'string', value });
      continue;
    }

    if (/[0-9]/.test(ch)) {
      let value = '';
      while (i < input.length && /[0-9.]/.test(input[i])) {
        value += input[i];
        i += 1;
      }
      tokens.push({ type: 'number', value });
      continue;
    }

    if (isIdentStart(ch)) {
      let value = '';
      while (i < input.length && isIdentPart(input[i])) {
        value += input[i];
        i += 1;
      }
      tokens.push({ type: 'ident', value });
      continue;
    }

    const two = input.slice(i, i + 2);
    if (two === '==' || two === '!=' || two === '<=' || two === '>=') {
      tokens.push({ type: 'op', value: two });
      i += 2;
      continue;
    }
    if (ch === '=' || ch === '<' || ch === '>') {
      tokens.push({ type: 'op', value: ch });
      i += 1;
      continue;
    }

    // Unknown character: the expression cannot be parsed.
    return null;
  }

  tokens.push({ type: 'eof', value: '' });
  return tokens;
}

function isTruthy(value: unknown): boolean {
  if (value === undefined || value === null || value === false) return false;
  if (value === true) return true;
  if (typeof value === 'number') return value !== 0;
  if (typeof value === 'string') return value.length > 0;
  if (Array.isArray(value)) return value.length > 0;
  return true;
}

function toNumber(value: unknown): number | null {
  if (typeof value === 'number') return Number.isFinite(value) ? value : null;
  if (typeof value === 'string' && value.trim() !== '') {
    const n = Number(value);
    return Number.isNaN(n) ? null : n;
  }
  return null;
}

function valuesEqual(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  const na = toNumber(a);
  const nb = toNumber(b);
  if (na !== null && nb !== null) return na === nb;
  return false;
}

function resolveField(name: string, values: Record<string, unknown>): unknown {
  if (Object.prototype.hasOwnProperty.call(values, name)) return values[name];
  if (name.includes('.')) {
    let current: unknown = values;
    for (const part of name.split('.')) {
      if (current !== null && typeof current === 'object' && part in (current as Record<string, unknown>)) {
        current = (current as Record<string, unknown>)[part];
      } else {
        return undefined;
      }
    }
    return current;
  }
  return undefined;
}

class ModifierParser {
  private pos = 0;

  constructor(
    private readonly tokens: Token[],
    private readonly values: Record<string, unknown>,
  ) {}

  parse(): boolean {
    const result = this.parseOr();
    if (this.peek().type !== 'eof') {
      throw new Error(`unexpected token "${this.peek().value}"`);
    }
    return result;
  }

  private peek(offset = 0): Token {
    return this.tokens[Math.min(this.pos + offset, this.tokens.length - 1)];
  }

  private next(): Token {
    const token = this.peek();
    this.pos += 1;
    return token;
  }

  private isIdent(token: Token, value: string): boolean {
    return token.type === 'ident' && token.value === value;
  }

  private parseOr(): boolean {
    let left = this.parseAnd();
    while (this.isIdent(this.peek(), 'or')) {
      this.next();
      const right = this.parseAnd();
      left = left || right;
    }
    return left;
  }

  private parseAnd(): boolean {
    let left = this.parseNot();
    while (this.isIdent(this.peek(), 'and')) {
      this.next();
      const right = this.parseNot();
      left = left && right;
    }
    return left;
  }

  private parseNot(): boolean {
    if (this.isIdent(this.peek(), 'not') && !this.isIdent(this.peek(1), 'in')) {
      this.next();
      return !this.parseNot();
    }
    return this.parseComparison();
  }

  private parseComparison(): boolean {
    const left = this.parsePrimary();

    const token = this.peek();
    const notIn = this.isIdent(token, 'not') && this.isIdent(this.peek(1), 'in');
    if (token.type !== 'op' && token.type !== 'ident') {
      return isTruthy(left);
    }

    if (notIn) {
      this.next();
      this.next();
      const right = this.parseOperandList();
      return !contains(right, left);
    }

    if (token.type === 'op' && ['==', '=', '!='].includes(token.value)) {
      this.next();
      const right = this.parsePrimary();
      const equal = valuesEqual(left, right);
      return token.value === '!=' ? !equal : equal;
    }

    if (this.isIdent(token, 'in')) {
      this.next();
      const right = this.parseOperandList();
      return contains(right, left);
    }

    return isTruthy(left);
  }

  private parseOperandList(): unknown[] {
    const token = this.peek();
    if (token.type !== 'lparen' && token.type !== 'lbracket') {
      // `field in other_field` — a single right-hand value.
      return asArray(this.parsePrimary());
    }
    const close = token.type === 'lparen' ? 'rparen' : 'rbracket';
    this.next();
    const items: unknown[] = [];
    if (this.peek().type !== close) {
      items.push(this.parsePrimary());
      while (this.peek().type === 'comma') {
        this.next();
        items.push(this.parsePrimary());
      }
    }
    if (this.peek().type !== close) {
      throw new Error('unterminated list');
    }
    this.next();
    return items;
  }

  private parsePrimary(): unknown {
    const token = this.next();

    if (token.type === 'lparen' || token.type === 'lbracket') {
      const close = token.type === 'lparen' ? 'rparen' : 'rbracket';
      // A parenthesised group is a full boolean expression, not a value.
      const inner = this.parseOr();
      if (this.peek().type !== close) throw new Error('missing closing bracket');
      this.next();
      return inner;
    }

    if (token.type === 'string') return token.value;

    if (token.type === 'number') {
      const n = Number(token.value);
      if (Number.isNaN(n)) throw new Error(`bad number "${token.value}"`);
      return n;
    }

    if (token.type === 'ident') {
      if (token.value === 'True') return true;
      if (token.value === 'False') return false;
      if (token.value === 'None') return null;
      return resolveField(token.value, this.values);
    }

    throw new Error(`unexpected token "${token.value}"`);
  }
}

function asArray(value: unknown): unknown[] {
  if (Array.isArray(value)) return value;
  if (value === undefined || value === null) return [];
  return [value];
}

function contains(list: unknown[], value: unknown): boolean {
  return list.some((item) => valuesEqual(item, value));
}

function logOnce(expression: string): void {
  if (loggedInvalidExpressions.has(expression)) return;
  loggedInvalidExpressions.add(expression);
  console.warn(`evalModifier: cannot parse expression "${expression}"; failing closed (field hidden)`);
}

export interface ModifierResult {
  hidden: boolean;
  parsed: boolean;
}

export function evalModifierResult(
  expression: string | undefined,
  values: Record<string, unknown>,
): ModifierResult {
  if (!expression || expression.trim() === '') return { hidden: false, parsed: true };
  try {
    const tokens = tokenize(expression);
    if (!tokens) {
      logOnce(expression);
      return { hidden: true, parsed: false };
    }
    return { hidden: new ModifierParser(tokens, values).parse(), parsed: true };
  } catch (error) {
    logOnce(expression);
    return { hidden: true, parsed: false };
  }
}

export function evalModifier(expression: string, values: Record<string, unknown>): boolean {
  return evalModifierResult(expression, values).hidden;
}

export default evalModifier;
