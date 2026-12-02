//go:build !windows

package transfer

import "syscall"

const oNoFollow = syscall.O_NOFOLLOW

var errNotSup error = syscall.ENOTSUP

func setXattr(path, name string, val []byte) error { return syscall.Setxattr(path, name, val, 0) }

func mknodWhiteout(dst string) error { return syscall.Mknod(dst, syscall.S_IFCHR|0o600, 0) }
