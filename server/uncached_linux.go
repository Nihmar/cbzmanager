package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// uncached drops what the computer remembers of a file, so that reading it asks
// the disk or the share. Otherwise a file just written is compared with itself:
// on an SMB share the answer came from memory, never from the NAS.
func uncached(f *os.File) { unix.Fadvise(int(f.Fd()), 0, 0, unix.FADV_DONTNEED) }
