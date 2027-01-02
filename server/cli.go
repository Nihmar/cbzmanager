package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var version = "dev" // set when building a release

const usage = `cbzmanager - comic archive manager

Usage:
  cbzmanager [server options]             Start the server
  cbzmanager <command> <dir> [options]    Work on the archives of one folder

Commands:
  validate        Read every page and report damaged archives
  convert-webp    Convert pages to WebP (quality 75, only if smaller)
  merge           Merge chapters (Title - NNNN.cbz) into volumes (Title VNNN.cbz)
  cbr-to-cbz      Convert CBR archives to CBZ, keeping the CBR

Options of the commands:
  --threads N                CPU cores to use (default: all)
  --delete                   Delete the originals for good (default: trash)
  --force                    merge: leftover chapters join the last volume
  --chapters N1,N2,...       merge: exact number of chapters of each volume
  --chapters-per-volume N    merge: chapters in every volume

Exit codes: 0 done, 1 something failed, 2 wrong usage.
Originals go to the trash of the server, where they can be restored for 30 days.

Server options:
`

// Messages for the terminal; the browser has its own.
var messages = map[string]string{
	"truncated": "not a complete ZIP or RAR file", "checksum": "wrong checksum", "webpage": "a web page, not an image",
	"notimage": "not an image", "noimages": "no images inside", "changed": "the file changed in the meantime",
	"exists": "a file with this name already exists", "permission": "no permission", "notfound": "not found",
	"toolarge": "larger than the memory limit", "undone": "nothing was merged, the chapters are where they were",
	"already": "all pages are already WebP", "notsmaller": "no space savings", "internal": "unexpected content",
}

// message puts a code in words; the name of a file may come before it.
func message(code string) string {
	i := strings.LastIndex(code, ": ") + 1
	if m, ok := messages[strings.TrimSpace(code[i:])]; ok {
		return strings.TrimSpace(code[:i] + " " + m)
	}
	return code
}

type options struct {
	dir      string
	delete   bool
	force    bool
	chapters []int
	per      int
	threads  int
}

func parseOptions(cmd string, args []string) (o options, err error) {
	number := func(name, s string, least int) (int, error) {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < least {
			return 0, fmt.Errorf("%s expects whole numbers from %d", name, least)
		}
		return n, nil
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		merging := arg == "--force" || arg == "--chapters" || arg == "--chapters-per-volume"
		if merging && cmd == "validate" {
			return o, fmt.Errorf("option not valid for '%s'", cmd)
		}
		value := ""
		if arg == "--threads" || arg == "--chapters" || arg == "--chapters-per-volume" {
			if i++; i == len(args) {
				return o, fmt.Errorf("%s expects a value", arg)
			}
			value = args[i]
		}
		switch {
		case arg == "--delete":
			o.delete = true
		case arg == "--force":
			o.force = true
		case arg == "--threads":
			o.threads, err = number(arg, value, 0)
		case arg == "--chapters-per-volume":
			o.per, err = number(arg, value, 1)
		case arg == "--chapters":
			for _, s := range strings.Split(value, ",") {
				n, e := number(arg, s, 1)
				o.chapters, err = append(o.chapters, n), errors.Join(err, e)
			}
		case strings.HasPrefix(arg, "--"):
			err = fmt.Errorf("unknown option '%s'", arg)
		case o.dir != "":
			err = fmt.Errorf("unexpected argument '%s'", arg)
		default:
			o.dir = arg
		}
		if err != nil {
			return o, err
		}
	}
	if o.dir == "" {
		return o, fmt.Errorf("missing directory for '%s'", cmd)
	}
	return o, nil
}

var commands = map[string]func(c *console, o options, names []string) (int, error){
	"validate": (*console).validate, "convert-webp": (*console).webp, "merge": (*console).merge, "cbr-to-cbz": (*console).cbr,
}

