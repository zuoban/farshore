import * as React from "react"
import { cn } from "../../lib/utils.js"
import { ChevronDownIcon } from "lucide-react"

function nativeSelectProps(className, size = "default") {
  return {
    "data-slot": "native-select",
    "data-size": size,
    className: cn(
      "tw:block tw:min-h-control tw:w-full tw:min-w-0 tw:rounded-md tw:border tw:border-input tw:bg-background tw:px-3 tw:py-2 tw:text-input tw:shadow-xs tw:outline-none tw:disabled:cursor-not-allowed tw:disabled:opacity-50 tw:data-[size=sm]:min-h-row-action tw:data-[size=sm]:py-1",
      "tw:focus-visible:border-ring tw:focus-visible:ring-[3px] tw:focus-visible:ring-ring/50",
      "tw:aria-invalid:border-destructive tw:aria-invalid:ring-destructive/20",
      className
    ),
  }
}

function NativeSelect({
  className,
  size = "default",
  ...props
}) {
  return (
    <span
      className="select-control"
      data-slot="native-select-wrapper"
    >
      <select
        {...nativeSelectProps(className, size)}
        {...props}
      />
      <ChevronDownIcon
        className="icon"
        aria-hidden="true"
        data-slot="native-select-icon"
      />
    </span>
  )
}

function NativeSelectOption({
  className,
  ...props
}) {
  return (
    <option
      data-slot="native-select-option"
      className={cn("tw:bg-[Canvas] tw:text-[CanvasText]", className)}
      {...props}
    />
  )
}

function NativeSelectOptGroup({
  className,
  ...props
}) {
  return (
    <optgroup
      data-slot="native-select-optgroup"
      className={cn("tw:bg-[Canvas] tw:text-[CanvasText]", className)}
      {...props}
    />
  )
}

export { NativeSelect, NativeSelectOptGroup, NativeSelectOption, nativeSelectProps }
