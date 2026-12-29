package tls

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"udit.ca/arcanum/internal/platform"
	"udit.ca/arcanum/internal/testenv"
)

func TestMain(m *testing.M) {
	// Force the Go crypto path in tests. Each mkcert invocation runs
	// update-ca-certificates (~4s), making the suite extremely slow.
	lookMkcertFn = func(string) (string, error) {
		return "", exec.ErrNotFound
	}
	// Linux is the default platform wherever the tests run; useDarwin overrides it.
	capabilitiesFn = func() platform.Capabilities { return platform.For(platform.Linux) }
	// Under WSL, trust installation would otherwise run the real certutil.exe.
	isWSLFn = func() bool { return false }
	testenv.Run(m)
}

func TestEnsureCerts_GeneratesFiles(t *testing.T) {
	dir := t.TempDir()
	paths, err := EnsureCerts(dir)
	if err != nil {
		t.Fatalf("EnsureCerts() error: %v", err)
	}

	for _, f := range []string{paths.CACert, paths.CAKey, paths.ServerCert, paths.ServerKey} {
		if pathIsMissing(f) {
			t.Errorf("expected file %s to exist", f)
		}
	}
}

func TestEnsureCerts_KeyPermissions(t *testing.T) {
	dir := t.TempDir()
	paths, err := EnsureCerts(dir)
	if err != nil {
		t.Fatalf("EnsureCerts() error: %v", err)
	}

	for _, keyFile := range []string{paths.CAKey, paths.ServerKey} {
		info, err := os.Stat(keyFile)
		if err != nil {
			t.Fatalf("stat %s: %v", keyFile, err)
		}
		perm := info.Mode().Perm()
		if perm != 0o600 {
			t.Errorf("%s permissions = %o, want 0600", keyFile, perm)
		}
	}
}

func TestEnsureCerts_ValidCerts(t *testing.T) {
	dir := t.TempDir()
	paths, err := EnsureCerts(dir)
	if err != nil {
		t.Fatalf("EnsureCerts() error: %v", err)
	}

	// Parse CA cert
	caCert := parseCert(t, paths.CACert)
	if !caCert.IsCA {
		t.Error("CA cert should have IsCA=true")
	}
	if caCert.Subject.CommonName != "Arcanum Development CA" {
		t.Errorf("CA CN = %q, want %q", caCert.Subject.CommonName, "Arcanum Development CA")
	}

	// Parse server cert
	serverCert := parseCert(t, paths.ServerCert)
	if serverCert.IsCA {
		t.Error("server cert should not be a CA")
	}

	// Check SANs
	foundLocalhost := false
	for _, dns := range serverCert.DNSNames {
		if dns == localhostDNS {
			foundLocalhost = true
		}
	}
	if !foundLocalhost {
		t.Errorf("server cert DNSNames = %v, want 'localhost' included", serverCert.DNSNames)
	}

	foundLoopback := false
	for _, ip := range serverCert.IPAddresses {
		if ip.String() == "127.0.0.1" {
			foundLoopback = true
		}
	}
	if !foundLoopback {
		t.Errorf("server cert IPAddresses = %v, want 127.0.0.1 included", serverCert.IPAddresses)
	}

	// Verify server cert was signed by CA
	pool := x509.NewCertPool()
	pool.AddCert(caCert)
	if _, err := serverCert.Verify(x509.VerifyOptions{Roots: pool}); err != nil {
		t.Errorf("server cert verification failed: %v", err)
	}
}

func TestEnsureCerts_Idempotent(t *testing.T) {
	dir := t.TempDir()

	paths1, err := EnsureCerts(dir)
	if err != nil {
		t.Fatalf("first EnsureCerts() error: %v", err)
	}
	data1, _ := os.ReadFile(paths1.ServerCert)

	paths2, err := EnsureCerts(dir)
	if err != nil {
		t.Fatalf("second EnsureCerts() error: %v", err)
	}
	data2, _ := os.ReadFile(paths2.ServerCert)

	if string(data1) != string(data2) {
		t.Error("second call should reuse existing certs")
	}
}

func TestNeedsRenewal_ValidCert(t *testing.T) {
	dir := t.TempDir()
	paths, err := EnsureCerts(dir)
	if err != nil {
		t.Fatalf("EnsureCerts() error: %v", err)
	}
	if needsRenewal(paths.ServerCert) {
		t.Error("freshly generated cert should not need renewal")
	}
}

func TestNeedsRenewal_MissingFile(t *testing.T) {
	if !needsRenewal(filepath.Join(t.TempDir(), "nonexistent.pem")) {
		t.Error("missing file should trigger renewal")
	}
}

