import { useLayoutEffect, useRef } from "react";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { Button } from "./components/ui/button.jsx";
import { Dialog, DialogContent, DialogFooter, DialogTitle } from "./components/ui/dialog.jsx";

let active;
let dialogRoot;

export function FormDialogFooter({ dialogId, secondaryAction, children }) {
  return (
    <DialogFooter className="dialog-footer tw:flex-row">
      {secondaryAction}
      <div className="tw:ml-auto tw:flex tw:gap-2">
        <Button variant="outline" type="button" data-close={dialogId}>取消</Button>
        {children}
      </div>
    </DialogFooter>
  );
}

function FormBody({ element, parent, next }) {
  const mount = useRef(null);

  useLayoutEffect(() => {
    mount.current.append(element);
    element.hidden = false;
    return () => {
      element.hidden = true;
      parent.insertBefore(element, next);
    };
  }, [element, parent, next]);

  return <div ref={mount} />;
}

function FormDialog({ entry }) {
  const { element, opener, initialFocus } = entry;
  const titleId = element.getAttribute("aria-labelledby");

  return (
    <Dialog open onOpenChange={(open) => {
      if (!open && element.dispatchEvent(new Event("cancel", { cancelable: true }))) closeFormDialog(element);
    }}>
      <DialogContent className="form-dialog-content" showCloseButton={false}
        aria-labelledby={titleId} aria-describedby={undefined}
        onInteractOutside={(event) => event.preventDefault()}
        onOpenAutoFocus={(event) => {
          const target = initialFocus;
          if (!target || target.disabled) return;
          event.preventDefault();
          target.focus();
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          if (!active && document.activeElement === document.body &&
              !document.querySelector('[data-slot="dialog-content"]') && opener?.isConnected) {
            opener.focus({ preventScroll: true });
          }
        }}>
        <DialogTitle className="tw:sr-only" aria-hidden="true">{document.getElementById(titleId).textContent}</DialogTitle>
        <FormBody element={element} parent={entry.parent} next={entry.next} />
      </DialogContent>
    </Dialog>
  );
}

export function isFormDialogOpen(element) {
  return active === element;
}

export function openFormDialog(element, initialFocus) {
  if (active) return;
  const entry = {
    element, initialFocus, parent: element.parentNode,
    next: element.nextSibling, opener: document.activeElement,
  };
  active = element;
  dialogRoot ??= createRoot(document.createElement("div"));
  flushSync(() => dialogRoot.render(<FormDialog entry={entry} />));
}

export function closeFormDialog(element) {
  if (active !== element) return;
  active = undefined;
  flushSync(() => dialogRoot.render(null));
  element.dispatchEvent(new Event("close"));
}