// runCommand is the command line. Everything goes through the job queue of the
// server, so it can be followed and undone from the browser. While a server is
// running it does the work, since two processes must not share a data folder.
func runCommand(args []string, dataDir string, out, errOut io.Writer) int {
	wrong := func(code int, err error) int {
		fmt.Fprintf(errOut, "Error: %v\n", err)
		if code == 2 {
			fmt.Fprintln(errOut, "Try 'cbzmanager --help' for usage.")
		}
		return code
	}
	run, ok := commands[args[0]]
	if !ok {
		return wrong(2, fmt.Errorf("unknown command '%s'", args[0]))
	}
	o, err := parseOptions(args[0], args[1:])
	if err != nil {
		return wrong(2, err)
	}
	dir, err := filepath.Abs(o.dir)
	if st, e := os.Stat(dir); err != nil || e != nil || !st.IsDir() {
		return wrong(1, fmt.Errorf("'%s' is not a valid directory", o.dir))
	}
	if len(o.chapters) > 0 && o.per > 0 {
		return wrong(1, errors.New("--chapters and --chapters-per-volume are mutually exclusive"))
	}
	o.dir = dir
	a, err := openApp(dataDir, nil)
	if err != nil {
		return wrong(1, err)
	}
	defer a.close()
	own, err := a.takeOver()
	if err != nil {
		return wrong(1, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	names, err := archiveNames(dir)
	if err != nil {
		return wrong(1, err)
	}
	code, err := run(&console{a, own, ctx, out, errOut}, o, names)
	if err != nil {
		return wrong(1, err)
	}
	return code
}

// claim reserves the data folder for this process; false when another has it.
// The lock is a transaction, so it ends with the process however that happens.
func (a *App) claim() (bool, error) {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(a.dataDir, "lock.db")))
	if err != nil {
		return false, err
	}
	c, err := db.Conn(context.Background())
	if err != nil {
		db.Close()
		return false, err
	}
	if _, err := c.ExecContext(context.Background(), `BEGIN EXCLUSIVE`); err != nil {
		db.Close()
		if strings.Contains(err.Error(), "SQLITE_BUSY") {
			return false, nil
		}
		return false, err
	}
	a.release = func() { c.Close(); db.Close() }
	return true, nil
}

// takeOver is claim, followed by cleaning up what an interruption left.
func (a *App) takeOver() (bool, error) {
	own, err := a.claim()
	if own {
		err = errors.Join(a.recover(), a.dropPartial())
	}
	return own, err
}

type console struct {
	*App
	own    bool
	ctx    context.Context
	out    io.Writer
	errOut io.Writer
}

func (c *console) say(format string, args ...any) { fmt.Fprintf(c.out, format+"\n", args...) }

