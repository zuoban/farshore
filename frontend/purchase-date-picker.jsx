import { useId, useImperativeHandle, useLayoutEffect, useRef, useState } from "react";
import { CalendarIcon } from "lucide-react";
import { zhCN } from "react-day-picker/locale";
import { Calendar } from "./components/ui/calendar.jsx";
import { Field, FieldLabel } from "./components/ui/field.jsx";
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupInput } from "./components/ui/input-group.jsx";
import { Popover, PopoverContent, PopoverTrigger } from "./components/ui/popover.jsx";

const datePattern = "[0-9]{4}-[0-9]{2}-[0-9]{2}";
const dateFormat = new RegExp(`^${datePattern}$`);
const firstDate = new Date("0001-01-01T00:00:00Z");
const lastDate = new Date("9999-12-31T00:00:00Z");
const unavailableDays = [{ before: firstDate }, { after: lastDate }];

function parseDate(value) {
  if (!dateFormat.test(value)) return;
  const date = new Date(`${value}T00:00:00Z`);
  if (date >= firstDate && date <= lastDate && date.toISOString().slice(0, 10) === value) return date;
}

function validateDate(input) {
  const date = parseDate(input.value);
  input.setCustomValidity(input.value && !date ? "请输入有效日期，格式为 YYYY-MM-DD。" : "");
  return date;
}

function validatePurchaseDates(input) {
  const { from, to } = input.form.elements;
  if (input !== from && input !== to) {
    validateDate(input);
    return;
  }
  const start = validateDate(from);
  const end = validateDate(to);
  if (start && end && start > end) to.setCustomValidity("结束日期不能早于开始日期。");
}

export function PurchaseDatePicker({ name, label, required, ref }) {
  const id = useId();
  const inputRef = useRef(null);
  const [open, setOpen] = useState(false);
  const [selected, setSelected] = useState();
  useImperativeHandle(ref, () => ({ close: () => setOpen(false) }), []);

  useLayoutEffect(() => {
    const input = inputRef.current;
    const form = input.form;
    function reset() {
      input.setCustomValidity("");
      setOpen(false);
    }
    form.addEventListener("reset", reset);
    return () => form.removeEventListener("reset", reset);
  }, []);

  return (
    <Field className="tw:gap-1">
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Popover open={open} onOpenChange={(next) => {
        if (next) setSelected(parseDate(inputRef.current.value));
        setOpen(next);
      }}>
        <InputGroup>
          <InputGroupInput
            ref={inputRef}
            id={id}
            name={name}
            required={required}
            maxLength={10}
            pattern={datePattern}
            placeholder="YYYY-MM-DD"
            autoComplete="off"
            onInput={(event) => validatePurchaseDates(event.currentTarget)}
          />
          <InputGroupAddon align="inline-end" className="tw:px-0">
            <PopoverTrigger asChild>
              <InputGroupButton className="tw:min-h-[calc(var(--tw-spacing-control)-2px)] tw:w-control tw:p-0" aria-label={`选择${label}`}>
                <CalendarIcon aria-hidden="true" />
              </InputGroupButton>
            </PopoverTrigger>
          </InputGroupAddon>
        </InputGroup>
        <PopoverContent align="start" className="tw:w-auto tw:p-2" aria-label={label}>
          <Calendar
            autoFocus
            mode="single"
            required
            timeZone="UTC"
            today={parseDate(localPurchaseDate())}
            locale={zhCN}
            startMonth={firstDate}
            endMonth={lastDate}
            disabled={unavailableDays}
            defaultMonth={selected ?? parseDate(localPurchaseDate())}
            selected={selected}
            onSelect={(date) => {
              const input = inputRef.current;
              const value = date.toISOString().slice(0, 10);
              if (value !== input.value) {
                input.value = value;
                input.dispatchEvent(new Event("input", { bubbles: true }));
              }
              setOpen(false);
            }}
          />
        </PopoverContent>
      </Popover>
    </Field>
  );
}

export function localPurchaseDate() {
  const now = new Date();
  return [now.getFullYear(), now.getMonth() + 1, now.getDate()]
    .map((part) => String(part).padStart(2, "0")).join("-");
}
