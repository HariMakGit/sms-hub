// Package m3ua implements a minimal M3UA (RFC 4666) framing layer over TCP.
// In production this would run over SCTP; TCP is used here for local dev
// since SCTP support in Docker on Windows requires kernel configuration.
package m3ua

import "encoding/binary"

// M3UA message header size in bytes.
const HeaderSize = 8

// Message classes.
const (
	ClassManagement = 0x00
	ClassTransfer   = 0x01
	ClassSSNM       = 0x02 // SS7 Signalling Network Management
	ClassASPSM      = 0x03 // ASP State Management
	ClassASPTM      = 0x04 // ASP Traffic Management
	ClassRKM        = 0x09 // Routing Key Management
)

// ASPSM message types.
const (
	TypeASPUp      = 0x01
	TypeASPUpAck   = 0x02
	TypeASPDown    = 0x03
	TypeASPDownAck = 0x04
	TypeBeat       = 0x05
	TypeBeatAck    = 0x06
)

// ASPTM message types.
const (
	TypeASPActive      = 0x01
	TypeASPActiveAck   = 0x02
	TypeASPInactive    = 0x03
	TypeASPInactiveAck = 0x04
)

// Transfer message types.
const (
	TypeData = 0x01
)

// Parameter tags.
const (
	TagRoutingContext  = 0x0006
	TagProtocolData   = 0x0011
	TagInfoString     = 0x0004
	TagNetworkAppear  = 0x0200
)

// Header represents a parsed M3UA message header.
type Header struct {
	Version   uint8
	MsgClass  uint8
	MsgType   uint8
	MsgLength uint32 // total length including header
}

// ParseHeader parses the 8-byte M3UA header.
func ParseHeader(b []byte) Header {
	return Header{
		Version:   b[0],
		MsgClass:  b[2],
		MsgType:   b[3],
		MsgLength: binary.BigEndian.Uint32(b[4:8]),
	}
}

// BuildHeader builds an 8-byte M3UA message header.
func BuildHeader(class, msgType uint8, totalLen uint32) []byte {
	b := make([]byte, HeaderSize)
	b[0] = 1 // version
	b[1] = 0 // reserved
	b[2] = class
	b[3] = msgType
	binary.BigEndian.PutUint32(b[4:], totalLen)
	return b
}

// Parameter holds a parsed M3UA TLV parameter.
type Parameter struct {
	Tag   uint16
	Value []byte
}

// ParseParams parses all TLV parameters from M3UA message body.
func ParseParams(body []byte) []Parameter {
	var params []Parameter
	for len(body) >= 4 {
		tag := binary.BigEndian.Uint16(body[0:2])
		length := binary.BigEndian.Uint16(body[2:4])
		if int(length) < 4 || int(length) > len(body) {
			break
		}
		value := make([]byte, int(length)-4)
		copy(value, body[4:length])
		params = append(params, Parameter{Tag: tag, Value: value})
		padded := (int(length) + 3) &^ 3
		if padded > len(body) {
			break
		}
		body = body[padded:]
	}
	return params
}

// FindParam returns the first parameter with the given tag.
func FindParam(params []Parameter, tag uint16) (Parameter, bool) {
	for _, p := range params {
		if p.Tag == tag {
			return p, true
		}
	}
	return Parameter{}, false
}

// BuildParam builds a TLV parameter (padded to 4-byte boundary).
func BuildParam(tag uint16, value []byte) []byte {
	length := uint16(4 + len(value))
	padded := (int(length) + 3) &^ 3
	b := make([]byte, padded)
	binary.BigEndian.PutUint16(b[0:], tag)
	binary.BigEndian.PutUint16(b[2:], length)
	copy(b[4:], value)
	return b
}

// ProtocolData contains the SS7 signalling data from an M3UA DATA message.
type ProtocolData struct {
	OPC      uint32 // Originating Point Code
	DPC      uint32 // Destination Point Code
	SI       uint8  // Service Indicator: 3=SCCP
	NI       uint8  // Network Indicator: 0=international, 2=national
	MP       uint8  // Message Priority
	SLS      uint8  // Signalling Link Selection
	UserData []byte // SCCP message
}

// ParseProtocolData parses the Protocol Data parameter payload.
func ParseProtocolData(b []byte) (ProtocolData, bool) {
	if len(b) < 12 {
		return ProtocolData{}, false
	}
	return ProtocolData{
		OPC:      binary.BigEndian.Uint32(b[0:4]),
		DPC:      binary.BigEndian.Uint32(b[4:8]),
		SI:       b[8],
		NI:       b[9],
		MP:       b[10],
		SLS:      b[11],
		UserData: b[12:],
	}, true
}

// BuildProtocolData encodes a ProtocolData value.
func BuildProtocolData(pd ProtocolData) []byte {
	b := make([]byte, 12+len(pd.UserData))
	binary.BigEndian.PutUint32(b[0:], pd.OPC)
	binary.BigEndian.PutUint32(b[4:], pd.DPC)
	b[8] = pd.SI
	b[9] = pd.NI
	b[10] = pd.MP
	b[11] = pd.SLS
	copy(b[12:], pd.UserData)
	return b
}
