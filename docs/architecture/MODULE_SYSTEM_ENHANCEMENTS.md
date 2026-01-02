# Module System Enhancement Details

This document outlines the remaining enhancements for the module system, with detailed implementation plans.

## 1. XML View Parsing Enhancements

### Current Limitations

The current XML view parser (`xml_views.go`) has several limitations:

1. **Simple Structure Only**: Only handles basic `<record>` elements with single `<field>` children
2. **No Inheritance Support**: Cannot handle view inheritance (`inherit_id` references)
3. **No Complex Field Types**: Doesn't handle nested field structures (e.g., `<field name="arch" type="xml">`)
4. **No View Types**: Doesn't distinguish between different view types (form, tree, kanban, etc.) properly
5. **No Context Handling**: Doesn't process view context attributes
6. **No Domain Support**: Doesn't handle view domain filters

### Enhancement Plan

#### 1.1 Enhanced XML Structure Parsing

**Current Structure:**
```xml
<record id="view_id" model="ir.ui.view">
    <field name="name">View Name</field>
    <field name="type">form</field>
    <field name="arch">...</field>
</record>
```

**Enhanced Structure Support:**
```xml
<record id="view_id" model="ir.ui.view">
    <field name="name">View Name</field>
    <field name="model">res.partner</field>
    <field name="type">form</field>
    <field name="priority" eval="16"/>
    <field name="arch" type="xml">
        <form string="Partner">
            <sheet>
                <group>
                    <field name="name"/>
                    <field name="email"/>
                </group>
            </sheet>
        </form>
    </field>
    <field name="inherit_id" ref="base.view_partner_form"/>
    <field name="domain">[('active', '=', True)]</field>
    <field name="context">{'default_is_company': True}</field>
</record>
```

**Implementation Steps:**
1. Parse nested XML in `<field name="arch" type="xml">` elements
2. Handle `eval` attributes for field values (e.g., `eval="16"` for integers)
3. Parse `ref` attributes for `inherit_id` (resolve external IDs)
4. Parse domain and context as JSON/domain expressions
5. Support multiple field elements with proper attribute handling

**Files to Modify:**
- `backend/internal/modules/xml_views.go`
  - Enhance `ViewRecord` struct to handle all field types
  - Add `parseFieldValue` function for `eval` attributes
  - Add `resolveExternalID` function for `ref` attributes
  - Improve XML unmarshaling to handle nested structures

#### 1.2 View Inheritance Support

**Current State:** Views with `inherit_id` are stored but not processed

**Enhancement:**
1. Resolve `inherit_id` references (external IDs to view IDs)
2. Merge inherited views with parent views
3. Support view modification patterns:
   - Position attributes: `position="inside"`, `position="replace"`, `position="after"`, `position="before"`
   - XPath expressions for targeting elements
   - Field additions/modifications

**Example:**
```xml
<record id="view_partner_form_inherit" model="ir.ui.view">
    <field name="inherit_id" ref="base.view_partner_form"/>
    <field name="arch" type="xml">
        <xpath expr="//field[@name='name']" position="after">
            <field name="phone"/>
        </xpath>
    </field>
</record>
```

**Implementation Steps:**
1. Create `ViewInheritanceManager` to handle view merging
2. Parse XPath expressions in inherited views
3. Apply modifications to parent view architecture
4. Store merged view architecture in database

**Files to Create:**
- `backend/internal/modules/view_inheritance.go` - View inheritance logic

#### 1.3 View Type-Specific Parsing

**Enhancement:** Different view types need different parsing:
- **Form views**: Parse `<form>`, `<sheet>`, `<group>`, `<notebook>`, etc.
- **Tree/List views**: Parse `<tree>`, handle columns, sorting
- **Kanban views**: Parse `<kanban>`, cards, columns
- **Calendar views**: Parse `<calendar>`, date fields, event fields
- **Graph views**: Parse `<graph>`, chart types, dimensions
- **Pivot views**: Parse `<pivot>`, row/column fields, measures

**Implementation Steps:**
1. Create view type-specific parsers
2. Validate view architecture against view type
3. Extract view-specific metadata (e.g., default_order for tree views)

**Files to Create:**
- `backend/internal/modules/view_parsers/` - Directory for view type parsers
  - `form_parser.go`
  - `tree_parser.go`
  - `kanban_parser.go`
  - etc.

