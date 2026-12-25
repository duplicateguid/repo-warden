package tls

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// lookMkcertFn is the function used to locate the mkcert binary.
// Replaceable in tests to force the Go crypto fallback path.
var lookMkcertFn = exec.LookPath

// CertPaths holds the file paths for generated certificates.
type CertPaths struct {
	CACert     string
	CAKey      string
	ServerCert string
	ServerKey  string
}

// EnsureCerts generates TLS certificates if they do not exist or need renewal.
// It prefers mkcert if available, falling back to pure Go crypto.
func EnsureCerts(certDir string) (*CertPaths, error) {
	if err := os.MkdirAll(certDir, 0o755); err != nil {
		return nil, err
	}

	paths := &CertPaths{
		CACert:     filepath.Join(certDir, "ca.pem"),
		CAKey:      filepath.Join(certDir, "ca-key.pem"),
		ServerCert: filepath.Join(certDir, "server.pem"),
		ServerKey:  filepath.Join(certDir, "server-key.pem"),
	}

	if certsExist(paths) && !needsRenewal(paths.ServerCert) {
		return paths, nil
	}

	if mkcertPath, err := lookMkcertFn(mkcertBinary); err == nil {
		return paths, generateWithMkcert(mkcertPath, paths, certDir)
	}

	return paths, generateWithGoCrypto(paths)
}

func certsExist(p *CertPaths) bool {
	for _, f := range []string{p.CACert, p.CAKey, p.ServerCert, p.ServerKey} {
		if pathIsMissing(f) {
			return false
		}
	}
	return true
}

// needsRenewal returns true if the certificate at certPath expires within 30 days.
func needsRenewal(certPath string) bool {
	data, err := os.ReadFile(certPath)
	if err != nil {
		return true
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return true
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return true
	}
	return time.Until(cert.NotAfter) < 30*24*time.Hour
}

func generateWithMkcert(mkcertPath string, paths *CertPaths, certDir string) error {
	caRoot := certDir

	// Generate the server cert. mkcert auto-creates the CAROOT CA if it does
	// not exist yet. Trust-store installation is handled separately by
	// InstallCATrust at install time (it requires privileges and a TTY), so
	// we deliberately do NOT run `mkcert -install` here — this path also runs
	// from the unprivileged daemon, which must never prompt for sudo.
	cmd := exec.Command(mkcertPath,
		"-cert-file", paths.ServerCert,
		"-key-file", paths.ServerKey,
		localhostDNS, "127.0.0.1", "::1", "arcanum",
	)
	cmd.Env = append(os.Environ(), "CAROOT="+caRoot)
	if err := cmd.Run(); err != nil {
		return err
	}

	// Copy mkcert's CA cert/key to our paths
	mkcertCA := filepath.Join(caRoot, "rootCA.pem")
	mkcertCAKey := filepath.Join(caRoot, "rootCA-key.pem")
	return copyCAFiles(mkcertCA, mkcertCAKey, paths)
}

func copyCAFiles(srcCert, srcKey string, paths *CertPaths) error {
	if srcCert != paths.CACert {
		data, err := os.ReadFile(srcCert)
		if err != nil {
			return err
		}
		if err := os.WriteFile(paths.CACert, data, 0o644); err != nil {
			return err
		}
	}
	if srcKey != paths.CAKey {
		data, err := os.ReadFile(srcKey)
		if err != nil {
			return err
		}
		if err := os.WriteFile(paths.CAKey, data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func generateWithGoCrypto(paths *CertPaths) error {
	caKey, caCert, err := generateCA(paths)
	if err != nil {
		return err
	}
	return generateServerCert(paths, caKey, caCert)
}

func generateCA(paths *CertPaths) (*ecdsa.PrivateKey, *x509.Certificate, error) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}

	template := &x509.Certificate{
		SerialNumber: newSerial(),
		Subject: pkix.Name{
			Organization: []string{"Arcanum Dev CA"},
			CommonName:   "Arcanum Development CA",
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, nil, err
	}

	if err := writePEM(paths.CACert, "CERTIFICATE", certDER, 0o644); err != nil {
		return nil, nil, err
	}

	keyDER, err := x509.MarshalECPrivateKey(caKey)
	if err != nil {
		return nil, nil, err
	}
	if err := writePEM(paths.CAKey, "EC PRIVATE KEY", keyDER, 0o600); err != nil {
		return nil, nil, err
	}

	caCert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, nil, err
	}

	return caKey, caCert, nil
}

func generateServerCert(paths *CertPaths, caKey *ecdsa.PrivateKey, caCert *x509.Certificate) error {
	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}

	hostname, _ := os.Hostname()
	sans := []string{localhostDNS, "arcanum"}
	if hostname != "" {
		sans = append(sans, hostname)
	}

	template := &x509.Certificate{
		SerialNumber: newSerial(),
		Subject: pkix.Name{
			Organization: []string{"Arcanum"},
			CommonName:   localhostDNS,
		},
		DNSNames:    sans,
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		NotBefore:   time.Now(),
		NotAfter:    time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, caCert, &serverKey.PublicKey, caKey)
	if err != nil {
		return err
	}

	if err := writePEM(paths.ServerCert, "CERTIFICATE", certDER, 0o644); err != nil {
		return err
	}

	keyDER, err := x509.MarshalECPrivateKey(serverKey)
	if err != nil {
		return err
	}
	return writePEM(paths.ServerKey, "EC PRIVATE KEY", keyDER, 0o600)
}

func writePEM(path, blockType string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer f.Close()
	return pem.Encode(f, &pem.Block{Type: blockType, Bytes: data})
}

func newSerial() *big.Int {
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	return serial
}
