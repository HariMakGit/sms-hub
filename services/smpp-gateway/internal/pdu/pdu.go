package pdu

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
)

// SMPP v3.4 command IDs.
const (
	CmdBindReceiver        uint32 = 0x00000001
	CmdBindReceiverResp    uint32 = 0x80000001
	CmdBindTransmitter     uint32 = 0x00000002
	CmdBindTransmitterResp uint32 = 0x80000002
	CmdSubmitSM            uint32 = 0x00000004
	CmdSubmitSMResp        uint32 = 0x80000004
	CmdDeliverSM           uint32 = 0x00000005
	CmdDeliverSMResp       uint32 = 0x80000005
	CmdUnbind              uint32 = 0x00000006
	CmdUnbindResp          uint32 = 0x80000006
	CmdEnquireLink         uint32 = 0x00000015
	CmdEnquireLinkResp     uint32 = 0x80000015
	CmdBindTransceiver     uint32 = 0x00000009
	CmdBindTransceiverResp uint32 = 0x80000009
	CmdGenericNack         uint32 = 0x80000000

	StatusOK        uint32 = 0x00000000
	StatusInvCmdID  uint32 = 0x00000003
	StatusAlrBnd    uint32 = 0x00000005
	StatusSysErr    uint32 = 0x00000008
	StatusBindFail  uint32 = 0x0000000D
	StatusInvPaswd  uint32 = 0x0000000E
	StatusThrottled uint32 = 0x00000058

	ESMClassDeliveryReceipt byte = 0x04

	// TLV tags.
	TLVMessagePayload   uint16 = 0x0424 // long message body (> 254 bytes)
	TLVSARMsgRefNum     uint16 = 0x020C // multipart reference number
	TLVSARTotalSegments uint16 = 0x020E // total segments in multipart
	TLVSARSegmentSeqNum uint16 = 0x020F // segment sequence number

	// Maximum body size guard (4 MB).
	maxBodyLen = 4 * 1024 * 1024
)

// Header is the 16-byte SMPP PDU header.
type Header struct {
	Length   uint32
	CmdID    uint32
	Status   uint32
	Sequence uint32
}

func ReadHeader(r io.Reader) (Header, error) {
	var buf [16]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return Header{}, err
	}
	return Header{
		Length:   binary.BigEndian.Uint32(buf[0:4]),
		CmdID:    binary.BigEndian.Uint32(buf[4:8]),
		Status:   binary.BigEndian.Uint32(buf[8:12]),
		Sequence: binary.BigEndian.Uint32(buf[12:16]),
	}, nil
}

func Encode(cmdID, status, sequence uint32, body []byte) []byte {
	pdu := make([]byte, 16+len(body))
	binary.BigEndian.PutUint32(pdu[0:4], uint32(16+len(body)))
	binary.BigEndian.PutUint32(pdu[4:8], cmdID)
	binary.BigEndian.PutUint32(pdu[8:12], status)
	binary.BigEndian.PutUint32(pdu[12:16], sequence)
	copy(pdu[16:], body)
	return pdu
}

func AppendCStr(buf []byte, s string) []byte {
	return append(append(buf, []byte(s)...), 0)
}

func readCStr(r *bytes.Reader) (string, error) {
	var out []byte
	for {
		b, err := r.ReadByte()
		if err != nil {
			return string(out), err
		}
		if b == 0 {
			return string(out), nil
		}
		out = append(out, b)
	}
}

// BindPDU holds decoded bind request fields.
type BindPDU struct {
	SystemID     string
	Password     string
	SystemType   string
	IfVersion    byte
	AddrTON      byte
	AddrNPI      byte
	AddressRange string
}

