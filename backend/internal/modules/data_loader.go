package modules

import (
	"context"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"

	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"
)

// DataLoader handles loading data files (CSV, XML) into the database
type DataLoader struct {
	dbPool         db.Querier
	registry       *registry.Registry
	fieldConverter *FieldConverter
}

// NewDataLoader creates a new data loader
func NewDataLoader(dbPool db.Querier, reg *registry.Registry) *DataLoader {
	return &DataLoader{
		dbPool:         dbPool,
		registry:       reg,
		fieldConverter: NewFieldConverter(reg),
	}
}

// LoadData loads data files listed in the module manifest
func (dl *DataLoader) LoadData(ctx context.Context, module *Module) error {
	for _, dataFile := range module.Manifest.Data {
		dataPath := filepath.Join(module.Path, dataFile)

		// Check if file exists
		if _, err := os.Stat(dataPath); os.IsNotExist(err) {
			// File doesn't exist - log warning but continue
			fmt.Printf("Warning: data file %s not found\n", dataPath)
			continue
		}

		// Determine file type and load accordingly
		ext := strings.ToLower(filepath.Ext(dataPath))
		switch ext {
		case ".csv":
			if err := dl.loadCSV(ctx, dataPath, module.Name); err != nil {
				return fmt.Errorf("failed to load CSV file %s: %w", dataFile, err)
			}
		case ".xml":
			if err := dl.loadXML(ctx, dataPath, module.Name); err != nil {
				return fmt.Errorf("failed to load XML file %s: %w", dataFile, err)
			}
		default:
			return fmt.Errorf("unsupported data file type: %s", ext)
		}
	}

	return nil
}

