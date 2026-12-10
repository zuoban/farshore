import { cn } from "../../lib/utils.js";
import { Button } from "./button.jsx";
import { Input, inputProps } from "./input.jsx";

const groupClass = "tw:relative tw:flex tw:min-h-control tw:w-full tw:min-w-0 tw:items-center tw:rounded-md tw:border tw:border-input tw:bg-background tw:shadow-xs tw:transition-[color,box-shadow] tw:has-[[data-slot=input-group-control]:focus-visible]:border-ring tw:has-[[data-slot=input-group-control]:focus-visible]:ring-[3px] tw:has-[[data-slot=input-group-control]:focus-visible]:ring-ring/50";
const addonClass = "tw:flex tw:shrink-0 tw:items-center tw:gap-1 tw:px-2 tw:text-muted-foreground";
const controlClass = "tw:min-h-[calc(var(--tw-spacing-control)-2px)] tw:flex-1 tw:rounded-none tw:border-0 tw:bg-transparent tw:shadow-none tw:focus-visible:ring-0";

function inputGroupProps(className) {
  return { "data-slot": "input-group", role: "group", className: cn(groupClass, className) };
}

function inputGroupAddonProps(className, align = "inline-start") {
  return {
    "data-slot": "input-group-addon",
    "data-align": align,
    className: cn(addonClass, align === "inline-end" ? "tw:order-last" : "tw:-order-1", className),
  };
}

function inputGroupControlProps(className) {
  return { ...inputProps(cn(controlClass, className)), "data-slot": "input-group-control" };
}

function InputGroup({ className, ...props }) {
  return <div {...inputGroupProps(className)} {...props} />;
}

function InputGroupAddon({ className, align, ...props }) {
  return <div {...inputGroupAddonProps(className, align)} onClick={(event) => {
    if (!event.target.closest("button")) event.currentTarget.parentElement.querySelector("input")?.focus();
  }} {...props} />;
}

function InputGroupInput({ className, ...props }) {
  return <Input {...inputGroupControlProps(className)} {...props} />;
}

function InputGroupButton({ className, ...props }) {
  return <Button type="button" variant="ghost" size="sm" className={cn("tw:max-w-full", className)} data-slot="input-group-button" {...props} />;
}

export { InputGroup, InputGroupAddon, InputGroupInput, InputGroupButton, inputGroupControlProps };
