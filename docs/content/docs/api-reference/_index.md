+++
title = "API Reference"
description = "REST API endpoints served by the Arcanum dashboard server."
icon = "api"
draft = false
toc = true
weight = 300
tags = ["api"]
+++

The daemon that serves the dashboard also serves a REST API under `/api`, by default at `https://localhost:8420/api`.

## Authentication

Send the daemon's token as `Authorization: Bearer <token>`. See [Access and Errors](access/) for where the token comes from.
