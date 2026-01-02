# 🎯 Next Development Priorities

**Last Updated:** January 2025  
**Current Status:** Core Platform 85% Complete

---

## 📊 Current State Summary

### ✅ Recently Completed (December 2024 - January 2025)
1. ✅ View Inheritance MVP (compile-time merging)
2. ✅ View Caching (in-memory with TTL)
3. ✅ Enhanced XML View Parsing (nested XML, eval, ref)
4. ✅ XPath Library Integration
5. ✅ Multi-Company Support (backend + frontend)
6. ✅ Internationalization (i18n) - Translation system + UI

### 📈 Platform Completion
- **Core Platform:** 85% Complete
- **Business Applications:** 0% Complete

---

## 🎯 Recommended Next Steps (Priority Order)

### Priority 1: Core Platform Polish (2-3 weeks)

#### 1.1 Field-Level Permissions ⭐ High Value
**Why:** Completes the security system, enables fine-grained access control  
**Effort:** Medium (1-2 weeks)

**Tasks:**
- [ ] Add `ir_model_fields_access` table
- [ ] Extend security service to check field-level permissions
- [ ] Update ORM operations to filter fields based on permissions
- [ ] Add field-level permission UI (similar to access rights)
- [ ] Update API responses to exclude unauthorized fields
- [ ] Add tests for field-level permission enforcement

**Impact:** Enables scenarios like "Users can read partner name but not email"

---

#### 1.2 Enhanced i18n Features ⭐ High Value
**Why:** Completes the internationalization system  
**Effort:** Low-Medium (1 week)

**Tasks:**
- [ ] Add date/time formatting based on locale
- [ ] Add number/currency formatting based on locale
- [ ] Add translation management UI (admin interface)
- [ ] Add translation import/export functionality
- [ ] Add translation state management (translated/to_translate)
- [ ] Enhance translation API to return all translations for a language

**Impact:** Makes godo truly multi-language ready

---

#### 1.3 Static Asset Handling in Modules ⚠️ Medium Value
**Why:** Enables modules to include CSS/JS files  
**Effort:** Medium (1 week)

**Tasks:**
- [ ] Add static asset discovery in module loader
- [ ] Serve static assets from modules
- [ ] Add asset versioning/caching
- [ ] Support CSS/JS bundling
- [ ] Add asset loading in module manifest

**Impact:** Enables richer module development

---

### Priority 2: Developer Experience (2-3 weeks)

#### 2.1 CLI Tools ⭐ High Value
**Why:** Improves developer productivity significantly  
**Effort:** Medium (1-2 weeks)

**Tasks:**
- [ ] Create `godo` CLI command
- [ ] Add `godo migrate` (run migrations)
- [ ] Add `godo module install <name>` (install module)
- [ ] Add `godo module uninstall <name>` (uninstall module)
- [ ] Add `godo module list` (list modules)
- [ ] Add `godo db reset` (reset database)
- [ ] Add `godo user create` (create user)
- [ ] Add `godo shell` (interactive shell)

**Files to Create:**
- `backend/cmd/godo/main.go` - CLI entry point
- `backend/internal/cli/` - CLI commands

**Impact:** Makes development and deployment much easier

---

#### 2.2 Developer Tools ⚠️ Medium Value
**Why:** Helps with debugging and development  
**Effort:** Medium (1 week)

**Tasks:**
- [ ] Add API Explorer (Swagger/OpenAPI docs)
- [ ] Add Model Inspector (view model structure)
- [ ] Add Query Profiler (log slow queries)
- [ ] Add Debug Mode enhancements
- [ ] Add Request/Response logging middleware

**Impact:** Improves debugging and API documentation

---

### Priority 3: Workflow & Automation (3-4 weeks)

#### 3.1 Automated Actions Engine ⭐ High Value
**Why:** Enables business automation, critical for ERP  
**Effort:** High (2-3 weeks)

**Tasks:**
- [ ] Create `ir_actions_server` model
- [ ] Add action types (email, python code, create/update/delete)
- [ ] Add trigger conditions (on create, on update, scheduled)
- [ ] Add action execution engine
- [ ] Add scheduled actions (cron-like)
- [ ] Add action UI (create/edit automated actions)
- [ ] Add action logging/audit

**Impact:** Enables business process automation

---

#### 3.2 Workflow Engine ⚠️ Lower Priority
**Why:** Complex feature, can come after automated actions  
**Effort:** Very High (4-6 weeks)

**Tasks:**
- [ ] Design workflow state machine
- [ ] Create workflow definition model
- [ ] Add workflow execution engine
- [ ] Add workflow UI (visual editor)
- [ ] Add workflow transitions and conditions

**Impact:** Enables complex business workflows

---

### Priority 4: Testing & Quality (Ongoing)

