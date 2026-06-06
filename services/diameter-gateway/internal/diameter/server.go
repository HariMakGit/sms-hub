package diameter

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/smshub/diameter-gateway/internal/metrics"
	"github.com/smshub/diameter-gateway/internal/model"
)

// Publisher is the interface for publishing MessageEnvelope to Pulsar.
type Publisher interface {
	Publish(ctx context.Context, env model.MessageEnvelope) error
}

// Server is a TCP Diameter server implementing a subset of 3GPP TS 29.338.
type Server struct {
	pub         Publisher
	originHost  string
	originRealm string
	tenantID    string
	wg          sync.WaitGroup
}

func NewServer(pub Publisher, originHost, originRealm, tenantID string) *Server {
	return &Server{
		pub:         pub,
		originHost:  originHost,
		originRealm: originRealm,
		tenantID:    tenantID,
	}
}

// Serve accepts TCP Diameter connections until ctx is cancelled.
func (s *Server) Serve(ctx context.Context, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("diameter: listen %s: %w", addr, err)
	}
	defer ln.Close()

	slog.Info("diameter: listening", "addr", addr)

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
			slog.Warn("diameter: accept error", "err", err)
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
	slog.Info("diameter: peer connected", "remote", remote)
	defer slog.Info("diameter: peer disconnected", "remote", remote)

	hdr := make([]byte, HeaderSize)
	for {
		if err := conn.SetReadDeadline(time.Now().Add(120 * time.Second)); err != nil {
			return
		}
		if _, err := io.ReadFull(conn, hdr); err != nil {
			return
		}

		_, msgLen, flags, cmdCode, appID, hbh, ete := ParseHeader(hdr)
		if msgLen < HeaderSize {
			return
		}
		body := make([]byte, int(msgLen)-HeaderSize)
		if _, err := io.ReadFull(conn, body); err != nil {
			return
		}

		avps := ParseAVPs(body)
		isRequest := flags&FlagRequest != 0

		switch cmdCode {
		case CmdCapabilitiesExchange:
			if isRequest {
				s.sendCEA(conn, hbh, ete)
			}
		case CmdDeviceWatchdog:
			if isRequest {
				s.sendDWA(conn, hbh, ete)
			}
		case CmdDisconnectPeer:
			if isRequest {
				s.sendDPA(conn, hbh, ete)
				return
			}
		case CmdMOForwardSM:
			if isRequest {
				s.handleMOForwardSM(ctx, conn, appID, hbh, ete, avps)
			}
		default:
			if isRequest {
				s.sendError(conn, flags, cmdCode, appID, hbh, ete, ResultCommandUnsupported)
			}
		}
	}
}

func (s *Server) handleMOForwardSM(ctx context.Context, conn net.Conn, _ uint32, hbh, ete uint32, avps []AVP) {
	// Extract User-Name (MSISDN of the originating subscriber).
	var msisdn string
	if a, ok := FindAVP(avps, AVPUserName, 0); ok {
		msisdn = string(a.Data)
	}

	// Extract SC-Address or SM-RP-OA for the destination (SMSC GT).
	var dest string
	if a, ok := FindAVP(avps, AVPSMRPOa, VendorID3GPP); ok && len(a.Data) > 1 {
		// SM-RP-OA: first byte is address type/NPI, rest is digits
		dest = string(a.Data[1:])
	} else if a, ok := FindAVP(avps, AVPSCAddress, VendorID3GPP); ok && len(a.Data) > 1 {
		dest = string(a.Data[1:])
	}

	// Extract SM-RP-UI (TPDU: the actual SMS deliver PDU bytes).
	var tpdu []byte
	var shortMessage string
	if a, ok := FindAVP(avps, AVPSMRPUI, VendorID3GPP); ok {
		tpdu = a.Data
		shortMessage = decodeSMRPUI(tpdu)
	}

	if msisdn == "" {
		msisdn = "unknown"
	}
	if dest == "" {
		dest = s.originRealm
	}

	env := model.MessageEnvelope{
		MessageUUID:     uuid.New().String(),
		TenantID:        s.tenantID,
		SourceAddr:      msisdn,
		DestinationAddr: dest,
		ShortMessage:    shortMessage,
		Encoding:        "GSM7",
		Protocol:        "DIAMETER",
		ReceivedAtMs:    time.Now().UnixMilli(),
		Metadata:        map[string]string{"diam_tpdu_hex": fmt.Sprintf("%x", tpdu)},
	}
	if err := s.pub.Publish(ctx, env); err != nil {
		slog.Error("diameter: publish failed", "err", err)
		metrics.PublishErrorsTotal.Inc()
		s.sendError(conn, 0, CmdMOForwardSM, AppSGd, hbh, ete, ResultUnableToDeliver)
		return
	}
	metrics.InboundTotal.WithLabelValues(s.tenantID, "MO-Forward-SM").Inc()
	s.sendMOForwardSMAnswer(conn, hbh, ete, ResultSuccess)
}

