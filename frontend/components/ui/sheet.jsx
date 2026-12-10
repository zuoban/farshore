import { Dialog as SheetPrimitive } from "radix-ui";
import { XIcon } from "lucide-react";
import { cn } from "../../lib/utils.js";
import { Button } from "./button.jsx";
import { DialogOverlay } from "./dialog.jsx";

const Sheet = SheetPrimitive.Root;
const SheetTrigger = SheetPrimitive.Trigger;
const SheetTitle = SheetPrimitive.Title;

function SheetContent({ className, children, ...props }) {
  return (
    <SheetPrimitive.Portal>
      <DialogOverlay />
      <SheetPrimitive.Content
        data-slot="sheet-content"
        className={cn(
          "tw:fixed tw:inset-y-0 tw:right-0 tw:z-50 tw:flex tw:w-[calc(100%-2rem)] tw:max-w-[340px] tw:flex-col tw:gap-4 tw:overflow-y-auto tw:overscroll-contain tw:border-l tw:bg-background tw:p-4 tw:shadow-lg tw:outline-none tw:motion-safe:animate-in tw:motion-safe:slide-in-from-right",
          className,
        )}
        {...props}
      >
        {children}
        <SheetPrimitive.Close data-slot="sheet-close" asChild>
          <Button type="button" variant="ghost" size="icon" className="tw:absolute tw:top-3 tw:right-3" aria-label="关闭导航"><XIcon /></Button>
        </SheetPrimitive.Close>
      </SheetPrimitive.Content>
    </SheetPrimitive.Portal>
  );
}

export { Sheet, SheetContent, SheetTitle, SheetTrigger };
