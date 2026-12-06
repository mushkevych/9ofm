# Drawterm setup for 9front on macOS (UTM)

This guide documents the development configuration used to connect an Apple Silicon Mac to a 9front AMD64 virtual machine running in UTM. Drawterm provides a graphical Plan 9 session, clipboard integration, and access to the host filesystem through `/mnt/term`.

## 1. Clone and compile Drawterm

On macOS, install the Xcode Command Line Tools if they are not already installed:

```sh
xcode-select --install
```

Clone the official 9front Drawterm repository:

```sh
git clone git://git.9front.org/plan9front/drawterm
cd drawterm
```

Alternatively, use the HTTPS mirror:

```sh
git clone https://github.com/9front/drawterm.git
cd drawterm
```

Compile using the native Cocoa backend and populate the application bundle supplied with the repository:

```sh
CONF=osx-cocoa make
file drawterm
cp drawterm gui-cocoa/drawterm.app/
```

On Apple Silicon, the expected architecture is:

```text
drawterm: Mach-O 64-bit executable arm64
```

The Cocoa build uses native macOS frameworks, including Metal and QuartzCore. XQuartz and Rosetta are not required for this ARM64 build. There is no need to install Drawterm into `/Applications` or add it to `PATH`.

## 2. Configure UTM networking

With the VM shut down, open **UTM → Edit → Network** and use the following configuration:

| Setting | Value |
| --- | --- |
| Network mode | Emulated VLAN |
| Emulated network card | Intel Gigabit Ethernet (e1000) |
| Guest IPv4 address | `10.0.2.15` (assigned by DHCP in this setup) |
| Default gateway | `10.0.2.2` |

Under **Port Forwarding**, add the following TCP rules:

| Protocol | Host address | Host port | Guest address | Guest port |
| --- | --- | ---: | --- | ---: |
| TCP | `127.0.0.1` | 17019 | `10.0.2.15` | 17019 |
| TCP | `127.0.0.1` | 567 | `10.0.2.15` | 567 |

Port 17019 is the remote CPU service (`rcpu`). Port 567 is the authentication service port; forwarding it alone does not start an authentication server. The single-user terminal configuration below does not explicitly start a separate authentication server, so this second rule may be unnecessary. It is included to reproduce the previously configured UTM setup.

Bind the host ports to `127.0.0.1` to avoid exposing the services to the physical network. If the guest's DHCP address changes, update the forwarding rules accordingly.

Boot 9front and inspect its network configuration:

```rc
cat /net/ipselftab
cat /net/iproute
```

UTM's SPICE WebDAV and VirtFS sharing are not needed for Drawterm. In this installation, the VirtIO 9P device was detected but no corresponding filesystem transport driver was identified.

## 3. Configure 9front for incoming Drawterm connections

This is the single-user terminal-mode configuration for the existing hostowner `glenda`, using the `dp9ik` authentication protocol and the domain `9front`. It does not require reinstalling 9front as a dedicated CPU server.

### Test the services manually

In a local 9front `rio` terminal, verify that Factotum is available:

```rc
ls /mnt/factotum
```

If Factotum is not already running, start it with `auth/factotum -n`. Otherwise, reuse the existing instance.

Load the authentication key and start the CPU listener:

```rc
echo 'key proto=dp9ik dom=9front user=glenda !password=YOURPASSWORD' > /mnt/factotum/ctl
aux/listen1 -t 'tcp!*!17019' /rc/bin/service/tcp17019 &
```

Replace `YOURPASSWORD` with a strong, unique password for this VM. Do not commit the actual password to the project repository.

### Persist the configuration across reboots

The local terminal startup script is:

```text
/rc/bin/termrc.local
```

Check that the installed terminal startup script references this hook, and create the local file if it does not already exist:

```rc
grep -n termrc.local /rc/bin/termrc
touch /rc/bin/termrc.local
acme /rc/bin/termrc.local
```

Add the following lines to the local startup script (preserve any existing customizations):

```rc
#!/bin/rc
echo 'key proto=dp9ik dom=9front user=glenda !password=YOURPASSWORD' > /mnt/factotum/ctl
aux/listen1 -t 'tcp!*!17019' /rc/bin/service/tcp17019 &
```

In Acme, middle-click `Put` to save. Set the script permissions:

```rc
chmod 700 /rc/bin/termrc.local
```

The script is stored on the main hjfs filesystem, not on the `9fat` boot partition. Running `9fs 9fat` is therefore unnecessary.

To test the script without rebooting, provided the listener has not already been started:

```rc
rc /rc/bin/termrc.local
cat /mnt/factotum/ctl
ps | grep listen
```

Do not start a second listener on the same port. To verify automatic startup, reboot safely with `fshalt -r`.

**Security caveat:** This simple startup method stores the authentication password in plaintext inside the VM. Restrictive permissions do not protect it from VM disk images, snapshots, backups, or privileged access. Use a unique development password and keep the VM and forwarding rules private. For stronger credential storage, investigate NVRAM-backed Factotum configuration or Secstore. Those alternatives were not tested in this setup.

## 4. Launch Drawterm from macOS

From the cloned Drawterm repository, verify the forwarded CPU port if desired:

```sh
nc -vz 127.0.0.1 17019
```

Launch the application bundle directly from the repository:

```sh
open gui-cocoa/drawterm.app --args \
    -h 127.0.0.1 \
    -a 127.0.0.1 \
    -u glenda \
    -x 2
```

| Argument | Purpose |
| --- | --- |
| `--args` | Pass subsequent options to Drawterm instead of macOS `open` |
| `-h 127.0.0.1` | CPU server address |
| `-a 127.0.0.1` | Authentication server address |
| `-u glenda` | Login identity |
| `-x 2` | Display scaling factor |

Enter the configured password when prompted. The application bundle does not need to be installed system-wide.

## 5. Verify the session

In the Drawterm session, inspect the exported macOS filesystem:

```rc
rc
ls /mnt/term
ls /mnt/term/Users
```

The `/mnt/term` namespace is provided by Drawterm and is independent of UTM's shared-directory settings.

## References

- Official Drawterm repository: <https://git.9front.org/plan9front/drawterm/HEAD/info.html>
- Drawterm GitHub mirror: <https://github.com/9front/drawterm>
- 9front server configuration: <https://fqa.9front.org/fqa7.html>
- UTM network settings: <https://docs.getutm.app/settings-qemu/network/>

## Validation notes

The native ARM64 Cocoa build and password-authenticated Drawterm connection were demonstrated in the development session. Automatic service startup after reboot was configured but not separately confirmed in the recorded session. The authentication database previously created with `auth/keyfs` and `auth/changeuser` is not reproduced here because this guide documents the simplified Factotum-based listener; a standalone authentication server would require additional configuration.
