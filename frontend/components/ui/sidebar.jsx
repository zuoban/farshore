import { Slot } from "radix-ui";
import { cn } from "../../lib/utils.js";

function Sidebar({ className, ...props }) {
  return <aside data-slot="sidebar" className={cn("tw:flex tw:flex-col tw:bg-rail tw:text-body", className)} {...props} />;
}

function SidebarContent({ className, ...props }) {
  return <nav data-slot="sidebar-content" className={cn("tw:flex tw:min-h-0 tw:flex-1 tw:flex-col tw:gap-4", className)} {...props} />;
}

function SidebarGroup(props) {
  return <div data-slot="sidebar-group" role="group" {...props} />;
}

function SidebarGroupLabel(props) {
  return <div data-slot="sidebar-group-label" className="tw:px-3 tw:pb-2 tw:text-xs tw:text-muted" {...props} />;
}

function SidebarMenu(props) {
  return <ul data-slot="sidebar-menu" role="list" className="tw:m-0 tw:grid tw:list-none tw:gap-1 tw:p-0" {...props} />;
}

function SidebarMenuItem(props) {
  return <li data-slot="sidebar-menu-item" {...props} />;
}

function SidebarMenuButton({ asChild, isActive = false, className, ...props }) {
  const Component = asChild ? Slot.Root : "button";
  return (
    <Component data-slot="sidebar-menu-button" data-active={isActive}
      className={cn(
        "tw:relative tw:flex tw:min-h-compact tw:w-full tw:items-center tw:gap-2 tw:rounded-control tw:px-3 tw:py-1 tw:text-left tw:font-medium tw:whitespace-nowrap tw:text-body tw:transition-colors tw:hover:bg-raised tw:hover:text-ink",
        "tw:data-[active=true]:bg-accent-soft tw:data-[active=true]:text-accent",
        "tw:data-[active=true]:before:absolute tw:data-[active=true]:before:inset-y-3 tw:data-[active=true]:before:start-0 tw:data-[active=true]:before:w-0.5 tw:data-[active=true]:before:rounded-[2px] tw:data-[active=true]:before:bg-accent",
        className,
      )}
      {...props} />
  );
}

export { Sidebar, SidebarContent, SidebarGroup, SidebarGroupLabel, SidebarMenu, SidebarMenuButton, SidebarMenuItem };
