// Package pidexists says whether a process id names a process now.
//
// A process another user runs exists too: on Unix a signal 0 sent to it
// is refused with EPERM, which is an answer about it, not an absence. On
// Windows a process this user may not open is read as absent, as the
// checks this one replaces did.
package pidexists
