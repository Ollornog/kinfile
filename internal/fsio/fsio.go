// Package fsio opens the files kinfile reads in bulk (originals and their copies). It exists so that a test can
// count the reads: the public edition must read each shared original once, which matters on a slow mount.
package fsio

import "os"

// Open opens a file for reading. Tests replace it to count reads; production code never does.
var Open = os.Open
