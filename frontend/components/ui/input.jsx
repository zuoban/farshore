import * as React from "react"
import { cn } from "../../lib/utils.js"

function inputProps(className) {
  return {
    "data-slot": "input",
    className: cn(
      "tw:block tw:min-h-control tw:w-full tw:min-w-0 tw:rounded-md tw:border tw:border-input tw:bg-background tw:px-3 tw:py-1 tw:text-input tw:shadow-xs tw:transition-[color,box-shadow] tw:outline-none tw:selection:bg-primary tw:selection:text-primary-foreground tw:file:inline-flex tw:file:h-7 tw:file:border-0 tw:file:bg-transparent tw:file:text-sm tw:file:font-medium tw:file:text-foreground tw:placeholder:text-muted-foreground tw:disabled:cursor-not-allowed tw:disabled:opacity-50",
      "tw:focus-visible:border-ring tw:focus-visible:ring-[3px] tw:focus-visible:ring-ring/50",
      "tw:aria-invalid:border-destructive tw:aria-invalid:ring-destructive/20",
      className
    ),
  }
}

function Input({
  className,
  type,
  ...props
}) {
  return (
    <input
      type={type}
      {...inputProps(className)}
      {...props}
    />
  )
}

export { Input, inputProps }
