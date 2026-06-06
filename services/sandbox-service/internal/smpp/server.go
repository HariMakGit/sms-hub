package smpp

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/smshub/sandbox-service/internal/config"
	"github.com/smshub/sandbox-service/internal/metrics"
	"github.com/smshub/sandbox-service/internal/session"
)

// SMPP v3.4 command IDs.
const (
	cmdBindReceiver        uint32 = 0x00000001
	cmdBindReceiverResp    uint32 = 0x80000001
	cmdBindTransmitter     uint32 = 0x00000002
	cmdBindTransmitterResp uint32 = 0x80000002
	cmdSubmitSM            uint32 = 0x00000004
	cmdSubmitSMResp        uint32 = 0x80000004
	cmdDeliverSM           uint32 = 0x00000005
	cmdDeliverSMResp       uint32 = 0x80000005
	cmdUnbind              uint32 = 0x00000006
	cmdUnbindResp          uint32 = 0x80000006
	cmdEnquireLink         uint32 = 0x00000015
	cmdEnquireLinkResp     uint32 = 0x80000015
	cmdBindTransceiver     uint32 = 0x00000009
	cmdBindTransceiverResp uint32 = 0x80000009

	statusOK            uint32 = 0x00000000
	statusInvPaswd      uint32 = 0x0000000E
	statusInvBndSts     uint32 = 0x0000000D
	smscDeliveryReceipt byte   = 0x04
)

var msgCounter int64

// sendFn is a function that encodes and writes a single PDU to the connection.
type sendFn func(cmdID, status, sequence uint32, body []byte)

// nextSeqFn atomically returns the next server-side sequence number.
type nextSeqFn func() uint32

// Server is the SMPP TCP listener.
type Server struct {
	cfg     *config.Config
	manager *session.Manager
}

// NewServer constructs a Server with the given config and session manager.
func NewServer(cfg *config.Config, mgr *session.Manager) *Server {
	return &Server{cfg: cfg, manager: mgr}
}

// Listen starts accepting SMPP connections until ctx is cancelled.
func (s *Server) Listen(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.SMPPAddr)
	if err != nil {
		return fmt.Errorf("smpp listen %s: %w", s.cfg.SMPPAddr, err)
	}
	slog.Info("SMPP listening", "addr", s.cfg.SMPPAddr)

	go func() {
		<-ctx.Done()
		ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				slog.Warn("SMPP accept error", "err", err)
				continue
			}
		}
		go s.handleConn(ctx, conn)
	}
}

// ----- PDU helpers -----

type pduHeader struct {
	length   uint32
	cmdID    uint32
	status   uint32
	sequence uint32
}

func readHeader(r io.Reader) (pduHeader, error) {
	var buf [16]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return pduHeader{}, err
	}
	return pduHeader{
		length:   binary.BigEndian.Uint32(buf[0:4]),
		cmdID:    binary.BigEndian.Uint32(buf[4:8]),
		status:   binary.BigEndian.Uint32(buf[8:12]),
		sequence: binary.BigEndian.Uint32(buf[12:16]),
	}, nil
}

func encodePDU(cmdID, status, sequence uint32, body []byte) []byte {
	length := uint32(16 + len(body))
	pdu := make([]byte, length)
	binary.BigEndian.PutUint32(pdu[0:4], length)
	binary.BigEndian.PutUint32(pdu[4:8], cmdID)
	binary.BigEndian.PutUint32(pdu[8:12], status)
	binary.BigEndian.PutUint32(pdu[12:16], sequence)
	copy(pdu[16:], body)
	return pdu
}

func readCString(r *bytes.Reader) string {
	var out []byte
	for {
		b, err := r.ReadByte()
		if err != nil || b == 0 {
			return string(out)
		}
		out = append(out, b)
	}
}

func appendCStr(buf []byte, s string) []byte {
	return append(append(buf, []byte(s)...), 0)
}