// loadCSV loads a CSV data file
func (dl *DataLoader) loadCSV(ctx context.Context, csvPath string, moduleName string) error {
	file, err := os.Open(csvPath)
	if err != nil {
		return fmt.Errorf("failed to open CSV file: %w", err)
	}
	defer file.Close()

	// Enhanced CSV reader with better options
	reader := csv.NewReader(file)
	reader.TrimLeadingSpace = true
	reader.ReuseRecord = true
	reader.LazyQuotes = true    // Allow unquoted quotes in quoted fields
	reader.FieldsPerRecord = -1 // Variable number of fields allowed

	records, err := reader.ReadAll()
	if err != nil {
		return fmt.Errorf("failed to read CSV: %w", err)
	}

	if len(records) < 2 {
		return nil // No data rows
	}

	// First row is header
	headers := records[0]

	// Determine model from filename (e.g., ir.model.access.csv -> ir.model.access)
	modelName := dl.getModelFromFilename(csvPath)
	if modelName == "" {
		return fmt.Errorf("could not determine model from filename: %s", csvPath)
	}

	// Start transaction for atomic loading
	tx, err := dl.dbPool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// Prepare records for batch insertion
	preparedRecords := make([]map[string]interface{}, 0, len(records)-1)

	// Process all rows first
	for i := 1; i < len(records); i++ {
		row := records[i]

		// Build field-value map
		fields := make(map[string]interface{})
		externalID := ""

		for j, header := range headers {
			if j < len(row) && row[j] != "" {
				if header == "id" {
					externalID = row[j]
				} else {
					fields[header] = row[j]
				}
			}
		}

		// Validate and convert fields
		convertedFields, err := dl.fieldConverter.ValidateAndConvertFields(ctx, modelName, fields)
		if err != nil {
			return fmt.Errorf("failed to validate/convert fields at line %d: %w", i+1, err)
		}

		// Resolve relationships
		if err := dl.resolveRelationships(ctx, tx, modelName, convertedFields); err != nil {
			return fmt.Errorf("failed to resolve relationships at line %d: %w", i+1, err)
		}

		// Store metadata for external ID creation
		convertedFields["_external_id"] = externalID
		convertedFields["_module_name"] = moduleName

		preparedRecords = append(preparedRecords, convertedFields)
	}

	// Batch insert all records
	if err := dl.batchInsertTx(ctx, tx, modelName, preparedRecords, moduleName); err != nil {
		return fmt.Errorf("failed to batch insert records: %w", err)
	}

	// Commit transaction
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// loadXML loads an XML data file
func (dl *DataLoader) loadXML(ctx context.Context, xmlPath string, moduleName string) error {
	data, err := os.ReadFile(xmlPath)
	if err != nil {
		return fmt.Errorf("failed to read XML file: %w", err)
	}

	// Parse XML
	var xmlData XMLData
	if err := xml.Unmarshal(data, &xmlData); err != nil {
		return fmt.Errorf("failed to parse XML: %w", err)
	}

	// Records nested under a <data noupdate="1"> block are only created on the
	// first load; on every subsequent load an existing record with the same
	// external ID is left untouched. Records nested under <data noupdate="0">
	// (or directly under <odoo>) are updated in place when their external ID
	// already exists, matching Odoo's module-data lifecycle semantics.
	for _, record := range xmlData.Records {
		if err := dl.insertXMLRecord(ctx, record, moduleName, false); err != nil {
			return fmt.Errorf("failed to insert XML record (id=%s, model=%s): %w", record.ID, record.Model, err)
		}
	}

	for _, dataBlock := range xmlData.DataBlocks {
		for _, record := range dataBlock.Records {
			noupdate := dataBlock.NoUpdate == "1" || strings.EqualFold(strings.TrimSpace(dataBlock.NoUpdate), "true")
			noupdate = noupdate || record.NoUpdate == "1" || strings.EqualFold(strings.TrimSpace(record.NoUpdate), "true")
			if err := dl.insertXMLRecord(ctx, record, moduleName, noupdate); err != nil {
				return fmt.Errorf("failed to insert XML record (id=%s, model=%s): %w", record.ID, record.Model, err)
			}
		}
	}

	return nil
}

// XMLData represents the root element of a data XML file
type XMLData struct {
	XMLName    xml.Name       `xml:"odoo"`
	Records    []XMLRecord    `xml:"record"`
	DataBlocks []XMLDataBlock `xml:"data"`
}

// XMLDataBlock represents a <data> element that contains records
type XMLDataBlock struct {
	NoUpdate string      `xml:"noupdate,attr"`
	Records  []XMLRecord `xml:"record"`
}

// XMLRecord represents a single data record
type XMLRecord struct {
	ID       string     `xml:"id,attr"`
	Model    string     `xml:"model,attr"`
	NoUpdate string     `xml:"noupdate,attr"`
	Fields   []XMLField `xml:"field"`
}

// XMLField represents a field in an XML record
type XMLField struct {
	Name     string `xml:"name,attr"`
	Ref      string `xml:"ref,attr"`
	RefModel string `xml:"ref_model,attr"` // Reference to a model by name (looks up in ir_model)
	Eval     string `xml:"eval,attr"`
	Type     string `xml:"type,attr"`
	Value    string `xml:",chardata"`
	InnerXML string `xml:",innerxml"`
}

// getModelFromFilename extracts model name from CSV filename
func (dl *DataLoader) getModelFromFilename(filename string) string {
	base := filepath.Base(filename)
	// Remove extension
	base = strings.TrimSuffix(base, filepath.Ext(base))
	// Convert dots to underscores for table name (e.g., ir.model.access -> ir_model_access)
	// But keep model name with dots
	return strings.ReplaceAll(base, "_", ".")
}

// batchInsertTx performs batch insertion within a transaction
func (dl *DataLoader) batchInsertTx(ctx context.Context, tx pgx.Tx, modelName string, records []map[string]interface{}, moduleName string) error {
	if len(records) == 0 {
		return nil
	}

	tableName := strings.ReplaceAll(modelName, ".", "_")

	// Get field names from first record (all records should have same fields)
	if len(records[0]) == 0 {
		return nil
	}

	fieldNames := make([]string, 0, len(records[0]))
	for name := range records[0] {
		if name == "_external_id" || name == "_module_name" {
			continue // Skip metadata fields
		}
		fieldNames = append(fieldNames, name)
	}

	if len(fieldNames) == 0 {
		return nil
	}

	// Build batch INSERT query
	var placeholders []string
	var args []interface{}
	var externalIDs []string
	var moduleNames []string
	argIndex := 1

	for _, record := range records {
		var rowPlaceholders []string
		for _, fieldName := range fieldNames {
			rowPlaceholders = append(rowPlaceholders, fmt.Sprintf("$%d", argIndex))
			args = append(args, record[fieldName])
			argIndex++
		}
		placeholders = append(placeholders, "("+strings.Join(rowPlaceholders, ", ")+")")

		// Collect external IDs
		if extID, ok := record["_external_id"].(string); ok {
			externalIDs = append(externalIDs, extID)
		} else {
			externalIDs = append(externalIDs, "")
		}
		moduleNames = append(moduleNames, moduleName)
	}

	// Build quoted field names
	quotedFields := make([]string, len(fieldNames))
	for i, f := range fieldNames {
		quotedFields[i] = fmt.Sprintf(`"%s"`, f)
	}

	// Execute batch INSERT
	query := fmt.Sprintf(`
		INSERT INTO %s (%s)
		VALUES %s
		RETURNING id
	`, tableName, strings.Join(quotedFields, ", "), strings.Join(placeholders, ", "))

	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to execute batch insert: %w", err)
	}
	defer rows.Close()

	// Collect inserted IDs and create external ID records
	var recordIDs []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("failed to scan record ID: %w", err)
		}
		recordIDs = append(recordIDs, id)
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("error iterating rows: %w", err)
	}

	// Create external ID records in batch
	if len(recordIDs) > 0 {
		if err := dl.batchCreateExternalIDs(ctx, tx, modelName, recordIDs, externalIDs, moduleNames); err != nil {
			return fmt.Errorf("failed to create external IDs: %w", err)
		}
	}

	return nil
}