---

## 2. Data Loader Improvements

### Current Limitations

1. **Basic CSV Parsing**: Simple comma-separated parsing, no handling of quoted fields
2. **No CSV Header Validation**: Doesn't validate CSV headers against model fields
3. **Limited XML Parsing**: Simple attribute-based parsing, no nested structures
4. **No Field Type Validation**: Doesn't validate field types before insertion
5. **No Relationship Resolution**: Doesn't resolve Many2one references (e.g., `id/model` syntax)
6. **No Data Validation**: Doesn't validate required fields, constraints
7. **No Transaction Rollback**: Errors don't rollback partial data loads

### Enhancement Plan

#### 2.1 Enhanced CSV Parsing

**Current Issues:**
- Doesn't handle quoted fields with commas: `"Name, Inc."`
- Doesn't handle escaped quotes: `"He said ""Hello"""`
- Doesn't handle multiline fields
- No encoding detection

**Enhancement:**
```go
// Use proper CSV reader with all options
reader := csv.NewReader(file)
reader.TrimLeadingSpace = true
reader.ReuseRecord = true
reader.LazyQuotes = true  // Allow unquoted quotes in quoted fields
reader.FieldsPerRecord = -1  // Variable number of fields

// Handle encoding
// Detect encoding (UTF-8, UTF-16, ISO-8859-1, etc.)
// Convert to UTF-8 if needed
```

**Implementation:**
- Add encoding detection using `golang.org/x/text/encoding`
- Proper CSV parsing with all edge cases
- Better error messages with line numbers

**Files to Modify:**
- `backend/internal/modules/data_loader.go`
  - Enhance `loadCSV` function
  - Add encoding detection
  - Improve error handling

#### 2.2 Field Type Validation and Conversion

**Enhancement:** Validate and convert field values based on model field definitions

**Example:**
```go
// Get model from registry
model, ok := registry.Get(modelName)
if !ok {
    return fmt.Errorf("model %s not found", modelName)
}

// Validate each field
for fieldName, value := range fields {
    field, ok := model.Fields()[fieldName]
    if !ok {
        return fmt.Errorf("field %s not found in model %s", fieldName, modelName)
    }
    
    // Convert value based on field type
    convertedValue, err := convertFieldValue(value, field.Type())
    if err != nil {
        return fmt.Errorf("failed to convert field %s: %w", fieldName, err)
    }
    
    // Validate constraints
    if field.Required() && convertedValue == nil {
        return fmt.Errorf("required field %s is missing", fieldName)
    }
    
    fields[fieldName] = convertedValue
}
```

**Implementation Steps:**
1. Get model definition from registry
2. Validate field names exist in model
3. Convert values based on field types:
   - `char`, `text`: string
   - `integer`: int64
   - `float`: float64
   - `boolean`: bool
   - `date`: time.Time
   - `datetime`: time.Time
   - `many2one`: resolve reference to ID
   - `selection`: validate against selection options
4. Validate required fields
5. Validate field constraints (length, range, etc.)

**Files to Create:**
- `backend/internal/modules/field_converter.go` - Field value conversion logic

#### 2.3 Relationship Resolution

**Enhancement:** Resolve Many2one and other relationship references

**Current:** `group_id:id/groups` is stored as string
**Enhanced:** Resolve `id/groups` to actual group ID

**Example:**
```csv
id,name,group_id:id/groups
access_1,Access 1,base.group_user
```

**Implementation:**
1. Parse reference syntax: `id/model` or `module.external_id`
2. Query `ir_model_data` to resolve external IDs
3. Replace references with actual IDs
4. Handle missing references with clear error messages

**Files to Modify:**
- `backend/internal/modules/data_loader.go`
  - Add `resolveReference` function
  - Update `insertCSVRecord` and `insertXMLRecord` to resolve references

#### 2.4 Transaction-Based Data Loading

**Enhancement:** Load all data in a transaction, rollback on error

**Current:** Each record is inserted individually, partial loads possible
**Enhanced:** All records in a file are loaded atomically

