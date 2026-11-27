import type { KeyboardEvent } from "react";
import { FOCUSABLE } from "@/components/constants";

// keepFocusInside wraps Tab from a box's last field to its first, and
// Shift+Tab from the first to the last, so focus never leaves a modal.
export function keepFocusInside(e: KeyboardEvent, box: HTMLElement | null) {
  const fields = [...(box?.querySelectorAll<HTMLElement>(FOCUSABLE) ?? [])];
  const first = fields.at(0);
  const last = fields.at(-1);
  if (e.shiftKey && document.activeElement === first) {
    e.preventDefault();
    last?.focus();
  } else if (!e.shiftKey && document.activeElement === last) {
    e.preventDefault();
    first?.focus();
  }
}
