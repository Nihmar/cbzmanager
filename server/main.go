// Command cbzmanager serves a comic library to the browser.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"
	"syscall"
	"time"
)

var numCPU = runtime.NumCPU()

// list is a flag that may be given more than once.
type list []string

func (l *list) String() string     { return fmt.Sprint(*l) }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }

func main() {
	log.SetFlags(log.Ldate | log.Ltime)
	conf, _ := os.UserConfigDir()
	var libraries, allow list
	flag.Var(&libraries, "library", "folder with one subfolder per series; may be repeated and is remembered")
	flag.Var(&allow, "allow", "other folder that may be opened from the browser; may be repeated (default: your home)")
	data := flag.String("data", filepath.Join(conf, "cbzmanager", "server"), "folder for the index and settings")
	listen := flag.String("listen", ":7777", "address to listen on")
	flag.Usage = func() {
		log.SetFlags(0)
		log.Print("usage: cbzmanager [-library DIR] [-allow DIR] [-data DIR] [-listen ADDR]\n",
			"CBZMANAGER_PASSWORD sets the password; without it one is generated on the first start.\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	if allow == nil {
		if home, err := os.UserHomeDir(); err == nil {
			allow = list{home}
		}
	}
	debug.SetGCPercent(50) // decoded pages are short-lived and huge
	if err := run(libraries, allow, *data, *listen, os.Getenv("CBZMANAGER_PASSWORD")); err != nil {
		log.Fatal(err)
	}
}

func run(libraries, allow []string, data, listen, password string) error {
	a, err := openApp(data, allow)
	if err != nil {
		return err
	}
	defer a.db.Close()
	for _, l := range libraries {
		if err := a.addLibrary(l); err != nil {
			return err
		}
	}
	auth, generated, err := newAuth(a.db, password)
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
	log.Printf("listening on http://%s", ln.Addr())

	srv := &http.Server{Handler: newHandler(a, auth), ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := errors.Join(a.recover(), a.dropPartial()); err != nil {
		return err
	}
	var busy sync.WaitGroup
	busy.Go(func() { a.every(ctx) })
	for lane := range a.wake {
		busy.Go(func() { a.work(ctx, lane) })
	}
	srv.BaseContext = func(net.Listener) context.Context { return ctx } // ends the event streams
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(c)
	}()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	busy.Wait() // a file being written is finished first
	return nil
}

// every runs the periodic work: scanning now and then, and tidying up.
func (a *App) every(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	var scanned, tidied time.Time
	for {
		if m := a.Settings().Rescan; scanned.IsZero() || m > 0 && time.Since(scanned) >= time.Duration(m)*time.Minute {
			a.scanAndLog()
			scanned = time.Now()
		}
		if time.Since(tidied) >= time.Hour {
			if err := errors.Join(a.pruneThumbs(), a.recover(), a.tidyTrash(), a.tidyJobs(), a.tidyEdits()); err != nil {
				log.Print(err)
			}
			tidied = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
