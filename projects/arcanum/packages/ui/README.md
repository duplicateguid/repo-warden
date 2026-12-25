# @loom/ui

Shared UI component library for the Loom ecosystem. Built on [shadcn/ui](https://ui.shadcn.com/) with Radix primitives, Tailwind CSS v4, and class-variance-authority.

## Components (48)

accordion, alert-dialog, alert, aspect-ratio, avatar, badge, breadcrumb, button, calendar, card, carousel, chart, checkbox, collapsible, command, confirm-dialog, context-menu, dialog, drawer, dropdown-menu, form, hover-card, input-otp, input, label, menubar, navigation-menu, pagination, popover, progress, radio-group, resizable, scroll-area, select, separator, sheet, sidebar, skeleton, slider, sonner, switch, table, tabs, textarea, toggle-group, toggle, tooltip, use-mobile

## Usage

Import individual components:

```tsx
import { Button } from "@loom/ui/button";
import { Avatar, AvatarFallback, AvatarImage } from "@loom/ui/avatar";
import { cn } from "@loom/utils";
```

## Requirements

- pnpm workspace (consumed via `workspace:*` protocol)
- React 18+
- Tailwind CSS v4
- Theme CSS variables (see the consuming app's `theme.css`)

## Tailwind Source Scanning

Consuming apps must include this package in their Tailwind source directive:

```css
@source '../../packages/ui/src/**/*.{ts,tsx}';
```

## Architecture

- **No build step** — TypeScript source consumed directly via workspace protocol
- **Peer dependencies** — React and React DOM provided by the consuming app
- **Internal utilities** — Uses `@loom/utils` for the `cn()` helper
- **Individual exports** — Each component is a separate export path to enable tree-shaking
