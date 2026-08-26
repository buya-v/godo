package report

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"

	"github.com/rs/zerolog/log"
)

// ReportType defines the output format
type ReportType string

const (
	ReportTypePDF  ReportType = "pdf"
	ReportTypeHTML ReportType = "html"
	ReportTypeXLSX ReportType = "xlsx"
	ReportTypeCSV  ReportType = "csv"
	ReportTypeText ReportType = "text"
)

// ReportAction represents a report definition
type ReportAction struct {
	ID              int64
	Name            string
	Model           string
	ReportType      ReportType
	ReportName      string
	Template        string
	PrintReportName string
	Multi           bool
	Attachment      string
	BindingModel    string
	BindingType     string
	Active          bool
}

// ReportEngine generates reports
type ReportEngine struct {
	dbPool   *db.Pool
	registry *registry.Registry
}

// ReportResult contains the generated report
type ReportResult struct {
	Content     []byte
	ContentType string
	Filename    string
}

// NewReportEngine creates a new report engine
func NewReportEngine(dbPool *db.Pool, reg *registry.Registry) *ReportEngine {
	return &ReportEngine{
		dbPool:   dbPool,
		registry: reg,
	}
}

// Generate generates a report
func (e *ReportEngine) Generate(ctx context.Context, reportID int64, recordIDs []int64) (*ReportResult, error) {
	// Get report definition
	report, err := e.getReportAction(ctx, reportID)
	if err != nil {
		return nil, err
	}

	// Get records
	model, ok := e.registry.Get(report.Model)
	if !ok {
		return nil, fmt.Errorf("model %s not found", report.Model)
	}

	records, err := operations.Read(ctx, e.dbPool, e.registry, report.Model, model.Table(), recordIDs, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to read records: %w", err)
	}

	if len(records) == 0 {
		return nil, fmt.Errorf("no records found")
	}

	log.Info().
		Int64("report_id", reportID).
		Str("type", string(report.ReportType)).
		Int("records", len(records)).
		Msg("Generating report")

	// Generate based on type
	switch report.ReportType {
	case ReportTypeHTML:
		return e.generateHTML(report, records)
	case ReportTypeCSV:
		return e.generateCSV(report, records)
	case ReportTypeText:
		return e.generateText(report, records)
	case ReportTypePDF:
		// For PDF, generate HTML first and note that actual PDF conversion
		// would require external library like wkhtmltopdf
		result, err := e.generateHTML(report, records)
		if err != nil {
			return nil, err
		}
		result.ContentType = "application/pdf"
		result.Filename = strings.TrimSuffix(result.Filename, ".html") + ".pdf"
		// Note: Actual PDF conversion not implemented
		// Would use wkhtmltopdf or similar
		return result, nil
	default:
		return nil, fmt.Errorf("unsupported report type: %s", report.ReportType)
	}
}

// getReportAction retrieves the report definition
func (e *ReportEngine) getReportAction(ctx context.Context, reportID int64) (*ReportAction, error) {
	record, err := operations.ReadOne(ctx, e.dbPool, e.registry, "ir.actions.report", "ir_actions_report", reportID, nil)
	if err != nil {
		return nil, fmt.Errorf("report not found: %w", err)
	}

	report := &ReportAction{
		ID:     reportID,
		Active: true,
	}

	if v, ok := record["name"].(string); ok {
		report.Name = v
	}
	if v, ok := record["model"].(string); ok {
		report.Model = v
	}
	if v, ok := record["report_type"].(string); ok {
		report.ReportType = ReportType(v)
	} else {
		report.ReportType = ReportTypePDF
	}
	if v, ok := record["report_name"].(string); ok {
		report.ReportName = v
	}
	if v, ok := record["template"].(string); ok {
		report.Template = v
	}
	if v, ok := record["print_report_name"].(string); ok {
		report.PrintReportName = v
	}
	if v, ok := record["multi"].(bool); ok {
		report.Multi = v
	}

	return report, nil
}