// batchInsertXMLRecordsTx performs batch insertion for XML records
func (dl *DataLoader) batchInsertXMLRecordsTx(ctx context.Context, tx pgx.Tx, modelName string, records []map[string]interface{}, moduleName string) error {
	return dl.batchInsertTx(ctx, tx, modelName, records, moduleName)
}

// batchCreateExternalIDs creates external ID records in batch
func (dl *DataLoader) batchCreateExternalIDs(ctx context.Context, tx pgx.Tx, modelName string, recordIDs []int, externalIDs []string, moduleNames []string) error {
	if len(recordIDs) != len(externalIDs) || len(recordIDs) != len(moduleNames) {
		return fmt.Errorf("mismatched array lengths")
	}

	// Build batch INSERT for external IDs
	var placeholders []string
	var args []interface{}
	argIndex := 1

	for i, recordID := range recordIDs {
		if externalIDs[i] == "" {
			continue // Skip records without external IDs
		}

		// Parse external ID (may include module prefix)
		parts := strings.SplitN(externalIDs[i], ".", 2)
		extModule := moduleNames[i]
		extName := externalIDs[i]

		if len(parts) == 2 {
			extModule = parts[0]
			extName = parts[1]
		}

		placeholders = append(placeholders, fmt.Sprintf("($%d, $%d, $%d, $%d)", argIndex, argIndex+1, argIndex+2, argIndex+3))
		args = append(args, extModule, extName, modelName, recordID)
		argIndex += 4
	}

	if len(placeholders) == 0 {
		return nil // No external IDs to create
	}

	query := fmt.Sprintf(`
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES %s
		ON CONFLICT (module, name) DO UPDATE SET res_id = EXCLUDED.res_id
	`, strings.Join(placeholders, ", "))

	_, err := tx.Exec(ctx, query, args...)
	return err
}

