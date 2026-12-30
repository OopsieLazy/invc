package cli

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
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

// ensureSelfSignedCert generates a local TLS certificate for a LAN/phone bind
// when the operator did not pass --cert/--key. No external CA or asset is needed:
// Go's stdlib makes a P-256 certificate valid for localhost, the hostname and all
// current private/Tailscale interface addresses, stored under DataDir with the
// private key mode 0600. Phones click through once (or use Tailscale/real cert).
func ensureSelfSignedCert(dataDir string) (certPath, keyPath string, err error) {
	if dataDir == "" {
		return "", "", errors.New("self-signed TLS needs a data directory")
	}
	certPath = filepath.Join(dataDir, "tls-selfsigned.crt")
	keyPath = filepath.Join(dataDir, "tls-selfsigned.key")
	if ok, _ := certStillValid(certPath, keyPath); ok {
		return certPath, keyPath, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", "", err
	}
	host, _ := os.Hostname()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "INVC self-signed", Organization: []string{"INVC"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(1, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	if host != "" {
		tmpl.DNSNames = append(tmpl.DNSNames, host)
	}
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, _ := iface.Addrs()
			for _, a := range addrs {
				var ip net.IP
				switch v := a.(type) {
				case *net.IPNet:
					ip = v.IP
				case *net.IPAddr:
					ip = v.IP
				}
				if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
					continue
				}
				if ip4 := ip.To4(); ip4 != nil {
					tmpl.IPAddresses = append(tmpl.IPAddresses, ip4)
				} else {
					tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
				}
			}
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return "", "", err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return "", "", err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return "", "", err
	}
	tmpKey := keyPath + ".tmp"
	if err := os.WriteFile(tmpKey, keyPEM, 0o600); err != nil {
		return "", "", err
	}
	if err := os.Rename(tmpKey, keyPath); err != nil {
		_ = os.Remove(tmpKey)
		return "", "", err
	}
	tmpCert := certPath + ".tmp"
	if err := os.WriteFile(tmpCert, certPEM, 0o644); err != nil {
		return "", "", err
	}
	if err := os.Rename(tmpCert, certPath); err != nil {
		_ = os.Remove(tmpCert)
		return "", "", err
	}
	return certPath, keyPath, nil
}

func certStillValid(certPath, keyPath string) (bool, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return false, err
	}
	if _, err := os.Stat(keyPath); err != nil {
		return false, err
	}
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return false, errors.New("bad certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return false, err
	}
	if time.Now().After(cert.NotAfter.Add(-7 * 24 * time.Hour)) {
		return false, fmt.Errorf("certificate expires soon")
	}
	return true, nil
}
