import { CheckIcon, ChevronsUpDownIcon } from "lucide-react";
import { useId, useRef } from "react";
import { createRoot } from "react-dom/client";
import { Alert } from "./components/ui/alert.jsx";
import { Button } from "./components/ui/button.jsx";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "./components/ui/command.jsx";
import { Field, FieldLabel } from "./components/ui/field.jsx";
import { Popover, PopoverContent, PopoverTrigger } from "./components/ui/popover.jsx";
import { cn } from "./lib/utils.js";

const pickers = new WeakMap();
let activePicker;

function filterOptions(_, search, [label]) {
  const caption = label.toLowerCase();
  return Number(search.trim().toLowerCase().split(/\s+/).every((term) => caption.includes(term)));
}

function CatalogPicker({ label, searchLabel, options, value, caption, disabled, open, onOpenChange, onSelect, error }) {
  const id = useId();
  const trigger = useRef(null);
  return (
    <Field className="tw:gap-1">
      <FieldLabel id={`${id}-label`} htmlFor={id}>{label}</FieldLabel>
      <Popover open={open} onOpenChange={onOpenChange}>
        <PopoverTrigger asChild>
          <Button ref={trigger} id={id} type="button" variant="outline" disabled={disabled}
            className={cn("tw:w-full tw:min-w-0 tw:justify-between tw:text-input tw:font-normal",
              !value && "tw:text-muted-foreground")}
            aria-labelledby={`${id}-label ${id}-value`}
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? `${id}-error` : undefined}>
            <span id={`${id}-value`} className="tw:min-w-0 tw:truncate">{caption}</span>
            <ChevronsUpDownIcon className="tw:text-muted-foreground" aria-hidden="true" />
          </Button>
        </PopoverTrigger>
        <PopoverContent align="start" collisionPadding={8} aria-label={`选择${label}`}
          className="tw:w-(--radix-popover-trigger-width) tw:min-w-[min(14rem,var(--radix-popover-content-available-width))] tw:max-w-(--radix-popover-content-available-width) tw:p-0"
          onEscapeKeyDown={(event) => {
            if (event.isComposing || event.keyCode === 229) event.preventDefault();
          }}
          onCloseAutoFocus={(event) => {
            if (!trigger.current?.getClientRects().length || trigger.current.disabled) event.preventDefault();
          }}>
          <Command label={searchLabel} filter={filterOptions} vimBindings={false}>
            <CommandInput placeholder={searchLabel} autoComplete="off" autoCapitalize="off" spellCheck={false} />
            <CommandList label={`${label}选项`}
              className="tw:max-h-[min(16rem,calc(var(--radix-popover-content-available-height)_-_2.5rem))]">
              <CommandEmpty role="status">没有匹配的{label}</CommandEmpty>
              <CommandGroup>
                {options.map((option, index) => (
                  <CommandItem key={option.value} value={`option-${index}`} keywords={[option.label]}
                    onSelect={() => onSelect(option.value)} className="tw:cursor-pointer">
                    <CheckIcon className={cn("tw:text-current", value !== option.value && "tw:invisible")} aria-hidden="true" />
                    <span className="tw:min-w-0 tw:wrap-anywhere">{option.label}</span>
                    {value === option.value && <span className="tw:sr-only">当前选项</span>}
                  </CommandItem>
                ))}
              </CommandGroup>
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
      <Alert id={`${id}-error`} variant="destructive" role="status" hidden={!error}
        className="tw:block tw:px-2 tw:py-1.5 tw:text-xs tw:wrap-anywhere">{error}</Alert>
    </Field>
  );
}

export function mountCatalogPicker(select, { label, searchLabel, placeholder, allowClear = false }) {
  const container = document.createElement("div");
  select.after(container);
  const root = createRoot(container);
  let open = false;
  let invalid = false;

  function render() {
    invalid &&= !select.validity.valid;
    if (open && select.matches(":disabled")) {
      open = false;
      if (activePicker === picker) activePicker = undefined;
    }
    root.render(
      <CatalogPicker label={label} searchLabel={searchLabel}
        options={Array.from(select.options).filter((option) => !option.disabled && (option.value || (allowClear && select.value)))}
        value={select.value} caption={select.selectedOptions[0]?.label || placeholder}
        disabled={select.disabled} open={open} onOpenChange={setOpen}
        onSelect={(value) => {
          setOpen(false);
          if (value === select.value) return;
          select.value = value;
          select.dispatchEvent(new Event("input", { bubbles: true }));
          select.dispatchEvent(new Event("change", { bubbles: true }));
          render();
        }} error={invalid ? `请选择${label}` : ""} />,
    );
  }

  function setOpen(next) {
    if (next && activePicker !== picker) closeCatalogPicker();
    open = next;
    if (next) activePicker = picker;
    else if (activePicker === picker) activePicker = undefined;
    render();
  }

  function focus() {
    container.querySelector("button")?.focus();
  }

  const picker = {
    render,
    close: () => setOpen(false),
    focus,
    invalidate() {
      invalid = true;
      render();
    },
    unmount() {
      if (activePicker === picker) activePicker = undefined;
      root.unmount();
      container.remove();
      pickers.delete(select);
    },
  };
  pickers.set(select, picker);
  render();
}

export function bindCatalogValidation(form) {
  form.addEventListener("invalid", (event) => {
    const picker = catalogPicker(event.target);
    const firstInvalid = Array.from(form.elements).find((field) => field.willValidate && !field.validity.valid);
    const firstPicker = catalogPicker(firstInvalid);
    if (picker || firstPicker) event.preventDefault();
    picker?.invalidate();
    if (picker && picker === firstPicker) picker.focus();
  }, true);
}

export function closeCatalogPicker() {
  activePicker?.close();
}

export function catalogPicker(select) {
  return pickers.get(select);
}