**Implementation:**
```go
func (dl *DataLoader) loadCSV(ctx context.Context, csvPath string, moduleName string) error {
    // ... parse CSV ...
    
    // Start transaction
    tx, err := dl.dbPool.Begin(ctx)
    if err != nil {
        return err
    }
    defer tx.Rollback(ctx)
    
    // Load all records
    for i := 1; i < len(records); i++ {
        if err := dl.insertCSVRecordTx(ctx, tx, modelName, headers, records[i], moduleName); err != nil {
            return fmt.Errorf("failed at line %d: %w", i+1, err)
        }
    }
    
    // Commit transaction
    return tx.Commit(ctx)
}
```

**Files to Modify:**
- `backend/internal/modules/data_loader.go`
  - Add transaction support to all load functions
  - Create `insertCSVRecordTx` and `insertXMLRecordTx` variants

#### 2.5 Enhanced XML Data Parsing

**Enhancement:** Support more complex XML structures

**Current:** Simple attribute-based parsing
**Enhanced:** Support nested fields, eval expressions, refs

**Example:**
```xml
<record id="access_1" model="ir.model.access">
    <field name="name">Access 1</field>
    <field name="model_id" ref="ir.model"/>
    <field name="group_id" ref="base.group_user"/>
    <field name="perm_read" eval="True"/>
    <field name="perm_write" eval="False"/>
</record>
```

**Implementation:**
1. Parse `ref` attributes for relationships
2. Parse `eval` attributes for expressions
3. Support nested field structures
4. Handle field modifiers (readonly, required, etc.)

**Files to Modify:**
- `backend/internal/modules/data_loader.go`
  - Enhance `XMLRecord` struct
  - Improve XML parsing logic

---

## 3. Performance Optimizations

### Current Performance Issues

1. **No Caching**: Views and data are loaded from database every time
2. **N+1 Queries**: Loading views/data may cause multiple queries
3. **No Batch Operations**: Records inserted one at a time
4. **No Query Optimization**: No use of prepared statements
5. **No Connection Pooling Optimization**: Not leveraging connection pool effectively

### Enhancement Plan

#### 3.1 View Caching

**Enhancement:** Cache parsed views in memory

**Implementation:**
```go
type ViewCache struct {
    views map[string]*CachedView  // key: "module.view_id"
    mu    sync.RWMutex
    ttl   time.Duration
}

type CachedView struct {
    View      *ViewRecord
    Parsed    interface{}  // Parsed view architecture
    LoadedAt  time.Time
}

func (vc *ViewCache) Get(moduleName, viewID string) (*CachedView, bool) {
    vc.mu.RLock()
    defer vc.mu.RUnlock()
    
    key := fmt.Sprintf("%s.%s", moduleName, viewID)
    cached, ok := vc.views[key]
    if !ok {
        return nil, false
    }
    
    // Check TTL
    if time.Since(cached.LoadedAt) > vc.ttl {
        delete(vc.views, key)
        return nil, false
    }
    
    return cached, true
}
```

**Benefits:**
- Faster view loading (no database queries)
- Reduced database load
- Better performance for frequently accessed views

**Files to Create:**
- `backend/internal/modules/view_cache.go` - View caching implementation

#### 3.2 Batch Data Insertion

**Enhancement:** Insert multiple records in a single query

**Current:**
```go
for _, record := range records {
    INSERT INTO table VALUES (...)
}
```

**Enhanced:**
```go
// Batch insert
INSERT INTO table (field1, field2, ...) VALUES
    ($1, $2, ...),
    ($3, $4, ...),
    ($5, $6, ...),
    ...
```

**Implementation:**
```go
func (dl *DataLoader) batchInsert(ctx context.Context, tableName string, records []map[string]interface{}) error {
    if len(records) == 0 {
        return nil
    }
    
    // Get field names from first record
    fieldNames := make([]string, 0, len(records[0]))
    for name := range records[0] {
        fieldNames = append(fieldNames, name)
    }
    
    // Build batch INSERT query
    var placeholders []string
    var args []interface{}
    argIndex := 1
    
    for _, record := range records {
        var rowPlaceholders []string
        for _, fieldName := range fieldNames {
            rowPlaceholders = append(rowPlaceholders, fmt.Sprintf("$%d", argIndex))
            args = append(args, record[fieldName])
            argIndex++
        }
        placeholders = append(placeholders, "("+strings.Join(rowPlaceholders, ", ")+")")
    }
    
    query := fmt.Sprintf(`
        INSERT INTO %s (%s)
        VALUES %s
    `, tableName, strings.Join(quotedFields(fieldNames), ", "), strings.Join(placeholders, ", "))
    
    _, err := dl.dbPool.Exec(ctx, query, args...)
    return err
}
```

