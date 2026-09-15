import type { Domain, DomainCondition, DomainLogicalOperator } from '../types';

// Odoo writes domains in prefix (Polish) notation: "&" and "|" are binary
// operators that consume the two operands which follow them, "!" is unary, and
// a bare sequence of operands is implicitly ANDed. The reference therefore
// reads ["|", a, b, c] as (a OR b) AND c, not as an n-ary "a OR b OR c".
// These helpers always emit the fully parenthesised binary prefix shape the
// reference accepts, so a search no longer depends on godo's n-ary reading.

/** A parse node used while normalising a flat prefix domain. */
type DomainNode =
  | { kind: 'leaf'; leaf: DomainCondition }
  | { kind: 'not'; operand: DomainNode }
  | { kind: 'binary'; op: Extract<DomainLogicalOperator, '&' | '|'>; left: DomainNode; right: DomainNode };

/**
 * Builds the OR of the given leaves as a binary prefix domain. One leaf stays
 * bare, two leaves become ["|", a, b] and n leaves become ["|", "|", ..., a, b, c]
 * (n - 1 operators first, then the conditions).
 */
export function orDomain(leaves: DomainCondition[]): Domain {
  if (leaves.length === 0) {
    return [];
  }
  const operators: DomainLogicalOperator[] = [];
  for (let i = 1; i < leaves.length; i += 1) {
    operators.push('|');
  }
  return [...operators, ...leaves];
}

/** Parses one prefix expression starting at `index`, or null when malformed. */
function parseNode(items: Domain, index: number): { node: DomainNode; next: number } | null {
  if (index >= items.length) {
    return null;
  }
  const token = items[index];
  if (token === '!') {
    const operand = parseNode(items, index + 1);
    if (!operand) {
      return null;
    }
    return { node: { kind: 'not', operand: operand.node }, next: operand.next };
  }
  if (token === '&' || token === '|') {
    const left = parseNode(items, index + 1);
    if (!left) {
      return null;
    }
    const right = parseNode(items, left.next);
    if (!right) {
      return null;
    }
    return {
      node: { kind: 'binary', op: token, left: left.node, right: right.node },
      next: right.next,
    };
  }
  return { node: { kind: 'leaf', leaf: token }, next: index + 1 };
}

/** Serialises a parse node back into one flat binary prefix expression. */
function serializeNode(node: DomainNode): Domain {
  switch (node.kind) {
    case 'leaf':
      return [node.leaf];
    case 'not':
      return ['!', ...serializeNode(node.operand)];
    case 'binary':
      return [node.op, ...serializeNode(node.left), ...serializeNode(node.right)];
  }
}

/**
 * Rewrites a flat domain into a single prefix expression, making every
 * implicit AND explicit by prepending one "&" per missing operator, the way
 * Odoo's normalisation does. Already prefix expressions are re-emitted in the
 * same shape; a malformed domain is returned unchanged.
 */
export function normalizeDomain(domain: Domain): Domain {
  if (domain.length === 0) {
    return [];
  }

  const operands: DomainNode[] = [];
  let index = 0;
  while (index < domain.length) {
    const parsed = parseNode(domain, index);
    if (!parsed) {
      return [...domain];
    }
    operands.push(parsed.node);
    index = parsed.next;
  }

  // Left-fold the leftover operands so the implicit ANDs end up as a run of
  // "&" operators in front of the conditions.
  let node = operands[0];
  for (let i = 1; i < operands.length; i += 1) {
    node = { kind: 'binary', op: '&', left: node, right: operands[i] };
  }
  return serializeNode(node);
}

/**
 * ANDs two domains, normalising each side first so the result is one prefix
 * expression. An empty side is ignored, matching an implicit AND with nothing.
 */
export function andDomains(a: Domain, b: Domain): Domain {
  const left = normalizeDomain(a);
  const right = normalizeDomain(b);
  if (left.length === 0) {
    return right;
  }
  if (right.length === 0) {
    return left;
  }
  return ['&', ...left, ...right];
}
