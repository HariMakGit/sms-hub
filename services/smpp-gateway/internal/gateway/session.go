package gateway

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"github.com/smshub/smpp-gateway/internal/config"
	"github.com/smshub/smpp-gateway/internal/metrics"
	"github.com/smshub/smpp-gateway/internal/pdu"
	"github.com/smshub/smpp-gateway/internal/publisher"
	"github.com/smshub/smpp-gateway/internal/registry"
)

type session struct {
	id          string
	conn        net.Conn
	mu          sync.Mutex // guards conn writes and seqNum
	seqNum      uint32     // server-initiated sequence counter
	bound       bool
	systemID    string
	tenantID    string
	limiter     *rate.Limiter
	pub         *publisher.Publisher
	reg         *registry.Registry
	idleTimeout time.Duration
	log         *slog.Logger
	msgCount    uint64
}

func newSession(conn net.Conn, pub *publisher.Publisher, reg *registry.Registry, idleTimeout time.Duration) *session {
	id := uuid.NewString()[:8]
	return &session{
		id:          id,
		conn:        conn,
		pub:         pub,
		reg:         reg,
		idleTimeout: idleTimeout,
		log:         slog.With("session", id, "remote", conn.RemoteAddr().String()),
	}
}

// ID implements registry.Session.
func (s *session) ID() string { return s.id }

// TenantID implements registry.Session.
func (s *session) TenantID() string { return s.tenantID }

// send writes a response PDU using the client's sequence number.
func (s *session) send(cmdID, status, sequence uint32, body []byte) {
	data := pdu.Encode(cmdID, status, sequence, body)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.conn.Write(data); err != nil {
		s.log.Warn("write error", "err", err)
	}
}

// sendInitiated writes a server-initiated PDU with the next server-side sequence number.
func (s *session) sendInitiated(cmdID uint32, body []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seqNum++
	data := pdu.Encode(cmdID, pdu.StatusOK, s.seqNum, body)
	_, err := s.conn.Write(data)
	return err
}

// SendDeliverSM implements registry.Session.
// Encodes and sends a deliver_sm PDU to the ESME. Safe to call from any goroutine.
func (s *session) SendDeliverSM(srcAddr, dstAddr, text string) error {
	if !s.bound {
		return fmt.Errorf("session %s: not bound", s.id)
	}
	body := pdu.EncodeDeliverSM(pdu.DeliverSM{
		SourceAddr:      srcAddr,
		DestinationAddr: dstAddr,
		ESMClass:        pdu.ESMClassDeliveryReceipt,
		DataCoding:      0,
		ShortMessage:    []byte(text),
	})
	return s.sendInitiated(pdu.CmdDeliverSM, body)
}

func (s *session) handleBind(cmdID, sequence uint32, body []byte, creds map[string]config.Credential) {
	bind, err := pdu.ParseBind(body)
	if err != nil {
		s.log.Warn("bind parse error", "err", err)
		s.send(cmdID|0x80000000, pdu.StatusSysErr, sequence, []byte{0})
		return
	}

	cred, ok := creds[bind.SystemID]
	if !ok || cred.Password != bind.Password {
		s.log.Warn("bind rejected", "system_id", bind.SystemID)
		s.send(cmdID|0x80000000, pdu.StatusInvPaswd, sequence, []byte{0})
		metrics.BindsTotal.WithLabelValues("rejected").Inc()
		return
	}

	s.bound = true
	s.systemID = bind.SystemID
	s.tenantID = cred.TenantID
	s.limiter = rate.NewLimiter(rate.Limit(cred.TPSLimit), cred.TPSLimit)
	s.reg.Register(s)
	s.log.Info("bound", "system_id", bind.SystemID, "tenant", cred.TenantID, "tps_limit", cred.TPSLimit)
	metrics.BindsTotal.WithLabelValues("ok").Inc()

	var resp []byte
	resp = pdu.AppendCStr(resp, bind.SystemID)
	s.send(cmdID|0x80000000, pdu.StatusOK, sequence, resp)
}

