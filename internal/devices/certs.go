package devices

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// The broker always speaks TLS. An instance gives it its certificate
// (BUBBLE_MQTT_CERT, BUBBLE_MQTT_KEY); under `just dev` a CA of its own is made
// once in the data folder (mqtt/), with a server certificate for localhost,
// this machine's name and its LAN addresses, and a claimed device is handed
// that CA. The same code path as production: never plain TCP.

// TLS is what the broker serves with, and the CA a device must trust ("" when
// the certificate is a public one the device already trusts).
type TLS struct {
	Config *tls.Config
	CAPEM  string
}

func loadTLS(dataDir string, dev bool) (TLS, error) {
	cert, key := os.Getenv("BUBBLE_MQTT_CERT"), os.Getenv("BUBBLE_MQTT_KEY")
	if cert != "" && key != "" {
		pair, err := tls.LoadX509KeyPair(cert, key)
		if err != nil {
			return TLS{}, err
		}
		ca := ""
		if p := os.Getenv("BUBBLE_MQTT_CA"); p != "" {
			b, err := os.ReadFile(p)
			if err != nil {
				return TLS{}, err
			}
			ca = string(b)
		}
		return TLS{Config: &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}, CAPEM: ca}, nil
	}
	if !dev {
		return TLS{}, errors.New("BUBBLE_MQTT_CERT and BUBBLE_MQTT_KEY are needed to serve MQTT")
	}
	return devTLS(filepath.Join(dataDir, "mqtt"))
}

// devTLS makes (once) and loads the development CA and server certificate.
func devTLS(dir string) (TLS, error) {
	caCert, caKey := filepath.Join(dir, "ca.pem"), filepath.Join(dir, "ca.key")
	srvCert, srvKey := filepath.Join(dir, "server.pem"), filepath.Join(dir, "server.key")
	if _, err := os.Stat(srvCert); err != nil {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return TLS{}, err
		}
		if err := makeDevCerts(caCert, caKey, srvCert, srvKey); err != nil {
			return TLS{}, err
		}
	}
	pair, err := tls.LoadX509KeyPair(srvCert, srvKey)
	if err != nil {
		return TLS{}, err
	}
	ca, err := os.ReadFile(caCert)
	if err != nil {
		return TLS{}, err
	}
	return TLS{Config: &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}, CAPEM: string(ca)}, nil
}

func makeDevCerts(caCertPath, caKeyPath, srvCertPath, srvKeyPath string) error {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	now := time.Now()
	ca := &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: "Bubble Work dev CA"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(10, 0, 0),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	srvKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	srv := &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: "bubble-work dev mqtt"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(2, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames: []string{"localhost", host}, IPAddresses: append([]net.IP{net.ParseIP("127.0.0.1")}, lanIPs()...),
	}
	srvDER, err := x509.CreateCertificate(rand.Reader, srv, ca, &srvKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	for _, f := range []struct {
		path, kind string
		der        []byte
		mode       os.FileMode
	}{
		{caCertPath, "CERTIFICATE", caDER, 0o644},
		{srvCertPath, "CERTIFICATE", srvDER, 0o644},
		{caKeyPath, "EC PRIVATE KEY", mustEC(caKey), 0o600},
		{srvKeyPath, "EC PRIVATE KEY", mustEC(srvKey), 0o600},
	} {
		if err := os.WriteFile(f.path, pem.EncodeToMemory(&pem.Block{Type: f.kind, Bytes: f.der}), f.mode); err != nil {
			return err
		}
	}
	return nil
}

func mustEC(k *ecdsa.PrivateKey) []byte {
	b, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		panic(fmt.Sprintf("devices: %v", err))
	}
	return b
}

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	return n
}

// lanIPs is this machine's non-loopback IPv4 addresses: where a device on the
// same network reaches the dev broker.
func lanIPs() []net.IP {
	out := []net.IP{}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil && !n.IP.IsLinkLocalUnicast() {
			out = append(out, n.IP.To4())
		}
	}
	return out
}
