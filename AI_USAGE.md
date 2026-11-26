# AI usage

**Tool:** Claude Code, with Claude Opus 5.5. No other AI tool was used.

**Where:** throughout the project, as a pair programmer: the Go backend and Simulator, the React console, the tests, the Docker, Prometheus and Grafana setup, the README, and the code reviews. Nothing was generated wholesale and accepted unread. Every task followed the same loop, with me deciding and approving at each step:

1. **Decide first.** Before any code, the assistant asked numbered questions about the task, each with a recommended answer. I made every decision: the architecture, the trade-offs, the UI design plan for console work, and what to cut. Each decision and its reason was logged as the task was planned.
2. **Test first.** We agreed which seams to test, then built in red → green steps: a failing test, then the code. We checked that the tests can fail by breaking the code on purpose.
3. **Two-axis review.** Every change was reviewed against the repo's written coding standards, and separately against what the task asked for. I chose which findings to fix and which to keep.
4. **Hands-on check.** I ran the stack and tried each change myself, alongside the automated tests.
5. **Commit only on my approval**, as small commits that each build and pass on their own.

The assistant ran under project instructions that I wrote: the coding standards, the architecture rules (enforced by the linters), and the workflow above. The workflow came from a set of Claude Code skills: grilling, TDD and code-review from mattpocock-skills, and frontend-design for the console's visual design.

I own every line: I can explain each decision and its trade-off, and extend the code live.
