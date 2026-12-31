+++
title = "Dashboard"
description = "Every view of the web dashboard and what you can do in it."
icon = "dashboard"
draft = false
toc = true
weight = 150
tags = ["dashboard"]
+++

The dashboard is Arcanum's web interface. It runs from the `arc` daemon and, by default, is served only to your own machine. To start and open it, see [Opening the dashboard](../getting-started/dashboard/).

## Getting around

The bar at the top of every view holds the same things.

| Item | What it does |
|------|--------------|
| Arcanum logo | Returns to Repositories. Its tooltip shows the version |
| View icons | Open [Repositories](repositories/), [Pull Requests](pull-requests/), [Familiars](familiars/), [Clusters](clusters/), [Codex](codex/), [Stats](stats/), [Achievements](achievements/) and [Settings](settings/) |
| Search box | Filters the current view. Only views with something to filter show it; `Esc` clears it |
| Docs status | Shown while a repository's documentation is being served: a link to the site and **Stop docs** |
| Jobs | Shown while a [background job](jobs/) runs or has just ended: how many, and a short list of them |
| Summons count | The agent sessions that are waiting for you. Selecting it opens them in [Familiars](familiars/) |
| Bell | The [notifications](settings/#the-notification-bell) you have received |

Some icons are shown only when they have something to offer: Familiars and Clusters follow their [aspects](../plugins/aspects/), and Achievements also needs a tracked repository built with golem.

Two keys work throughout: `Esc` returns to Repositories (unless you are typing, a dialog is open or several [familiars](familiars/) are marked), and `Ctrl+K` (`Cmd+K` on macOS) opens the [cantrip palette](cantrip-palette/).

## When a view crashes

If a view fails to draw, its place shows the error and a **Reload** button, which loads the page again. The bar at the top keeps working, so you can also open another view. If the whole dashboard fails, the same message fills the window. In a repository's Security and Achievements tabs the button is **Try Again**: it redraws only that tab. These errors are counted in [Stats](stats/).
