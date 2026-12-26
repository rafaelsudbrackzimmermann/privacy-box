package main

var args = []string{"-L", "firmware", "-accel", "tcg", "-machine", "q35", "-cpu", "max", "-smp", "2", "-m", "1536", "-nodefaults", "-no-user-config", "-display", "none", "-monitor", "none", "-serial", "null", "-no-reboot", "-nic", "none", "-kernel", "kernel", "-initrd", "guest.cpio", "-append", "console=ttyS0 rdinit=/init quiet panic=1 reboot=k", "-device", "virtio-serial-pci", "-chardev", "stdio,id=wire,signal=off", "-device", "virtserialport,chardev=wire,name=privacy"}
