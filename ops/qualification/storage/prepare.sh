#!/bin/sh
# Run only from a fresh copy of this directory on Ubuntu 24.04 x86-64.
set -eu
umask 077
mkdir root/autonomy root/bin root/usr root/lib root/lib64 root/case root/tmp root/proc root/dev root/sys
mkdir root/usr/bin root/usr/lib root/lib/x86_64-linux-gnu
cp "$1"/ops/autonomy/ledger.py "$1"/ops/autonomy/budget.py "$1"/ops/autonomy/dispatch.py root/autonomy/
sha256sum -c inputs.sha256
cp /bin/busybox root/bin/
cp /usr/bin/python3.12 root/usr/bin/
cp -r /usr/lib/python3.12 root/usr/lib/
cp -L /lib64/ld-linux-x86-64.so.2 root/lib64/
for lib in libc.so.6 libcrypto.so.3 libexpat.so.1 libm.so.6 libsqlite3.so.0 libz.so.1; do
    cp -L "/lib/x86_64-linux-gnu/$lib" root/lib/x86_64-linux-gnu/
done
