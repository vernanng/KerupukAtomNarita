#!/bin/sh
set -eu
(cd root && find . -print0 | cpio --null -o --format=newc --quiet | gzip -1 > ../init.gz)
case "$1" in claim.raw|worker.raw|review.raw|full.raw) ;; *) exit 2 ;; esac
(set -C; : > "$1")
truncate -s 48M "$1"
mkfs.ext4 -q -F "$1"
export LD_LIBRARY_PATH="$PWD/local/usr/lib/x86_64-linux-gnu"
export QEMU_MODULE_DIR="$LD_LIBRARY_PATH/qemu"
exec local/usr/bin/qemu-system-x86_64 -machine pc,accel=tcg -m 384M -nodefaults -display none -no-reboot -serial stdio -nic none -bios local/usr/share/seabios/bios-256k.bin -L local/usr/share/qemu -kernel local/boot/vmlinuz-6.8.0-151-generic -initrd init.gz -append 'console=ttyS0 quiet panic=-1' -drive "file=$1,format=raw,if=virtio,cache=none"
