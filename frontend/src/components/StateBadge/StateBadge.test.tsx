import { render, screen } from "@testing-library/react";
import { StateBadge, type BadgeState } from "@/components/StateBadge/StateBadge";

// A state shows as its word, always, with its colour and (when not known yet)
// a hollow dot exposed for styling.
describe("StateBadge", () => {
  it.each<{ state: BadgeState; tone: string; hollow: boolean }>([
    { state: { label: "Online", tone: "ok" }, tone: "ok", hollow: false },
    { state: { label: "Offline", tone: "fault" }, tone: "fault", hollow: false },
    { state: { label: "Unknown", tone: "neutral", outline: true }, tone: "neutral", hollow: true },
  ])("$state.label is shown in $tone", ({ state, tone, hollow }) => {
    render(<StateBadge state={state} />);

    const badge = screen.getByText(state.label).parentElement;
    expect(badge).toHaveAttribute("data-tone", tone);
    expect(badge?.hasAttribute("data-outline")).toBe(hollow);
  });
});
