+++
title = "Open the Dashboard"
description = "Start the daemon and open the web dashboard over HTTPS."
icon = "dashboard"
draft = false
toc = true
weight = 130
tags = ["getting-started", "dashboard", "daemon", "tls"]
+++

![The Repositories view of the dashboard, showing a card for each tracked repository](../../../screenshots/repositories.jpg)

## Start the daemon

On **macOS** there is no service: `arc daemon install` does not exist. [Trust the certificate](#https), then use `arc daemon foreground`, described below.

On Linux, run this once:

```bash
arc daemon install
```

It does the following:

- Sets up a certificate for HTTPS and adds its authority to your system and browser trust stores. This can prompt for your `sudo` password.
- Installs and starts a systemd user service that serves the dashboard.
- Enables lingering, so the service starts at boot and keeps running after you log out.
- Opens the dashboard in your browser and prints its address.

To try the dashboard without installing a service, run it in your terminal and press `Ctrl+C` to stop:

```bash
arc daemon foreground
```

If the service is running, this stops it and starts it again when you exit. Use `--port` (`-p`) to serve on another port.

## Open it

By default the dashboard listens on your machine only, at <https://127.0.0.1:8420>. On Linux, once you have set up the [local name](#use-the-local-name), it is also at <https://arcanum>.

See the [Dashboard guide](../../dashboard/) for what each view does. A new installation uses the Tarot skin with the Arcanum colour theme; change either under **Settings → Appearance**.

## HTTPS

`arc daemon install` uses [mkcert](https://github.com/FiloSottile/mkcert) to create a certificate your browser trusts. On Debian and Ubuntu it installs mkcert if it is missing. On other distributions, install mkcert and the NSS tools (`certutil`) with your package manager first, or your browser will warn about the certificate.

To repair or inspect the certificate:

```bash
arc tls status
arc tls trust
arc tls regenerate
arc tls export-ca
```

- `arc tls status`: show where the certificates are
- `arc tls trust`: install the certificate authority again
- `arc tls regenerate`: create new certificates and trust them
- `arc tls export-ca`: print the CA certificate path, to import by hand

Restart the service after changing certificates: `arc daemon restart`.

On **macOS** there is no service, and nothing is installed for you. Install mkcert (and, if you use Firefox, `nss` with `brew install nss`), add the certificate authority to the system keychain, then start the server:

```bash
brew install mkcert
arc tls trust
arc daemon foreground
```

If `arc daemon foreground` is already running when you change certificates, stop it and start it again.

Under **WSL**, HTTPS is off by default and the dashboard is served at `http://127.0.0.1:8420`. To turn it on, set `tls.enabled: true` in the [configuration file](../../configuration/server-and-tls/).

## Use the local name

The local name without a port is available on Linux only. On other platforms Arcanum says so when it starts and serves on its port.

Serving `https://arcanum`, with no port, needs two changes that require root, once per machine:

```bash
# Make the name resolve to your machine (skip if /etc/hosts already has it)
echo '127.0.0.1 arcanum' | sudo tee -a /etc/hosts

# Let unprivileged programs use ports 80 and above, also after a reboot
echo 'net.ipv4.ip_unprivileged_port_start=80' | sudo tee /etc/sysctl.d/99-arcanum-privileged-ports.conf
sudo sysctl --system
```

The second change lets any program on the machine, not only Arcanum, listen on ports 80 to 1023. Arcanum uses port 443 with HTTPS and port 80 without it.

The daemon's `listen_address` must also cover loopback (the default, or a wildcard such as `0.0.0.0`).

Then run `arc daemon restart`. If the port is taken by another program, Arcanum logs a warning and stays on port 8420.

In a clone of the repository, `task host-setup` makes both changes, and `task host-setup-check` reports what is missing.

## Next

[Manage the service](../service/).
