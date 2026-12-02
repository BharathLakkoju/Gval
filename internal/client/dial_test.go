package client

import (
	"os"
	"testing"
)

func TestTransportCredsRequiresAddr(t *testing.T) {
	_, err := TransportCreds("", false)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestTransportCredsPlain(t *testing.T) {
	c, err := TransportCreds("gval.gval.svc.cluster.local:9090", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Info().SecurityProtocol; got != "insecure" {
		t.Fatalf("protocol=%s", got)
	}
}

func TestTransportCredsTLSServerName(t *testing.T) {
	c, err := TransportCreds("gval.prod.internal:443", false)
	if err != nil {
		t.Fatal(err)
	}
	info := c.Info()
	if info.SecurityProtocol != "tls" {
		t.Fatalf("protocol=%s", info.SecurityProtocol)
	}
	if info.ServerName != "gval.prod.internal" {
		t.Fatalf("serverName=%s", info.ServerName)
	}
}

func TestInsecureFromEnv(t *testing.T) {
	t.Setenv("GVAL_INSECURE", "")
	if InsecureFromEnv() {
		t.Fatal("empty should be TLS")
	}
	t.Setenv("GVAL_INSECURE", "1")
	if !InsecureFromEnv() {
		t.Fatal("1 should be plain")
	}
	t.Setenv("GVAL_INSECURE", "true")
	if !InsecureFromEnv() {
		t.Fatal("true should be plain")
	}
	t.Setenv("GVAL_INSECURE", "0")
	if InsecureFromEnv() {
		t.Fatal("0 should be TLS")
	}
	_ = os.Unsetenv("GVAL_INSECURE")
}
