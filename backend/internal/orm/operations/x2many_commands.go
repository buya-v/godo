package operations

// x2many command opcodes, shared by the one2many and many2many handlers.
//
// The numeric values ARE the wire protocol: clients and the differential suite
// both send them, so they must never be renumbered. Odoo 17 wrapped the same
// integers in Command.create()/Command.set() for the same reason -- naming them
// is the part worth copying, changing them is not.
//
// TestX2manyCommandOpcodeValues pins each value, so a renumbering fails a test
// instead of silently breaking every client.
const (
	cmdCreate = 0 // create a target record and link it
	cmdUpdate = 1 // update a linked target record
	cmdDelete = 2 // delete a target record
	cmdUnlink = 3 // remove one link
	cmdLink   = 4 // link an existing record
	cmdClear  = 5 // remove every link
	cmdSet    = 6 // replace all links
)
