# Market Scan: Alternatives to a Go Business Suite (as of 2026-12-08)

## Summary

The open-source business-suite market is crowded and mature. It is led by **Odoo** (Python, LGPLv3 Community plus a proprietary Enterprise edition, about 56k GitHub stars, Odoo 20 released September 2026) and **ERPNext/Frappe** (Python, GPLv3, about 42k stars, v16 line releasing weekly). Behind them sit long-lived PHP and Java suites: Dolibarr, Tryton, iDempiere, OFBiz, Axelor and metasfresh. **No mature, open-source, full-breadth ERP is written in Go.** The closest is **Corteza** (Go plus Vue, Apache-2.0, about 2.2k stars, 45 contributors), but it is a low-code platform with CRM templates. It has no accounting, inventory or sales engine. The Go projects that do describe themselves as ERPs (**IOTA SDK**, **Hexya**, OneBase, Sumeru) have fewer than 500 stars each, and some have essentially one main contributor or no published releases. Modern-stack point solutions (Twenty, Huly, NocoBase, erxes, Akaunting, Invoice Ninja, Ever Gauzy) have strong adoption, but all are TypeScript or PHP, and several have moved to source-available or open-core licences. A Go suite can credibly claim operational simplicity (a single binary), a typed extension model, a permissive or truly open licence with no enterprise tier, and cooperative or public-sector governance features. It cannot credibly out-feature Odoo or ERPNext on breadth of accounting, inventory or localisation, and it should not try to.

## Comparison table

Stars and last-push dates come from the GitHub REST API, fetched 2026-12-08, unless noted. "Families" uses: C/P = Contacts/Products, CRM, S = Sales, Inv = Inventory, Acc = Accounting/Invoicing, PM = Project, Mail = Mail/Discuss/realtime, Coop = cooperative, WF = workflow.

