import { Slot } from "radix-ui";
import { cn } from "../../lib/utils.js";

function Sidebar({ className, ...props }) {
  return <aside data-slot="sidebar" className={cn("tw:flex tw:flex-col tw:bg-sidebar tw:text-sidebar-text", className)} {...props} />;
}

function SidebarContent({ className, ...props }) {
  return <nav data-slot="sidebar-content" className={cn("tw:flex tw:min-h-0 tw:flex-1 tw:flex-col tw:gap-3.5", className)} {...props} />;
}

function SidebarGroup(props) {
  return <div data-slot="sidebar-group" role="group" {...props} />;
}

function SidebarGroupLabel(props) {
  return <div data-slot="sidebar-group-label" className="tw:px-2.5 tw:py-1 tw:text-xs tw:text-sidebar-muted" {...props} />;
}

function SidebarMenu(props) {
  return <ul data-slot="sidebar-menu" role="list" className="tw:m-0 tw:grid tw:list-none tw:gap-[3px] tw:p-0" {...props} />;
}

function SidebarMenuItem(props) {
  return <li data-slot="sidebar-menu-item" {...props} />;
}

function SidebarMenuButton({ asChild, isActive = false, className, ...props }) {
  const Component = asChild ? Slot.Root : "button";
  return (
    <Component data-slot="sidebar-menu-button" data-active={isActive}
      className={cn(
        "tw:relative tw:flex tw:min-h-compact tw:w-full tw:items-center tw:gap-2.5 tw:rounded-control tw:border tw:border-transparent tw:px-3 tw:py-1 tw:text-left tw:font-medium tw:whitespace-nowrap tw:text-sidebar-text tw:transition-colors tw:hover:bg-sidebar-panel tw:hover:text-white",
        "tw:data-[active=true]:bg-[#294472] tw:data-[active=true]:font-semibold tw:data-[active=true]:text-white",
        "tw:data-[active=true]:before:absolute tw:data-[active=true]:before:inset-y-[9px] tw:data-[active=true]:before:left-0 tw:data-[active=true]:before:w-[3px] tw:data-[active=true]:before:rounded-[2px] tw:data-[active=true]:before:bg-[#9eb8ff]",
        className,
      )}
      {...props} />
  );
}

export { Sidebar, SidebarContent, SidebarGroup, SidebarGroupLabel, SidebarMenu, SidebarMenuButton, SidebarMenuItem };
