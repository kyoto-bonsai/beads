# gc-gate payload: busybox_static

This branch holds one input of the gc-gate workflow (branch `gc-gate`), byte for byte as its upstream publishes it.
The gate job copies the binary into Bazel's repository cache, so the `busybox_static` http_file in beads' MODULE.bazel
resolves from that cache by its pinned sha256, and a GitHub-hosted runner never needs a route to busybox.net.
Bazel checks the sha256 again when it uses the cache entry.

| file | sha256 | upstream |
|---|---|---|
| busybox-1.35.0-x86_64-linux-musl/busybox | 6e123e7f3202a8c1e9b1f94d8941580a25135382b99e8d3e34fb858bba311348 | https://busybox.net/downloads/binaries/1.35.0-x86_64-linux-musl/busybox |
| source/busybox-1.35.0.tar.bz2 | faeeb244c35a348a334f4a59e44626ee870fb07b6884d68c10ae8bc19f83a694 | https://busybox.net/downloads/busybox-1.35.0.tar.bz2 |

BusyBox is licensed under the GNU General Public License version 2 (see `LICENSE` in the source tarball). The binary
is redistributed unmodified, and the tarball is the BusyBox 1.35.0 source that busybox.net publishes beside it.
