package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// SMPP v3.4 command IDs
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

	statusOK       uint32 = 0x00000000
	statusInvPaswd uint32 = 0x0000000E

	smscDeliveryReceipt byte = 0x04
)

// simConfig holds runtime-tunable parameters.
type simConfig struct {
	systemID       string
	password       string
	dlrDelayMs     int64
	dlrSuccessRate float64
}

var (
	totalSubmitted int64
	totalDelivered int64
	totalFailed    int64
	msgCounter     int64

	cfgMu   sync.RWMutex
	current simConfig
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func loadConfig() simConfig {
	dlrDelay, _ := strconv.ParseInt(envOr("DLR_DELAY_MS", "1000"), 10, 64)
	dlrRate, _ := strconv.ParseFloat(envOr("DLR_SUCCESS_RATE", "0.95"), 64)
	return simConfig{
		systemID:       envOr("SMPP_SYSTEM_ID", "simulator"),
		password:       envOr("SMPP_PASSWORD", "password"),
		dlrDelayMs:     dlrDelay,
		dlrSuccessRate: dlrRate,
	}
}

// pduHeader represents the 16-byte SMPP PDU header.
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

// session represents one connected ESME client.
type session struct {
	conn   net.Conn
	mu     sync.Mutex
	seqNum uint32
	bound  bool
}

func (s *session) send(cmdID, status, sequence uint32, body []byte) {
	pdu := encodePDU(cmdID, status, sequence, body)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.conn.Write(pdu); err != nil {
		log.Printf("[%s] write error: %v", s.conn.RemoteAddr(), err)
	}
}

func (s *session) nextSeq() uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seqNum++
	return s.seqNum
}

func handleBind(s *session, cmdID, sequence uint32, body []byte) {
	r := bytes.NewReader(body)
	sysID := readCString(r)
	pwd := readCString(r)

	cfgMu.RLock()
	c := current
	cfgMu.RUnlock()

	respCmdID := cmdID | 0x80000000 // set MSB for response

	if sysID != c.systemID || pwd != c.password {
		log.Printf("[%s] bind rejected system_id=%q", s.conn.RemoteAddr(), sysID)
		s.send(respCmdID, statusInvPaswd, sequence, []byte{0})
		return
	}

	s.bound = true
	log.Printf("[%s] bound system_id=%q", s.conn.RemoteAddr(), sysID)

	var resp []byte
	resp = appendCStr(resp, c.systemID)
	s.send(respCmdID, statusOK, sequence, resp)
}

type submitInfo struct {
	sourceAddr string
	destAddr   string
}

func parseSubmitSM(body []byte) submitInfo {
	r := bytes.NewReader(body)
	readCString(r) // service_type
	r.ReadByte()   // source_addr_ton
	r.ReadByte()   // source_addr_npi
	src := readCString(r)
	r.ReadByte() // dest_addr_ton
	r.ReadByte() // dest_addr_npi
	dst := readCString(r)
	return submitInfo{sourceAddr: src, destAddr: dst}
}

func handleSubmitSM(s *session, sequence uint32, body []byte) {
	atomic.AddInt64(&totalSubmitted, 1)
	info := parseSubmitSM(body)
	msgID := fmt.Sprintf("SIM%010d", atomic.AddInt64(&msgCounter, 1))

	log.Printf("[%s] submit_sm src=%s dst=%s msgID=%s", s.conn.RemoteAddr(), info.sourceAddr, info.destAddr, msgID)

	var resp []byte
	resp = appendCStr(resp, msgID)
	s.send(cmdSubmitSMResp, statusOK, sequence, resp)

	cfgMu.RLock()
	c := current
	cfgMu.RUnlock()

	go func() {
		time.Sleep(time.Duration(c.dlrDelayMs) * time.Millisecond)
		success := rand.Float64() < c.dlrSuccessRate
		if success {
			atomic.AddInt64(&totalDelivered, 1)
		} else {
			atomic.AddInt64(&totalFailed, 1)
		}
		sendDLR(s, msgID, info, success)
	}()
}

