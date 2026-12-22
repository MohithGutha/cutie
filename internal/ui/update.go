package ui

import "golang.org/x/mod/semver"

// cutieRepo is upstream cutie, whose releases this fork follows.
const cutieRepo = "rohansharmasitoula/cutie"

// newerRelease reports whether release tag is newer than this build's version. Builds
// without a version (go build in a checkout without VCS info) never see a notice.
func newerRelease(current, tag string) bool {
	cur, latest := withV(current), withV(tag)
	return semver.IsValid(cur) && semver.IsValid(latest) && semver.Compare(latest, cur) > 0
}

// withV adds the v that release builds' versions (0.2.0) lack and Go's (v0.2.0) have.
func withV(v string) string {
	if v != "" && v[0] != 'v' {
		return "v" + v
	}
	return v
}

// mergeHint is how an upstream release reaches this build. This build is the fork, so
// installing upstream's release would replace it; the release is merged in instead.
const mergeHint = "git fetch upstream && git merge upstream/main"

// addUpstream is the step before mergeHint in a fresh clone of the fork, which has no
// upstream remote to fetch from; it is needed once.
const (
	addUpstreamWhen = "with no upstream remote yet, first:"
	addUpstream     = "git remote add upstream https://github.com/" + cutieRepo
)
