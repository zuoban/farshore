import { createRoot } from "react-dom/client";
import { ChevronDownIcon } from "lucide-react";
import {
  AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription,
  AlertDialogFooter, AlertDialogHeader, AlertDialogTitle,
} from "./components/ui/alert-dialog.jsx";
import { Button } from "./components/ui/button.jsx";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "./components/ui/collapsible.jsx";
import { FieldLabel } from "./components/ui/field.jsx";
import { RadioGroup, RadioGroupItem } from "./components/ui/radio-group.jsx";

export function Disclosure({ label, className, children }) {
  return (
    <Collapsible className={className}>
      <CollapsibleTrigger asChild>
        <Button type="button" variant="ghost" className="tw:group tw:-ml-2 tw:px-2 tw:font-semibold">
          <ChevronDownIcon className="tw:group-data-[state=open]:rotate-180" />{label}
        </Button>
      </CollapsibleTrigger>
      <CollapsibleContent forceMount className="tw:data-[state=closed]:hidden">{children}</CollapsibleContent>
    </Collapsible>
  );
}

export function ImportConflictOptions() {
  return (
    <RadioGroup name="onConflict" defaultValue="skip" aria-labelledby="import-conflict-label">
      <div className="product-check">
        <RadioGroupItem id="import-conflict-skip" value="skip" />
        <FieldLabel className="tw:w-auto tw:flex-1 tw:self-stretch tw:content-center" htmlFor="import-conflict-skip"><strong>跳过</strong>，保留本机档案</FieldLabel>
      </div>
      <div className="product-check">
        <RadioGroupItem id="import-conflict-overwrite" value="overwrite" />
        <FieldLabel className="tw:w-auto tw:flex-1 tw:self-stretch tw:content-center" htmlFor="import-conflict-overwrite"><strong>覆盖</strong>，用包内资料替换本机档案，包括全部 SKU 和图片</FieldLabel>
      </div>
    </RadioGroup>
  );
}

let confirmation;
let confirmationRoot;

function finishConfirmation(accepted) {
  const entry = confirmation;
  if (!entry) return;
  confirmation = undefined;
  confirmationRoot.render(null);
  entry.resolve(accepted);
}

export function cancelConfirmation() {
  if (!confirmation) return;
  confirmation.restoreFocus = false;
  finishConfirmation(false);
}

export function confirmAction({ title, description, action, destructive = true }) {
  if (confirmation) return Promise.resolve(false);
  confirmationRoot ??= createRoot(document.createElement("div"));
  return new Promise((resolve) => {
    const opener = document.activeElement;
    const entry = { resolve, restoreFocus: true };
    confirmation = entry;
    confirmationRoot.render(
      <AlertDialog open onOpenChange={(open) => {
        if (!open) finishConfirmation(false);
      }}>
        <AlertDialogContent
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            if (entry.restoreFocus && !confirmation && document.activeElement === document.body &&
                opener?.getClientRects().length && !opener.disabled && !opener.closest("[inert]")) {
              opener.focus({ preventScroll: true });
            }
          }}>
          <AlertDialogHeader>
            <AlertDialogTitle>{title}</AlertDialogTitle>
            <AlertDialogDescription>{description}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>取消</AlertDialogCancel>
            <AlertDialogAction variant={destructive ? "destructive" : "default"} onClick={() => finishConfirmation(true)}>
              {action}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>,
    );
  });
}
