import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { Dialog } from "@/components/Dialog/Dialog";

// A settings dialog: focus moves into it and back out to what opened it, Tab
// stays inside, and Esc closes it.
function Opener({ onClose = () => undefined }: { onClose?: () => void }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        onClick={() => {
          setOpen(true);
        }}
      >
        Change settings
      </button>
      {open && (
        <Dialog
          title="Fan control settings"
          onClose={() => {
            onClose();
            setOpen(false);
          }}
        >
          <input aria-label="Turn on above" />
          <button type="button" aria-label="Save changes">
            Save changes
          </button>
        </Dialog>
      )}
    </>
  );
}

function openDialog(onClose: () => void = () => undefined) {
  render(<Opener onClose={onClose} />);
  const opener = screen.getByRole("button", { name: "Change settings" });
  opener.focus();
  fireEvent.click(opener);
  return opener;
}

describe("Dialog", () => {
  it("is a modal named by its title, with focus on its first field", () => {
    openDialog();
    expect(screen.getByRole("dialog", { name: "Fan control settings" })).toHaveAttribute(
      "aria-modal",
      "true",
    );
    expect(screen.getByLabelText("Turn on above")).toHaveFocus();
  });

  it("closes on Esc and hands focus back to what opened it", () => {
    let closed = 0;
    const opener = openDialog(() => {
      closed++;
    });
    fireEvent.keyDown(screen.getByLabelText("Turn on above"), { key: "Escape" });
    expect(closed).toBe(1);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(opener).toHaveFocus();
  });

  it.each([
    {
      name: "Tab from the last field wraps to the first",
      from: "Save changes",
      shift: false,
      to: "Turn on above",
    },
    {
      name: "Shift+Tab from the first field wraps to the last",
      from: "Turn on above",
      shift: true,
      to: "Save changes",
    },
  ])("$name", ({ from, shift, to }) => {
    openDialog();
    const start = screen.getByLabelText(from);
    start.focus();
    fireEvent.keyDown(start, { key: "Tab", shiftKey: shift });
    expect(screen.getByLabelText(to)).toHaveFocus();
  });
});
