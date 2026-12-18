// Package adapterclient is the kernel side of the version-2 adapter protocol (§6.4–§6.5).
package adapterclient

import "github.com/huseyinonalcom/hoc-backbone/protocol"

// Wire types are canonical in the shared protocol module; these
// aliases keep the adapterclient API (and schema-bound JSON tags)
// unchanged.

// ProtocolVersion is the only protocol major this kernel speaks (§6.5).
const ProtocolVersion = protocol.ProtocolVersion

// Describe is the JSON object printed by `backbone-adapter-<lang> --describe` (§6.4).
type Describe = protocol.Describe

// Toolchain is describe.toolchain. Null when the adapter cannot find it.
type Toolchain = protocol.Toolchain

// HarvestRequest is the harvest stdin document (§6.5, A.6).
type HarvestRequest = protocol.HarvestRequest

// Overlay is an unsaved LSP buffer (§6.5).
type Overlay = protocol.Overlay

// HarvestRecord is one NDJSON stdout object. Record discriminates the shape.
type HarvestRecord = protocol.HarvestRecord

// AdapterDecl is a file-record declaration (§6.5).
type AdapterDecl = protocol.AdapterDecl

// AdapterReference is one occurrence (§6.5, §10.4).
type AdapterReference = protocol.AdapterReference

// Read is one unit read-set entry (§23).
type Read = protocol.Read

// EntryRef indexes a trackedTypes settings entry (§6.5).
type EntryRef = protocol.EntryRef

// ParseRequest is the TS parse operation (§6.5).
type ParseRequest = protocol.ParseRequest

// ParseRecord is one parse NDJSON object (§6.5, A.6).
type ParseRecord = protocol.ParseRecord

// ParseError is a syntax error from the parse operation.
type ParseError = protocol.ParseError

// SignatureRequest is the signatureAt stdin document.
type SignatureRequest = protocol.SignatureRequest

// SignatureRecord is the one-line signatureAt stdout response.
type SignatureRecord = protocol.SignatureRecord
