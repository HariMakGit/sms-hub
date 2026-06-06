package m3ua

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/smshub/ss7-gateway/internal/metrics"
	"github.com/smshub/ss7-gateway/internal/model"
)

// Publisher is the interface for publishing MessageEnvelope to Pulsar.
type Publisher interface {
	Publish(ctx context.Context, env model.MessageEnvelope) error
}

// Server is a TCP M3UA server for receiving SS7 signalling from carrier nodes.
// Production deployments replace TCP with SCTP using CGO/libosmo-sigtran.
type Server struct {
	pub      Publisher
	pointCode string
	tenantID  string
	wg        sync.WaitGroup
}

func NewServer(pub Publisher, pointCode, tenantID string) *Server {
	return &Server{pub: pub, pointCode: pointCode, tenantID: tenantID}
}

// Serve accepts TCP M3UA connections until ctx is cancelled.
func (s *Server) Serve(ctx context.Context, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("m3ua: listen %s: %w", addr, err)
	}
	defer ln.Close()

	slog.Info("m3ua: listening (TCP mode)", "addr", addr)

	go func() {
		<-ctx.Done()
		ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			slog.Warn("m3ua: accept error", "err", err)
			continue
		}
		metrics.PeerConnectionsTotal.Inc()
		s.wg.Add(1)
		go func(c net.Conn) {
			defer func() {
				c.Close()
				metrics.PeerConnectionsTotal.Dec()
				s.wg.Done()
			}()
			s.handleConn(ctx, c)
		}(conn)
	}

	s.wg.Wait()
	return nil
}

func (s *Server) handleConn(ctx context.Context, conn net.Conn) {
	remote := conn.RemoteAddr().String()
	slog.Info("m3ua: peer connected", "remote", remote)
	defer slog.Info("m3ua: peer disconnected", "remote", remote)

	hdr := make([]byte, HeaderSize)
	for {
		if err := conn.SetReadDeadline(time.Now().Add(120 * time.Second)); err != nil {
			return
		}
		if _, err := io.ReadFull(conn, hdr); err != nil {
			return
		}

		h := ParseHeader(hdr)
		if h.MsgLength < HeaderSize {
			return
		}
		body := make([]byte, int(h.MsgLength)-HeaderSize)
		if len(body) > 0 {
			if _, err := io.ReadFull(conn, body); err != nil {
				return
			}
		}

		s.handleMessage(ctx, conn, h, body)
	}
}

func (s *Server) handleMessage(ctx context.Context, conn net.Conn, h Header, body []byte) {
	switch h.MsgClass {
	case ClassASPSM:
		switch h.MsgType {
		case TypeASPUp:
			s.send(conn, ClassASPSM, TypeASPUpAck, nil)
			slog.Info("m3ua: ASP-UP received, sent ASP-UP-ACK")
		case TypeASPDown:
			s.send(conn, ClassASPSM, TypeASPDownAck, nil)
		case TypeBeat:
			s.send(conn, ClassASPSM, TypeBeatAck, body) // echo heartbeat info
		}
	case ClassASPTM:
		switch h.MsgType {
		case TypeASPActive:
			s.send(conn, ClassASPTM, TypeASPActiveAck, nil)
			slog.Info("m3ua: ASP-ACTIVE received, sent ASP-ACTIVE-ACK")
		case TypeASPInactive:
			s.send(conn, ClassASPTM, TypeASPInactiveAck, nil)
		}
	case ClassTransfer:
		if h.MsgType == TypeData {
			params := ParseParams(body)
			if pd, ok := FindParam(params, TagProtocolData); ok {
				s.handleProtocolData(ctx, pd.Value)
			}
		}
	}
}

// handleProtocolData processes the SS7 Protocol Data payload.
// Extracts SCCP addressing and SMS content (simplified MAP extraction).
func (s *Server) handleProtocolData(ctx context.Context, pdBytes []byte) {
	pd, ok := ParseProtocolData(pdBytes)
	if !ok {
		return
	}

	// Only process SCCP (SI=3).
	if pd.SI != 3 {
		return
	}

	src, dst, smsText, metadata := extractSCCP(pd)
	if src == "" {
		src = fmt.Sprintf("PC:%d", pd.OPC)
	}
	if dst == "" {
		dst = s.pointCode
	}

	metadata["opc"] = fmt.Sprintf("%d", pd.OPC)
	metadata["dpc"] = fmt.Sprintf("%d", pd.DPC)
	metadata["si"] = fmt.Sprintf("%d", pd.SI)

	env := model.MessageEnvelope{
		MessageUUID:     uuid.New().String(),
		TenantID:        s.tenantID,
		SourceAddr:      src,
		DestinationAddr: dst,
		ShortMessage:    smsText,
		Encoding:        "GSM7",
		Protocol:        "SS7",
		ReceivedAtMs:    time.Now().UnixMilli(),
		Metadata:        metadata,
	}
	if err := s.pub.Publish(ctx, env); err != nil {
		slog.Error("m3ua: publish failed", "err", err)
		metrics.PublishErrorsTotal.Inc()
		return
	}
	metrics.InboundTotal.WithLabelValues(s.tenantID, "MO-ForwardSM").Inc()
}