// generateHTML generates an HTML report
func (e *ReportEngine) generateHTML(report *ReportAction, records []map[string]interface{}) (*ReportResult, error) {
	// Use custom template if provided, otherwise use default
	tmplStr := report.Template
	if tmplStr == "" {
		tmplStr = e.defaultHTMLTemplate(report)
	}

	tmpl, err := template.New("report").Funcs(e.templateFuncs()).Parse(tmplStr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse template: %w", err)
	}

	data := map[string]interface{}{
		"report":    report,
		"records":   records,
		"now":       time.Now(),
		"count":     len(records),
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("failed to execute template: %w", err)
	}

	filename := report.ReportName
	if filename == "" {
		filename = strings.ReplaceAll(report.Name, " ", "_")
	}
	if !strings.HasSuffix(filename, ".html") {
		filename += ".html"
	}

	return &ReportResult{
		Content:     buf.Bytes(),
		ContentType: "text/html; charset=utf-8",
		Filename:    filename,
	}, nil
}

// generateCSV generates a CSV report
func (e *ReportEngine) generateCSV(report *ReportAction, records []map[string]interface{}) (*ReportResult, error) {
	if len(records) == 0 {
		return nil, fmt.Errorf("no records to export")
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	// Get headers from first record
	var headers []string
	for key := range records[0] {
		headers = append(headers, key)
	}

	if err := writer.Write(headers); err != nil {
		return nil, err
	}

	// Write data
	for _, record := range records {
		row := make([]string, len(headers))
		for i, header := range headers {
			row[i] = fmt.Sprintf("%v", record[header])
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}

	filename := report.ReportName
	if filename == "" {
		filename = strings.ReplaceAll(report.Name, " ", "_")
	}
	if !strings.HasSuffix(filename, ".csv") {
		filename += ".csv"
	}

	return &ReportResult{
		Content:     buf.Bytes(),
		ContentType: "text/csv; charset=utf-8",
		Filename:    filename,
	}, nil
}

// generateText generates a plain text report
func (e *ReportEngine) generateText(report *ReportAction, records []map[string]interface{}) (*ReportResult, error) {
	tmplStr := report.Template
	if tmplStr == "" {
		tmplStr = e.defaultTextTemplate(report)
	}

	tmpl, err := template.New("report").Funcs(e.templateFuncs()).Parse(tmplStr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse template: %w", err)
	}

	data := map[string]interface{}{
		"report":  report,
		"records": records,
		"now":     time.Now(),
		"count":   len(records),
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("failed to execute template: %w", err)
	}

	filename := report.ReportName
	if filename == "" {
		filename = strings.ReplaceAll(report.Name, " ", "_")
	}
	if !strings.HasSuffix(filename, ".txt") {
		filename += ".txt"
	}

	return &ReportResult{
		Content:     buf.Bytes(),
		ContentType: "text/plain; charset=utf-8",
		Filename:    filename,
	}, nil
}

// templateFuncs returns template helper functions
func (e *ReportEngine) templateFuncs() template.FuncMap {
	return template.FuncMap{
		"formatDate": func(t time.Time) string {
			return t.Format("2006-01-02")
		},
		"formatDateTime": func(t time.Time) string {
			return t.Format("2006-01-02 15:04:05")
		},
		"formatNumber": func(n interface{}) string {
			return fmt.Sprintf("%v", n)
		},
		"formatDecimal": func(n interface{}, decimals int) string {
			switch v := n.(type) {
			case float64:
				return fmt.Sprintf(fmt.Sprintf("%%.%df", decimals), v)
			case float32:
				return fmt.Sprintf(fmt.Sprintf("%%.%df", decimals), float64(v))
			case int:
				return fmt.Sprintf(fmt.Sprintf("%%.%df", decimals), float64(v))
			case int64:
				return fmt.Sprintf(fmt.Sprintf("%%.%df", decimals), float64(v))
			default:
				return fmt.Sprintf("%v", n)
			}
		},
		"formatCurrency": func(amount interface{}, symbol ...string) string {
			s := "$"
			if len(symbol) > 0 {
				s = symbol[0]
			}
			switch v := amount.(type) {
			case float64:
				return fmt.Sprintf("%s%.2f", s, v)
			case float32:
				return fmt.Sprintf("%s%.2f", s, float64(v))
			case int:
				return fmt.Sprintf("%s%.2f", s, float64(v))
			case int64:
				return fmt.Sprintf("%s%.2f", s, float64(v))
			default:
				return fmt.Sprintf("%s%v", s, amount)
			}
		},
		"upper": strings.ToUpper,
		"lower": strings.ToLower,
		"title": strings.Title,
		"safeHTML": func(s string) template.HTML {
			return template.HTML(s)
		},
		"add": func(a, b interface{}) float64 {
			return toFloat64(a) + toFloat64(b)
		},
		"sub": func(a, b interface{}) float64 {
			return toFloat64(a) - toFloat64(b)
		},
		"mul": func(a, b interface{}) float64 {
			return toFloat64(a) * toFloat64(b)
		},
		"div": func(a, b interface{}) float64 {
			denom := toFloat64(b)
			if denom == 0 {
				return 0
			}
			return toFloat64(a) / denom
		},
		"join": func(sep string, s []string) string {
			return strings.Join(s, sep)
		},
		"default": func(def interface{}, val interface{}) interface{} {
			if val == nil || val == "" {
				return def
			}
			return val
		},
	}
}

func toFloat64(val interface{}) float64 {
	switch v := val.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case int32:
		return float64(v)
	default:
		return 0
	}
}

// defaultHTMLTemplate returns a default HTML template
func (e *ReportEngine) defaultHTMLTemplate(report *ReportAction) string {
	return `<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8">
    <title>{{.report.Name}}</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 20px; }
        h1 { color: #333; }
        table { border-collapse: collapse; width: 100%; margin-top: 20px; }
        th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
        th { background-color: #4CAF50; color: white; }
        tr:nth-child(even) { background-color: #f2f2f2; }
        .footer { margin-top: 20px; font-size: 12px; color: #666; }
    </style>
</head>
<body>
    <h1>{{.report.Name}}</h1>
    <p>Generated: {{formatDateTime .now}}</p>
    <p>Total Records: {{.count}}</p>

    <table>
        <thead>
            <tr>
                {{range $key, $val := index .records 0}}
                <th>{{$key}}</th>
                {{end}}
            </tr>
        </thead>
        <tbody>
            {{range .records}}
            <tr>
                {{range $key, $val := .}}
                <td>{{$val}}</td>
                {{end}}
            </tr>
            {{end}}
        </tbody>
    </table>

    <div class="footer">
        Generated by GODO Report Engine
    </div>
</body>
</html>`
}

// defaultTextTemplate returns a default text template
func (e *ReportEngine) defaultTextTemplate(report *ReportAction) string {
	return `{{.report.Name}}
Generated: {{formatDateTime .now}}
Total Records: {{.count}}

{{range .records}}
---
{{range $key, $val := .}}{{$key}}: {{$val}}
{{end}}{{end}}`
}

// Global engine instance
var globalEngine *ReportEngine

// InitReportEngine initializes the global report engine
func InitReportEngine(dbPool *db.Pool, reg *registry.Registry) *ReportEngine {
	globalEngine = NewReportEngine(dbPool, reg)
	return globalEngine
}

// GetReportEngine returns the global report engine
func GetReportEngine() *ReportEngine {
	if globalEngine == nil {
		panic("report engine not initialized")
	}
	return globalEngine
}

// GetReportEngineOrNil returns the global report engine or nil
func GetReportEngineOrNil() *ReportEngine {
	return globalEngine
}
