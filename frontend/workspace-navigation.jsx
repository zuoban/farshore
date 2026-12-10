import {
  ArrowLeftRightIcon, CalculatorIcon, ChevronDownIcon, GlobeIcon, ListIcon, LogOutIcon,
  PackageIcon, PlugIcon, ReceiptIcon, SearchIcon, TagIcon,
} from "lucide-react";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { Button } from "./components/ui/button.jsx";
import { Kbd } from "./components/ui/kbd.jsx";
import { Sheet, SheetContent, SheetTitle, SheetTrigger } from "./components/ui/sheet.jsx";
import {
  Sidebar, SidebarContent, SidebarGroup, SidebarGroupLabel, SidebarMenu, SidebarMenuButton, SidebarMenuItem,
} from "./components/ui/sidebar.jsx";

const groups = [
  { label: "商品与采购", items: [
    { view: "products", label: "商品档案", icon: PackageIcon, pinyin: "shang pin dang an" },
    { view: "categories", label: "商品分类", icon: ListIcon, pinyin: "shang pin fen lei" },
    { view: "purchase-orders", label: "采购单", icon: ReceiptIcon, pinyin: "cai gou dan" },
  ] },
  { label: "定价与利润", items: [
    { view: "pricing", label: "商品定价", icon: TagIcon, pinyin: "shang pin ding jia" },
    { view: "order-profit", label: "订单利润", icon: CalculatorIcon, pinyin: "ding dan li run" },
  ] },
  { label: "设置", items: [
    { view: "markets", label: "市场与平台", icon: GlobeIcon, pinyin: "shi chang yu ping tai" },
    { view: "rates", label: "汇率", icon: ArrowLeftRightIcon, pinyin: "hui lü" },
    { view: "shipping-mark", label: "唛头配置", icon: TagIcon, pinyin: "mai tou pei zhi" },
    { view: "mcp", label: "MCP 配置", icon: PlugIcon, pinyin: "m c p pei zhi" },
  ] },
];

export const navigationItems = groups.flatMap(({ items }) => items);

function NavigationMenu({ className, current, onNavigate, onCommand, onLogout, logoutRequired }) {
  const shortcut = /Mac|iOS|iPhone|iPad|iPod/i.test(navigator.userAgentData?.platform || navigator.platform) ? "⌘K" : "Ctrl+K";
  return (
    <SidebarContent className={className} aria-label="工作台">
      <Button className="secondary tw:justify-start" type="button" variant="outline"
        aria-haspopup="dialog" aria-controls="command-palette" aria-keyshortcuts="Meta+K Control+K"
        onClick={(event) => onCommand(event.currentTarget)}>
        <SearchIcon className="icon" aria-hidden="true" />
        快捷操作
        <Kbd className="tw:ms-auto tw:border-sidebar-line tw:bg-sidebar-panel tw:px-1.25 tw:text-[11px] tw:text-sidebar-muted" aria-hidden="true">{shortcut}</Kbd>
      </Button>
      {groups.map(({ label, items }) => (
        <SidebarGroup key={label} aria-label={label}>
          <SidebarGroupLabel>{label}</SidebarGroupLabel>
          <SidebarMenu>
            {items.map(({ view, label, icon: Icon }) => (
              <SidebarMenuItem key={view}>
                <SidebarMenuButton asChild isActive={current === view}>
                  <a href={`#${view}`} aria-current={current === view ? "page" : undefined} onClick={(event) => onNavigate(event, view)}>
                    <Icon className="icon" aria-hidden="true" />{label}
                  </a>
                </SidebarMenuButton>
              </SidebarMenuItem>
            ))}
          </SidebarMenu>
        </SidebarGroup>
      ))}
      {logoutRequired && (
        <SidebarMenuButton type="button" className="tw:mt-auto" onClick={onLogout}>
          <LogOutIcon className="icon" aria-hidden="true" />退出工作台
        </SidebarMenuButton>
      )}
    </SidebarContent>
  );
}

export function mountWorkspaceNavigation(container, actions) {
  const root = createRoot(container);
  const mobile = window.matchMedia("(max-width: 760px)");
  let open = false;
  let current = "products";
  let logoutRequired = false;
  let restoreFocus = true;

  function close() {
    if (!open) return;
    open = false;
    restoreFocus = false;
    flushSync(render);
  }

  function render() {
    const menuProps = { current, logoutRequired, ...actions };
    const currentLabel = navigationItems.find(({ view }) => view === current).label;
    root.render(
      <Sidebar className="sidebar">
        <a href="#products" className="brand" aria-label="Farshore 远岸">
          <span className="brand-mark" aria-hidden="true" /><span>Farshore <small>远岸</small></span>
        </a>
        <Button className="secondary command-mobile-trigger" type="button" variant="outline"
          aria-label="搜索快捷操作" aria-haspopup="dialog" aria-controls="command-palette"
          onClick={(event) => actions.onCommand(event.currentTarget)}>
          <SearchIcon className="icon" aria-hidden="true" />
        </Button>
        <Sheet open={open} onOpenChange={(next) => {
          if (next && !mobile.matches) return;
          restoreFocus = true;
          open = next;
          render();
        }}>
          <SheetTrigger asChild>
            <Button className="nav-toggle secondary" type="button" variant="outline">
              <span className="tw:sr-only">切换栏目：</span>
              <span className="tw:truncate">{currentLabel}</span><ChevronDownIcon />
            </Button>
          </SheetTrigger>
          <SheetContent className="navigation-sheet" aria-describedby={undefined}
            onCloseAutoFocus={(event) => {
              if (!restoreFocus || !mobile.matches) event.preventDefault();
            }}>
            <SheetTitle className="tw:pr-10 tw:leading-9 tw:font-semibold">工作台导航</SheetTitle>
            <NavigationMenu {...menuProps} className="tw:overflow-y-auto" />
          </SheetContent>
        </Sheet>
        <NavigationMenu {...menuProps} className="desktop-navigation" />
      </Sidebar>,
    );
  }

  mobile.addEventListener("change", close);
  flushSync(render);
  return {
    close,
    setCurrent(view) {
      if (current === view) return;
      current = view;
      render();
    },
    setLogoutRequired(required) {
      logoutRequired = required;
      render();
    },
  };
}
