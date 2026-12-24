/* Best-effort 2.4 GHz TSC scaling when Cloud Hypervisor is dynamically linked and KVM supports tsc_scaling. */
#define _GNU_SOURCE
#include <linux/kvm.h>
#include <stdarg.h>
#include <sys/syscall.h>
#include <unistd.h>

int ioctl(int fd, unsigned long req, ...) {
    va_list ap;
    va_start(ap, req);
    void *arg = va_arg(ap, void *);
    va_end(ap);
    long r = syscall(SYS_ioctl, fd, req, arg);
    if (req == KVM_CREATE_VCPU && r >= 0) {
        (void)syscall(SYS_ioctl, (int)r, KVM_SET_TSC_KHZ, (unsigned long)2400000);
    }
    return (int)r;
}
