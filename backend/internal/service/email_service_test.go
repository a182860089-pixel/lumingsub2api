package service

import (
	"bufio"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSMTPConnectionWithConfigRejectsIMAPHost(t *testing.T) {
	svc := &EmailService{}

	err := svc.TestSMTPConnectionWithConfig(&SMTPConfig{
		Host:   "imap.qq.com",
		Port:   993,
		UseTLS: false,
	})

	require.Error(t, err)
	require.Contains(t, err.Error(), "looks like an IMAP/POP server")
	require.Contains(t, err.Error(), "smtp.qq.com:465")
}

func TestSMTPConnectionWithConfigSupportsSTARTTLS(t *testing.T) {
	withTestSMTPTLSConfig(t)
	server := newSMTPTestServer(t, false)
	defer server.Close()

	svc := &EmailService{}
	err := svc.TestSMTPConnectionWithConfig(&SMTPConfig{
		Host:     "127.0.0.1",
		Port:     server.Port(),
		Username: "user@example.com",
		Password: "app-password",
		UseTLS:   true,
	})

	require.NoError(t, err)
	require.True(t, server.SawSTARTTLS())
	require.True(t, server.SawAUTH())
}

func TestSendEmailWithConfigSupportsSTARTTLS(t *testing.T) {
	withTestSMTPTLSConfig(t)
	server := newSMTPTestServer(t, false)
	defer server.Close()

	svc := &EmailService{}
	err := svc.SendEmailWithConfig(&SMTPConfig{
		Host:     "127.0.0.1",
		Port:     server.Port(),
		Username: "user@example.com",
		Password: "app-password",
		From:     "sender@example.com",
		FromName: "Sub2API",
		UseTLS:   true,
	}, "receiver@example.com", "SMTP test", "<p>hello</p>")

	require.NoError(t, err)
	require.True(t, server.SawMAIL())
	require.True(t, server.SawRCPT())
	require.True(t, server.SawDATA())
}

func withTestSMTPTLSConfig(t *testing.T) {
	t.Helper()
	original := smtpTLSConfigFactory
	smtpTLSConfigFactory = func(host string) *tls.Config {
		cfg := original(host)
		cfg.InsecureSkipVerify = true
		return cfg
	}
	t.Cleanup(func() {
		smtpTLSConfigFactory = original
	})
}

type smtpTestServer struct {
	listener    net.Listener
	tlsConfig   *tls.Config
	startTLS    bool
	mu          sync.Mutex
	sawStartTLS bool
	sawAuth     bool
	sawMail     bool
	sawRcpt     bool
	sawData     bool
}

func newSMTPTestServer(t *testing.T, implicitTLS bool) *smtpTestServer {
	t.Helper()

	cert := newSelfSignedCert(t)
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := &smtpTestServer{
		tlsConfig: tlsConfig,
		startTLS:  !implicitTLS,
	}

	if implicitTLS {
		server.listener = tls.NewListener(ln, tlsConfig)
	} else {
		server.listener = ln
	}

	go server.serve(t)
	return server
}

func (s *smtpTestServer) Port() int {
	return s.listener.Addr().(*net.TCPAddr).Port
}

func (s *smtpTestServer) Close() {
	_ = s.listener.Close()
}

func (s *smtpTestServer) SawSTARTTLS() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sawStartTLS
}

func (s *smtpTestServer) SawAUTH() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sawAuth
}

func (s *smtpTestServer) SawMAIL() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sawMail
}

func (s *smtpTestServer) SawRCPT() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sawRcpt
}

func (s *smtpTestServer) SawDATA() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sawData
}

func (s *smtpTestServer) serve(t *testing.T) {
	t.Helper()

	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.handleConn(t, conn)
	}
}

func (s *smtpTestServer) handleConn(t *testing.T, conn net.Conn) {
	t.Helper()
	defer func() { _ = conn.Close() }()

	if err := conn.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Errorf("set deadline: %v", err)
		return
	}

	reader := bufio.NewReader(conn)
	writeLine(t, conn, "220 localhost ESMTP test")
	tlsActive := !s.startTLS

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}

		cmd := strings.TrimSpace(line)
		upper := strings.ToUpper(cmd)

		switch {
		case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
			if s.startTLS && !tlsActive {
				writeRaw(t, conn, "250-localhost\r\n250-STARTTLS\r\n250 AUTH PLAIN\r\n")
			} else {
				writeRaw(t, conn, "250-localhost\r\n250 AUTH PLAIN\r\n")
			}
		case upper == "STARTTLS":
			s.mu.Lock()
			s.sawStartTLS = true
			s.mu.Unlock()
			writeLine(t, conn, "220 Ready to start TLS")
			tlsConn := tls.Server(conn, s.tlsConfig)
			if err := tlsConn.Handshake(); err != nil {
				t.Errorf("tls handshake: %v", err)
				return
			}
			if err := tlsConn.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
				t.Errorf("set tls deadline: %v", err)
				return
			}
			conn = tlsConn
			reader = bufio.NewReader(conn)
			tlsActive = true
		case strings.HasPrefix(upper, "AUTH PLAIN"):
			s.mu.Lock()
			s.sawAuth = true
			s.mu.Unlock()
			writeLine(t, conn, "235 2.7.0 Authentication successful")
		case strings.HasPrefix(upper, "MAIL FROM:"):
			s.mu.Lock()
			s.sawMail = true
			s.mu.Unlock()
			writeLine(t, conn, "250 2.1.0 OK")
		case strings.HasPrefix(upper, "RCPT TO:"):
			s.mu.Lock()
			s.sawRcpt = true
			s.mu.Unlock()
			writeLine(t, conn, "250 2.1.5 OK")
		case upper == "DATA":
			s.mu.Lock()
			s.sawData = true
			s.mu.Unlock()
			writeLine(t, conn, "354 End data with <CR><LF>.<CR><LF>")
			for {
				dataLine, err := reader.ReadString('\n')
				if err != nil {
					return
				}
				if dataLine == ".\r\n" {
					break
				}
			}
			writeLine(t, conn, "250 2.0.0 Queued")
		case upper == "QUIT":
			writeLine(t, conn, "221 2.0.0 Bye")
			return
		default:
			writeLine(t, conn, "250 OK")
		}
	}
}

func writeLine(t *testing.T, conn net.Conn, line string) {
	t.Helper()
	writeRaw(t, conn, line+"\r\n")
}

func writeRaw(t *testing.T, conn net.Conn, text string) {
	t.Helper()
	if _, err := conn.Write([]byte(text)); err != nil {
		t.Errorf("write smtp response: %v", err)
	}
}

func newSelfSignedCert(t *testing.T) tls.Certificate {
	t.Helper()

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName: "127.0.0.1",
		},
		NotBefore:   time.Now().Add(-time.Hour),
		NotAfter:    time.Now().Add(time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &priv.PublicKey, priv)
	require.NoError(t, err)

	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
		Leaf:        template,
	}
}

func (s *smtpTestServer) String() string {
	return fmt.Sprintf("smtpTestServer(%s)", s.listener.Addr().String())
}
