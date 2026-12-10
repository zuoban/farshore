import { PlusIcon, SearchIcon, XIcon } from "lucide-react";
import { useRef, useState } from "react";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { Badge } from "./components/ui/badge.jsx";
import { Button } from "./components/ui/button.jsx";
import { Command, CommandGroup, CommandInput, CommandItem, CommandList } from "./components/ui/command.jsx";
import { Dialog, DialogContent, DialogTitle } from "./components/ui/dialog.jsx";
import { Empty, EmptyDescription, EmptyTitle } from "./components/ui/empty.jsx";
import { InputGroup, InputGroupAddon, InputGroupButton } from "./components/ui/input-group.jsx";
import { Kbd } from "./components/ui/kbd.jsx";

function normalize(text) {
  return text.normalize("NFKD").toLowerCase()
    .replace(/u\u0308/g, "v")
    .replace(/\p{M}+/gu, "")
    .replace(/([a-z])['’](?=[a-z])/g, "$1");
}

function commandOptions(items) {
  return items.map(({ label, hash, icon, pinyin }) => {
    const syllables = pinyin?.split(/\s+/) ?? [];
    return {
      label,
      hash,
      icon,
      search: normalize(`${label.replace(/\s+/g, "")} ${syllables.join("")} ${syllables.map((syllable) => syllable[0]).join("")}`),
    };
  });
}

function Palette({ groups, recent, close, select, onClosed }) {
  const [query, setQuery] = useState("");
  const search = useRef(null);
  const terms = normalize(query).match(/\S+/g);
  const visible = terms
    ? groups.map(({ title, options }) => ({ title, options: options.filter(({ search }) => terms.every((term) => search.includes(term))) }))
    : [{ title: "最近使用", options: recent }, ...groups.map(({ title, options }) => ({
      title, options: options.filter((option) => !recent.includes(option)),
    }))];
  const count = visible.reduce((total, { options }) => total + options.length, 0);

  return (
    <Dialog open onOpenChange={(open) => { if (!open) close(true); }}>
      <DialogContent id="command-palette" className="command-palette" showCloseButton={false}
        aria-describedby={undefined} onOpenAutoFocus={(event) => {
          event.preventDefault();
          search.current.focus();
        }} onEscapeKeyDown={(event) => {
          if (event.isComposing || event.keyCode === 229) event.preventDefault();
        }} onCloseAutoFocus={(event) => {
          event.preventDefault();
          onClosed();
        }}>
        <Command shouldFilter={false} vimBindings={false} label="搜索操作" className="dialog-form">
          <header className="dialog-header">
            <div className="tw:flex tw:items-baseline">
              <DialogTitle>快捷操作</DialogTitle>
              <Badge variant="secondary" className="tw:ml-2 tw:border-0 tw:text-[13px] tw:text-muted tw:tabular-nums" role="status">
                {count} 项操作
              </Badge>
            </div>
            <Button className="close-button" variant="ghost" type="button" aria-label="关闭" onClick={() => close(true)}>
              <XIcon className="icon" aria-hidden="true" />
            </Button>
          </header>
          <InputGroup className="tw:mx-4 tw:my-3 tw:w-auto tw:shrink-0">
            <InputGroupAddon className="tw:ps-3 tw:pe-0">
              <SearchIcon className="tw:size-4" aria-hidden="true" />
            </InputGroupAddon>
            <CommandInput groupControl className="tw:ps-2 tw:text-sm" ref={search} value={query} onValueChange={setQuery}
              placeholder="采购、caigou 或 cg" aria-description="支持名称、拼音和首字母，多个关键词用空格分开。"
              enterKeyHint="go" autoComplete="off" autoCapitalize="off" autoCorrect="off" spellCheck={false} />
            {query && (
              <InputGroupAddon align="inline-end">
                <InputGroupButton className="tw:min-h-compact tw:text-accent"
                  onKeyDown={(event) => {
                    if (event.key === "Enter") event.stopPropagation();
                  }}
                  onClick={() => {
                    setQuery("");
                    search.current.focus();
                  }}>清除</InputGroupButton>
              </InputGroupAddon>
            )}
          </InputGroup>
          <CommandList className="command-results" label="匹配的操作">
            {visible.map(({ title, options }) => options.length > 0 && (
              <CommandGroup key={title} heading={title}>
                {options.map((option) => {
                  const { icon: Icon, hash, label } = option;
                  return (
                    <CommandItem key={hash} value={hash} className="command-option" onSelect={() => select(option)}>
                      <Icon className="icon" aria-hidden="true" />
                      {label}
                    </CommandItem>
                  );
                })}
              </CommandGroup>
            ))}
            {!count && (
              <Empty id="command-empty" className="tw:min-h-0 tw:gap-1 tw:px-4 tw:pt-4 tw:pb-7" role="status">
                <EmptyTitle className="tw:text-sm tw:font-semibold">没有匹配的操作</EmptyTitle>
                <EmptyDescription>试试「采购」、caigou 或 cg。</EmptyDescription>
              </Empty>
            )}
          </CommandList>
          {count > 0 && (
            <footer className="command-keys"><span><Kbd>↑</Kbd> <Kbd>↓</Kbd> 选择</span><span><Kbd>Enter</Kbd> 打开</span><span><Kbd>Esc</Kbd> 关闭</span></footer>
          )}
        </Command>
      </DialogContent>
    </Dialog>
  );
}

export function createCommandPalette(navigationItems, createLinks, fallbackFocus, currentHash) {
  const root = createRoot(document.createElement("div"));
  const groups = [
    { title: "前往页面", options: commandOptions(navigationItems.map((item) => ({ ...item, hash: `#${item.view}` }))) },
    { title: "新建表单", options: commandOptions(Array.from(createLinks, (link) => ({
      label: link.textContent.trim(), hash: link.hash, icon: PlusIcon, pinyin: link.dataset.pinyin,
    }))) },
  ];
  const maxRecent = 3;
  const history = [];
  let active;

  function close(restoreFocus = false) {
    if (!active) return;
    active.restoreFocus = restoreFocus;
    active = undefined;
    flushSync(() => root.render(null));
  }

  return {
    get open() { return Boolean(active); },
    close,
    reset() {
      close();
      history.length = 0;
    },
    show(opener) {
      const session = { restoreFocus: false };
      active = session;
      const recent = history.filter((entry) => entry.hash !== currentHash()).slice(0, maxRecent);
      flushSync(() => root.render(
        <Palette groups={groups} recent={recent} close={close} select={(option) => {
          const index = history.indexOf(option);
          if (index !== -1) history.splice(index, 1);
          history.unshift(option);
          if (history.length > maxRecent + 1) history.pop();
          const sameRoute = currentHash() === option.hash;
          close(sameRoute);
          if (!sameRoute) location.hash = option.hash;
        }} onClosed={() => {
          if (session.restoreFocus && !active && !document.querySelector('[data-slot="dialog-content"]')) {
            (opener?.getClientRects().length ? opener : fallbackFocus())?.focus({ preventScroll: true });
          }
        }} />
      ));
    },
  };
}
