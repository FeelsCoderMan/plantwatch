# AI usage

**Tool:** Claude Code, with Claude Opus 5.5. No other AI tool was used.

**Where**: AI was used throughout the entire project. It include backend, frontend and identity microservice with Docker, Prometheus and Grafana setup. Every planned task is following the loop below:
- Make a plan and ask user to confirm things that are design-specific.
- After answering the questions, implement the changes using TDD as a base development style.
  - It will follow CODING_STANDARDS.md and GLOSSARY.md to keep the domain language and software engineering standards obvious for all of the backend, frontend and identity systems
- After development is finished, code review skill is used to detect principle violations such as DRY
- Lastly, allow AI's commits using git conventions

**Skills**: Claude's built-in approved frontend-design skill with mattpocock-skills such as grilling, TDD and code-review