| Product | Licence | Backend / Frontend | Families covered | Adoption signals (date) |
|---|---|---|---|---|
| **Odoo Community** | LGPLv3 [1] | Python / OWL (JS) [2] | C/P, CRM, S, Inv, Acc (Invoicing; full accounting is Enterprise), PM, Mail, WF (server actions). Coop via OCA addon | 56,368 stars, 34,526 forks, pushed 2026-12-08 [2]; Odoo 20 released Sep 2026 [3]; ~28M users claimed (Sep 2026) [4] |
| **Odoo Enterprise / Online** | Proprietary (Odoo Enterprise Edition License v1.0) [1] | same | all of the above plus full accounting, Studio, mobile | Price rise of about 20% announced Sep 2026; Custom plan EUR 29 to 35 per user per month [4] |
| **ERPNext** (on Frappe) | GPLv3 (ERPNext) [5]; MIT (Frappe framework) [6] | Python / Vue + JS; MariaDB, Redis, Node [7] | C/P, CRM, S, Inv, Acc, PM, HR, Mfg, Assets, POS [8]; Discuss-like comments; WF (Workflow DocType) | 41,974 stars, pushed 2026-12-08 [5]; v16.62.0 on 2026-12-02 [9]; "30,000+ companies" (self-reported) [8] |
| **Dolibarr** | GPLv3 [10] | PHP / server-rendered | C/P, CRM, S, Inv, Acc, PM, Members/Foundations module [11] | 7,942 stars [10]; 24.0.4 on 2026-11-25 [12] |
| **Tryton** | GPL-3.0-or-later [13] | Python / GTK desktop + web client (client details unverified) | C/P, CRM, S, Inv, Acc, analytic, PM, Mfg, subscriptions [14] | trytond 8.2.5 on 2026-12-07 [13]; foundation-governed [14]; basis of GNU Health [15] |
| **iDempiere** | GPLv2 [16] | Java (OSGi) / ZK [17] | C/P, CRM, S, Inv, Acc, Mfg (no strong PM or Mail) | 683 stars, pushed 2026-12-08 [18]; v13 LTS March 2026 [17] |
| **Apache OFBiz** | Apache-2.0 [19] | Java / server-rendered | C/P, CRM, S, Inv, Acc, Mfg, e-commerce | 1,177 stars [19]; 24.09.09 Dec 2026 [20] |
| **Axelor Open Suite** | AGPLv3 [21] | Java (Axelor Open Platform) / web client [22] | C/P, CRM, S, Inv, Acc, PM, HR, Mfg, helpdesk; multi-company [22]; WF (BPM; not verified here) | 994 stars, pushed 2026-12-07 [23] |
| **metasfresh** | GPL (version not verified; GitHub shows no SPDX) [24] | Java / Spring Boot / React [25] | C/P, S, Inv, Acc, Mfg (distribution/food focus) | 2,477 stars, pushed 2026-12-08 [24]; weekly stable releases claimed [25] |
| **Corteza** (Go) | Apache-2.0 [26] | **Go** / Vue (Vue per repo topics only) [27] | Low-code (records, workflow, CRM templates). No native Acc/Inv/S | 2,198 stars, 535 forks, **45 contributors** [26][28]; 2026.9.0 on 2026-10-19 [29] |
| **IOTA SDK** (Go) | Apache-2.0 [30] | **Go** / htmx + Alpine + Templ [30] | Finance (core), warehouse, manufacturing; CRM in progress; HRM upcoming [30] | 488 stars, 9,445 commits, 31 contributors, one dominant (≈6.5k of commits) [30][31]; no GitHub releases [30] |
| **Hexya** (Go) | Apache-2.0 [32] | **Go** / XML-defined generated UI [32] | Framework plus addons (Odoo-like ORM/views/actions; Odoo lineage **unverified**) | 466 stars, 720 commits; no releases; last commit 2026-09-26 [32][33][34] |
| **Twenty** | AGPLv3 + commercial "Enterprise" files [35] | TypeScript / React | CRM only (C, CRM, WF) | 62,012 stars, pushed 2026-12-08 [36]; v2.70.0 on 2026-12-07 [37] |
| **Huly** | EPL-2.0 [38] | TypeScript (Svelte UI unverified) | PM, chat/Discuss, docs, HR-lite | 28,283 stars; v0.7.426 on 2026-07-05 [38][39] |
| **NocoBase** | NocoBase License (Apache-2.0 plus restrictions) [40] | TypeScript / React | No-code platform (data apps, WF) | 25,168 stars [41]; v3 beta 2026-12-08 [42] |
| **erxes** | AGPLv3 core; Accounting, HR and others "EE License Only" [43] | Node/TypeScript, PostgreSQL, React (v4) [43] | CRM, S, POS, inbox, Acc (EE) | 4,115 stars [44] |
| **Ever Gauzy** | AGPL-3.0 [45] | TypeScript | ERP/CRM/HRM/ATS/PM [45] | 8,934 stars [45] |
| **Akaunting** | BSL 1.1, converting to GPLv3 after 4 years [46] | PHP (Laravel) | Acc/Invoicing | 10,369 stars [47]; 3.3.2 on 2026-11-20 [48] |
| **Invoice Ninja** | Elastic License 2.0 (source-available) [49] | PHP (Laravel) | Invoicing, quotes, expenses, light PM | 10,656 stars [50]; v5.14.1 on 2026-11-27 [51] |
| **CiviCRM** (NGO CRM) | AGPLv3 [52] | PHP (on Drupal/WordPress/Joomla) | Contacts, memberships, donations, events | 14,000+ non-profits (self-reported) [52] |
| **Mattermost** (Go backend, chat only) | Mixed / "Other" [53] | Go / React | Mail/Discuss-type realtime chat | 39,826 stars [53] |
| **Zoho One** | Proprietary SaaS | n/a | 50+ apps: all families | USD 37 per employee per month (all-employee, first year) or USD 90 per user per month [54] |
| **MS Dynamics 365 Business Central** | Proprietary SaaS | n/a | C/P, S, Inv, Acc, PM (jobs) | USD 80 / 110 per user per month (Essentials / Premium) [55] |
| **SAP Business One** | Proprietary | n/a | C/P, CRM, S, Inv, Acc | 85,000+ customers (SAP, 2026) [56][57] |
| **Oracle NetSuite** | Proprietary SaaS | n/a | All families, mid-market | ~43,000 customers (secondary source, **unverified**) [58]; pricing not published (page blocked, **unverified**) |

