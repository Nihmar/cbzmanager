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
	"strings"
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
	dataDir := os.Getenv("CBZMANAGER_DATA")
	if dataDir == "" {
		conf, _ := os.UserConfigDir()
		dataDir = filepath.Join(conf, "cbzmanager", "server")
	}
	if len(os.Args) > 1 {
		switch first := os.Args[1]; {
		case first == "--version":
			fmt.Println("cbzmanager " + version)
			return
		case first == "help":
			os.Args[1] = "--help"
		case !strings.HasPrefix(first, "-"):
			os.Exit(runCommand(os.Args[1:], dataDir, os.Stdout, os.Stderr))
		}
	}
	var libraries, allow list
	flag.Var(&libraries, "library", "folder with one subfolder per series; may be repeated and is remembered")
	flag.Var(&allow, "allow", "other folder that may be opened from the browser; may be repeated (default: your home)")
	data := flag.String("data", dataDir, "folder for the index and settings (also CBZMANAGER_DATA)")
	listen := flag.String("listen", ":7777", "address to listen on")
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), usage)
		flag.PrintDefaults()
		fmt.Fprintln(flag.CommandLine.Output(), "\nCBZMANAGER_PASSWORD sets the password; without it one is generated on the first start.")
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
	defer a.close()
	if own, err := a.takeOver(); err != nil {
		return err
	} else if !own {
		return fmt.Errorf("another cbzmanager is using %s", a.dataDir)
	}
	for _, l := range libraries {
		if err := a.addLibrary(l); err != nil { // no reason to do without the rest
			log.Printf("library %s: %v", l, err)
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop) // a second Ctrl+C does not wait
	return a.serve(ctx, ln, newHandler(a, auth))
}

// serve answers requests and runs the jobs until ctx ends, and then finishes
// the files being written.
func (a *App) serve(ctx context.Context, ln net.Listener, h http.Handler) error {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	var busy sync.WaitGroup
	busy.Go(func() { a.every(ctx) })
	for lane := range a.wake {
		busy.Go(func() { a.work(ctx, lane) })
	}
	srv.BaseContext = func(net.Listener) context.Context { return ctx } // ends the event streams
	busy.Go(func() {                                                    // Serve returns at once, Shutdown when the requests are over
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		srv.Shutdown(c)
	})
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	busy.Wait()
	return nil
}

// every runs the periodic work: scanning now and then, and tidying up.
func (a *App) every(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	var scanned, tidied time.Time
	for {
		// A share that went away in the middle of a change is often back at once.
		if err := a.recover(); err != nil {
			log.Print(err)
		}
		if m := a.Settings().Rescan; scanned.IsZero() || m > 0 && time.Since(scanned) >= time.Duration(m)*time.Minute {
			a.scanAndLog()
			scanned = time.Now()
		}
		if time.Since(tidied) >= time.Hour {
			if err := errors.Join(a.pruneThumbs(), a.tidyTrash(), a.tidyJobs(), a.tidyEdits()); err != nil {
				log.Print(err)
			}
			tidied = time.Now()
		}
		if err := a.nightly(time.Now()); err != nil {
			log.Print(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