func TestNeedsRenewal_InvalidPEM(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.pem")
	if err := os.WriteFile(path, []byte("not a pem file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !needsRenewal(path) {
		t.Error("invalid PEM should trigger renewal")
	}
}

func TestNeedsRenewal_ExpiringCert(t *testing.T) {
	dir := t.TempDir()
	paths, err := EnsureCerts(dir)
	if err != nil {
		t.Fatalf("EnsureCerts() error: %v", err)
	}

	// The freshly-generated cert has 1 year validity, so it should NOT need renewal
	cert := parseCert(t, paths.ServerCert)
	remaining := time.Until(cert.NotAfter)
	if remaining < 30*24*time.Hour {
		t.Skip("cert expires within 30 days (unexpected for fresh cert)")
	}
	if needsRenewal(paths.ServerCert) {
		t.Error("cert with >30 days remaining should not need renewal")
	}
}

func TestGenerateWithMkcertCommandFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	paths := &CertPaths{
		CACert:     filepath.Join(dir, "ca.pem"),
		CAKey:      filepath.Join(dir, "ca-key.pem"),
		ServerCert: filepath.Join(dir, "server.pem"),
		ServerKey:  filepath.Join(dir, "server-key.pem"),
	}
	missingMkcert := filepath.Join(dir, "missing-mkcert")
	if generateWithMkcert(missingMkcert, paths, dir) == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestCopyCAFilesErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(t *testing.T) (string, string, *CertPaths)
	}{
		{
			name: "missing source cert",
			setup: func(t *testing.T) (string, string, *CertPaths) {
				t.Helper()
				dir := t.TempDir()
				key := filepath.Join(dir, "rootCA-key.pem")
				if err := os.WriteFile(key, []byte("key"), 0o600); err != nil {
					t.Fatal(err)
				}
				return filepath.Join(dir, "missing.pem"), key, &CertPaths{
					CACert: filepath.Join(dir, "ca.pem"),
					CAKey:  filepath.Join(dir, "ca-key.pem"),
				}
			},
		},
		{
			name: "cert destination is directory",
			setup: func(t *testing.T) (string, string, *CertPaths) {
				t.Helper()
				dir := t.TempDir()
				cert := filepath.Join(dir, "rootCA.pem")
				key := filepath.Join(dir, "rootCA-key.pem")
				if err := os.WriteFile(cert, []byte("cert"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(key, []byte("key"), 0o600); err != nil {
					t.Fatal(err)
				}
				return cert, key, &CertPaths{CACert: dir, CAKey: filepath.Join(dir, "ca-key.pem")}
			},
		},
		{
			name: "missing source key",
			setup: func(t *testing.T) (string, string, *CertPaths) {
				t.Helper()
				dir := t.TempDir()
				cert := filepath.Join(dir, "rootCA.pem")
				if err := os.WriteFile(cert, []byte("cert"), 0o600); err != nil {
					t.Fatal(err)
				}
				return cert, filepath.Join(dir, "missing-key.pem"), &CertPaths{
					CACert: filepath.Join(dir, "ca.pem"),
					CAKey:  filepath.Join(dir, "ca-key.pem"),
				}
			},
		},
		{
			name: "key destination is directory",
			setup: func(t *testing.T) (string, string, *CertPaths) {
				t.Helper()
				dir := t.TempDir()
				cert := filepath.Join(dir, "rootCA.pem")
				key := filepath.Join(dir, "rootCA-key.pem")
				if err := os.WriteFile(cert, []byte("cert"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(key, []byte("key"), 0o600); err != nil {
					t.Fatal(err)
				}
				return cert, key, &CertPaths{CACert: filepath.Join(dir, "ca.pem"), CAKey: dir}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srcCert, srcKey, paths := tc.setup(t)
			if copyCAFiles(srcCert, srcKey, paths) == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestCopyCAFilesSamePaths(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	paths := &CertPaths{
		CACert: filepath.Join(dir, "ca.pem"),
		CAKey:  filepath.Join(dir, "ca-key.pem"),
	}
	if err := os.WriteFile(paths.CACert, []byte("cert"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.CAKey, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyCAFiles(paths.CACert, paths.CAKey, paths); err != nil {
		t.Fatalf("copyCAFiles() error: %v", err)
	}
}

func TestGenerateCAWriteError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	paths := &CertPaths{
		CACert: dir,
		CAKey:  filepath.Join(dir, "ca-key.pem"),
	}
	if _, _, err := generateCA(paths); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestGenerateServerCertWriteErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		paths func(t *testing.T, dir string) *CertPaths
	}{
		{
			name: "server cert destination is directory",
			paths: func(t *testing.T, dir string) *CertPaths {
				t.Helper()
				return &CertPaths{CACert: filepath.Join(dir, "ca.pem"), CAKey: filepath.Join(dir, "ca-key.pem"), ServerCert: dir, ServerKey: filepath.Join(dir, "server-key.pem")}
			},
		},
		{
			name: "server key destination is directory",
			paths: func(t *testing.T, dir string) *CertPaths {
				t.Helper()
				return &CertPaths{CACert: filepath.Join(dir, "ca.pem"), CAKey: filepath.Join(dir, "ca-key.pem"), ServerCert: filepath.Join(dir, "server.pem"), ServerKey: dir}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			caPaths := &CertPaths{CACert: filepath.Join(dir, "ca.pem"), CAKey: filepath.Join(dir, "ca-key.pem")}
			caKey, caCert, err := generateCA(caPaths)
			if err != nil {
				t.Fatalf("generateCA() error: %v", err)
			}
			if generateServerCert(tc.paths(t, dir), caKey, caCert) == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func parseCert(t *testing.T, path string) *x509.Certificate {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		t.Fatalf("no PEM block in %s", path)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parse cert %s: %v", path, err)
	}
	return cert
}
