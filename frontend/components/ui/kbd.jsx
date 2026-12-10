import { cn } from "../../lib/utils.js"

export function Kbd({ className, ...props }) {
  return <kbd {...kbdProps(className)} {...props} />
}

export function kbdProps(className) {
  return {
    "data-slot": "kbd",
    className: cn(
      "tw:pointer-events-none tw:inline-flex tw:h-5 tw:w-fit tw:min-w-5 tw:items-center tw:justify-center tw:rounded-sm tw:border tw:bg-rail tw:px-1 tw:font-mono tw:text-xs tw:text-body tw:select-none",
      className
    ),
  }
}
