/// <reference types="vite/client" />

// Build-time settings, passed to the build by frontend/compose.yml (built
// from GRAFANA_HOST_PORT in backend/.env). Empty when not set (npm run dev).
interface ImportMetaEnv {
  readonly VITE_GRAFANA_URL: string | undefined; // where Grafana is, e.g. http://localhost:13001
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
