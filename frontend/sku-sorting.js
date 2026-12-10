import { pointerIntersection } from "@dnd-kit/collision";
import { AutoScroller, DragDropManager, PointerActivationConstraints, PointerSensor } from "@dnd-kit/dom";
import { Sortable } from "@dnd-kit/dom/sortable";
import { DOMRectangle } from "@dnd-kit/dom/utilities";

export function createSKUSorting(table, canSort, onMove) {
  const document = table.ownerDocument;
  const rows = new Map();
  const manager = new DragDropManager({
    plugins: [AutoScroller.configure({ threshold: { x: 0, y: 0.15 } })],
    sensors: [PointerSensor.configure({
      activationConstraints: () => [new PointerActivationConstraints.Distance({ value: 5 })],
      preventActivation: () => !canSort(),
    })],
  });
  let sequence = 0;
  let marker;
  let pointer;
  let dragging = false;

  function targetAtPointer(source, { clientX, clientY }) {
    const block = document.elementFromPoint(clientX, clientY)?.closest(".sku-block");
    const target = rows.get(block);
    if (target && target.id !== source.id) return target;
  }

  function setMarker(target, direction) {
    if (marker === target && marker?.dataset.skuDrop === direction) return;
    marker?.removeAttribute("data-sku-drop");
    marker = target;
    if (marker) marker.dataset.skuDrop = direction;
  }

  function updateMarker() {
    const source = manager.dragOperation.source;
    const destination = targetAtPointer(source, pointer);
    if (!destination) {
      setMarker();
      return;
    }
    setMarker(destination.element, destination.index < source.index ? "before" : "after");
  }

  function trackPointer(event) {
    if (event.pointerId !== pointer.pointerId) return;
    pointer = event;
    updateMarker();
  }

  manager.monitor.addEventListener("beforedragstart", (event) => {
    if (!canSort() || rows.size < 2) event.preventDefault();
  });
  manager.monitor.addEventListener("dragstart", ({ operation, nativeEvent }) => {
    dragging = true;
    manager.dragOperation.shape = new DOMRectangle(operation.source.element);
    operation.source.element.classList.add("sku-dragging");
    pointer = nativeEvent;
    updateMarker();
    document.addEventListener("pointermove", trackPointer, true);
    document.addEventListener("scroll", updateMarker, true);
  });
  manager.monitor.addEventListener("dragend", ({ operation, nativeEvent, canceled }) => {
    dragging = false;
    document.removeEventListener("pointermove", trackPointer, true);
    document.removeEventListener("scroll", updateMarker, true);
    pointer = undefined;
    const { source } = operation;
    source.element.classList.remove("sku-dragging");
    setMarker();
    if (canceled || !canSort() || nativeEvent?.type !== "pointerup") return;
    const destination = targetAtPointer(source, nativeEvent);
    if (!destination) return;
    const target = destination.element;
    onMove(source.element, destination.index < source.index ? target : target.nextElementSibling);
    source.handle.focus({ preventScroll: true });
  });

  table.addEventListener("keydown", (event) => {
    const handle = event.target.closest(".sku-sort-handle");
    if (!handle || dragging || !canSort() || event.altKey || event.ctrlKey || event.metaKey ||
        !["ArrowUp", "ArrowDown"].includes(event.key)) return;
    event.preventDefault();
    const block = handle.closest(".sku-block");
    const up = event.key === "ArrowUp";
    const neighbor = up ? block.previousElementSibling : block.nextElementSibling;
    if (!rows.has(neighbor)) return;
    onMove(block, up ? neighbor : neighbor.nextElementSibling);
    handle.focus();
  });

  return {
    get dragging() { return dragging; },
    register(block) {
      rows.set(block, new Sortable({
        id: ++sequence,
        index: rows.size,
        element: block,
        handle: block.querySelector(".sku-sort-handle"),
        collisionDetector: pointerIntersection,
        plugins: [],
        transition: null,
      }, manager));
    },
    unregister(block) {
      rows.get(block)?.destroy();
      rows.delete(block);
    },
    refresh() {
      Array.from(table.tBodies).forEach((block, index) => {
        rows.get(block).index = index;
      });
    },
    cancel() {
      if (dragging || manager.dragOperation.status.initializing) manager.actions.stop({ canceled: true });
    },
  };
}
