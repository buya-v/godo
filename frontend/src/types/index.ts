/**
 * Core type definitions for GODO frontend
 */

// Domain types for search queries (Odoo-style domain syntax)
export type DomainOperator = '=' | '!=' | '>' | '>=' | '<' | '<=' | 'like' | 'ilike' | 'in' | 'not in' | 'child_of' | 'parent_of';
export type DomainLogicalOperator = '&' | '|' | '!';
export type DomainValue = string | number | boolean | null | string[] | number[];
export type DomainCondition = [string, DomainOperator, DomainValue];
export type DomainElement = DomainCondition | DomainLogicalOperator;
export type Domain = DomainElement[];

// Base record type with common fields
export interface BaseRecord {
  id: number;
  create_date?: string;
  write_date?: string;
  active?: boolean;
}

// Generic record type for dynamic model data
export interface ModelRecord extends BaseRecord {
  [key: string]: unknown;
}

// API error with response info
export interface ApiErrorWithResponse extends Error {
  response?: {
    data: { error: string; message?: string };
    status: number;
  };
  isExpected?: boolean;
}

// Search parameters
export interface SearchParams {
  domain?: Domain;
  fields?: string[];
  limit?: number;
  offset?: number;
  order?: string;
}

// List parameters
export interface ListParams {
  limit?: number;
  offset?: number;
  order?: string;
  [key: string]: string | number | boolean | undefined;
}

// Field selection option
export interface SelectOption<T = string | number> {
  value: T;
  label: string;
}

// Context for view operations
export interface ViewContext {
  [key: string]: string | number | boolean | null | undefined;
}

// Partner model
export interface Partner extends BaseRecord {
  name: string;
  email?: string | null;
  phone?: string | null;
  is_company?: boolean;
  parent_id?: number | null;
  company_id?: number | null;
}

// User model
export interface User extends BaseRecord {
  name: string;
  login: string;
  email?: string | null;
  lang?: string;
}

// Company model
export interface Company extends BaseRecord {
  name: string;
  email?: string | null;
  phone?: string | null;
  currency_id?: number | null;
}

// Group model
export interface Group extends BaseRecord {
  name: string;
}

// Access rights model
export interface AccessRight extends BaseRecord {
  name: string;
  model_id: number;
  group_id?: number | null;
  perm_read: boolean;
  perm_write: boolean;
  perm_create: boolean;
  perm_unlink: boolean;
}

// Record rule model
export interface RecordRule extends BaseRecord {
  name: string;
  model_id: number;
  domain_force?: string | null;
  global: boolean;
}

// Product model
export interface Product extends BaseRecord {
  name: string;
  description?: string | null;
  list_price?: number;
  standard_price?: number;
  categ_id?: number | null;
  type?: string;
  sale_ok?: boolean;
  purchase_ok?: boolean;
  barcode?: string | null;
  default_code?: string | null;
}

// Sale order model
export interface SaleOrder extends BaseRecord {
  name: string;
  partner_id?: number | null;
  date_order?: string;
  state?: string;
  amount_total?: number;
  user_id?: number | null;
}

// Project model
export interface Project extends BaseRecord {
  name: string;
  partner_id?: number | null;
  user_id?: number | null;
  date_start?: string | null;
  // APP-PROJ-001e: the reference's project end date is `date` ('Expiration
  // Date'), not `date_end`.
  date?: string | null;
  description?: string | null;
}

// Task model
export interface Task extends BaseRecord {
  name: string;
  project_id: number;
  stage_id?: number | null;
  user_ids?: number[];
  date_deadline?: string | null;
  priority?: string;
  description?: string | null;
}

// Type guard for API errors
export function isApiError(error: unknown): error is ApiErrorWithResponse {
  return error instanceof Error && 'response' in error;
}

// Type guard for checking if value is a Domain
export function isDomain(value: unknown): value is Domain {
  return Array.isArray(value);
}
