# gc-gate payload: busybox_static and toybox_static

This branch holds two inputs of the gc-gate workflow (branch `gc-gate`), byte for byte as their upstreams publish them.
The gate job copies each binary into Bazel's repository cache, so the `busybox_static` and `toybox_static` http_file
entries in beads' MODULE.bazel resolve from that cache by their pinned sha256, and a GitHub-hosted runner never needs a
route to busybox.net or landley.net. Bazel checks the sha256 again when it uses a cache entry.

| file | sha256 | upstream |
|---|---|---|
| busybox-1.35.0-x86_64-linux-musl/busybox | 6e123e7f3202a8c1e9b1f94d8941580a25135382b99e8d3e34fb858bba311348 | https://busybox.net/downloads/binaries/1.35.0-x86_64-linux-musl/busybox |
| source/busybox-1.35.0.tar.bz2 | faeeb244c35a348a334f4a59e44626ee870fb07b6884d68c10ae8bc19f83a694 | https://busybox.net/downloads/busybox-1.35.0.tar.bz2 |
| toybox-0.8.15-x86_64/toybox-x86_64 | 38e03ffd8aead8ca26833e1e5c90a9ea7250f3719c29d779ebff7aa55c9d2dac | https://landley.net/toybox/downloads/binaries/0.8.15/toybox-x86_64 |
| toybox-0.8.15-x86_64/LICENSE | 948039f91e7e23916019047a035c69214447323c5fc272aefc0fd21e505bf41d | https://raw.githubusercontent.com/landley/toybox/0.8.15/LICENSE |

BusyBox is licensed under the GNU General Public License version 2 (see `LICENSE` in the source tarball). The binary
is redistributed unmodified, and the tarball is the BusyBox 1.35.0 source that busybox.net publishes beside it.

Toybox is under the permissive licence in `toybox-0.8.15-x86_64/LICENSE` (the 0.8.15 tag's own file). The binary is
redistributed unmodified; that licence asks for no source offer.
