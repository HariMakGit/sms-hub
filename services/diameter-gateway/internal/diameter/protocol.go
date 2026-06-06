// Package diameter implements a minimal Diameter protocol parser/builder
// for 3GPP TS 29.338 S6c/SGd (SMS over Diameter).
// Wire format per RFC 6733.
package diameter

import "encoding/binary"

// Diameter message header size in bytes.
const HeaderSize = 20

// Command flags.
const (
	FlagRequest    = 0x80
	FlagProxiable  = 0x40
	FlagError      = 0x20
	FlagRetransmit = 0x10
)

// AVP flags.
const (
	AVPFlagVendor    = 0x80
	AVPFlagMandatory = 0x40
)

// Command codes.
const (
	CmdCapabilitiesExchange = 257  // CER/CEA
	CmdDeviceWatchdog       = 280  // DWR/DWA
	CmdDisconnectPeer       = 282  // DPR/DPA
	CmdMOForwardSM          = 8388646 // 3GPP TS 29.338 MO-Forward-Short-Message
	CmdMTForwardSM          = 8388645 // 3GPP TS 29.338 MT-Forward-Short-Message
)

// Application IDs.
const (
	AppBaseProto = 0
	AppSGd       = 16777313 // 3GPP SGd / S6c (TS 29.338)
)

// Result codes.
const (
	ResultSuccess        = 2001
	ResultCommandUnsupported = 3001
	ResultUnableToDeliver    = 3002
)

// AVP codes (RFC 6733 base + 3GPP TS 29.338 vendor-specific).
const (
	AVPSessionID   = 263
	AVPOriginHost  = 264
	AVPOriginRealm = 296
	AVPDestHost    = 293
	AVPDestRealm   = 283
	AVPAuthAppID   = 258
	AVPResultCode  = 268
	AVPUserName    = 1   // MSISDN in E.164 (no leading +)

	// 3GPP vendor-specific (Vendor-ID 10415).
	VendorID3GPP   = 10415
	AVPSMRPUI      = 3301 // SM-RP-User-Data (TPDU bytes)
	AVPSMRPDa      = 3303 // SM-RP-Destination-Address
	AVPSMRPOa      = 3304 // SM-RP-Originating-Address
	AVPSCAddress   = 3300 // Service-Centre-Address
)

// AVP holds a parsed Diameter AVP.
type AVP struct {
	Code     uint32
	Flags    uint8
	VendorID uint32
	Data     []byte
}

// ParseHeader parses the 20-byte Diameter message header.
// Returns version, total message length, flags, command code,
// application ID, hop-by-hop ID, end-to-end ID.
func ParseHeader(b []byte) (version uint8, msgLen uint32, flags uint8, cmdCode uint32, appID, hbh, ete uint32) {
	version = b[0]
	msgLen = uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	flags = b[4]
	cmdCode = uint32(b[5])<<16 | uint32(b[6])<<8 | uint32(b[7])
	appID = binary.BigEndian.Uint32(b[8:12])
	hbh = binary.BigEndian.Uint32(b[12:16])
	ete = binary.BigEndian.Uint32(b[16:20])
	return
}

// BuildHeader builds a 20-byte Diameter message header.
func BuildHeader(flags uint8, cmdCode, appID, hbh, ete, totalLen uint32) []byte {
	b := make([]byte, HeaderSize)
	b[0] = 1 // version
	b[1] = byte(totalLen >> 16)
	b[2] = byte(totalLen >> 8)
	b[3] = byte(totalLen)
	b[4] = flags
	b[5] = byte(cmdCode >> 16)
	b[6] = byte(cmdCode >> 8)
	b[7] = byte(cmdCode)
	binary.BigEndian.PutUint32(b[8:], appID)
	binary.BigEndian.PutUint32(b[12:], hbh)
	binary.BigEndian.PutUint32(b[16:], ete)
	return b
}

// BuildAVP encodes a single AVP (no vendor ID).
func BuildAVP(code uint32, flags uint8, data []byte) []byte {
	hdrLen := 8
	totalLen := hdrLen + len(data)
	padded := (totalLen + 3) &^ 3
	b := make([]byte, padded)
	binary.BigEndian.PutUint32(b[0:], code)
	b[4] = flags
	b[5] = byte(totalLen >> 16)
	b[6] = byte(totalLen >> 8)
	b[7] = byte(totalLen)
	copy(b[8:], data)
	return b
}

// BuildVendorAVP encodes a vendor-specific AVP (sets V flag, includes Vendor-ID).
func BuildVendorAVP(code uint32, flags uint8, vendorID uint32, data []byte) []byte {
	flags |= AVPFlagVendor
	hdrLen := 12
	totalLen := hdrLen + len(data)
	padded := (totalLen + 3) &^ 3
	b := make([]byte, padded)
	binary.BigEndian.PutUint32(b[0:], code)
	b[4] = flags
	b[5] = byte(totalLen >> 16)
	b[6] = byte(totalLen >> 8)
	b[7] = byte(totalLen)
	binary.BigEndian.PutUint32(b[8:], vendorID)
	copy(b[12:], data)
	return b
}

// ParseAVPs parses all AVPs from the data portion of a Diameter message.
func ParseAVPs(data []byte) []AVP {
	var avps []AVP
	for len(data) >= 8 {
		code := binary.BigEndian.Uint32(data[0:4])
		avpFlags := data[4]
		length := uint32(data[5])<<16 | uint32(data[6])<<8 | uint32(data[7])
		if length < 8 || int(length) > len(data) {
			break
		}
		var vendorID uint32
		var valueStart int
		if avpFlags&AVPFlagVendor != 0 && length >= 12 {
			vendorID = binary.BigEndian.Uint32(data[8:12])
			valueStart = 12
		} else {
			valueStart = 8
		}
		value := make([]byte, int(length)-valueStart)
		copy(value, data[valueStart:length])
		avps = append(avps, AVP{Code: code, Flags: avpFlags, VendorID: vendorID, Data: value})
		padded := (int(length) + 3) &^ 3
		if padded > len(data) {
			break
		}
		data = data[padded:]
	}
	return avps
}

// FindAVP returns the first AVP matching the code (and optional vendorID if > 0).
func FindAVP(avps []AVP, code uint32, vendorID uint32) (AVP, bool) {
	for _, a := range avps {
		if a.Code == code && (vendorID == 0 || a.VendorID == vendorID) {
			return a, true
		}
	}
	return AVP{}, false
}

// Uint32AVP encodes a uint32 as a 4-byte big-endian AVP value.
func Uint32AVP(v uint32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, v)
	return b
}
