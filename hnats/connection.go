package hnats

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"go.uber.org/zap"
)

type ConnectionConfig struct {
	URLs            []string
	Name            string
	Token           string
	CredentialsFile string
	NKeySeedFile    string
	TLSConfig       *tls.Config
	CAFile          string
	ClientCertFile  string
	ClientKeyFile   string
	TLSServerName   string
	ConnectTimeout  time.Duration
	ReconnectWait   time.Duration
	MaxReconnects   int
}

func Connect(config ConnectionConfig, logger *zap.Logger) (*nats.Conn, error) {
	urls := strings.Join(config.URLs, ",")
	if urls == "" {
		urls = nats.DefaultURL
	}
	options := []nats.Option{
		nats.Name(config.Name),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			if logger != nil {
				logger.Warn("disconnected from NATS", zap.Error(err))
			}
		}),
		nats.ReconnectHandler(func(connection *nats.Conn) {
			if logger != nil {
				logger.Info("reconnected to NATS", zap.String("server", connection.ConnectedUrl()))
			}
		}),
		nats.ClosedHandler(func(_ *nats.Conn) {
			if logger != nil {
				logger.Info("NATS connection closed")
			}
		}),
	}
	authMethods := 0
	for _, configured := range []bool{config.Token != "", config.CredentialsFile != "", config.NKeySeedFile != ""} {
		if configured {
			authMethods++
		}
	}
	if authMethods > 1 {
		return nil, fmt.Errorf("NATS token, credentials file, and NKey seed file are mutually exclusive")
	}
	if config.Token != "" {
		options = append(options, nats.Token(config.Token))
	}
	if config.CredentialsFile != "" {
		options = append(options, nats.UserCredentials(config.CredentialsFile))
	}
	if config.NKeySeedFile != "" {
		nkeyOption, err := nats.NkeyOptionFromSeed(config.NKeySeedFile)
		if err != nil {
			return nil, fmt.Errorf("load NATS NKey seed: %w", err)
		}
		options = append(options, nkeyOption)
	}
	if config.TLSConfig != nil && (config.CAFile != "" || config.ClientCertFile != "" || config.ClientKeyFile != "" || config.TLSServerName != "") {
		return nil, fmt.Errorf("NATS TLSConfig and TLS file options are mutually exclusive")
	}
	tlsConfig := config.TLSConfig
	if tlsConfig == nil && (config.CAFile != "" || config.ClientCertFile != "" || config.ClientKeyFile != "" || config.TLSServerName != "") {
		var err error
		tlsConfig, err = TLSConfigFromFiles(config.CAFile, config.ClientCertFile, config.ClientKeyFile, config.TLSServerName)
		if err != nil {
			return nil, err
		}
	}
	if tlsConfig != nil {
		options = append(options, nats.Secure(tlsConfig.Clone()))
	}
	if config.ConnectTimeout > 0 {
		options = append(options, nats.Timeout(config.ConnectTimeout))
	}
	if config.ReconnectWait > 0 {
		options = append(options, nats.ReconnectWait(config.ReconnectWait))
	}
	if config.MaxReconnects != 0 {
		options = append(options, nats.MaxReconnects(config.MaxReconnects))
	}

	connection, err := nats.Connect(urls, options...)
	if err != nil {
		return nil, fmt.Errorf("connect to NATS: %w", err)
	}
	return connection, nil
}

func TLSConfigFromFiles(caFile, clientCertFile, clientKeyFile, serverName string) (*tls.Config, error) {
	if (clientCertFile == "") != (clientKeyFile == "") {
		return nil, fmt.Errorf("NATS client certificate and key files must be configured together")
	}
	config := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: serverName}
	if caFile != "" {
		roots, err := x509.SystemCertPool()
		if err != nil || roots == nil {
			roots = x509.NewCertPool()
		}
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("read NATS CA file: %w", err)
		}
		if !roots.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("NATS CA file contains no valid certificates")
		}
		config.RootCAs = roots
	}
	if clientCertFile != "" {
		certificate, err := tls.LoadX509KeyPair(clientCertFile, clientKeyFile)
		if err != nil {
			return nil, fmt.Errorf("load NATS client certificate: %w", err)
		}
		config.Certificates = []tls.Certificate{certificate}
	}
	return config, nil
}