## 1. Open-source ERP / business suites

**Odoo Community / Enterprise.** The market leader and the model GODO was originally derived from. Community is LGPLv3; Enterprise is under a proprietary licence that requires a subscription [1].
- **Strengths:** the broadest app catalogue; a polished UI; a huge partner and OCA ecosystem; multi-company support.
- **Weaknesses:**
  - Open-core boundary drift. Payroll moved to Enterprise in v13, according to forum reports [59]. Manufacturing work orders became Enterprise-only in v11 [60]. Odoo said in its own blog that it would move the reconciliation widget code to the Enterprise repository [61]. OCA modules exist specifically to "restore account reconciliation models functions moved from Odoo community to enterprise in V. 17.0" [62].
  - Community has no built-in financial reports; OCA or third-party modules fill the gap (vendor source) [63].
  - Upgrades between major versions for Community rely on OCA OpenUpgrade [64], and forum users report multi-hop, fragile migrations [65][66]. Each major version is supported for three years [67].
  - Pricing went up about 20% in September 2026 [4].
- **Note for GODO:** the Odoo 20 release notes say record rules are removed and domains are applied directly to access rights [3]. GODO's `ir.rule` design therefore now diverges from current Odoo, which is worth knowing even though compatibility is no longer a goal.

**ERPNext / Frappe.** Fully GPLv3, with no enterprise edition. Frappe makes money from hosting (Frappe Cloud) and services [5][8].
- **Strengths:** genuinely open; broad modules, including HR, payroll and assets; a metadata-driven DocType model; strong in India, Africa and South-East Asia (regional claim not verified here).
- **Weaknesses:**
  - Heavy operations stack: Python, Node, MariaDB, Redis and Yarn, managed with bench [7].
  - Frequent breaking changes and churn. A June 2026 forum thread asks for five-year support windows. A Frappe maintainer replied that Frappe has "lagged Odoo in UI / UX" [68]. Frappe's own upgrade guide warns that code overriding standard ERPNext code is the main upgrade risk [69].
  - In a 2022 "why would you abandon ERPNext" thread, users cite bugs, update instability, thin documentation and scaling concerns [70].

**Dolibarr.** PHP, GPLv3, simple to host on shared PHP hosting.
- **Strengths:** a built-in Members/Foundations module (membership types, subscriptions) that suits associations [11].
- **Weaknesses:** reviewers report a dated, non-mobile-friendly UI, bugs in some modules and costly add-ons [71]. Dolibarr's own wiki says the Members module suits only small foundations [11].

**Tryton.** Python, GPL-3.0-or-later, with foundation governance. The foundation does not own the code; it manages infrastructure and the trademark [15].
- **Strengths:** clean modular accounting; a long-term-support cadence; the base of GNU Health, which has national deployments such as Suriname and Jamaica [15].
- **Weaknesses:** a small ecosystem and a dated UI (not verified with a source).

**iDempiere, Apache OFBiz, Axelor, metasfresh.** Java suites.
- **iDempiere and OFBiz:** mature but old-fashioned. They are strong in distribution and manufacturing, and their communities are small (683 and 1,177 stars) [18][19].
- **Axelor:** AGPLv3, with a broad module list including multi-company [21][22].
- **metasfresh:** focused on distribution and food [25].
- All four are heavier to operate (JVM plus app server) and have smaller talent pools than Python or JS (talent-pool claim not verified).

**Notable newer entrants (TypeScript):**
- **Ever Gauzy** (AGPL; ERP/CRM/HRM/PM) [45].
- **erxes.** Version 4 moved to Node, PostgreSQL and Drizzle, with Accounting and HR plugins under an EE licence [43].

## 2. Go-based and modern-stack projects

