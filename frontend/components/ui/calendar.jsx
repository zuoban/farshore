import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react"
import { DayButton, DayPicker, getDefaultClassNames } from "react-day-picker"
import { cn } from "../../lib/utils.js"
import { buttonVariants } from "./button.jsx"

const calendarClasses = getDefaultClassNames()
const navigationClasses = cn(buttonVariants({ variant: "ghost", size: "icon" }), "tw:aria-disabled:opacity-50")

function CalendarChevron({ className, orientation, ...props }) {
  const Icon = orientation === "left" ? ChevronLeftIcon : ChevronRightIcon
  return <Icon className={cn("tw:size-4", className)} {...props} />
}

function CalendarDayButton({ className, modifiers, ...props }) {
  return (
    <DayButton
      {...props}
      modifiers={modifiers}
      data-selected={modifiers.selected || undefined}
      className={cn(
        buttonVariants({ variant: "ghost", size: "icon" }),
        "tw:font-normal tw:data-[selected]:bg-primary tw:data-[selected]:text-primary-foreground",
        className
      )}
    />
  )
}

function Calendar(props) {
  return (
    <DayPicker
      data-slot="calendar"
      showOutsideDays
      {...props}
      classNames={{
        root: cn(calendarClasses.root, "tw:w-fit"),
        months: cn(calendarClasses.months, "tw:relative"),
        nav: cn(calendarClasses.nav, "tw:absolute tw:inset-x-0 tw:top-0 tw:flex tw:items-center tw:justify-between"),
        button_previous: cn(calendarClasses.button_previous, navigationClasses),
        button_next: cn(calendarClasses.button_next, navigationClasses),
        month_caption: cn(calendarClasses.month_caption, "tw:flex tw:h-9 tw:items-center tw:justify-center tw:text-sm tw:font-medium"),
        month_grid: cn(calendarClasses.month_grid, "tw:mt-2 tw:border-collapse"),
        weekday: cn(calendarClasses.weekday, "tw:py-1 tw:text-center tw:text-xs tw:font-normal tw:text-muted-foreground"),
        day: cn(calendarClasses.day, "tw:p-0"),
        today: cn(calendarClasses.today, "tw:rounded-md tw:bg-accent-soft"),
        outside: cn(calendarClasses.outside, "tw:opacity-55"),
        hidden: cn(calendarClasses.hidden, "tw:invisible"),
      }}
      components={{ Chevron: CalendarChevron, DayButton: CalendarDayButton }}
    />
  )
}

export { Calendar }
