// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package rdp

// Protocol is the RDP security protocol bitmask used in the X.224 negotiation.
type Protocol uint32

const (
	ProtocolRDP      Protocol = 0x00000000 // standard RDP security (no TLS)
	ProtocolSSL      Protocol = 0x00000001 // TLS 1.x
	ProtocolHybrid   Protocol = 0x00000002 // CredSSP / NLA
	ProtocolRDSTLS   Protocol = 0x00000004
	ProtocolHybridEx Protocol = 0x00000008
)

// Has reports whether the bitmask includes p.
func (m Protocol) Has(p Protocol) bool { return m&p == p }

// RDP negotiation structure types (first byte of the 8-byte structure).
const (
	negTypeRequest  = 0x01
	negTypeResponse = 0x02
	negTypeFailure  = 0x03
)

const negStructLen = 8

// Negotiation failure codes (MS-RDPBCGR 2.2.1.2.2).
const (
	failSSLRequiredByServer     = 0x00000001
	failSSLNotAllowedByServer   = 0x00000002
	failSSLCertNotOnServer      = 0x00000003
	failInconsistentFlags       = 0x00000004
	failHybridRequiredByServer  = 0x00000005
	failSSLWithUserAuthRequired = 0x00000006
)