// decodeSMRPUI attempts basic 7-bit GSM text extraction from SM-RP-UI (GSM 03.40 TPDU).
// Returns hex string on failure or binary content.
func decodeSMRPUI(tpdu []byte) string {
	if len(tpdu) < 3 {
		return fmt.Sprintf("[binary:%x]", tpdu)
	}
	// GSM 03.40: byte 0 = MTI (Message Type Indicator)
	// For SMS-DELIVER (MTI bits 1-0 = 00): byte 2 = OA length in semi-octets
	mti := tpdu[0] & 0x03
	if mti != 0x00 { // not SMS-DELIVER
		return fmt.Sprintf("[binary:%x]", tpdu)
	}
	oaLen := int(tpdu[2]) // originating address length in semi-octets
	oaBytes := (oaLen + 1) / 2
	if len(tpdu) < 4+oaBytes+3 {
		return fmt.Sprintf("[binary:%x]", tpdu)
	}
	offset := 3 + oaBytes // past MTI, MR(unused), OA-len, OA-type, OA-value
	// offset+1 = TP-PID, offset+2 = TP-DCS, offset+3..9 = TP-SCTS, offset+10 = TP-UDL
	if len(tpdu) <= offset+10 {
		return fmt.Sprintf("[binary:%x]", tpdu)
	}
	dcs := tpdu[offset+1]
	udl := int(tpdu[offset+10])
	ud := tpdu[offset+11:]
	_ = dcs
	if len(ud) == 0 || udl == 0 {
		return ""
	}
	// Return raw bytes as hex — full 7-bit unpacking is left to the routing-engine.
	return fmt.Sprintf("[gsm7:%x]", ud[:min(len(ud), (udl*7+7)/8)])
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (s *Server) sendCEA(conn net.Conn, hbh, ete uint32) {
	avps := concat(
		BuildAVP(AVPResultCode, AVPFlagMandatory, Uint32AVP(ResultSuccess)),
		BuildAVP(AVPOriginHost, AVPFlagMandatory, []byte(s.originHost)),
		BuildAVP(AVPOriginRealm, AVPFlagMandatory, []byte(s.originRealm)),
		BuildAVP(AVPAuthAppID, AVPFlagMandatory, Uint32AVP(AppSGd)),
	)
	s.send(conn, 0, CmdCapabilitiesExchange, AppBaseProto, hbh, ete, avps)
}

func (s *Server) sendDWA(conn net.Conn, hbh, ete uint32) {
	avps := concat(
		BuildAVP(AVPResultCode, AVPFlagMandatory, Uint32AVP(ResultSuccess)),
		BuildAVP(AVPOriginHost, AVPFlagMandatory, []byte(s.originHost)),
		BuildAVP(AVPOriginRealm, AVPFlagMandatory, []byte(s.originRealm)),
	)
	s.send(conn, 0, CmdDeviceWatchdog, AppBaseProto, hbh, ete, avps)
}

func (s *Server) sendDPA(conn net.Conn, hbh, ete uint32) {
	avps := concat(
		BuildAVP(AVPResultCode, AVPFlagMandatory, Uint32AVP(ResultSuccess)),
		BuildAVP(AVPOriginHost, AVPFlagMandatory, []byte(s.originHost)),
		BuildAVP(AVPOriginRealm, AVPFlagMandatory, []byte(s.originRealm)),
	)
	s.send(conn, 0, CmdDisconnectPeer, AppBaseProto, hbh, ete, avps)
}

func (s *Server) sendMOForwardSMAnswer(conn net.Conn, hbh, ete uint32, resultCode uint32) {
	avps := concat(
		BuildAVP(AVPResultCode, AVPFlagMandatory, Uint32AVP(resultCode)),
		BuildAVP(AVPOriginHost, AVPFlagMandatory, []byte(s.originHost)),
		BuildAVP(AVPOriginRealm, AVPFlagMandatory, []byte(s.originRealm)),
	)
	s.send(conn, 0, CmdMOForwardSM, AppSGd, hbh, ete, avps)
}

func (s *Server) sendError(conn net.Conn, _ uint8, cmdCode, appID, hbh, ete, resultCode uint32) {
	avps := concat(
		BuildAVP(AVPResultCode, AVPFlagMandatory, Uint32AVP(resultCode)),
		BuildAVP(AVPOriginHost, AVPFlagMandatory, []byte(s.originHost)),
		BuildAVP(AVPOriginRealm, AVPFlagMandatory, []byte(s.originRealm)),
	)
	s.send(conn, FlagError, cmdCode, appID, hbh, ete, avps)
}

func (s *Server) send(conn net.Conn, flags uint8, cmdCode, appID, hbh, ete uint32, avpData []byte) {
	totalLen := uint32(HeaderSize + len(avpData))
	hdr := BuildHeader(flags, cmdCode, appID, hbh, ete, totalLen)
	msg := append(hdr, avpData...)
	if _, err := conn.Write(msg); err != nil {
		slog.Warn("diameter: write error", "err", err)
	}
}

func concat(parts ...[]byte) []byte {
	var total int
	for _, p := range parts {
		total += len(p)
	}
	out := make([]byte, 0, total)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}
