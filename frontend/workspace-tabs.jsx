import { XIcon } from "lucide-react";
import { useLayoutEffect, useRef } from "react";
import { Button } from "./components/ui/button.jsx";
import { Tabs, TabsList, TabsTrigger } from "./components/ui/tabs.jsx";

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

  return (
    <Tabs value={active} onValueChange={onOpen}>
      <TabsList ref={list} className="workspace-tablist tw:w-full tw:justify-start tw:h-auto!" variant="line" aria-label="工作台标签页">
        {tabs.map(({ view, panel, label, icon: Icon }) => {
          const closable = view !== "products";
          return (
            <div className="workspace-tab" data-active={view === active} key={view} role="presentation">
              <TabsTrigger type="button" value={view} className="workspace-tab-label tw:h-auto tw:after:hidden"
                id={`workspace-tab-${view}`} aria-controls={panel} aria-keyshortcuts={closable ? "Delete" : undefined}
                onKeyDown={(event) => {
                  if (closable && event.key === "Delete" && !event.altKey && !event.ctrlKey && !event.metaKey && !event.shiftKey) {
                    event.preventDefault();
                    onClose(view);
                  }
                }}>
                <Icon className="icon" aria-hidden="true" />
                {label}
              </TabsTrigger>
              {closable && (
                <Button type="button" variant="ghost" size="icon-sm" className="workspace-tab-close" tabIndex={-1}
                  aria-label={`关闭${label}标签页`} onClick={() => onClose(view)}>
                  <XIcon className="icon" aria-hidden="true" />
                </Button>
              )}
            </div>
          );
        })}
      </TabsList>
    </Tabs>
  );
}