#### 4.1 Complete Test Coverage ⚠️ Medium Value
**Why:** Ensures code quality and prevents regressions  
**Effort:** Ongoing (1-2 weeks initial)

**Tasks:**
- [ ] Add remaining ORM edge case tests
- [ ] Add field-level permission tests
- [ ] Add workflow/automation tests (when implemented)
- [ ] Add more E2E test scenarios
- [ ] Increase test coverage to 90%+
- [ ] Add performance regression tests

**Impact:** Maintains code quality

---

### Priority 5: Business Modules (When Core is Ready)

#### 5.1 Sales Module ⭐ Highest Business Value
**Why:** Most requested, core ERP functionality  
**Effort:** High (4-6 weeks)

**Tasks:**
- [ ] Create `sale.order` model
- [ ] Create `sale.order.line` model
- [ ] Add sales workflow (draft → confirmed → delivered)
- [ ] Add sales order UI (form, list, kanban)
- [ ] Add quotation generation
- [ ] Add invoice integration (when accounting is ready)

**Impact:** Enables sales management

---

#### 5.2 Inventory Module ⭐ High Business Value
**Why:** Essential for stock management  
**Effort:** High (4-6 weeks)

**Tasks:**
- [ ] Create `stock.location` model
- [ ] Create `stock.move` model
- [ ] Create `stock.quant` model (inventory quantities)
- [ ] Add stock operations (receipt, delivery, internal transfer)
- [ ] Add inventory valuation
- [ ] Add stock reports

**Impact:** Enables inventory management

---

#### 5.3 Accounting Module ⚠️ Lower Priority (Complex)
**Why:** Complex, can come after sales/inventory  
**Effort:** Very High (6-8 weeks)

**Tasks:**
- [ ] Create chart of accounts
- [ ] Create journal entries
- [ ] Add double-entry bookkeeping
- [ ] Add financial reports
- [ ] Add invoice management
- [ ] Add payment processing

**Impact:** Enables financial management

---

## 🚀 Quick Wins (Can be done in parallel)

### Quick Win 1: Complete TODOs in Code (1-2 days)
- [ ] Implement missing functionality in `router.go` (line 679)
- [ ] Add logging hooks for computed field recomputation
- [ ] Implement module uninstallation data removal
- [ ] Implement schema removal on uninstall
- [ ] Enhance validation error messages

### Quick Win 2: RTL Language Support (3-5 days)
- [ ] Add RTL detection in i18n system
- [ ] Add RTL CSS classes to frontend
- [ ] Update Material-UI theme for RTL
- [ ] Test with Arabic/Hebrew languages

### Quick Win 3: Enhanced Date/Time Formatting (2-3 days)
- [ ] Add locale-based date formatting
- [ ] Add timezone support
- [ ] Update date widgets to use locale
- [ ] Add date/time formatting utilities

---

## 📋 Decision Matrix

### What to Do Next?

**If you want to:**
- **Complete core platform** → Priority 1 (Field-Level Permissions, Enhanced i18n)
- **Improve developer experience** → Priority 2 (CLI Tools, Developer Tools)
- **Enable business automation** → Priority 3 (Automated Actions)
- **Start building business features** → Priority 5 (Sales Module)
- **Polish existing features** → Quick Wins

### Recommended Path

**Option A: Complete Core Platform First (Recommended)**
1. Priority 1.1: Field-Level Permissions (1-2 weeks)
2. Priority 1.2: Enhanced i18n (1 week)
3. Quick Wins: TODOs, RTL, Date formatting (1 week)
4. Priority 2.1: CLI Tools (1-2 weeks)
5. **Then:** Move to Business Modules

**Option B: Start Business Modules Now**
1. Priority 5.1: Sales Module (4-6 weeks)
2. Priority 5.2: Inventory Module (4-6 weeks)
3. **Then:** Complete remaining core features as needed

**Option C: Focus on Automation**
1. Priority 3.1: Automated Actions (2-3 weeks)
2. Priority 1.1: Field-Level Permissions (1-2 weeks)
3. **Then:** Business Modules with automation support

---

## 💡 My Recommendation

**Start with Priority 1.1 (Field-Level Permissions)** because:
1. ✅ Completes the security system (high value)
2. ✅ Relatively straightforward implementation
3. ✅ Enables more sophisticated use cases
4. ✅ Sets foundation for business modules

**Then proceed with:**
- Quick Wins (TODOs, RTL, Date formatting) - can be done in parallel
- Priority 1.2 (Enhanced i18n) - completes i18n system
- Priority 2.1 (CLI Tools) - improves developer experience

**After that:**
- Either start Business Modules (Sales) OR
- Implement Automated Actions (enables business automation)

---

## 📝 Notes

- All priorities are flexible and can be adjusted based on business needs
- Testing should be ongoing throughout all development
- Documentation should be updated as features are added
- Consider user feedback when prioritizing features