// job queues the work, waits for it and calls each for every file, in order.
func (c *console) job(kind, label string, paths []string, p Params, each func(name string, i item)) (*Job, error) {
	id, err := c.enqueue(kind, "user", label, paths, p)
	if err != nil {
		return nil, err
	}
	var ended chan error
	interrupted := c.ctx.Done()
	for shown := 0; ; {
		list, err := c.jobs(`id = ?`, id)
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return nil, errors.New("the job was removed")
		}
		items, err := c.items(`job = ? AND n >= ? ORDER BY n`, id, shown)
		if err != nil {
			return nil, err
		}
		j := list[0]
		over := j.State == "done" || j.State == "cancelled"
		if each != nil {
			for _, i := range items {
				if i.state == "" || i.bare && !over {
					break
				}
				each(filepath.Base(i.path), i)
				shown++
			}
		}
		if over {
			if ended != nil {
				err = <-ended // a merge that is given up tidies up last
			}
			if err != nil {
				return j, err
			}
			if j.State == "cancelled" {
				return j, errors.New("interrupted")
			}
			return j, nil
		}
		if !c.own { // the server may have stopped meanwhile
			if c.own, err = c.takeOver(); err != nil {
				return nil, err
			}
		}
		if c.own && ended == nil && j.State != "paused" {
			ended = make(chan error, 1)
			go func() { ended <- c.runJob(context.Background(), j) }()
		}
		select {
		case err := <-ended: // look once more, or report why it stopped
			if err != nil {
				return nil, err
			}
			ended = nil
		case <-interrupted:
			interrupted = nil
			c.control(id, "cancel") // the file being written is finished first
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func pick(dir string, names []string, accepts func(string) bool) (paths []string) {
	for _, n := range names {
		if accepts(n) {
			paths = append(paths, filepath.Join(dir, n))
		}
	}
	return paths
}

func (c *console) validate(o options, names []string) (int, error) {
	paths := pick(o.dir, names, isCBZ)
	if len(paths) == 0 {
		c.say("No .cbz files found in %s", o.dir)
		return 0, nil
	}
	c.say("Checking %d CBZ file(s)...", len(paths))
	bad := 0
	_, err := c.job("validate", labelOf(paths), paths, Params{Cores: o.threads, Deep: true, Force: true}, func(name string, i item) {
		if i.state != "error" {
			c.say("  OK   %s (%d image(s))", name, i.Pages)
			return
		}
		bad++
		if len(i.Problems) == 0 {
			c.say("  FAIL %s: %s", name, message(i.Note))
			return
		}
		p := i.Problems[0]
		text := message(p.Error)
		if p.Name != "" {
			text = p.Name + ": " + text
		}
		if more := len(i.Problems) - 1; more > 0 {
			text += fmt.Sprintf(" (and %d more)", more)
		}
		c.say("  FAIL %s: %s", name, text)
	})
	c.say("Valid: %d  Invalid: %d  Total: %d", len(paths)-bad, bad, len(paths))
	return min(bad, 1), err
}

func (c *console) convert(kind string, paths []string, p Params, pages func(item) int, done string) (int, error) {
	converted := 0
	_, err := c.job(kind, labelOf(paths), paths, p, func(name string, i item) {
		if i.state == "ok" {
			converted++
			c.say("  %s: %d page(s) "+done, name, pages(i))
		} else {
			c.say("  - %s: %s", name, message(i.Note))
		}
	})
	c.say("Summary: Converted: %d  Skipped: %d", converted, len(paths)-converted)
	return 0, err
}

func (c *console) webp(o options, names []string) (int, error) {
	paths := pick(o.dir, names, func(n string) bool { k, _ := classify(n); return isCBZ(n) && k != Backup })
	if len(paths) == 0 {
		c.say("No .cbz files found in %s", o.dir)
		return 0, nil
	}
	c.say("Found %d CBZ file(s)", len(paths))
	return c.convert("webp", paths, Params{Cores: o.threads, Quality: 75, Permanent: o.delete}, func(i item) int { return i.Changed }, "converted")
}

func (c *console) cbr(o options, names []string) (int, error) {
	paths := pick(o.dir, names, isCBR)
	if len(paths) == 0 {
		c.say("No .cbr files found in %s", o.dir)
		return 0, nil
	}
	c.say("Found %d CBR file(s)", len(paths))
	return c.convert("cbr", paths, Params{Cores: o.threads, TrashSource: o.delete, Permanent: o.delete}, func(i item) int { return i.Pages }, "-> .cbz")
}

func (c *console) merge(o options, names []string) (int, error) {
	all := mergeSeries(names)
	if len(all) == 0 {
		c.say("No chapter files found (pattern: 'Title - NNNN.cbz' or 'Title - SP01.cbz')")
		return 0, nil
	}
	code := 0
	for _, series := range all {
		chapters := collectChapters(names, series)
		per := float64(o.per)
		if per == 0 {
			per = perVolume(names, series)
		}
		sizes := divide(len(chapters), per, MergeOptions{Force: o.force, List: o.chapters, To: math.MaxInt})
		if len(sizes) == 0 {
			c.say("%s: Not enough chapters for a full volume (%d chapter(s), %.1f per volume)", series, len(chapters), per)
			continue
		}
		plan, err := planMerge(o.dir, series, names, chapters, sizes)
		if err != nil {
			return 1, err
		}
		if o.delete {
			plan.Sources = "delete"
		}
		var notes []string
		j, err := c.job("merge", series, plan.targets(o.dir), Params{Cores: o.threads, Merge: plan}, func(name string, i item) {
			if i.state == "error" {
				notes = append(notes, name+": "+message(i.Note))
			}
		})
		if err != nil {
			return 1, err
		}
		if j.Counts.Errors > 0 || j.Counts.Error != "" {
			code = 1
			fmt.Fprintf(c.errOut, "%s: %s\n", series, strings.Join(slices.Concat(notes, []string{message(j.Counts.Error)}), "; "))
			continue
		}
		c.say("%s: %d volume(s) created", series, len(sizes))
	}
	return code, nil
}