// ----- connection handler -----

func (s *Server) handleConn(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	remote := conn.RemoteAddr().String()
	slog.Info("SMPP client connected", "remote", remote)

	var (
		sess   *session.Session
		seqNum uint32
		mu     sync.Mutex // guards seqNum and conn.Write
	)

	send := func(cmdID, status, sequence uint32, body []byte) {
		pdu := encodePDU(cmdID, status, sequence, body)
		mu.Lock()
		defer mu.Unlock()
		if _, err := conn.Write(pdu); err != nil {
			slog.Warn("SMPP write error", "remote", remote, "err", err)
		}
	}

	nextSeq := func() uint32 {
		mu.Lock()
		defer mu.Unlock()
		seqNum++
		return seqNum
	}

	var deregOnce sync.Once

	for {
		hdr, err := readHeader(conn)
		if err != nil {
			if ctx.Err() == nil {
				slog.Info("SMPP client disconnected", "remote", remote, "err", err)
			}
			break
		}

		bodyLen := int(hdr.length) - 16
		var body []byte
		if bodyLen > 0 {
			body = make([]byte, bodyLen)
			if _, err := io.ReadFull(conn, body); err != nil {
				slog.Warn("SMPP body read error", "remote", remote, "err", err)
				break
			}
		}

		switch hdr.cmdID {
		case cmdBindTransceiver, cmdBindTransmitter, cmdBindReceiver:
			r := bytes.NewReader(body)
			sysID := readCString(r)
			pwd := readCString(r)

			respCmdID := hdr.cmdID | 0x80000000

			if sysID != s.cfg.SystemID || pwd != s.cfg.Password {
				slog.Warn("SMPP bind rejected", "remote", remote, "system_id", sysID)
				send(respCmdID, statusInvPaswd, hdr.sequence, []byte{0})
				continue
			}

			sessionID := fmt.Sprintf("%s-%d", remote, time.Now().UnixNano())
			sess = s.manager.Register(sessionID, sysID)
			metrics.ActiveSessions.Inc()
			slog.Info("SMPP bound", "remote", remote, "system_id", sysID, "session_id", sessionID)

			var resp []byte
			resp = appendCStr(resp, s.cfg.SystemID)
			send(respCmdID, statusOK, hdr.sequence, resp)

		case cmdSubmitSM:
			if sess == nil {
				send(cmdSubmitSMResp, statusInvBndSts, hdr.sequence, []byte{0})
				continue
			}
			s.handleSubmitSM(ctx, sess, hdr.sequence, body, send, nextSeq)

		case cmdEnquireLink:
			send(cmdEnquireLinkResp, statusOK, hdr.sequence, nil)

		case cmdDeliverSMResp:
			// ESME acknowledged our DLR — nothing to do.

		case cmdUnbind:
			send(cmdUnbindResp, statusOK, hdr.sequence, nil)
			slog.Info("SMPP unbound", "remote", remote)
			if sess != nil {
				deregOnce.Do(func() {
					s.manager.Deregister(sess.ID)
					metrics.ActiveSessions.Dec()
				})
			}
			return

		default:
			slog.Debug("unhandled SMPP command", "cmd", fmt.Sprintf("0x%08X", hdr.cmdID))
		}
	}

	// Clean up session on disconnect.
	if sess != nil {
		deregOnce.Do(func() {
			s.manager.Deregister(sess.ID)
			metrics.ActiveSessions.Dec()
		})
	}
}

