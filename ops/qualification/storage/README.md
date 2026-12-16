# Guest interruption and quarantine drill

The test uses Narita's offline Ledger (01b279f), Budget (ca4b349)
and shadow dispatcher (6e7ca17), pinned by file hash. A synthetic
worker publishes files and a synthetic review records a decision.
SQLite uses its default rollback journal. The guest fsyncs each
sidecar and its directory before publishing the serial checkpoint.
The stores have separate commit points. A partial publication or a
completed worker without settlement must leave the reservation held.

## Reproduce

Use a private, fresh temporary copy of this directory on Ubuntu 24.04
x86-64 with Python 3.12, busybox-static, cpio, gzip and e2fsprogs.
Run as an ordinary user. The commands below assume the shell is in
that copy and REPO points to the checkout. Use a trusted kernel with
built-in virtio block and ext4. Adjust boot.sh for another kernel
package version and record that change. No host mounts or guest network.

```sh
sh prepare.sh "$REPO"
mkdir local
apt-get download linux-image-6.8.0-151-generic qemu-system-x86 qemu-system-common qemu-system-data seabios libdaxctl1 libfdt1 libibverbs1 libndctl6 libnl-route-3-200 libpmem1 librdmacm1t64 libslirp0 liburing2
for pkg in ./*.deb; do dpkg-deb -x "$pkg" local; done
python3 -B execute.py
python3 -B verify.py
```

Stop on any error. Preserve the original raw images and hashes. Only
inspect copies. Replay the ext4 journal on each copy, extract the files,
allow SQLite to recover hot journals there, then open read-only in a
fresh process. Compare the rows and sidecars below. Between inspections
deliver stale serial 6 to the dispatcher on the copy. It must reject the
proposal and leave all hashes unchanged. On mismatch quarantine the
entire set for manual reconciliation. Never dispatch, settle or infer
a missing charge from a recovered image.

## Observations

QEMU 8.2.2 with TCG, Linux 6.8.0-151, ext4, cache=none. The host killed
each guest with SIGKILL after its marker. All four images retained attempt
1 and lease 7:621. Two independent opens per image passed integrity and
foreign key checks. Stale delivery proposed nothing in all four cases.

| Boundary | Evidence | Events | Held / settled fixture micros | Result |
| --- | --- | ---: | --- | --- |
| Claim reserved, partial sidecar | claim.tmp | 0 | 1000 / 0 | quarantine |
| Worker completed before settlement | claim | 0 | 1000 / 0 | quarantine |
| After review | claim and review | 2 | 0 / 650 | inspection only |
| SQLITE_FULL during a subsequent write | claim and review | 2 | 0 / 650 | inspection only |

The storage failure uses SQLite's page limit. A temporary trigger forces
a page allocation inside Ledger.record for a verification event. The
transaction must fail without committing the event or trigger data.
For quarantined images a separate inspection process opens both stores
with mode=ro. A fresh serial 8 and a matching settlement must each return
SQLITE_READONLY. This is a restriction of the recovery environment.
A normal writable process would still be dangerous. Host disk exhaustion,
physical power loss, device write caches, provider authenticity, a live
runtime and automatic resumption remain untested. A preliminary
single-table model recovered an earlier checkpoint during one worker
cut. That failed run was retained separately. Adding directory sync and
changing the model yielded the results above. This does not isolate a
root cause. Directory ownership restoration warnings from unprivileged
debugfs do not qualify permissions. Process-only tests are tracked in #613.
