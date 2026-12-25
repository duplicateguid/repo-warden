"use client";

import * as React from "react";
import { GripVerticalIcon } from "lucide-react";
import * as ResizablePrimitive from "react-resizable-panels";

import { cn } from "@loom/utils";

// react-resizable-panels v4 renamed PanelGroup -> Group and PanelResizeHandle ->
// Separator, and no longer emits a direction data attribute. Publish it here so
// the orientation-dependent styles below have something to key off.
function ResizablePanelGroup({
  className,
  orientation = "horizontal",
  ...props
}: Readonly<React.ComponentProps<typeof ResizablePrimitive.Group>>) {
  return (
    <ResizablePrimitive.Group
      data-slot="resizable-panel-group"
      data-panel-group-direction={orientation}
      orientation={orientation}
      className={cn(
        "flex h-full w-full data-[panel-group-direction=vertical]:flex-col",
        className,
      )}
      {...props}
    />
  );
}

function ResizablePanel({
  ...props
}: Readonly<React.ComponentProps<typeof ResizablePrimitive.Panel>>) {
  return <ResizablePrimitive.Panel data-slot="resizable-panel" {...props} />;
}

function ResizableHandle({
  withHandle,
  className,
  ...props
}: Readonly<React.ComponentProps<typeof ResizablePrimitive.Separator> & {
  withHandle?: boolean;
}>) {
  return (
    <ResizablePrimitive.Separator
      data-slot="resizable-handle"
      className={cn(
        "bg-border focus-visible:ring-ring relative flex w-px items-center justify-center after:absolute after:inset-y-0 after:left-1/2 after:w-1 after:-translate-x-1/2 focus-visible:ring-1 focus-visible:ring-offset-1 focus-visible:outline-hidden [[data-panel-group-direction=vertical]_&]:h-px [[data-panel-group-direction=vertical]_&]:w-full [[data-panel-group-direction=vertical]_&]:after:left-0 [[data-panel-group-direction=vertical]_&]:after:h-1 [[data-panel-group-direction=vertical]_&]:after:w-full [[data-panel-group-direction=vertical]_&]:after:-translate-y-1/2 [[data-panel-group-direction=vertical]_&]:after:translate-x-0 [[data-panel-group-direction=vertical]_&>div]:rotate-90",
        className,
      )}
      {...props}
    >
      {withHandle && (
        <div className="bg-border z-10 flex h-4 w-3 items-center justify-center rounded-xs border">
          <GripVerticalIcon className="size-2.5" />
        </div>
      )}
    </ResizablePrimitive.Separator>
  );
}

export { ResizablePanelGroup, ResizablePanel, ResizableHandle };
