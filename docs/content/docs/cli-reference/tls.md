+++
title = "arc tls"
description = "Manage the dashboard HTTPS certificates."
icon = "lock"
draft = false
toc = true
weight = 330
tags = ["cli", "tls", "security"]
+++

## `arc tls`

Manages the certificates the dashboard uses for HTTPS, kept in `~/.config/arcanum/tls`. [`arc daemon install`](../daemon/) normally sets these up for you.

```console
$ arc tls status
  Cert dir: /home/dev/.config/arcanum/tls
  CA cert: /home/dev/.config/arcanum/tls/ca.pem
  Server cert: /home/dev/.config/arcanum/tls/server.pem
  WSL: false
```

## `arc tls status`

Shows the certificate directory and file paths. It creates the certificates if they are missing, and renews them if the server certificate expires within 30 days. It does not change any trust store.

## `arc tls trust`

Installs the CA certificate into the system and browser trust stores, so Firefox and Chromium-based browsers accept the dashboard. It uses `mkcert`, installing it and `libnss3-tools` with `apt-get` if missing, and may ask for your `sudo` password.

## `arc tls regenerate`

Deletes the certificate directory, creates new certificates and installs trust again. Anything else you put in that directory is deleted too.

## `arc tls export-ca`

Prints the path of the CA certificate, creating the certificates if needed, so you can import it by hand.

```console
$ arc tls export-ca
/home/dev/.config/arcanum/tls/ca.pem
```
