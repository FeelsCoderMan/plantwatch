import type { ReactNode } from "react";
import { AlertDialog } from "@/components/AlertDialog/AlertDialog";

type Props = {
  title: string; // the question
  confirm: string; // the button that does it
  cancel: string; // the button that doesn't
  onConfirm: () => void;
  onCancel: () => void; // also Esc
  children?: ReactNode; // what doing it means, if the question needs it
};

// Confirm asks before something that can't be taken back by itself; Cancel
// is the safe choice, focused first, and Esc.
export function Confirm({ title, confirm, cancel, onConfirm, onCancel, children }: Props) {
  return (
    <AlertDialog
      title={title}
      choices={[
        { label: confirm, onChoose: onConfirm },
        { label: cancel, onChoose: onCancel, safe: true },
      ]}
      onEscape={onCancel}
    >
      {children}
    </AlertDialog>
  );
}
