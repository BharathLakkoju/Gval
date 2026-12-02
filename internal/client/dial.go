package client

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"os"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

func InsecureFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GVAL_INSECURE"))) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func TransportCreds(addr string, plain bool) (credentials.TransportCredentials, error) {
	if strings.TrimSpace(addr) == "" {
		return nil, fmt.Errorf("address is required")
	}
	if plain {
		return insecure.NewCredentials(), nil
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	if host == "" {
		return nil, fmt.Errorf("TLS server name missing in %q", addr)
	}
	return credentials.NewTLS(&tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: host,
	}), nil
}

func Dial(ctx context.Context, addr string, plain bool) (*grpc.ClientConn, error) {
	creds, err := TransportCreds(addr, plain)
	if err != nil {
		return nil, err
	}
	return grpc.DialContext(ctx, addr,
		grpc.WithTransportCredentials(creds),
		grpc.WithBlock(),
	)
}
