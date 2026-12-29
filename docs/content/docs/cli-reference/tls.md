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

Manages the certificates the dashboard uses for HTTPS, kept in `~/.config/arcanum/tls`. On Linux, [`arc daemon install`](../daemon/) normally sets these up for you. macOS has no service to install, so run `arc tls trust` yourself.

{{< cli "tls-status" >}}

## `arc tls status`

Shows the certificate directory and file paths. It creates the certificates if they are missing, and renews them if the server certificate expires within 30 days. It does not change any trust store.

## `arc tls trust`

Installs the CA certificate into the system and browser trust stores, so Firefox and Chromium-based browsers accept the dashboard. It uses `mkcert`, installing it and `libnss3-tools` with `apt-get` if missing, and may ask for your `sudo` password.

On macOS it installs nothing for you: run `brew install mkcert` first, and `brew install nss` as well if you use Firefox. The certificate goes into the system keychain. If it cannot be installed there, `arc tls trust` and `arc tls regenerate` exit with an error, and `regenerate` keeps the existing certificates when `mkcert` is missing. Restart `arc daemon foreground` afterwards if it is running: it loads the certificate only when it starts.

## `arc tls regenerate`

Deletes the certificate directory, creates new certificates and installs trust again. Anything else you put in that directory is deleted too.

## `arc tls export-ca`

Prints the path of the CA certificate, creating the certificates if needed, so you can import it by hand.

{{< cli "tls-export-ca" >}}