// resolveRelationships resolves Many2one and other relationship references
func (dl *DataLoader) resolveRelationships(ctx context.Context, tx pgx.Tx, modelName string, fields map[string]interface{}) error {
	// Get model from registry
	model, ok := dl.registry.Get(modelName)
	if !ok {
		return nil // Model not found, skip relationship resolution
	}

	modelFields := model.Fields()

	for fieldName, value := range fields {
		field, ok := modelFields[fieldName]
		if !ok {
			continue // Field not in model
		}

		// Check if this is a relationship field
		fieldType := field.Type()
		if fieldType != "many2one" && fieldType != "one2many" && fieldType != "many2many" {
			continue
		}

		// Skip if value is empty
		if value == nil || value == "" {
			fields[fieldName] = nil
			continue
		}

		valueStr := fmt.Sprintf("%v", value)

		// Resolve reference
		resolvedID, err := dl.resolveReference(ctx, tx, valueStr, field.Relation())
		if err != nil {
			return fmt.Errorf("failed to resolve reference for field %s: %w", fieldName, err)
		}

		if resolvedID != nil {
			fields[fieldName] = resolvedID
		} else {
			// Reference not found - set to NULL
			fields[fieldName] = nil
		}
	}

	return nil
}

// resolveReference resolves a reference string to a record ID
// Supports formats:
// - "module.external_id" - external ID reference
// - "id/model" - model reference (looks up in ir_model_data)
func (dl *DataLoader) resolveReference(ctx context.Context, tx pgx.Tx, refStr string, relationModel string) (*int, error) {
	if refStr == "" {
		return nil, nil
	}

	// Check if it's an external ID format (module.external_id)
	if strings.Contains(refStr, ".") {
		parts := strings.SplitN(refStr, ".", 2)
		if len(parts) == 2 {
			// Query ir_model_data for external ID
			var resID int
			err := tx.QueryRow(ctx, `
				SELECT res_id 
				FROM ir_model_data 
				WHERE module = $1 AND name = $2 AND model = $3
			`, parts[0], parts[1], relationModel).Scan(&resID)

			if err != nil {
				// External ID not found - return nil (will be set to NULL)
				return nil, nil
			}

			return &resID, nil
		}
	}

	// Try to parse as direct ID
	if id, err := strconv.Atoi(refStr); err == nil {
		return &id, nil
	}

	// Could not resolve - return nil
	return nil, nil
}

// insertCSVRecord inserts a CSV record into the database (legacy, kept for compatibility)
func (dl *DataLoader) insertCSVRecord(ctx context.Context, modelName string, headers []string, values []string, moduleName string) error {
	// Get table name from model (e.g., ir.model.access -> ir_model_access)
	tableName := strings.ReplaceAll(modelName, ".", "_")

	// Build field-value map
	fields := make(map[string]interface{})
	for i, header := range headers {
		if i < len(values) && values[i] != "" {
			fields[header] = values[i]
		}
	}

	// Extract external ID if present
	externalID := ""
	if id, ok := fields["id"]; ok {
		externalID = fmt.Sprintf("%v", id)
		delete(fields, "id") // Remove from fields as it's not a database column
	}

	// Build INSERT query
	fieldNames := make([]string, 0, len(fields))
	placeholders := make([]string, 0, len(fields))
	args := make([]interface{}, 0, len(fields))
	argIndex := 1

	for name, value := range fields {
		fieldNames = append(fieldNames, fmt.Sprintf(`"%s"`, name))
		placeholders = append(placeholders, fmt.Sprintf("$%d", argIndex))
		args = append(args, value)
		argIndex++
	}

	if len(fieldNames) == 0 {
		return nil // No fields to insert
	}

	// Insert record
	var recordID int
	query := fmt.Sprintf(`
		INSERT INTO %s (%s)
		VALUES (%s)
		RETURNING id
	`, tableName, strings.Join(fieldNames, ", "), strings.Join(placeholders, ", "))

	err := dl.dbPool.QueryRow(ctx, query, args...).Scan(&recordID)
	if err != nil {
		return fmt.Errorf("failed to insert record: %w", err)
	}

	// Create external ID if provided
	if externalID != "" {
		// External ID format: module_name.external_id
		parts := strings.SplitN(externalID, ".", 2)
		if len(parts) == 2 {
			// External ID already includes module
			_, err = dl.dbPool.Exec(ctx, `
				INSERT INTO ir_model_data (module, name, model, res_id)
				VALUES ($1, $2, $3, $4)
				ON CONFLICT (module, name) DO UPDATE SET res_id = $4
			`, parts[0], parts[1], modelName, recordID)
		} else {
			// External ID without module, use current module
			_, err = dl.dbPool.Exec(ctx, `
				INSERT INTO ir_model_data (module, name, model, res_id)
				VALUES ($1, $2, $3, $4)
				ON CONFLICT (module, name) DO UPDATE SET res_id = $4
			`, moduleName, externalID, modelName, recordID)
		}
		if err != nil {
			return fmt.Errorf("failed to create external ID: %w", err)
		}
	}

	return nil
}

