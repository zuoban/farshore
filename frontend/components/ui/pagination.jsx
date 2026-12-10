import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react";
import { Button } from "./button.jsx";

function Pagination({ label, status, hasPrevious, hasNext, onPrevious, onNext }) {
  return (
    <nav data-slot="pagination" aria-label={label} className="tw:flex tw:justify-end tw:px-4 tw:py-3">
      <ul data-slot="pagination-content" role="list" className="tw:m-0 tw:flex tw:flex-wrap tw:items-center tw:gap-2 tw:p-0 tw:list-none">
        <li data-slot="pagination-item">
          <Button data-slot="pagination-previous" type="button" variant="outline" disabled={!hasPrevious} onClick={onPrevious}>
            <ChevronLeftIcon aria-hidden="true" />上一页
          </Button>
        </li>
        <li data-slot="pagination-item" className="tw:text-muted tw:tabular-nums" aria-live="polite">{status}</li>
        <li data-slot="pagination-item">
          <Button data-slot="pagination-next" type="button" variant="outline" disabled={!hasNext} onClick={onNext}>
            下一页<ChevronRightIcon aria-hidden="true" />
          </Button>
        </li>
      </ul>
    </nav>
  );
}

export { Pagination };
