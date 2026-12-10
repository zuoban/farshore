import { LoaderCircleIcon } from "lucide-react";
import { cn } from "../../lib/utils.js";

function Spinner({ className }) {
  return (
    <LoaderCircleIcon data-slot="spinner" aria-hidden="true"
      className={cn("tw:size-4 tw:shrink-0 tw:motion-safe:animate-spin", className)} />
  );
}

export { Spinner };
