"use client";

import * as React from "react";
import * as ScrollAreaPrimitive from "@radix-ui/react-scroll-area";

import { cn } from "@loom/utils";

/**
 * Overrides the inline `display: table` Radix sets on the viewport's content
 * wrapper. A table box sizes to its max-content width, so a `truncate` child
 * grows the wrapper instead of clipping — every ellipsis in the app silently
 * became a horizontal overflow.
 *
 * Applied unconditionally rather than behind a prop because `ScrollArea` renders
 * `<ScrollBar />` with the default `orientation="vertical"` and exposes no way to
 * change it, so no consumer of this component can be relying on the table box to
 * measure horizontal scroll width. Reach for `ScrollBar` directly if you ever
 * need a horizontal one, and revisit this then.
 *
 * The `!` is load-bearing: Radix writes `display: table` as an inline style, and
 * a class cannot beat an inline style without it.
 */
const VIEWPORT_CONTENT_BLOCK = "[&>div]:block!";

function ScrollArea({
  className,
  children,
  ...props
}: Readonly<React.ComponentProps<typeof ScrollAreaPrimitive.Root>>) {
  return (
    <ScrollAreaPrimitive.Root
      data-slot="scroll-area"
      className={cn("relative", className)}
      {...props}
    >
      <ScrollAreaPrimitive.Viewport
        data-slot="scroll-area-viewport"
        className={cn(
          "focus-visible:ring-ring/50 size-full rounded-[inherit] transition-[color,box-shadow] outline-none focus-visible:ring-[3px] focus-visible:outline-1",
          VIEWPORT_CONTENT_BLOCK,
        )}
      >
        {children}
      </ScrollAreaPrimitive.Viewport>
      <ScrollBar />
      <ScrollAreaPrimitive.Corner />
    </ScrollAreaPrimitive.Root>
  );
}

function ScrollBar({
  className,
  orientation = "vertical",
  ...props
}: Readonly<React.ComponentProps<typeof ScrollAreaPrimitive.ScrollAreaScrollbar>>) {
  return (
    <ScrollAreaPrimitive.ScrollAreaScrollbar
      data-slot="scroll-area-scrollbar"
      orientation={orientation}
      className={cn(
        "flex touch-none p-px transition-colors select-none",
        orientation === "vertical" &&
          "h-full w-2.5 border-l border-l-transparent",
        orientation === "horizontal" &&
          "h-2.5 flex-col border-t border-t-transparent",
        className,
      )}
      {...props}
    >
      <ScrollAreaPrimitive.ScrollAreaThumb
        data-slot="scroll-area-thumb"
        className="bg-border relative flex-1 rounded-full"
      />
    </ScrollAreaPrimitive.ScrollAreaScrollbar>
  );
}

export { ScrollArea, ScrollBar };
