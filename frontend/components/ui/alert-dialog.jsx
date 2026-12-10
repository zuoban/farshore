import { AlertDialog as AlertDialogPrimitive } from "radix-ui";
import { cn } from "../../lib/utils.js";
import { Button } from "./button.jsx";
import { DialogFooter, DialogHeader, DialogOverlay } from "./dialog.jsx";

const AlertDialog = AlertDialogPrimitive.Root;

function AlertDialogContent({ className, ...props }) {
  return (
    <AlertDialogPrimitive.Portal>
      <DialogOverlay />
      <AlertDialogPrimitive.Content
        data-slot="alert-dialog-content"
        className={cn(
          "tw:fixed tw:top-1/2 tw:left-1/2 tw:z-50 tw:grid tw:w-[calc(100%-2rem)] tw:max-w-lg tw:max-h-[calc(100dvh-2rem)] tw:-translate-1/2 tw:gap-4 tw:overflow-y-auto tw:rounded-overlay tw:border tw:bg-background tw:p-6 tw:shadow-overlay tw:outline-none",
          className,
        )}
        {...props}
      />
    </AlertDialogPrimitive.Portal>
  );
}

function AlertDialogTitle(props) {
  return <AlertDialogPrimitive.Title data-slot="alert-dialog-title" className="tw:wrap-anywhere tw:text-lg tw:font-semibold" {...props} />;
}

function AlertDialogDescription(props) {
  return <AlertDialogPrimitive.Description data-slot="alert-dialog-description" className="tw:wrap-anywhere tw:text-sm tw:text-muted-foreground" {...props} />;
}

function AlertDialogAction({ variant = "default", ...props }) {
  return <AlertDialogPrimitive.Action asChild><Button variant={variant} {...props} /></AlertDialogPrimitive.Action>;
}

function AlertDialogCancel(props) {
  return <AlertDialogPrimitive.Cancel asChild><Button variant="outline" {...props} /></AlertDialogPrimitive.Cancel>;
}

export {
  AlertDialog, AlertDialogContent, AlertDialogTitle, AlertDialogDescription,
  AlertDialogAction, AlertDialogCancel, DialogHeader as AlertDialogHeader, DialogFooter as AlertDialogFooter,
};
