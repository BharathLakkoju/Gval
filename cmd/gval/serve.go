package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	gvalv1 "gval/api/gval/v1"
	"gval/internal/server"
)

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", ":9090", "gRPC listen address")
	pprofAddr := fs.String("pprof", "127.0.0.1:6060", "pprof HTTP address (empty to disable)")
	backend := fs.String("backend", "memory", "memory|postgres")
	dsn := fs.String("dsn", "", "postgres DSN")
	if err := fs.Parse(args); err != nil {
		return err
	}
	kind, err := parseBackend(*backend)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	parts, err := wire(ctx, kind, *dsn)
	if err != nil {
		return err
	}
	defer parts.Close()

	if *pprofAddr != "" {
		go func() {
			if err := http.ListenAndServe(*pprofAddr, nil); err != nil {
				fmt.Fprintln(os.Stderr, "pprof:", err)
			}
		}()
	}

	lis, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	grpcSrv := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ConnectionTimeout(10*time.Second),
	)
	gvalv1.RegisterEngineServer(grpcSrv, &server.Engine{
		Pipeline:  parts.pipeline,
		Retriever: parts.retriever,
		Store:     parts.store,
	})
	hs := attachHealth(grpcSrv)
	reflection.Register(grpcSrv)

	errCh := make(chan error, 1)
	go func() {
		fmt.Printf("gval serving gRPC on %s backend=%s embedder=%s pprof=%s\n",
			*addr, kind, parts.embed.Name(), *pprofAddr)
		errCh <- grpcSrv.Serve(lis)
	}()

	select {
	case <-ctx.Done():
		fmt.Println("shutting down")
		hs.SetServingStatus("", grpc_health_v1.HealthCheckResponse_NOT_SERVING)
		done := make(chan struct{})
		go func() {
			grpcSrv.GracefulStop()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			grpcSrv.Stop()
		}
		return nil
	case err := <-errCh:
		return err
	}
}
