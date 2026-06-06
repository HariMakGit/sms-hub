package carrier

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

// ErrThrottled is returned by Session.Submit when the carrier responds with ESME_RTHROTTLED.
var ErrThrottled = errors.New("carrier throttled")

// SMPP v3.4 command IDs used by the delivery-manager SMPP client.
const (
	CmdBindTransceiver     uint32 = 0x00000009
	CmdBindTransceiverResp uint32 = 0x80000009
	CmdSubmitSM            uint32 = 0x00000004
	CmdSubmitSMResp        uint32 = 0x80000004
	CmdDeliverSM           uint32 = 0x00000005
	CmdDeliverSMResp       uint32 = 0x80000005
	CmdEnquireLink         uint32 = 0x00000015
	CmdEnquireLinkResp     uint32 = 0x80000015
	CmdUnbind              uint32 = 0x00000006
	CmdUnbindResp          uint32 = 0x80000006
	CmdGenericNack         uint32 = 0x80000000

	StatusOK        uint32 = 0x00000000
	StatusThrottled uint32 = 0x00000058

	ESMClassDeliveryReceipt byte = 0x04
)

// Header is the 16-byte SMPP PDU header.
type Header struct {
	Length   uint32
	CmdID    uint32
	Status   uint32
	Sequence uint32
}

func readHeader(r io.Reader) (Header, error) {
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

func encode(cmdID, status, sequence uint32, body []byte) []byte {
	pdu := make([]byte, 16+len(body))
	binary.BigEndian.PutUint32(pdu[0:4], uint32(16+len(body)))
	binary.BigEndian.PutUint32(pdu[4:8], cmdID)
	binary.BigEndian.PutUint32(pdu[8:12], status)
	binary.BigEndian.PutUint32(pdu[12:16], sequence)
	copy(pdu[16:], body)
	return pdu
}

func appendCStr(buf []byte, s string) []byte {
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

func bodyLen(hdr Header) (int, error) {
	if hdr.Length < 16 {
		return 0, fmt.Errorf("PDU length %d below minimum", hdr.Length)
	}
	n := int(hdr.Length) - 16
	if n > 4*1024*1024 {
		return 0, fmt.Errorf("PDU body %d bytes exceeds limit", n)
	}
	return n, nil
}

// DeliverSMFields holds the decoded fields from an inbound DELIVER_SM (DLR receipt).
type DeliverSMFields struct {
	SourceAddr      string
	DestinationAddr string
	ESMClass        byte
	DataCoding      byte
	ShortMessage    []byte
}

func parseDeliverSM(body []byte) (DeliverSMFields, error) {
	r := bytes.NewReader(body)
	var d DeliverSMFields
	var err error

	if _, err = readCStr(r); err != nil { // service_type
		return d, err
	}
	r.ReadByte() // source_addr_ton
	r.ReadByte() // source_addr_npi
	if d.SourceAddr, err = readCStr(r); err != nil {
		return d, err
	}
	r.ReadByte() // dest_addr_ton
	r.ReadByte() // dest_addr_npi
	if d.DestinationAddr, err = readCStr(r); err != nil {
		return d, err
	}
	if err = binary.Read(r, binary.BigEndian, &d.ESMClass); err != nil {
		return d, err
	}
	r.ReadByte() // protocol_id
	r.ReadByte() // priority_flag
	readCStr(r)  // schedule_delivery_time
	readCStr(r)  // validity_period
	r.ReadByte() // registered_delivery
	r.ReadByte() // replace_if_present_flag
	if err = binary.Read(r, binary.BigEndian, &d.DataCoding); err != nil {
		return d, err
	}
	r.ReadByte() // sm_default_msg_id
	var smLen byte
	if err = binary.Read(r, binary.BigEndian, &smLen); err != nil {
		return d, err
	}
	if smLen > 0 {
		d.ShortMessage = make([]byte, smLen)
		if _, err = io.ReadFull(r, d.ShortMessage); err != nil {
			return d, err
		}
	}
	return d, nil
}

// parseDLRText extracts msgID, status, and error code from a SMSC delivery receipt text.
// Format: "id:MSGID sub:001 dlvrd:001 submit date:YYMMDDHHNN done date:YYMMDDHHNN stat:DELIVRD err:000 text:"
func parseDLRText(text string) (msgID, stat, errCode string) {
	if i := strings.Index(text, "id:"); i >= 0 {
		rest := text[i+3:]
		if j := strings.IndexAny(rest, " \t"); j >= 0 {
			msgID = rest[:j]
		} else {
			msgID = strings.TrimSpace(rest)
		}
	}
	if i := strings.Index(text, "stat:"); i >= 0 {
		rest := text[i+5:]
		if j := strings.IndexAny(rest, " \t"); j >= 0 {
			stat = rest[:j]
		} else {
			stat = strings.TrimSpace(rest)
		}
	}
	if i := strings.Index(text, "err:"); i >= 0 {
		rest := text[i+4:]
		if j := strings.IndexAny(rest, " \t"); j >= 0 {
			errCode = rest[:j]
		} else {
			errCode = strings.TrimSpace(rest)
		}
	}
	if stat == "" {
		stat = "UNKNOWN"
	}
	if errCode == "" {
		errCode = "000"
	}
	return
}

// EncodeMessage converts a decoded string back to SMPP bytes for the outbound SUBMIT_SM.
// Returns (payload bytes, data_coding byte).
func EncodeMessage(text, encoding string) ([]byte, byte) {
	switch encoding {
	case "UCS2":
		return encodeUCS2(text), 0x08
	default:
		// GSM7, ASCII, LATIN1 — send as UTF-8 bytes, coding 0x00
		return []byte(text), 0x00
	}
}

// cstrFromBytes reads a null-terminated C-string from a raw byte slice.
func cstrFromBytes(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

func encodeUCS2(s string) []byte {
	runes := []rune(s)
	buf := make([]byte, len(runes)*2)
	for i, r := range runes {
		buf[i*2] = byte(r >> 8)
		buf[i*2+1] = byte(r)
	}
	return buf
}
