const $ = (id) => document.getElementById(id);
const NS = "http://www.w3.org/2000/svg";
const STREAM_OFF = new URLSearchParams(location.search).get("stream") === "off";
const state = { channels: [], nodes: new Map() };

async function api(path) { const r = await fetch(path); if (!r.ok) throw new Error("fail"); return r.json(); }

function layout() {
  const g = $("graph");
  g.innerHTML = "";
  const cx = 400, cy = 320;

  const hub = document.createElementNS(NS, "g");
  hub.setAttribute("class", "hub");
  for (const r of [26, 40]) {
    const halo = document.createElementNS(NS, "circle");
    halo.setAttribute("class", "halo"); halo.setAttribute("cx", cx); halo.setAttribute("cy", cy); halo.setAttribute("r", r);
    hub.appendChild(halo);
  }
  const core = document.createElementNS(NS, "circle");
  core.setAttribute("cx", cx); core.setAttribute("cy", cy); core.setAttribute("r", 14);
  hub.appendChild(core);
  const label = document.createElementNS(NS, "text");
  label.setAttribute("x", cx); label.setAttribute("y", cy + 4); label.setAttribute("text-anchor", "middle");
  label.setAttribute("fill", "#06090c"); label.setAttribute("font-size", "10"); label.setAttribute("font-family", "monospace");
  label.textContent = "hub";
  hub.appendChild(label);

  state.nodes.clear();
  const n = state.channels.length;
  const radius = Math.min(250, 120 + n * 8);
  state.channels.forEach((ch, i) => {
    const angle = (i / Math.max(n, 1)) * 2 * Math.PI - Math.PI / 2;
    const x = cx + radius * Math.cos(angle);
    const y = cy + radius * Math.sin(angle);

    const beam = document.createElementNS(NS, "line");
    beam.setAttribute("class", "beam");
    beam.setAttribute("x1", cx); beam.setAttribute("y1", cy); beam.setAttribute("x2", x); beam.setAttribute("y2", y);
    g.appendChild(beam);

    const node = document.createElementNS(NS, "g");
    node.setAttribute("class", "node");
    node.setAttribute("transform", `translate(${x},${y})`);
    const c = document.createElementNS(NS, "circle");
    c.setAttribute("r", Math.min(30, 9 + ch.members * 3));
    node.appendChild(c);
    const name = document.createElementNS(NS, "text");
    name.setAttribute("y", -Math.min(30, 9 + ch.members * 3) - 8);
    name.textContent = ch.name;
    node.appendChild(name);
    const mem = document.createElementNS(NS, "text");
    mem.setAttribute("class", "members"); mem.setAttribute("y", 4);
    mem.textContent = ch.members;
    node.appendChild(mem);
    g.appendChild(node);

    state.nodes.set(ch.name, { beam, node });
  });
  g.appendChild(hub);
}

function pulse(channel) {
  const entry = state.nodes.get(channel);
  if (!entry) return;
  entry.beam.classList.remove("pulse"); entry.node.classList.remove("pulse");
  void entry.beam.getBBox();
  entry.beam.classList.add("pulse"); entry.node.classList.add("pulse");
  setTimeout(() => { entry.beam.classList.remove("pulse"); entry.node.classList.remove("pulse"); }, 750);
}

function pushFeed(event) {
  const feed = $("feed");
  const near = feed.scrollHeight - feed.scrollTop - feed.clientHeight < 40;
  const line = document.createElementNS ? document.createElement("div") : null;
  line.className = "feed-line " + event.kind;
  const k = event.kind === "message" ? "msg" : event.event;
  const extra = event.kind === "message" ? "→" + event.delivered : event.id;
  line.innerHTML = `<span class="k">${k}</span><span class="c"></span><span class="x">${extra}</span>`;
  line.querySelector(".c").textContent = event.channel;
  feed.appendChild(line);
  while (feed.children.length > 200) feed.removeChild(feed.firstChild);
  if (near) feed.scrollTop = feed.scrollHeight;
}

function renderChannels() {
  const list = $("channels");
  list.innerHTML = "";
  if (!state.channels.length) { list.innerHTML = '<p class="empty">no channels</p>'; return; }
  for (const ch of state.channels) {
    const row = document.createElement("div");
    row.className = "ch-row";
    row.innerHTML = `<span class="n"></span><span class="m">${ch.members}</span>`;
    row.querySelector(".n").textContent = ch.name;
    list.appendChild(row);
  }
}

async function tick() {
  try {
    const status = await api("/api/v1/status");
    $("s-rate").textContent = Math.round(status.rate);
    $("s-clients").textContent = status.clients;
    $("s-channels").textContent = status.channels;
    $("s-delivered").textContent = status.delivered;
    const channels = await api("/api/v1/channels");
    const changed = JSON.stringify(channels.map((c) => c.name + c.members)) !== JSON.stringify(state.channels.map((c) => c.name + c.members));
    state.channels = channels;
    if (changed) { layout(); renderChannels(); }
  } catch (_) {}
}

function ingest(event) {
  if (event.kind === "message") pulse(event.channel);
  pushFeed(event);
}

async function boot() {
  await tick();
  layout(); renderChannels();
  setInterval(tick, 1000);
  if (STREAM_OFF) {
    try {
      const text = await (await fetch("/api/v1/stream?stream=off")).text();
      const events = text.split("\n").filter((l) => l.startsWith("data: ")).map((l) => JSON.parse(l.slice(6)));
      events.slice(-16).forEach((e, i) => setTimeout(() => ingest(e), i * 110));
    } catch (_) {}
    return;
  }
  const src = new EventSource("/api/v1/stream");
  src.onmessage = (e) => { try { ingest(JSON.parse(e.data)); } catch (_) {} };
}
boot();
