const elements = {
  overall: document.querySelector("#overall-status"),
  version: document.querySelector("#version"),
  environment: document.querySelector("#environment"),
  uptime: document.querySelector("#uptime"),
  postgresLight: document.querySelector("#postgres-light"),
  postgresStatus: document.querySelector("#postgres-status"),
  redisLight: document.querySelector("#redis-light"),
  redisStatus: document.querySelector("#redis-status"),
};

function formatUptime(seconds) {
  const total = Math.max(0, Number(seconds) || 0);
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const remainder = Math.floor(total % 60);
  return hours > 0 ? `${hours}h ${minutes}m` : `${minutes}m ${remainder}s`;
}

function setDependency(name, state) {
  const light = elements[`${name}Light`];
  const label = elements[`${name}Status`];
  const healthy = state === "ok";
  light.className = `light ${healthy ? "ok" : "error"}`;
  label.textContent = healthy ? "Online" : "Offline";
}

async function refreshStatus() {
  try {
    const response = await fetch("/api/status", { cache: "no-store" });
    if (!response.ok) throw new Error(`status ${response.status}`);
    const status = await response.json();
    document.querySelector("#world-debug-link").hidden = status.env !== "development";
    elements.overall.textContent = status.status;
    elements.overall.className = `status-pill ${status.status === "ready" ? "ready" : "degraded"}`;
    elements.version.textContent = status.version;
    elements.environment.textContent = status.env;
    elements.uptime.textContent = formatUptime(status.uptime_seconds);
    setDependency("postgres", status.dependencies.postgres);
    setDependency("redis", status.dependencies.redis);
  } catch (_) {
    elements.overall.textContent = "Offline";
    elements.overall.className = "status-pill degraded";
    setDependency("postgres", "unavailable");
    setDependency("redis", "unavailable");
  }
}

refreshStatus();
window.setInterval(refreshStatus, 2000);
