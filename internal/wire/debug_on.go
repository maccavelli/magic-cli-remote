//go:build debugpprof

package wire

// debugBuild is true in a debug build (`make debug`, tag debugpprof): outbound
// events are validated, logged at error, counted and still sent
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD6, row V2a).
const debugBuild = true
