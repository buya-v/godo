-- Attachment table for file uploads
CREATE TABLE IF NOT EXISTS ir_attachment (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    type VARCHAR(32) DEFAULT 'binary' CHECK (type IN ('binary', 'url')),
    res_model VARCHAR(255),
    res_id INTEGER,
    res_field VARCHAR(255),
    datas BYTEA,
    url VARCHAR(1024),
    store_fname VARCHAR(255),
    file_size INTEGER DEFAULT 0,
    mimetype VARCHAR(255) DEFAULT 'application/octet-stream',
    checksum VARCHAR(64),
    description TEXT,
    company_id INTEGER REFERENCES res_company(id) ON DELETE SET NULL,
    public BOOLEAN DEFAULT FALSE,
    access_token VARCHAR(64),
    active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Indexes for efficient lookups
CREATE INDEX IF NOT EXISTS idx_ir_attachment_res ON ir_attachment(res_model, res_id);
CREATE INDEX IF NOT EXISTS idx_ir_attachment_res_field ON ir_attachment(res_model, res_id, res_field);
CREATE INDEX IF NOT EXISTS idx_ir_attachment_checksum ON ir_attachment(checksum);
CREATE INDEX IF NOT EXISTS idx_ir_attachment_access_token ON ir_attachment(access_token);
CREATE INDEX IF NOT EXISTS idx_ir_attachment_active ON ir_attachment(active) WHERE active = TRUE;

COMMENT ON TABLE ir_attachment IS 'File attachments for records';
COMMENT ON COLUMN ir_attachment.type IS 'binary: file stored in database/filestore, url: external link';
COMMENT ON COLUMN ir_attachment.res_model IS 'Model name of the record this attachment belongs to';
COMMENT ON COLUMN ir_attachment.res_id IS 'ID of the record this attachment belongs to';
COMMENT ON COLUMN ir_attachment.res_field IS 'Field name if attached to a specific binary field';
COMMENT ON COLUMN ir_attachment.datas IS 'File content (for small files or when filestore is disabled)';
COMMENT ON COLUMN ir_attachment.store_fname IS 'Filename in the filestore directory';
COMMENT ON COLUMN ir_attachment.checksum IS 'SHA-256 hash for deduplication';
COMMENT ON COLUMN ir_attachment.access_token IS 'Token for public access to private attachments';