func ParseBind(body []byte) (BindPDU, error) {
	r := bytes.NewReader(body)
	var p BindPDU
	var err error

	if p.SystemID, err = readCStr(r); err != nil {
		return p, fmt.Errorf("system_id: %w", err)
	}
	if p.Password, err = readCStr(r); err != nil {
		return p, fmt.Errorf("password: %w", err)
	}
	if p.SystemType, err = readCStr(r); err != nil {
		return p, fmt.Errorf("system_type: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &p.IfVersion); err != nil {
		return p, fmt.Errorf("interface_version: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &p.AddrTON); err != nil {
		return p, fmt.Errorf("addr_ton: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &p.AddrNPI); err != nil {
		return p, fmt.Errorf("addr_npi: %w", err)
	}
	if p.AddressRange, err = readCStr(r); err != nil {
		return p, fmt.Errorf("address_range: %w", err)
	}
	return p, nil
}

// SubmitSM holds all decoded SUBMIT_SM fields, including optional TLVs.
type SubmitSM struct {
	ServiceType          string
	SourceAddrTON        byte
	SourceAddrNPI        byte
	SourceAddr           string
	DestAddrTON          byte
	DestAddrNPI          byte
	DestinationAddr      string
	ESMClass             byte
	ProtocolID           byte
	PriorityFlag         byte
	ScheduleDeliveryTime string
	ValidityPeriod       string
	RegisteredDelivery   byte
	ReplaceIfPresentFlag byte
	DataCoding           byte
	SMDefaultMsgID       byte
	ShortMessage         []byte
	// Multipart (SAR) TLV fields — zero values mean not a multipart message.
	SARMsgRefNum     uint16
	SARTotalSegments byte
	SARSegmentSeqNum byte
}

func ParseSubmitSM(body []byte) (SubmitSM, error) {
	r := bytes.NewReader(body)
	var s SubmitSM
	var err error

	if s.ServiceType, err = readCStr(r); err != nil {
		return s, fmt.Errorf("service_type: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &s.SourceAddrTON); err != nil {
		return s, fmt.Errorf("source_addr_ton: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &s.SourceAddrNPI); err != nil {
		return s, fmt.Errorf("source_addr_npi: %w", err)
	}
	if s.SourceAddr, err = readCStr(r); err != nil {
		return s, fmt.Errorf("source_addr: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &s.DestAddrTON); err != nil {
		return s, fmt.Errorf("dest_addr_ton: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &s.DestAddrNPI); err != nil {
		return s, fmt.Errorf("dest_addr_npi: %w", err)
	}
	if s.DestinationAddr, err = readCStr(r); err != nil {
		return s, fmt.Errorf("destination_addr: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &s.ESMClass); err != nil {
		return s, fmt.Errorf("esm_class: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &s.ProtocolID); err != nil {
		return s, fmt.Errorf("protocol_id: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &s.PriorityFlag); err != nil {
		return s, fmt.Errorf("priority_flag: %w", err)
	}
	if s.ScheduleDeliveryTime, err = readCStr(r); err != nil {
		return s, fmt.Errorf("schedule_delivery_time: %w", err)
	}
	if s.ValidityPeriod, err = readCStr(r); err != nil {
		return s, fmt.Errorf("validity_period: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &s.RegisteredDelivery); err != nil {
		return s, fmt.Errorf("registered_delivery: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &s.ReplaceIfPresentFlag); err != nil {
		return s, fmt.Errorf("replace_if_present_flag: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &s.DataCoding); err != nil {
		return s, fmt.Errorf("data_coding: %w", err)
	}
	if err = binary.Read(r, binary.BigEndian, &s.SMDefaultMsgID); err != nil {
		return s, fmt.Errorf("sm_default_msg_id: %w", err)
	}

	var smLen byte
	if err = binary.Read(r, binary.BigEndian, &smLen); err != nil {
		return s, fmt.Errorf("sm_length: %w", err)
	}
	if smLen > 0 {
		s.ShortMessage = make([]byte, smLen)
		if _, err = io.ReadFull(r, s.ShortMessage); err != nil {
			return s, fmt.Errorf("short_message: %w", err)
		}
	}

	// Parse optional TLVs from remaining bytes.
	tlvs, _ := parseTLVs(r)
	for _, tlv := range tlvs {
		switch tlv.Tag {
		case TLVMessagePayload:
			// Long message body overrides sm_length payload.
			if len(tlv.Value) > 0 {
				s.ShortMessage = tlv.Value
			}
		case TLVSARMsgRefNum:
			if len(tlv.Value) == 2 {
				s.SARMsgRefNum = binary.BigEndian.Uint16(tlv.Value)
			}
		case TLVSARTotalSegments:
			if len(tlv.Value) == 1 {
				s.SARTotalSegments = tlv.Value[0]
			}
		case TLVSARSegmentSeqNum:
			if len(tlv.Value) == 1 {
				s.SARSegmentSeqNum = tlv.Value[0]
			}
		}
	}

	return s, nil
}

type tlv struct {
	Tag   uint16
	Value []byte
}

func parseTLVs(r *bytes.Reader) ([]tlv, error) {
	var out []tlv
	for r.Len() >= 4 {
		var tag, length uint16
		if err := binary.Read(r, binary.BigEndian, &tag); err != nil {
			return out, err
		}
		if err := binary.Read(r, binary.BigEndian, &length); err != nil {
			return out, err
		}
		val := make([]byte, length)
		if _, err := io.ReadFull(r, val); err != nil {
			return out, err
		}
		out = append(out, tlv{Tag: tag, Value: val})
	}
	return out, nil
}

// DeliverSM is the minimal set of fields needed to build a deliver_sm PDU.
type DeliverSM struct {
	SourceAddr      string
	DestinationAddr string
	ESMClass        byte
	DataCoding      byte
	ShortMessage    []byte
}

// EncodeDeliverSM serialises a DeliverSM into the PDU body (excludes the 16-byte header).
func EncodeDeliverSM(sm DeliverSM) []byte {
	msg := sm.ShortMessage
	if len(msg) > 254 {
		msg = msg[:254]
	}

	var buf []byte
	buf = AppendCStr(buf, "")              // service_type
	buf = append(buf, 0, 0)               // source_addr_ton, source_addr_npi
	buf = AppendCStr(buf, sm.SourceAddr)
	buf = append(buf, 0, 0)               // dest_addr_ton, dest_addr_npi
	buf = AppendCStr(buf, sm.DestinationAddr)
	buf = append(buf, sm.ESMClass, 0, 0)  // esm_class, protocol_id, priority_flag
	buf = AppendCStr(buf, "")             // schedule_delivery_time
	buf = AppendCStr(buf, "")             // validity_period
	buf = append(buf, 0, 0, sm.DataCoding, 0) // registered_delivery, replace_if_present, data_coding, sm_default_msg_id
	buf = append(buf, byte(len(msg)))
	buf = append(buf, msg...)
	return buf
}

// BodyLen returns the number of body bytes expected after the header.
// Returns an error if the PDU length field is invalid.
func BodyLen(hdr Header) (int, error) {
	if hdr.Length < 16 {
		return 0, fmt.Errorf("PDU length %d below minimum 16", hdr.Length)
	}
	n := int(hdr.Length) - 16
	if n > maxBodyLen {
		return 0, fmt.Errorf("PDU body length %d exceeds limit", n)
	}
	return n, nil
}
