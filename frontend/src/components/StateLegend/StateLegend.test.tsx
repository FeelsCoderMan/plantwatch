import { fireEvent, render, screen, within } from "@testing-library/react";
import { StateLegend } from "@/components/StateLegend/StateLegend";

// A section's "ⓘ" button explains its states in a dialog: each state as its
// coloured word and what it means. Esc or Close shuts it and hands focus back.
const entries = [
  { tone: "auto", label: "Auto", meaning: "Fan control switches Fan 1 from the temperature." },
  { tone: "neutral", label: "Manual", meaning: "People switch Fan 1 in Relays." },
] as const;

function openLegend() {
  render(
    <StateLegend
      name="What Fan control's modes mean"
      title="Fan control modes"
      entries={entries}
    />,
  );
  const button = screen.getByRole("button", { name: "What Fan control's modes mean" });
  button.focus();
  fireEvent.click(button);
  return button;
}

describe("StateLegend", () => {
  it("is closed until its button is pressed", () => {
    render(
      <StateLegend
        name="What Fan control's modes mean"
        title="Fan control modes"
        entries={entries}
      />,
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it.each(entries)("lists $label with what it means", ({ label, meaning }) => {
    openLegend();
    const dialog = screen.getByRole("dialog", { name: "Fan control modes" });
    const state = within(dialog).getByText(label).closest("[data-tone]");
    expect(state).not.toBeNull();
    expect(within(dialog).getByText(meaning)).toBeVisible();
  });

  it.each([
    { name: "Esc", close: () => fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" }) },
    { name: "Close", close: () => fireEvent.click(screen.getByRole("button", { name: "Close" })) },
  ])("$name closes it and hands focus back to its button", ({ close }) => {
    const button = openLegend();
    close();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(button).toHaveFocus();
  });
});