func (s *session) handleSubmitSM(sequence uint32, body []byte) {
	if !s.bound {
		s.send(pdu.CmdSubmitSMResp, pdu.StatusBindFail, sequence, []byte{0})
		return
	}
	if !s.limiter.Allow() {
		s.log.Warn("throttled", "system_id", s.systemID)
		s.send(pdu.CmdSubmitSMResp, pdu.StatusThrottled, sequence, []byte{0})
		metrics.ThrottledTotal.WithLabelValues(s.tenantID).Inc()
		return
	}

	sm, err := pdu.ParseSubmitSM(body)
	if err != nil {
		s.log.Warn("submit_sm parse error", "err", err)
		s.send(pdu.CmdSubmitSMResp, pdu.StatusSysErr, sequence, []byte{0})
		return
	}

	msgUUID := uuid.NewString()
	s.msgCount++
	msgID := fmt.Sprintf("GW%016X", s.msgCount)

	metadata := map[string]string{
		"service_type":         sm.ServiceType,
		"esm_class":            fmt.Sprintf("0x%02X", sm.ESMClass),
		"registered_delivery":  fmt.Sprintf("0x%02X", sm.RegisteredDelivery),
		"data_coding":          fmt.Sprintf("0x%02X", sm.DataCoding),
		"smpp_system_id":       s.systemID,
		"smpp_sequence_number": fmt.Sprintf("%d", sequence),
	}
	if sm.SARTotalSegments > 0 {
		metadata["sar_msg_ref_num"] = fmt.Sprintf("%d", sm.SARMsgRefNum)
		metadata["sar_total_segments"] = fmt.Sprintf("%d", sm.SARTotalSegments)
		metadata["sar_segment_seqnum"] = fmt.Sprintf("%d", sm.SARSegmentSeqNum)
	}

	env := publisher.MessageEnvelope{
		MessageUUID:      msgUUID,
		TenantID:         s.tenantID,
		SourceAddr:       sm.SourceAddr,
		DestinationAddr:  sm.DestinationAddr,
		ShortMessage:     decodeShortMessage(sm.ShortMessage, sm.DataCoding),
		Encoding:         dataCodingName(sm.DataCoding),
		Protocol:         "SMPP",
		ReceivedAtMs:     time.Now().UnixMilli(),
		CarrierSessionID: s.id,
		Metadata:         metadata,
	}
	if sm.ESMClass == pdu.ESMClassDeliveryReceipt {
		env.UserData = sm.ShortMessage
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := s.pub.Publish(ctx, env); err != nil {
		s.log.Error("publish failed", "err", err, "msg_uuid", msgUUID)
		s.send(pdu.CmdSubmitSMResp, pdu.StatusSysErr, sequence, []byte{0})
		metrics.PublishErrorsTotal.WithLabelValues(s.tenantID).Inc()
		return
	}

	// Track so the DLR dispatcher can find this session when the DLR arrives.
	s.reg.TrackMessage(msgUUID, s)
	metrics.SubmittedTotal.WithLabelValues(s.tenantID).Inc()

	s.log.Info("submitted",
		"msg_uuid", msgUUID,
		"src", sm.SourceAddr,
		"dst", sm.DestinationAddr,
		"bytes", len(sm.ShortMessage),
		"encoding", env.Encoding,
	)

	var resp []byte
	resp = pdu.AppendCStr(resp, msgID)
	s.send(pdu.CmdSubmitSMResp, pdu.StatusOK, sequence, resp)
}

// handle runs the PDU read loop until the connection closes or idle timeout fires.
func (s *session) handle(creds map[string]config.Credential) {
	defer s.conn.Close()
	defer s.reg.Deregister(s)
	s.log.Info("connected")

	for {
		// Reset read deadline before every PDU — gives the client idleTimeout
		// to send anything (including enquire_link). Fires a net.Error timeout
		// if the client is truly silent, at which point we close.
		if err := s.conn.SetReadDeadline(time.Now().Add(s.idleTimeout)); err != nil {
			return
		}

		hdr, err := pdu.ReadHeader(s.conn)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				s.log.Info("idle timeout, closing")
				return
			}
			if err != io.EOF {
				s.log.Info("disconnected", "err", err)
			} else {
				s.log.Info("disconnected")
			}
			return
		}

		bodyLen, err := pdu.BodyLen(hdr)
		if err != nil {
			s.log.Warn("invalid PDU", "err", err)
			return
		}

		var body []byte
		if bodyLen > 0 {
			body = make([]byte, bodyLen)
			if _, err := io.ReadFull(s.conn, body); err != nil {
				s.log.Warn("body read error", "err", err)
				return
			}
		}

		switch hdr.CmdID {
		case pdu.CmdBindTransceiver, pdu.CmdBindTransmitter, pdu.CmdBindReceiver:
			if s.bound {
				s.send(hdr.CmdID|0x80000000, pdu.StatusAlrBnd, hdr.Sequence, []byte{0})
				continue
			}
			s.handleBind(hdr.CmdID, hdr.Sequence, body, creds)

		case pdu.CmdSubmitSM:
			s.handleSubmitSM(hdr.Sequence, body)

		case pdu.CmdDeliverSMResp:
			// ESME acknowledged our deliver_sm — no further action needed.

		case pdu.CmdEnquireLink:
			s.send(pdu.CmdEnquireLinkResp, pdu.StatusOK, hdr.Sequence, nil)

		case pdu.CmdUnbind:
			s.send(pdu.CmdUnbindResp, pdu.StatusOK, hdr.Sequence, nil)
			s.log.Info("unbound cleanly")
			return

		default:
			s.log.Debug("unhandled command", "cmd_id", fmt.Sprintf("0x%08X", hdr.CmdID))
			s.send(pdu.CmdGenericNack, pdu.StatusInvCmdID, hdr.Sequence, nil)
		}
	}
}

func decodeShortMessage(msg []byte, dataCoding byte) string {
	switch dataCoding {
	case 0x08:
		return decodeUCS2(msg)
	default:
		if utf8.Valid(msg) {
			return string(msg)
		}
		return string(msg)
	}
}

func decodeUCS2(msg []byte) string {
	if len(msg)%2 != 0 {
		msg = append(msg, 0)
	}
	u16 := make([]uint16, len(msg)/2)
	for i := range u16 {
		u16[i] = uint16(msg[i*2])<<8 | uint16(msg[i*2+1])
	}
	return string(utf16.Decode(u16))
}

func dataCodingName(dc byte) string {
	switch dc {
	case 0x00:
		return "GSM7"
	case 0x01:
		return "ASCII"
	case 0x03:
		return "LATIN1"
	case 0x04:
		return "BINARY"
	case 0x08:
		return "UCS2"
	default:
		return fmt.Sprintf("0x%02X", dc)
	}
}