**Go projects (verified on GitHub):**
- **Corteza** (Apache-2.0). The only Go business platform with sustained multi-year development: 45 contributors and yearly major releases [26][28][29]. It is low-code (record modules, workflow, CRM templates) rather than an ERP with accounting, stock or taxes. Its commercial steward is Planet Crust [72].
- **IOTA SDK** (Apache-2.0). Calls itself a "feature-complete ERP" written in Go, yet its own roadmap lists CRM as work in progress and HRM as upcoming [30]. It has no tagged GitHub releases, and one contributor accounts for about 6.5k of the commits [31]. Its UI is server-rendered htmx/Templ, not a SPA.
- **Hexya** (Apache-2.0). A Go framework with a typed ORM, XML views, actions and menus, and modules that extend models [32]. This is conceptually the closest to GODO. It has no releases [33], and its addon repos look stale (for example, hexya-addons/base was last pushed in 2020) [74]. Odoo lineage is **unverified**.
- **OneBase** (MIT, created April 2026, 152 stars; accounting DSL) [75] and **Sumeru** (Apache-2.0, created August 2026, 35 stars) [76]. Very early.
- **itcloudy/ERP** (828 stars) was last pushed in 2022, so it is effectively abandoned [74].
- Go CRMs (GopherCRM, meerkat-crm, AlphOne) each have fewer than 400 stars and most are personal CRMs [77].
- **Adjacent Go infrastructure with real adoption:**
  - **PocketBase** (MIT, 61.6k stars) is a single-file realtime backend, not a business suite [78]. It proves the demand for single-binary Go deployment.
  - **Mattermost** (Go backend) covers team chat [53].

**Modern-stack point solutions with meaningful adoption.** All are TypeScript or PHP:
- **Twenty** (CRM, 62k stars; AGPL plus commercial enterprise files) [35][36].
- **Huly** (PM plus chat, 28k stars, EPL-2.0) [38].
- **NocoBase** (no-code, 25k stars; custom licence restricting SaaS/PaaS resale) [40][41].
- **Akaunting** (accounting, BSL 1.1) [46].
- **Invoice Ninja** (invoicing, Elastic License 2.0) [49].
- **erxes** (AGPL core plus EE plugins) [43].
- **CiviCRM** (AGPLv3; 14,000+ non-profits, self-reported) [52].

## 3. Commercial SaaS (positioning only)

- **Odoo Online / Enterprise:** Standard and Custom plans, plus a free one-app plan [79]. Prices rose about 20% in September 2026 [4].
- **Zoho One:** USD 37 per employee per month (all-employee pricing, first year) or USD 90 per user per month (flexible), with 50+ apps [54].
- **Business Central:** USD 80 (Essentials) or 110 (Premium) per user per month [55].
- **SAP Business One:** 85,000+ customers; SMB-focused, sold through partners [56][57].
- **NetSuite:** mid-market [58]. Customer count and pricing are **unverified** (the primary page was blocked).

These set the price anchor: roughly USD 30 to 110 per user per month. They also set the feature bar: localisation, banking feeds, payroll and e-invoicing compliance.

## Is there a mature open-source business suite written in Go?

**No.** The evidence:
- The top Go repositories matching "erp" are either unrelated RPC libraries (andeya/erpc, erpc/erpc) or projects under 500 stars [74].
- The only mature, multi-contributor Go business platform is Corteza [26][28]. It covers Contacts and CRM (as low-code templates) and workflow. It does not cover Sales orders, Inventory, Accounting/taxes or Project management, and it has no Discuss-style chat (Corteza Messaging is not mentioned on the current README) [27].
- IOTA SDK is the most ambitious Go ERP. It covers finance and warehouse, but it is effectively a single-maintainer project with no releases [30][31].
- Hexya is the closest in design but appears dormant at the addon level [32][74].

Go suites therefore cover the requested families only partially or immaturely.

## Where a Go suite could credibly position