func sendDLR(s *session, msgID string, info submitInfo, success bool) {
	stat := "DELIVRD"
	if !success {
		stat = "UNDELIV"
	}
	now := time.Now().Format("0601021504") // YYMMDDHHmm
	receipt := fmt.Sprintf(
		"id:%s sub:001 dlvrd:001 submit date:%s done date:%s stat:%s err:000 text:",
		msgID, now, now, stat,
	)

	var body []byte
	body = appendCStr(body, "")             // service_type
	body = append(body, 0x01)               // source_addr_ton
	body = append(body, 0x01)               // source_addr_npi
	body = appendCStr(body, info.destAddr)  // DLR source = original destination
	body = append(body, 0x01)               // dest_addr_ton
	body = append(body, 0x01)               // dest_addr_npi
	body = appendCStr(body, info.sourceAddr) // DLR dest = original source
	body = append(body, smscDeliveryReceipt) // esm_class = SMSC delivery receipt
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

	s.send(cmdDeliverSM, statusOK, s.nextSeq(), body)
	log.Printf("[%s] deliver_sm DLR msgID=%s stat=%s", s.conn.RemoteAddr(), msgID, stat)
}

func handleConnection(conn net.Conn) {
	defer conn.Close()
	s := &session{conn: conn}
	remote := conn.RemoteAddr()
	log.Printf("[%s] connected", remote)

	for {
		hdr, err := readHeader(conn)
		if err != nil {
			log.Printf("[%s] disconnected: %v", remote, err)
			return
		}

		bodyLen := int(hdr.length) - 16
		var body []byte
		if bodyLen > 0 {
			body = make([]byte, bodyLen)
			if _, err := io.ReadFull(conn, body); err != nil {
				log.Printf("[%s] body read error: %v", remote, err)
				return
			}
		}

		switch hdr.cmdID {
		case cmdBindTransceiver, cmdBindTransmitter, cmdBindReceiver:
			handleBind(s, hdr.cmdID, hdr.sequence, body)

		case cmdSubmitSM:
			if !s.bound {
				s.send(cmdSubmitSMResp, 0x0000000D, hdr.sequence, []byte{0})
				continue
			}
			handleSubmitSM(s, hdr.sequence, body)

		case cmdEnquireLink:
			s.send(cmdEnquireLinkResp, statusOK, hdr.sequence, nil)

		case cmdDeliverSMResp:
			// ESME acked our DLR; nothing to do

		case cmdUnbind:
			s.send(cmdUnbindResp, statusOK, hdr.sequence, nil)
			log.Printf("[%s] unbound", remote)
			return

		default:
			log.Printf("[%s] unhandled cmd 0x%08X", remote, hdr.cmdID)
		}
	}
}

func startHTTP(addr string) {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]int64{
			"submitted": atomic.LoadInt64(&totalSubmitted),
			"delivered": atomic.LoadInt64(&totalDelivered),
			"failed":    atomic.LoadInt64(&totalFailed),
		})
	})

	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		atomic.StoreInt64(&totalSubmitted, 0)
		atomic.StoreInt64(&totalDelivered, 0)
		atomic.StoreInt64(&totalFailed, 0)
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /config", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			DLRDelayMs     *int64   `json:"dlr_delay_ms"`
			DLRSuccessRate *float64 `json:"dlr_success_rate"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		cfgMu.Lock()
		if req.DLRDelayMs != nil {
			current.dlrDelayMs = *req.DLRDelayMs
		}
		if req.DLRSuccessRate != nil {
			current.dlrSuccessRate = *req.DLRSuccessRate
		}
		cfgMu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	log.Printf("HTTP control API on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("HTTP server: %v", err)
	}
}

func main() {
	c := loadConfig()
	cfgMu.Lock()
	current = c
	cfgMu.Unlock()

	go startHTTP(":" + envOr("HTTP_PORT", "8080"))

	smppAddr := ":" + envOr("SMPP_PORT", "2775")
	ln, err := net.Listen("tcp", smppAddr)
	if err != nil {
		log.Fatalf("listen %s: %v", smppAddr, err)
	}
	log.Printf("carrier-simulator SMPP on %s  system_id=%s  dlr_delay=%dms  dlr_rate=%.0f%%",
		smppAddr, c.systemID, c.dlrDelayMs, c.dlrSuccessRate*100)

	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Printf("accept: %v", err)
			continue
		}
		go handleConnection(conn)
	}
}
