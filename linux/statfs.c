/* Cosmetic size for the read-only share, independent of guest libc. */
#define _GNU_SOURCE
#include <dlfcn.h>
#include <sys/statfs.h>
#include <sys/statvfs.h>
#define WRAP(fn, arg, type)                                           \
int fn(arg fd, struct type *s) {                                     \
    int (*next)(arg, struct type *) = dlsym(RTLD_NEXT, #fn);          \
    if (!next) return -1;                                             \
    int rc = next(fd, s);                                             \
    if (!rc) {                                                        \
        s->f_bsize = s->f_frsize = 4096;                              \
        s->f_blocks = 33554432;                                       \
        s->f_bavail = s->f_bfree = 16777216;                          \
        s->f_files = 8388608; s->f_ffree = 4194304;                  \
    }                                                                 \
    return rc;                                                        \
}
WRAP(statfs, const char *, statfs)
WRAP(fstatfs, int, statfs)
WRAP(statfs64, const char *, statfs64)
WRAP(fstatfs64, int, statfs64)
WRAP(statvfs, const char *, statvfs)
WRAP(fstatvfs, int, statvfs)
WRAP(statvfs64, const char *, statvfs64)
WRAP(fstatvfs64, int, statvfs64)
