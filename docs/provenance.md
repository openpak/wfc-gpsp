# Provenance

Derived from [WiiLink WFC](https://github.com/WiiLink24/wfc-server) (AGPL-3.0). Split out of the former nn-wfc monolith into its own repository, binary, image and release; wire behaviour follows WiiLink's.

License: see LICENSE.

TCP request framing uses the `\final\` terminator already parsed by this
repository's vendored `openpak/wfc-common/common/gamespy_message.go` and emitted
by `gpsp/main.go`. Regression fixtures are synthetic and use those existing
command shapes. No console captures or third-party implementations were used.