// insertXMLRecord inserts an XML record into the database
func (dl *DataLoader) insertXMLRecord(ctx context.Context, record XMLRecord, moduleName string, noupdate bool) error {
	fields, err := dl.buildRecordFields(ctx, record, moduleName)
	if err != nil {
		return err
	}

	// Split the external ID into (module, name); a bare name belongs to the
	// module currently being loaded.
	extModule, extName := moduleName, record.ID
	if i := strings.IndexByte(record.ID, '.'); i >= 0 {
		extModule, extName = record.ID[:i], record.ID[i+1:]
	}

	if extName != "" {
		found, existing, err := dl.lookupExternalID(ctx, extModule, extName)
		if err != nil {
			return fmt.Errorf("failed to look up external ID %s.%s: %w", extModule, extName, err)
		}
		if found && existing.model == record.Model {
			if noupdate {
				// <data noupdate="1">: keep the existing row untouched.
				return nil
			}
			if len(fields) == 0 {
				return nil // No fields to write on the existing record.
			}
			// <data noupdate="0">: reload updates the existing record in place.
			if err := dl.updateRecord(ctx, record.Model, existing.resID, fields); err != nil {
				return fmt.Errorf("failed to update existing record: %w", err)
			}
			return nil
		}
		if found {
			log.Warn().Str("module", extModule).Str("name", extName).
				Str("stored_model", existing.model).Str("new_model", record.Model).
				Msg("External ID already registered under a different model; new record replaces it")
		}
	}

	// No matching external ID: create a new row.
	if len(fields) == 0 {
		return nil // No fields to insert
	}
	recordID, err := dl.insertRecord(ctx, record.Model, fields)
	if err != nil {
		return err
	}
	if extName != "" {
		if err := dl.registerExternalID(ctx, extModule, extName, record.Model, recordID); err != nil {
			return fmt.Errorf("failed to create external ID: %w", err)
		}
	}
	return nil
}

// existingExternalID captures the target of an ir_model_data lookup.
type existingExternalID struct {
	model string
	resID int
}

// lookupExternalID returns the record registered for (module, name) in
// ir_model_data, if any.
func (dl *DataLoader) lookupExternalID(ctx context.Context, extModule, extName string) (bool, existingExternalID, error) {
	var existing existingExternalID
	err := dl.dbPool.QueryRow(ctx, `
		SELECT model, res_id FROM ir_model_data WHERE module = $1 AND name = $2
	`, extModule, extName).Scan(&existing.model, &existing.resID)
	if err == pgx.ErrNoRows {
		return false, existingExternalID{}, nil
	}
	if err != nil {
		return false, existingExternalID{}, err
	}
	return true, existing, nil
}

// registerExternalID inserts or re-points the (module, name) external ID to the
// given record.
func (dl *DataLoader) registerExternalID(ctx context.Context, extModule, extName, modelName string, recordID int) error {
	_, err := dl.dbPool.Exec(ctx, `
		INSERT INTO ir_model_data (module, name, model, res_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (module, name) DO UPDATE SET res_id = $4
	`, extModule, extName, modelName, recordID)
	return err
}

// insertRecord inserts a new row for the model's table and returns its id.
func (dl *DataLoader) insertRecord(ctx context.Context, modelName string, fields map[string]interface{}) (int, error) {
	tableName := strings.ReplaceAll(modelName, ".", "_")
	fieldNames := make([]string, 0, len(fields))
	placeholders := make([]string, 0, len(fields))
	args := make([]interface{}, 0, len(fields))
	argIndex := 1

	for name, value := range fields {
		fieldNames = append(fieldNames, fmt.Sprintf(`"%s"`, name))
		placeholders = append(placeholders, fmt.Sprintf("$%d", argIndex))
		args = append(args, value)
		argIndex++
	}

	query := fmt.Sprintf(`
		INSERT INTO %s (%s)
		VALUES (%s)
		RETURNING id
	`, tableName, strings.Join(fieldNames, ", "), strings.Join(placeholders, ", "))

	var recordID int
	if err := dl.dbPool.QueryRow(ctx, query, args...).Scan(&recordID); err != nil {
		return 0, fmt.Errorf("failed to insert record into %s: %w", tableName, err)
	}
	return recordID, nil
}