| Space | Real or claimed? | Who already occupies it |
|---|---|---|
| **Single static binary, easy self-hosting** | Real differentiator against Odoo (Python, PostgreSQL, wkhtmltopdf) and ERPNext (Python, Node, MariaDB, Redis, bench) [7]. | PocketBase proves the appeal [78]. Dolibarr is easy on PHP hosting. Corteza ships Docker images. No full ERP ships as one binary. |
| **Performance / concurrency** | Plausible (ERPNext users complain about ~300 requests per page and concurrency problems [80][70]), but users rarely buy ERP on raw speed. | None claim it credibly. Treat as a supporting point, not a headline. |
| **Typed extension model** (compiled Go modules, typed ORM instead of Python monkey-patching) | Real for developers. It directly addresses the main upgrade risk: Frappe warns about overrides [69], and Odoo Community upgrades are fragile [65]. | Hexya tried this (dormant) [32]. Corteza uses low-code instead. Open. |
| **Truly open licence, no enterprise tier** | Real and growing. Odoo (open-core) [1], Twenty (commercial files) [35], erxes (EE plugins) [43], NocoBase (restricted) [40], Akaunting (BSL) [46] and Invoice Ninja (ELv2) [49] all restrict. | ERPNext (GPLv3), Tryton (GPL), Dolibarr (GPL) already occupy "fully open". |
| **Cooperative management** | Niche but under-served. | The OCA `cooperator` addons for Odoo (AGPL) manage share subscriptions, the cooperator register and certificates [81][82]. Dolibarr has a Members module [11]. Apoidea (Codeberg) and CoopWorks are early or old [83]. No suite treats cooperatives as first-class (member equity, general-assembly voting, dividends). |
| **Multi-organisation** | Table stakes, not a differentiator. | Odoo, ERPNext and Axelor all do multi-company [22]. A differentiator only if it means tenant isolation plus federated or consolidated reporting for public bodies and federations (not verified as a gap). |
| **Modern UX** | Contested. Odoo is widely seen as the UX leader (Frappe itself concedes it lags Odoo [68]). | Twenty and Huly set the modern bar in CRM and PM. |
| **Public sector / NGO** | Partially open. | CiviCRM owns NGO CRM [52]. Tryton/GNU Health has a government health niche [15]. No Go option exists. Sovereignty and self-hosting arguments favour a simple, auditable, permissively licensed stack. |

## Common complaints about the leading open-source suites

1. **Open-core creep (Odoo).** Features have migrated to Enterprise (payroll, MRP work orders, reconciliation) [59][60][61][62]. Community lacks financial reports [63]. Prices rose about 20% in 2026 [4].
2. **Upgrade pain.**
   - Odoo Community depends on OpenUpgrade, migrations have to step through each version, and users call some of its scripts "not stable" [64][65][66].
   - ERPNext users report regressions, about a week of preparation per major upgrade, and too many updates [70][80]. A 2026 forum rant asks for backward compatibility and five-year support [68].
3. **Operational complexity.** Frappe needs Python 3.14, Node 24, MariaDB 11.8, Redis and Yarn for v16 [7].
4. **Performance.** ERPNext forum complaints mention about 300 network requests per page load and issues under concurrent users [80]. Scaling worries appear in the 2022 abandonment thread [70].
5. **UI and quality (Dolibarr).** Reviewers report an outdated UI and buggy modules [71].
6. **Licence shifts among newer tools.** Moves to BSL, ELv2 and EE tiers [43][46][49]. This creates a trust gap for governments and NGOs that need long-term guarantees.

## Recommendations for product scope

