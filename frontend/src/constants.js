export const DARK_THEME = "business";
export const LIGHT_THEME = "emerald";

const PRODUCTION_GO_API_BASE_URL = "https://get-me-hired-alphabyte.onrender.com/v1";
const PRODUCTION_LLM_API_BASE_URL = "https://get-me-hired-token-api.onrender.com";

const normalizeBaseUrl = (url) => url?.trim().replace(/\/+$/, "") || "";

const localOrConfiguredUrl = (configuredUrl, localUrl) => {
  const configured = normalizeBaseUrl(configuredUrl);
  if (configured) return configured;
  return import.meta.env.DEV ? localUrl : "";
};

export const BACKEND_BASE_URL =
  normalizeBaseUrl(import.meta.env.VITE_API_BASE_URL) ||
  (import.meta.env.PROD
    ? PRODUCTION_GO_API_BASE_URL
    : "http://localhost:3000/v1");

export const LLM_API_BASE_URL =
  localOrConfiguredUrl(
    import.meta.env.VITE_LLM_API_BASE_URL,
    "http://localhost:5000",
  ) || (import.meta.env.PROD ? PRODUCTION_LLM_API_BASE_URL : "");

export const FEEDBACK_API_BASE_URL = localOrConfiguredUrl(
  import.meta.env.VITE_FEEDBACK_API_BASE_URL,
  "http://localhost:6969",
);

export const VIDEO_ANALYSIS_API_BASE_URL = localOrConfiguredUrl(
  import.meta.env.VITE_VIDEO_ANALYSIS_API_BASE_URL,
  "http://localhost:5001",
);

export const serviceEndpoint = (baseUrl, envName, path) => {
  if (!baseUrl) {
    throw new Error(`${envName} must be set for this production feature.`);
  }

  return `${baseUrl}${path.startsWith("/") ? path : `/${path}`}`;
};
