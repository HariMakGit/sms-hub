package carrier

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// DLRHandler is called (in a goroutine) when a DELIVER_SM delivery receipt arrives.
type DLRHandler func(carrierMsgID, status, errorCode string)

// pduResp carries the result of an outstanding SUBMIT_SM.
type pduResp struct {
	status uint32
	msgID  string
}

// Session is a single SMPP BIND_TRANSCEIVER connection to a downstream carrier.
//
// Two mutexes keep concerns separate:
//   - writeMu: serialises all writes to conn (enquire_link, submit_sm, deliver_sm_resp, unbind)
//   - stateMu: protects seqNum and the pending-response map
type Session struct {
	conn    net.Conn
	reader  *bufio.Reader
	writeMu sync.Mutex
	stateMu sync.Mutex
	seqNum  uint32
	pending map[uint32]chan pduResp
	dlrFn   DLRHandler
	closed  atomic.Bool
	log     *slog.Logger
}

// Credentials holds the SMPP bind credentials for one carrier.
type Credentials struct {
	SystemID string
	Password string
}

// Connect dials the carrier, performs BIND_TRANSCEIVER, and starts the background
// read and keep-alive goroutines. Returns a ready-to-use Session.
func Connect(ctx context.Context, host string, port int32, creds Credentials, dlrFn DLRHandler) (*Session, error) {
	addr := fmt.Sprintf("%s:%d", host, port)
	d := net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}

	s := &Session{
		conn:    conn,
		reader:  bufio.NewReader(conn),
		pending: make(map[uint32]chan pduResp),
		dlrFn:   dlrFn,
		log:     slog.With("carrier_addr", addr, "system_id", creds.SystemID),
	}

	if err := s.bind(creds); err != nil {
		conn.Close()
		return nil, fmt.Errorf("bind: %w", err)
	}

	go s.readLoop()
	go s.enquireLoop()
	return s, nil
}

// bind sends BIND_TRANSCEIVER and reads the response synchronously (before readLoop starts).
func (s *Session) bind(creds Credentials) error {
	seq := s.allocNextSeq()

	var body []byte
	body = appendCStr(body, creds.SystemID)
	body = appendCStr(body, creds.Password)
	body = appendCStr(body, "")   // system_type
	body = append(body, 0x34)     // interface_version 3.4
	body = append(body, 0, 0)     // addr_ton, addr_npi
	body = appendCStr(body, "")   // address_range

	if _, err := s.conn.Write(encode(CmdBindTransceiver, StatusOK, seq, body)); err != nil {
		return err
	}

	hdr, err := readHeader(s.reader)
	if err != nil {
		return fmt.Errorf("bind resp: %w", err)
	}
	if hdr.CmdID != CmdBindTransceiverResp {
		return fmt.Errorf("unexpected cmd 0x%08X in bind response", hdr.CmdID)
	}
	if hdr.Status != StatusOK {
		return fmt.Errorf("bind rejected, status 0x%08X", hdr.Status)
	}
	// Discard bind_resp body (system_id echo).
	if n, err := bodyLen(hdr); err == nil && n > 0 {
		io.ReadFull(s.reader, make([]byte, n))
	}
	s.log.Info("SMPP bound")
	return nil
}

// Submit sends a SUBMIT_SM and blocks until the SUBMIT_SM_RESP arrives or ctx expires.
// Returns the carrier-assigned message ID.
func (s *Session) Submit(ctx context.Context, src, dst string, msg []byte, dataCoding byte) (string, error) {
	if s.closed.Load() {
		return "", fmt.Errorf("session closed")
	}

	seq, ch := s.allocateSeq()
	defer s.unregisterSeq(seq)

	var body []byte
	body = appendCStr(body, "")   // service_type
	body = append(body, 0x01, 0x01) // source_addr_ton, _npi
	body = appendCStr(body, src)
	body = append(body, 0x01, 0x01) // dest_addr_ton, _npi
	body = appendCStr(body, dst)
	body = append(body, 0x00)       // esm_class
	body = append(body, 0x00)       // protocol_id
	body = append(body, 0x00)       // priority_flag
	body = appendCStr(body, "")     // schedule_delivery_time
	body = appendCStr(body, "")     // validity_period
	body = append(body, 0x01)       // registered_delivery — request DLR
	body = append(body, 0x00)       // replace_if_present_flag
	body = append(body, dataCoding)
	body = append(body, 0x00)       // sm_default_msg_id
	body = append(body, byte(len(msg)))
	body = append(body, msg...)

	s.writeMu.Lock()
	_, err := s.conn.Write(encode(CmdSubmitSM, StatusOK, seq, body))
	s.writeMu.Unlock()
	if err != nil {
		return "", fmt.Errorf("write submit_sm: %w", err)
	}

	select {
	case resp := <-ch:
		if resp.status == StatusThrottled {
			return "", ErrThrottled
		}
		if resp.status != StatusOK {
			return "", fmt.Errorf("submit_sm_resp error 0x%08X", resp.status)
		}
		return resp.msgID, nil
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(15 * time.Second):
		return "", fmt.Errorf("submit_sm_resp timeout")
	}
}

