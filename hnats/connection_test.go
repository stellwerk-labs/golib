package hnats

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConnectRejectsAmbiguousAuthentication(t *testing.T) {
	_, err := Connect(ConnectionConfig{Token: "token", CredentialsFile: "credentials"}, nil)
	if err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("Connect() error = %v", err)
	}
}

func TestConnectRejectsAmbiguousTLSConfiguration(t *testing.T) {
	_, err := Connect(ConnectionConfig{TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}, CAFile: "ca.pem"}, nil)
	if err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("Connect() error = %v", err)
	}
}

func TestTLSConfigFromFiles(t *testing.T) {
	if _, err := TLSConfigFromFiles("", "client.pem", "", ""); err == nil {
		t.Fatal("TLSConfigFromFiles() accepted an incomplete client key pair")
	}
	path := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(path, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := TLSConfigFromFiles(path, "", "", ""); err == nil {
		t.Fatal("TLSConfigFromFiles() accepted an invalid CA")
	}
	config, err := TLSConfigFromFiles("", "", "", "nats.internal")
	if err != nil {
		t.Fatal(err)
	}
	if config.MinVersion != tls.VersionTLS12 || config.ServerName != "nats.internal" {
		t.Fatalf("TLS config = %#v", config)
	}
}
