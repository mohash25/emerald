// Load the site's Socket.IO client once for the Desk page.
async function socketClient() {
  if (globalThis.io) return globalThis.io;
  await new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = "/socket.io/socket.io.js";
    script.onload = resolve;
    script.onerror = reject;
    document.head.append(script);
  });
  return globalThis.io;
}

// Create an unconnected Socket.IO client for the authenticated site's namespace.
export async function openRealtime() {
  try {
    const response = await fetch("/api/method/emerald.desk.realtime_site");
    if (!response.ok) return;
    const { message: site } = await response.json();
    const io = await socketClient();
    const socket = io("/" + site, {
      autoConnect: false,
      withCredentials: true,
      reconnectionAttempts: 3,
      secure: location.protocol === "https:",
    });
    socket.on("connect_error", (error) => {
      console.error("Error connecting to Socket.IO:", error.message);
    });
    window.addEventListener("pagehide", () => socket.disconnect(), { once: true });
    return socket;
  } catch (error) {
    console.error("Unable to start realtime:", error);
    return;
  }

}
