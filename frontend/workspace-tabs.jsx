import { useLayoutEffect, useRef } from "react";

export function WorkspaceTabs({ tabs, active, onOpen, onClose }) {
  const list = useRef(null);

  useLayoutEffect(() => {
    const strip = list.current;
    const selected = strip.querySelector('[aria-selected="true"]')?.parentElement;
    if (!selected) return;
    const tab = selected.getBoundingClientRect();
    const viewport = strip.getBoundingClientRect();
    if (tab.left < viewport.left) strip.scrollLeft += tab.left - viewport.left;
    else if (tab.right > viewport.right) strip.scrollLeft += tab.right - viewport.right;
  }, [active, tabs.length]);

  function handleKey(event, index) {
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    let next;
    switch (event.key) {
      case "ArrowLeft": next = (index - 1 + tabs.length) % tabs.length; break;
      case "ArrowRight": next = (index + 1) % tabs.length; break;
      case "Home": next = 0; break;
      case "End": next = tabs.length - 1; break;
      case "Delete":
        if (tabs[index].view !== "products") onClose(tabs[index].view);
        event.preventDefault();
        return;
      default: return;
    }
    event.preventDefault();
    list.current.querySelectorAll('[role="tab"]')[next].focus({ preventScroll: true });
    onOpen(tabs[next].view);
  }

  return (
    <div ref={list} className="workspace-tablist" role="tablist" aria-label="工作台标签页">
      {tabs.map(({ view, panel, label, icon }, index) => {
        const selected = view === active;
        const closable = view !== "products";
        return (
          <div className="workspace-tab" data-active={selected} key={view} role="presentation">
            <button type="button" className="workspace-tab-label" id={`workspace-tab-${view}`} role="tab"
              aria-selected={selected} aria-controls={panel} tabIndex={selected ? 0 : -1}
              aria-keyshortcuts={closable ? "Delete" : undefined}
              onClick={() => onOpen(view)} onKeyDown={(event) => handleKey(event, index)}>
              <svg className="icon" aria-hidden="true"><use href={icon} /></svg>
              {label}
            </button>
            {closable && (
              <button type="button" className="workspace-tab-close" tabIndex={-1}
                aria-label={`关闭${label}标签页`} onClick={() => onClose(view)}>
                <svg className="icon" aria-hidden="true"><use href="#icon-close" /></svg>
              </button>
            )}
          </div>
        );
      })}
    </div>
  );
}