// extractSCCP parses a SCCP UDT message to extract calling/called party GT
// and SMS text from the MAP payload. Returns best-effort values.
func extractSCCP(pd ProtocolData) (src, dst, smsText string, metadata map[string]string) {
	metadata = make(map[string]string)
	data := pd.UserData
	if len(data) < 5 {
		metadata["sccp_raw"] = fmt.Sprintf("%x", data)
		return
	}

	msgType := data[0]
	metadata["sccp_type"] = fmt.Sprintf("0x%02x", msgType)

	// Handle SCCP UDT (0x09) — most common for MAP SMS.
	if msgType != 0x09 {
		metadata["sccp_raw"] = fmt.Sprintf("%x", data)
		return
	}

	// UDT: protocol class (1), pointer to CdPA (1), pointer to CgPA (1), pointer to data (1)
	if len(data) < 4 {
		return
	}
	// Pointers are relative offsets from the pointer field position.
	p1 := int(data[2]) + 2 // called party offset
	p2 := int(data[3]) + 3 // calling party offset
	p3 := int(data[4]) + 4 // data offset (if enough bytes)

	dst = extractGT(data, p1)
	src = extractGT(data, p2)
	metadata["sccp_dst_gt"] = dst
	metadata["sccp_src_gt"] = src

	// Extract MAP payload (TCAP wrapper around MAP ForwardSM).
	if p3 < len(data) {
		mapPayload := data[p3:]
		smsText, metadata["map_op"] = extractMAPSMS(mapPayload)
	}
	return
}

// extractGT extracts a Global Title string from a SCCP address field.
func extractGT(data []byte, offset int) string {
	if offset >= len(data) {
		return ""
	}
	addrLen := int(data[offset])
	if addrLen == 0 || offset+1+addrLen > len(data) {
		return ""
	}
	addrData := data[offset+1 : offset+1+addrLen]
	if len(addrData) < 2 {
		return ""
	}
	// Address indicator bits: GT format in bits 6-4
	ai := addrData[0]
	hasGT := (ai & 0x3C) != 0
	if !hasGT {
		return ""
	}
	// Decode BCD-encoded GT digits.
	gtBytes := addrData[2:]
	var sb strings.Builder
	for _, b := range gtBytes {
		lo := b & 0x0F
		hi := (b >> 4) & 0x0F
		if lo < 10 {
			sb.WriteByte('0' + lo)
		}
		if hi < 10 {
			sb.WriteByte('0' + hi)
		}
	}
	return sb.String()
}

// extractMAPSMS attempts to extract SMS text from a TCAP+MAP payload.
// Returns the text and MAP operation code as a string.
func extractMAPSMS(payload []byte) (text, opCode string) {
	if len(payload) < 4 {
		return fmt.Sprintf("[raw:%x]", payload), ""
	}
	// TCAP begin: tag=0x62, followed by component portion.
	// Very simplified: find MAP operation code and user data.
	// Full TCAP/MAP ASN.1 BER decoding is beyond scope for local dev.
	// We scan for MAP operation codes for MO-ForwardSM (46) or MT-ForwardSM (44).
	for i := 0; i < len(payload)-2; i++ {
		if payload[i] == 0x02 && payload[i+1] == 0x01 { // INTEGER, length 1
			op := int(payload[i+2])
			opCode = fmt.Sprintf("%d", op)
			if (op == 46 || op == 44) && i+3 < len(payload) {
				// Find the SM-RP-UI octet string in remaining bytes.
				rest := payload[i+3:]
				text = fmt.Sprintf("[map_op%d:%x]", op, rest[:min(len(rest), 32)])
			}
			break
		}
	}
	if text == "" {
		text = fmt.Sprintf("[map:%x]", payload[:min(len(payload), 32)])
	}
	return
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (s *Server) send(conn net.Conn, class, msgType uint8, params []byte) {
	totalLen := uint32(HeaderSize + len(params))
	hdr := BuildHeader(class, msgType, totalLen)
	msg := append(hdr, params...)
	if _, err := conn.Write(msg); err != nil {
		slog.Warn("m3ua: write error", "err", err)
	}
}

// ParsePointCode parses a dotted-decimal SS7 point code (e.g. "1.1.1") to uint32.
func ParsePointCode(s string) uint32 {
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return 0
	}
	var v [3]uint8
	for i, p := range parts {
		for _, c := range p {
			if c >= '0' && c <= '9' {
				v[i] = v[i]*10 + uint8(c-'0')
			}
		}
	}
	// ITU 14-bit point code: 3-8-3 encoding.
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(v[0])<<11|uint32(v[1])<<3|uint32(v[2]))
	return binary.BigEndian.Uint32(b)
}