// Close sends UNBIND and closes the connection.
func (s *Session) Close() {
	if s.closed.Swap(true) {
		return
	}
	seq := s.allocNextSeq()
	s.writeMu.Lock()
	s.conn.Write(encode(CmdUnbind, StatusOK, seq, nil))
	s.writeMu.Unlock()
	s.conn.Close()
}

// Closed reports whether the session is no longer usable.
func (s *Session) Closed() bool {
	return s.closed.Load()
}

func (s *Session) readLoop() {
	defer s.closed.Store(true)
	for {
		hdr, err := readHeader(s.reader)
		if err != nil {
			if !s.closed.Load() {
				s.log.Warn("read error, session closing", "err", err)
			}
			return
		}
		n, err := bodyLen(hdr)
		if err != nil {
			s.log.Warn("invalid PDU length", "err", err)
			return
		}
		var body []byte
		if n > 0 {
			body = make([]byte, n)
			if _, err := io.ReadFull(s.reader, body); err != nil {
				s.log.Warn("body read error", "err", err)
				return
			}
		}
		s.dispatch(hdr, body)
	}
}

func (s *Session) dispatch(hdr Header, body []byte) {
	switch hdr.CmdID {
	case CmdSubmitSMResp:
		// body is the message_id as a null-terminated C-string.
		msgID := cstrFromBytes(body)
		s.resolveSeq(hdr.Sequence, pduResp{status: hdr.Status, msgID: msgID})

	case CmdDeliverSM:
		fields, err := parseDeliverSM(body)
		if err != nil {
			s.log.Warn("deliver_sm parse error", "err", err)
		} else if fields.ESMClass == ESMClassDeliveryReceipt {
			msgID, stat, errCode := parseDLRText(string(fields.ShortMessage))
			if s.dlrFn != nil {
				go s.dlrFn(msgID, stat, errCode)
			}
		}
		s.writeMu.Lock()
		s.conn.Write(encode(CmdDeliverSMResp, StatusOK, hdr.Sequence, nil))
		s.writeMu.Unlock()

	case CmdEnquireLinkResp:
		// keep-alive ack — nothing to do

	case CmdUnbind:
		s.writeMu.Lock()
		s.conn.Write(encode(CmdUnbindResp, StatusOK, hdr.Sequence, nil))
		s.writeMu.Unlock()
		s.closed.Store(true)
		s.conn.Close()

	default:
		s.log.Debug("unhandled PDU", "cmd_id", fmt.Sprintf("0x%08X", hdr.CmdID))
	}
}

func (s *Session) enquireLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		if s.closed.Load() {
			return
		}
		seq := s.allocNextSeq()
		s.writeMu.Lock()
		s.conn.Write(encode(CmdEnquireLink, StatusOK, seq, nil))
		s.writeMu.Unlock()
	}
}

// allocNextSeq increments and returns the next sequence number.
// Use for PDUs that expect no reply (enquire_link, unbind).
func (s *Session) allocNextSeq() uint32 {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.seqNum++
	return s.seqNum
}

// allocateSeq atomically increments the sequence counter and registers a response channel.
// Must be paired with unregisterSeq (via defer) to clean up on timeout/cancel.
func (s *Session) allocateSeq() (uint32, chan pduResp) {
	ch := make(chan pduResp, 1)
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.seqNum++
	s.pending[s.seqNum] = ch
	return s.seqNum, ch
}

func (s *Session) unregisterSeq(seq uint32) {
	s.stateMu.Lock()
	delete(s.pending, seq)
	s.stateMu.Unlock()
}

func (s *Session) resolveSeq(seq uint32, resp pduResp) {
	s.stateMu.Lock()
	ch, ok := s.pending[seq]
	delete(s.pending, seq)
	s.stateMu.Unlock()
	if ok {
		select {
		case ch <- resp:
		default:
		}
	}
}
