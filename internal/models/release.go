package models

import "time"

// ReleaseState is how far a release date lookup got.
type ReleaseState int

const (
	ReleaseNotLooked ReleaseState = iota // not requested (or lookups are off)
	ReleasePending                       // lookup running
	ReleaseKnown                         // Time is set
	ReleaseUnknown                       // lookup done, no date available
)

// ReleaseInfo is when a package version was published.
type ReleaseInfo struct {
	State   ReleaseState
	Version string    // the version the date is for
	Time    time.Time // when it was published (State == ReleaseKnown)
	// Source says where Time comes from: "bottle" (the GHCR bottle was
	// created) or "download" (the cask download's Last-Modified header).
	Source string
	// Size is the download size in bytes (the bottle for this platform, or
	// the cask's Content-Length), 0 when unknown. Known with any State but
	// ReleaseNotLooked and ReleasePending.
	Size int64
}

// Age is how long ago the version was published.
func (r ReleaseInfo) Age(now time.Time) time.Duration { return now.Sub(r.Time) }