func (s *Server) handleSubmitSM(
	ctx context.Context,
	sess *session.Session,
	sequence uint32,
	body []byte,
	send sendFn,
	nextSeq nextSeqFn,
) {
	r := bytes.NewReader(body)
	readCString(r) // service_type
	r.ReadByte()   // source_addr_ton
	r.ReadByte()   // source_addr_npi
	srcAddr := readCString(r)
	r.ReadByte() // dest_addr_ton
	r.ReadByte() // dest_addr_npi
	dstAddr := readCString(r)
	r.ReadByte()    // esm_class
	r.ReadByte()    // protocol_id
	r.ReadByte()    // priority_flag
	readCString(r)  // schedule_delivery_time
	readCString(r)  // validity_period
	r.ReadByte()    // registered_delivery
	r.ReadByte()    // replace_if_present_flag
	r.ReadByte()    // data_coding
	r.ReadByte()    // sm_default_msg_id
	smLen, _ := r.ReadByte()
	textBuf := make([]byte, smLen)
	r.Read(textBuf) //nolint:errcheck
	text := string(textBuf)

	msgID := fmt.Sprintf("SBX%010d", atomic.AddInt64(&msgCounter, 1))
	now := time.Now()

	msg := &session.Message{
		ID:         msgID,
		SessionID:  sess.ID,
		SourceAddr: srcAddr,
		DestAddr:   dstAddr,
		Text:       text,
		ReceivedAt: now,
	}
	sess.AddMessage(msg)
	metrics.SubmittedTotal.WithLabelValues(sess.ID).Inc()

	slog.Info("SUBMIT_SM", "session_id", sess.ID, "msg_id", msgID, "src", srcAddr, "dst", dstAddr)

	var resp []byte
	resp = appendCStr(resp, msgID)
	send(cmdSubmitSMResp, statusOK, sequence, resp)

	cfg := sess.GetConfig()
	go s.dispatchDLR(ctx, sess, msg, cfg, send, nextSeq)
}

func (s *Server) dispatchDLR(
	ctx context.Context,
	sess *session.Session,
	msg *session.Message,
	cfg session.SessionConfig,
	send sendFn,
	nextSeq nextSeqFn,
) {
	delay := time.Duration(cfg.DLRDelayMs) * time.Millisecond
	select {
	case <-time.After(delay):
	case <-ctx.Done():
		return
	}

	success := rand.Float64() < cfg.DLRSuccessRate
	stat := "DELIVRD"
	if !success {
		stat = "UNDELIV"
	}

	now := time.Now()
	sess.UpdateDLRStatus(msg.ID, stat, now)

	if success {
		metrics.DeliveredTotal.WithLabelValues(sess.ID).Inc()
	} else {
		metrics.FailedTotal.WithLabelValues(sess.ID).Inc()
	}

	ts := now.Format("0601021504")
	receipt := fmt.Sprintf(
		"id:%s sub:001 dlvrd:001 submit date:%s done date:%s stat:%s err:000 text:",
		msg.ID, ts, ts, stat,
	)

	var body []byte
	body = appendCStr(body, "")              // service_type
	body = append(body, 0x01)               // source_addr_ton
	body = append(body, 0x01)               // source_addr_npi
	body = appendCStr(body, msg.DestAddr)   // DLR source = original destination
	body = append(body, 0x01)               // dest_addr_ton
	body = append(body, 0x01)               // dest_addr_npi
	body = appendCStr(body, msg.SourceAddr) // DLR dest = original source
	body = append(body, smscDeliveryReceipt) // esm_class
	body = append(body, 0x00)               // protocol_id
	body = append(body, 0x00)               // priority_flag
	body = appendCStr(body, "")             // schedule_delivery_time
	body = appendCStr(body, "")             // validity_period
	body = append(body, 0x00)               // registered_delivery
	body = append(body, 0x00)               // replace_if_present_flag
	body = append(body, 0x00)               // data_coding (GSM7)
	body = append(body, 0x00)               // sm_default_msg_id
	body = append(body, byte(len(receipt)))
	body = append(body, []byte(receipt)...)

	send(cmdDeliverSM, statusOK, nextSeq(), body)
	slog.Info("DELIVER_SM DLR sent", "session_id", sess.ID, "msg_id", msg.ID, "stat", stat)
}