1. **Position as a "sovereign, single-binary, fully open business core for public bodies, NGOs and cooperatives", not as an Odoo replacement.** Lead with one-binary self-hosting, a permissive or copyleft licence with a public no-enterprise-tier commitment, a typed Go extension API with a stability and deprecation policy, and long-term-support releases. These directly answer the documented open-core, upgrade and ops complaints. Do not market performance as the headline.
2. **Make cooperative and membership management the flagship vertical.** This means member register, share capital, subscriptions and redemptions, general-assembly votes, dividends or patronage refunds, and federation or multi-organisation consolidation. The incumbents are a niche Odoo addon [81] and small or old projects [83], which is the clearest defensible gap. Pair it with NGO needs (memberships, donors, grants) that CiviCRM covers only on PHP CMSs [52].
3. **Keep Accounting deliberately narrow: invoicing, taxes, payments, a basic ledger and exports.** Integrate rather than compete on payroll, deep localisation, bank feeds and e-invoicing networks, where Odoo, ERPNext and the SaaS suites have years of country-specific work. Likewise, do not build manufacturing or MRP, POS, e-commerce or HR/payroll now.
4. **Treat CRM, Project and Mail/Discuss as "good enough and integrated", not best-in-class.** Twenty (62k stars) and Huly (28k stars) already win stand-alone CRM and PM on UX [36][38]. The value is the shared contact, product and organisation model across families, plus the realtime bus. Avoid feature races with them.
5. **Invest in upgrade safety as a core feature.** Make typed module interfaces, automated migrations bundled in the binary, and a published compatibility window part of the product, not a service. Since Odoo 20 has dropped record rules in favour of domains on access rights [3], reconsider whether the `ir.rule` layer is worth carrying forward, or simplify it in a way that stays consistent with GODO's own security model.

## Unverified items

- NetSuite customer count and pricing.
- Huly's and Twenty's exact frontend frameworks.
- Hexya's Odoo lineage.
- metasfresh GPL version.
- Corteza's Vue frontend (repo topics only).
- Regional adoption claims for ERPNext.
- Tryton client details.

## Sources

