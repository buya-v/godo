/**
 * Multi-company context resolution shared by the company switcher.
 *
 * The security middleware rejects a `company_id` the authenticated user is not
 * a member of and falls back to that user's default company. The switcher must
 * make the same decision so it never displays a company other than the one the
 * backend actually used for the list.
 */

/**
 * Resolve the company the backend will use for a request.
 *
 * @param requestedCompanyId - company_id from the URL or an explicit prop
 * @param defaultCompanyId   - the user's default company (res_users.company_id)
 * @param companyIds         - the user's explicit memberships (may be empty for
 *                             superusers, who may access any company)
 * @returns the effective company id, or undefined when none can be determined
 */
export function resolveEffectiveCompanyId(
  requestedCompanyId: number | undefined,
  defaultCompanyId: number | null | undefined,
  companyIds: number[] | null | undefined
): number | undefined {
  const hasMemberships = Array.isArray(companyIds) && companyIds.length > 0;
  const requestedIsAllowed =
    requestedCompanyId !== undefined &&
    (!hasMemberships || (companyIds as number[]).includes(requestedCompanyId));

  if (requestedIsAllowed) {
    return requestedCompanyId;
  }
  if (defaultCompanyId !== undefined && defaultCompanyId !== null) {
    return defaultCompanyId;
  }
  return requestedCompanyId;
}
