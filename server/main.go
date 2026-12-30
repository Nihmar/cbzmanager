// Command cbzmanager serves a comic library to the browser.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(log.Ldate | log.Ltime)
	conf, _ := os.UserConfigDir()
	library := flag.String("library", "", "folder with one subfolder per series (required)")
	data := flag.String("data", filepath.Join(conf, "cbzmanager", "server"), "folder for the index and settings")
	listen := flag.String("listen", ":7777", "address to listen on")
	flag.Usage = func() {
		log.SetFlags(0)
		log.Print("usage: cbzmanager -library DIR [-data DIR] [-listen ADDR]\n",
			"CBZMANAGER_PASSWORD sets the password; without it one is generated on the first start.\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *library == "" || flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	// Decoded pages are short-lived and huge: collect them early instead of
	// letting the heap double. GOMEMLIMIT overrides the target.
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(512 << 20)
	}
	if err := run(*library, *data, *listen, os.Getenv("CBZMANAGER_PASSWORD")); err != nil {
		log.Fatal(err)
	}
}

func run(library, data, listen, password string) error {
	l, err := openLibrary(library, data)
	if err != nil {
		return err
	}
	defer l.db.Close()
	a, generated, err := newAuth(l.db, password)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	if generated != "" {
		log.Printf("password (shown only now): %s", generated)
	}
	log.Printf("library %s on http://%s", l.root, ln.Addr())

	srv := &http.Server{Handler: newHandler(l, a), ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go l.scanAndLog()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(c)
	}()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
