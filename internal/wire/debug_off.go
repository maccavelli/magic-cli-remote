//go:build !debugpprof

package wire

// debugBuild is false in a release build: outbound events are not validated
// there (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD6,
// row V3). debug_on.go is its twin under the debugpprof tag (`make debug`).
const debugBuild = false