// updateRecord updates the existing row identified by recordID using only the
// declared columns.
func (dl *DataLoader) updateRecord(ctx context.Context, modelName string, recordID int, fields map[string]interface{}) error {
	tableName := strings.ReplaceAll(modelName, ".", "_")
	setClauses := make([]string, 0, len(fields))
	args := make([]interface{}, 0, len(fields)+1)
	argIndex := 1

	for name, value := range fields {
		setClauses = append(setClauses, fmt.Sprintf(`"%s" = $%d`, name, argIndex))
		args = append(args, value)
		argIndex++
	}
	args = append(args, recordID)

	query := fmt.Sprintf(`
		UPDATE %s SET %s WHERE id = $%d
	`, tableName, strings.Join(setClauses, ", "), argIndex)
	if _, err := dl.dbPool.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("failed to update record %d in %s: %w", recordID, tableName, err)
	}
	return nil
}

// buildRecordFields converts an XML record's <field> elements into a
// column -> value map.
func (dl *DataLoader) buildRecordFields(ctx context.Context, record XMLRecord, moduleName string) (map[string]interface{}, error) {
	fields := make(map[string]interface{})
	for _, field := range record.Fields {
		var value interface{}

		if field.Ref != "" {
			// Resolve reference to another record. A `reference` field stores
			// "<model>,<id>" rather than a bare id, and which model it points
			// at is only known from the external ID's own row, so it is
			// resolved through the variant that reports the model too.
			if dl.isReferenceField(record.Model, field.Name) {
				refModel, resolvedID, err := dl.resolveXMLRefWithModel(ctx, field.Ref, moduleName)
				if err != nil {
					return nil, fmt.Errorf("failed to resolve ref %s for field %s: %w", field.Ref, field.Name, err)
				}
				if resolvedID == nil {
					value = nil
				} else {
					value = fmt.Sprintf("%s,%d", refModel, *resolvedID)
				}
			} else {
				resolvedID, err := dl.resolveXMLRef(ctx, field.Ref, moduleName)
				if err != nil {
					return nil, fmt.Errorf("failed to resolve ref %s for field %s: %w", field.Ref, field.Name, err)
				}
				value = resolvedID
			}
		} else if field.RefModel != "" {
			// Resolve reference to a model by name (looks up in ir_model)
			resolvedID, err := dl.resolveModelRef(ctx, field.RefModel)
			if err != nil {
				return nil, fmt.Errorf("failed to resolve ref_model %s for field %s: %w", field.RefModel, field.Name, err)
			}
			value = resolvedID
		} else if field.Eval != "" {
			// Evaluate expression (simplified - handle common cases)
			value = dl.evaluateExpr(field.Eval)
		} else if field.Type == "xml" {
			// For type="xml", use the inner XML content (nested elements)
			value = strings.TrimSpace(field.InnerXML)
		} else {
			// Parse value based on type hints.
			// Use InnerXML if Value is empty (handles mixed content).
			textValue := strings.TrimSpace(field.Value)
			if textValue == "" && field.InnerXML != "" {
				textValue = strings.TrimSpace(field.InnerXML)
			}
			value = dl.parseFieldValue(textValue)
		}

		fields[field.Name] = value
	}
	return fields, nil
}

// resolveModelRef resolves a model name to its ID from ir_model table
func (dl *DataLoader) resolveModelRef(ctx context.Context, modelName string) (*int, error) {
	var modelID int
	err := dl.dbPool.QueryRow(ctx, `
		SELECT id FROM ir_model WHERE model = $1
	`, modelName).Scan(&modelID)

	if err != nil {
		return nil, fmt.Errorf("model %s not found in ir_model table", modelName)
	}

	log.Debug().Str("model", modelName).Int("model_id", modelID).Msg("Resolved model reference")
	return &modelID, nil
}

