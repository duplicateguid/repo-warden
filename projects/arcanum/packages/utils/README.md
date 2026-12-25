# @loom/utils

Shared utility functions for the Loom ecosystem.

## Exports

### `cn(...inputs: ClassValue[]): string`

Merges class names using `clsx` and `tailwind-merge`. Handles conditional classes and deduplicates Tailwind utilities.

```tsx
import { cn } from "@loom/utils";

cn("px-4 py-2", isActive && "bg-primary", className);
```

## Dependencies

- `clsx` — conditional class composition
- `tailwind-merge` — intelligent Tailwind class deduplication