**Benefits:**
- Much faster data loading (10-100x for large datasets)
- Reduced database round trips
- Better transaction performance

**Files to Modify:**
- `backend/internal/modules/data_loader.go`
  - Add `batchInsert` function
  - Update load functions to use batch insertion

#### 3.3 Prepared Statements

**Enhancement:** Use prepared statements for repeated queries

**Implementation:**
```go
type DataLoader struct {
    dbPool     *db.Pool
    statements map[string]*pgxpool.Conn  // Cache prepared statements
    mu         sync.RWMutex
}

func (dl *DataLoader) getPreparedStatement(ctx context.Context, query string) (*pgxpool.Conn, error) {
    dl.mu.RLock()
    stmt, ok := dl.statements[query]
    dl.mu.RUnlock()
    
    if ok {
        return stmt, nil
    }
    
    // Prepare new statement
    conn, err := dl.dbPool.Acquire(ctx)
    if err != nil {
        return nil, err
    }
    
    _, err = conn.Exec(ctx, "PREPARE insert_record AS "+query)
    if err != nil {
        conn.Release()
        return nil, err
    }
    
    dl.mu.Lock()
    dl.statements[query] = conn
    dl.mu.Unlock()
    
    return conn, nil
}
```

**Benefits:**
- Faster query execution (parsing done once)
- Reduced CPU usage
- Better for high-frequency operations

**Files to Modify:**
- `backend/internal/modules/data_loader.go`
  - Add prepared statement support

#### 3.4 Connection Pool Optimization

**Enhancement:** Optimize connection pool usage for module operations

**Current:** Uses default pool settings
**Enhanced:** Use dedicated pool or optimize settings for bulk operations

**Implementation:**
1. Use separate connection pool for module operations
2. Increase pool size during module installation
3. Use read replicas for view queries
4. Implement connection pooling best practices

**Files to Modify:**
- `backend/internal/modules/loader.go`
  - Add pool configuration options

#### 3.5 Query Optimization

**Enhancement:** Optimize database queries

**Areas for Optimization:**
1. **Index Usage**: Ensure proper indexes on frequently queried columns
   - `ir_model_data.module, name` (already indexed)
   - `ir_ui_view.model, type` (already indexed)
   - `ir_module_migration.module_name, migration_name` (already indexed)

2. **Query Batching**: Combine multiple queries where possible
   ```go
   // Instead of:
   for _, id := range externalIDs {
       SELECT id FROM ir_model_data WHERE module = $1 AND name = $2
   }
   
   // Use:
   SELECT id, module, name FROM ir_model_data 
   WHERE (module, name) IN (($1, $2), ($3, $4), ...)
   ```

3. **Lazy Loading**: Load related data only when needed

**Files to Modify:**
- All module loader files
  - Review and optimize queries
  - Add query batching where applicable

---

## Implementation Priority

### High Priority (Core Functionality)
1. **Field Type Validation** (2.2) - Critical for data integrity
2. **Transaction-Based Loading** (2.4) - Critical for data consistency
3. **Batch Data Insertion** (3.2) - Major performance improvement

### Medium Priority (Enhanced Features)
1. **Enhanced CSV Parsing** (2.1) - Better compatibility
2. **Relationship Resolution** (2.3) - Better data loading
3. **View Inheritance** (1.2) - Core Odoo feature

### Low Priority (Nice to Have)
1. **View Caching** (3.1) - Performance optimization
2. **Prepared Statements** (3.3) - Performance optimization
3. **Enhanced XML Parsing** (1.1, 1.3) - Advanced features

---

## Estimated Effort

- **High Priority**: 2-3 days
- **Medium Priority**: 3-5 days
- **Low Priority**: 2-3 days
- **Total**: 7-11 days of development

---

## Testing Requirements

Each enhancement should include:
1. Unit tests for new functionality
2. Integration tests with real database
3. Performance benchmarks (for optimization features)
4. Error handling tests
5. Edge case coverage

