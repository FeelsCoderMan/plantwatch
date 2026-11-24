import { setupServer } from "msw/node";

// One MSW server for every test file; each test installs the handlers it needs.
export const server = setupServer();