1. https://www.odoo.com/documentation/19.0/legal/licenses.html
2. https://api.github.com/repos/odoo/odoo
3. https://www.odoo.com/odoo-20-release-notes
4. https://www.brusselstimes.com/2332306/odoo-announces-e10-billion-valuation-and-a-partial-price-increase
5. https://api.github.com/repos/frappe/erpnext
6. https://api.github.com/repos/frappe/frappe
7. https://docs.frappe.io/framework/user/en/installation
8. https://frappe.io/erpnext
9. https://api.github.com/repos/frappe/erpnext/releases
10. https://api.github.com/repos/Dolibarr/dolibarr
11. https://wiki.dolibarr.org/index.php/Module_Foundations
12. https://api.github.com/repos/Dolibarr/dolibarr/releases
13. https://pypi.org/project/trytond/
14. https://www.tryton.org/
15. https://www.orthanc-server.com/resources/orthanccon2019/Friday-PM-07-NicolasEvrard.pdf ; https://interoperable-europe.ec.europa.eu/collection/gnu-health/news/suriname-adopts-gnu-health-hospital-and-health-information-system ; https://opensource.com/health/13/11/jamaica-adopts-gnu-health
16. https://api.github.com/repos/idempiere/idempiere/license
17. https://www.idempiere.org/
18. https://api.github.com/repos/idempiere/idempiere
19. https://api.github.com/repos/apache/ofbiz-framework
20. https://ofbiz.apache.org/download.html
21. https://raw.githubusercontent.com/axelor/axelor-open-suite/master/LICENSE
22. https://github.com/axelor/axelor-open-suite
23. https://api.github.com/repos/axelor/axelor-open-suite
24. https://api.github.com/repos/metasfresh/metasfresh
25. https://github.com/metasfresh/metasfresh
26. https://api.github.com/repos/cortezaproject/corteza
27. https://github.com/cortezaproject/corteza
28. https://api.github.com/repos/cortezaproject/corteza/contributors
29. https://api.github.com/repos/cortezaproject/corteza/releases
30. https://github.com/iota-uz/iota-sdk
31. https://api.github.com/repos/iota-uz/iota-sdk/contributors
32. https://github.com/hexya-erp/hexya
33. https://api.github.com/repos/hexya-erp/hexya/releases
34. https://api.github.com/repos/hexya-erp/hexya/commits
35. https://raw.githubusercontent.com/twentyhq/twenty/main/LICENSE
36. https://api.github.com/repos/twentyhq/twenty
37. https://api.github.com/repos/twentyhq/twenty/releases
38. https://api.github.com/repos/hcengineering/platform
39. https://api.github.com/repos/hcengineering/platform/releases
40. https://raw.githubusercontent.com/nocobase/nocobase/main/LICENSE.txt
41. https://api.github.com/repos/nocobase/nocobase
42. https://api.github.com/repos/nocobase/nocobase/releases
43. https://github.com/erxes/erxes
44. https://api.github.com/repos/erxes/erxes
45. https://api.github.com/repos/ever-co/ever-gauzy
46. https://raw.githubusercontent.com/akaunting/akaunting/master/LICENSE.txt
47. https://api.github.com/repos/akaunting/akaunting
48. https://api.github.com/repos/akaunting/akaunting/releases
49. https://raw.githubusercontent.com/invoiceninja/invoiceninja/v5-stable/LICENSE
50. https://api.github.com/repos/invoiceninja/invoiceninja
51. https://api.github.com/repos/invoiceninja/invoiceninja/releases
52. https://civicrm.org ; https://civicrm.org/about ; https://docs.civicrm.org/user/en/latest/introduction/what-is-civicrm
53. https://api.github.com/repos/mattermost/mattermost
54. https://www.zoho.com/one/pricing.html
55. https://www.microsoft.com/en-us/dynamics-365/products/business-central/pricing
56. https://news.sap.com/2025/12/global-success-of-sap-business-one/
57. https://www.sap.com/products/erp/business-one.html (fetch blocked; figure via SAP regional product pages in search results)
58. https://qz.com/oracle-s-netsuite-division-in-focus-will-it-boost-revenue-growth (secondary, unverified)
59. https://www.odoo.com/forum/help-1/odoo-version-13-new-features-what-is-removed-communityenterprise-156846
60. https://www.odoo.com/forum/help-1/odoo-11-work-order-and-work-centers-in-manufacturing-app-are-now-only-for-enterprise-124677
61. https://www.odoo.com/blog/seyahat-5/odoo-community-enterprise-532
62. https://pypi.org/project/odoo-addon-account-reconcile-model-oca/
63. https://www.cybrosys.com/blog/odoo-20-community-vs-enterprise-invoicing-and-accounting-features
64. https://github.com/OCA/OpenUpgrade ; https://odoo-community.org/about/openupgrade
65. https://www.odoo.com/forum/help-1/odoo-16-community-data-base-migration-to-17-version-254111
66. https://www.odoo.com/hi_IN/forum/help-1/upgrading-from-odoo-11-ce-to-odoo-15-ce-via-12-13-14-215335
67. https://www.odoo.com/documentation/19.0/administration/upgrade.html
68. https://discuss.frappe.io/t/rant-why-cant-you-stay-constant/163271
69. https://frappe.io/blog/inside-erpnext/upgrade
70. https://discuss.frappe.io/t/if-you-were-to-abandon-erpnext-what-would-be-the-reason/88513
71. https://www.capterra.com/p/159500/Dolibarr-ERP-CRM/reviews/
72. https://www.producthunt.com/products/planet-crust ; https://www.capterra.in/software/1022228/corteza
73. (reserved)
74. https://api.github.com/search/repositories?q=erp+language:Go&sort=stars&order=desc
75. https://api.github.com/repos/ivanarama/onebase
76. https://api.github.com/repos/ProjectMeru/sumeru
77. https://api.github.com/search/repositories?q=crm+language:Go&sort=stars&order=desc
78. https://api.github.com/repos/pocketbase/pocketbase
79. https://www.odoo.com/pricing
80. https://discuss.frappe.io/tag/update-problem/4 (forum search summary; individual post claims not independently verified)
81. https://pypi.org/project/odoo-addon-cooperator/ ; https://apps.odoo.com/apps/modules/16.0/cooperator
82. https://github.com/OCA/cooperative
83. https://codeberg.org/brachylophus/apoidea ; https://sourceforge.net/projects/coopworks/
