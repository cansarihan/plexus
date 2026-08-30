package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/cansarihan/plexus/internal/hub"
	"github.com/cansarihan/plexus/internal/logging"
	"github.com/cansarihan/plexus/internal/server"
	"github.com/cansarihan/plexus/internal/ws"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "plexus: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "version":
			fmt.Printf("plexus %s (commit %s, built %s)\n", version, commit, date)
			return nil
		case "load":
			return runLoad(os.Args[2:])
		}
	}
	return serve(os.Args[1:])
}

func serve(args []string) error {
	flags := flag.NewFlagSet("plexus", flag.ContinueOnError)
	listen := flags.String("listen", "0.0.0.0:8080", "gateway and panel listen address")
	if err := flags.Parse(args); err != nil {
		return err
	}

	logger := logging.New("info", "text", os.Stderr)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := server.New(hub.New(), server.BuildInfo{
		Version:   version,
		Commit:    commit,
		GoVersion: runtime.Version(),
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
	})
	httpServer := &http.Server{Addr: *listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		logger.Info("plexus listening", "address", *listen)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server stopped", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutdown)
}

func runLoad(args []string) error {
	flags := flag.NewFlagSet("load", flag.ContinueOnError)
	url := flags.String("url", "ws://127.0.0.1:8080/ws", "gateway websocket url")
	clients := flags.Int("clients", 8, "number of clients")
	channels := flags.Int("channels", 4, "number of channels")
	rateHz := flags.Int("rate", 4, "publishes per second across all clients")
	if err := flags.Parse(args); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	names := make([]string, *channels)
	for i := range names {
		names[i] = "channel." + strconv.Itoa(i+1)
	}

	var wg sync.WaitGroup
	for i := 0; i < *clients; i++ {
		conn, err := ws.Dial(*url)
		if err != nil {
			return err
		}
		joined := names[i%len(names)]
		second := names[(i+1)%len(names)]
		subscribe(conn, joined)
		subscribe(conn, second)

		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { _ = conn.Close() }()
			for {
				if _, err := conn.Read(); err != nil {
					return
				}
			}
		}()
	}
	fmt.Printf("connected %d clients across %d channels\n", *clients, *channels)

	publisher, err := ws.Dial(*url)
	if err != nil {
		return err
	}
	defer func() { _ = publisher.Close() }()

	interval := time.Second / time.Duration(max(*rateHz, 1))
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	count := 0
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			return nil
		case <-ticker.C:
			channel := names[rand.Intn(len(names))]
			publish(publisher, channel, fmt.Sprintf("event-%d", count))
			count++
		}
	}
}

func subscribe(conn *ws.Conn, channel string) {
	raw, _ := json.Marshal(map[string]string{"action": "subscribe", "channel": channel})
	_ = conn.WriteText(raw)
}

func publish(conn *ws.Conn, channel, data string) {
	raw, _ := json.Marshal(map[string]any{"action": "publish", "channel": channel, "data": data})
	_ = conn.WriteText(raw)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