// isReferenceField reports whether model.fieldName is registered as a
// `reference` field, which stores "<model>,<id>" instead of a bare id.
func (dl *DataLoader) isReferenceField(model, fieldName string) bool {
	if dl.registry == nil || model == "" {
		return false
	}
	modelDef, ok := dl.registry.Get(model)
	if !ok {
		return false
	}
	field, ok := modelDef.Fields()[fieldName]
	if !ok {
		return false
	}
	return field.Type() == "reference"
}

// resolveXMLRefWithModel resolves an XML ref attribute to the model and record
// ID it names. Unlike resolveXMLRef it reports the model, which a reference
// field needs in order to build its "<model>,<id>" value.
func (dl *DataLoader) resolveXMLRefWithModel(ctx context.Context, ref string, currentModule string) (string, *int, error) {
	refModule, refName := splitXMLRef(ref, currentModule)

	var model string
	var resID int
	err := dl.dbPool.QueryRow(ctx, `
		SELECT model, res_id FROM ir_model_data
		WHERE module = $1 AND name = $2
	`, refModule, refName).Scan(&model, &resID)

	if err != nil {
		// Reference not found - log warning and return nil (will be set to NULL)
		log.Warn().Str("ref", ref).Str("module", refModule).Str("name", refName).Msg("External ID reference not found")
		return "", nil, nil
	}

	return model, &resID, nil
}

// splitXMLRef splits an external ID of the form "module.name" or bare "name",
// defaulting the module to the one currently being loaded.
func splitXMLRef(ref string, currentModule string) (module string, name string) {
	parts := strings.SplitN(ref, ".", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return currentModule, ref
}

// resolveXMLRef resolves an XML ref attribute to a database record ID
func (dl *DataLoader) resolveXMLRef(ctx context.Context, ref string, currentModule string) (*int, error) {
	// Parse ref format: "module.name" or just "name"
	refModule, refName := splitXMLRef(ref, currentModule)

	// Look up in ir_model_data
	var resID int
	err := dl.dbPool.QueryRow(ctx, `
		SELECT res_id FROM ir_model_data
		WHERE module = $1 AND name = $2
	`, refModule, refName).Scan(&resID)

	if err != nil {
		// Reference not found - log warning and return nil (will be set to NULL)
		log.Warn().Str("ref", ref).Str("module", refModule).Str("name", refName).Msg("External ID reference not found")
		return nil, nil
	}

	log.Debug().Str("ref", ref).Int("res_id", resID).Msg("Resolved external ID reference")
	return &resID, nil
}

// evaluateExpr evaluates a simple expression from XML eval attribute
func (dl *DataLoader) evaluateExpr(expr string) interface{} {
	expr = strings.TrimSpace(expr)

	// Handle integer first (before boolean)
	if intVal, err := strconv.Atoi(expr); err == nil {
		return intVal
	}

	// Handle float
	if floatVal, err := strconv.ParseFloat(expr, 64); err == nil {
		return floatVal
	}

	// Handle boolean (only exact string matches)
	if expr == "True" || expr == "true" {
		return true
	}
	if expr == "False" || expr == "false" {
		return false
	}

	// Return as string
	return expr
}

// parseFieldValue parses a field value from XML/CSV string
func (dl *DataLoader) parseFieldValue(value string) interface{} {
	value = strings.TrimSpace(value)

	// Empty string
	if value == "" {
		return nil
	}

	// Try to parse as integer first (before boolean to avoid "1" becoming true)
	if intVal, err := strconv.Atoi(value); err == nil {
		return intVal
	}

	// Try to parse as float
	if floatVal, err := strconv.ParseFloat(value, 64); err == nil {
		return floatVal
	}

	// Try to parse as boolean (only exact string matches)
	if value == "True" || value == "true" {
		return true
	}
	if value == "False" || value == "false" {
		return false
	}

	// Return as string
	return value
}
