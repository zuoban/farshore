import { Slot } from "radix-ui";
import { cn } from "../../lib/utils.js";
import { Button } from "./button.jsx";

function Attachment({ className, state = "done", ...props }) {
  return <div data-slot="attachment" data-state={state}
    className={cn("tw:group/attachment tw:relative tw:isolate tw:flex tw:max-w-full tw:min-w-0 tw:shrink-0 tw:flex-col tw:rounded-md tw:border tw:bg-card tw:text-card-foreground tw:transition-colors tw:focus-within:ring-1 tw:focus-within:ring-ring/50 tw:data-[state=idle]:border-dashed tw:data-[state=error]:border-destructive/50", className)}
    {...props} />;
}

function AttachmentMedia({ className, ...props }) {
  return <div data-slot="attachment-media"
    className={cn("tw:relative tw:flex tw:size-full tw:items-center tw:justify-center tw:overflow-hidden tw:rounded-[inherit] tw:bg-rail", className)}
    {...props} />;
}

function AttachmentActions({ className, ...props }) {
  return <div data-slot="attachment-actions"
    className={cn("tw:absolute tw:top-1 tw:right-1 tw:z-20 tw:flex tw:items-center", className)}
    {...props} />;
}

function AttachmentAction({ variant = "ghost", size = "icon-xs", ...props }) {
  return <Button data-slot="attachment-action" variant={variant} size={size} type="button" {...props} />;
}

function AttachmentTrigger({ className, asChild = false, ...props }) {
  const Component = asChild ? Slot.Root : "button";
  return <Component data-slot="attachment-trigger" type={asChild ? undefined : "button"}
    className={cn("tw:absolute tw:inset-0 tw:z-10 tw:outline-none", className)} {...props} />;
}

export { Attachment, AttachmentAction, AttachmentActions, AttachmentMedia, AttachmentTrigger };
