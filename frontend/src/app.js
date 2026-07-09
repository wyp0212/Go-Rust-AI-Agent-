// ===== 常量 =====
const API = "http://localhost:8080";
const POLL_INTERVAL = 10000; // 10 秒轮询
const FETCH_TIMEOUT = 5000;  // 5 秒超时
const MAX_FAILURES = 3;      // 连续失败 3 次后暂停

const chatBox = document.getElementById("chatBox");
const msgInput = document.getElementById("msgInput");
const sendBtn = document.getElementById("sendBtn");
const clearBtn = document.getElementById("clearBtn");
const modelSelect = document.getElementById("modelSelect");
let tokenTotal = 0;
let selectedModel = "deepseek-chat";

// 轮询控制
let pollTimer = null;
let pollFailures = 0;
let pollPaused = false;
let statusPending = false;
let metricsPending = false;

// ===== 初始化 =====
(async () => {
  await loadModels();
  refreshAll();
  startPolling();
  document.getElementById("sessionId").textContent = "sess-" + Date.now().toString(36);
})();

function startPolling() {
  stopPolling();
  pollTimer = setInterval(refreshAll, POLL_INTERVAL);
}

function stopPolling() {
  if (pollTimer) { clearInterval(pollTimer); pollTimer = null; }
}

// ===== 带超时的 fetch =====
function fetchWithTimeout(url, timeout = FETCH_TIMEOUT) {
  const ctrl = new AbortController();
  const timer = setTimeout(() => ctrl.abort(), timeout);
  return fetch(url, { signal: ctrl.signal }).finally(() => clearTimeout(timer));
}

// ===== 刷新全部 =====
async function refreshAll() {
  if (pollPaused) return;

  let ok = true;

  // /status：跳过上一次未完成的情况
  if (!statusPending) {
    statusPending = true;
    try {
      await refreshStatus();
      // 成功时重置失败计数
      if (pollFailures > 0) pollFailures = 0;
    } catch {
      ok = false;
    } finally {
      statusPending = false;
    }
  }

  // /metrics：跳过上一次未完成的情况
  if (!metricsPending) {
    metricsPending = true;
    try {
      await refreshMetrics();
    } catch {
      ok = false;
    } finally {
      metricsPending = false;
    }
  }

  // 熔断逻辑
  if (!ok) {
    pollFailures++;
    if (pollFailures >= MAX_FAILURES) {
      pollPaused = true;
      stopPolling();
      setDot("goStatus", false);
      setDot("rustStatus", false);
      setDot("dockerStatus", false);
      const el = document.getElementById("lastUpdate");
      if (el) el.textContent = "⚠ 服务不可用，轮询已暂停";
    }
  }

  const el = document.getElementById("lastUpdate");
  if (el && !pollPaused) el.textContent = "更新于 " + new Date().toLocaleTimeString();
}

// 手动恢复
document.getElementById("refreshMetrics").addEventListener("click", () => {
  pollPaused = false;
  pollFailures = 0;
  startPolling();
  refreshAll();
});

// ===== 模型列表 =====
async function loadModels() {
  try {
    const r = await fetchWithTimeout(API + "/models");
    const d = await r.json();
    modelSelect.innerHTML = "";
    d.models.forEach((m) => {
      const opt = document.createElement("option");
      opt.value = m.id;
      opt.textContent = m.name + " (" + m.provider + ")";
      if (m.id === selectedModel) opt.selected = true;
      modelSelect.appendChild(opt);
    });
  } catch {
    modelSelect.innerHTML = '<option value="deepseek-chat">DeepSeek Chat</option>';
  }
}
modelSelect.addEventListener("change", () => {
  selectedModel = modelSelect.value;
});

// ===== 系统状态 =====
async function refreshStatus() {
  const r = await fetchWithTimeout(API + "/status");
  const d = await r.json();
  setDot("goStatus", true);
  setDot("rustStatus", !!d.rust_available);
  setDot("dockerStatus", !!d.docker_available);
  safeText("mMemory", d.memory_usage_mb, v => v + " MB");
  if (d.uptime_seconds != null) {
    document.getElementById("mUptime").textContent = fmtUptime(d.uptime_seconds);
  }
  if (d.session_count != null) {
    document.getElementById("mSessions").textContent = d.session_count;
  }
}

function setDot(id, on) {
  const el = document.getElementById(id);
  if (!el) return;
  el.className = "status-dot " + (on ? "online" : "offline");
}

// ===== 性能指标 =====
async function refreshMetrics() {
  const r = await fetchWithTimeout(API + "/metrics");
  const d = await r.json();
  safeText("mTokenP99",  d.token_count_p99_ms,
    v => v < 0 ? "--" : v.toFixed(4) + " ms");
  safeText("mFirstResp", d.agent_first_response_ms,
    v => v <= 0 ? "--" : v + " ms");
  safeText("mSessions",  d.concurrent_sessions,      v => v);
  safeText("mBinSize",   d.binary_size_mb,
    v => v <= 0 ? "--" : v.toFixed(1) + " MB");
  safeText("mSwitch",    d.model_switch_ms,
    v => v <= 0 ? "--" : v + " ms");
  safeText("mMemory",    d.memory_usage_mb,
    v => v <= 0 ? "--" : v + " MB");
  safeText("mAvail",     d.availability_percent,
    v => v <= 0 ? "--" : v + "%");
  safeText("mTotalTokens", d.total_tokens,            v => v);
  safeText("mUptime",    d.uptime_seconds,
    v => v <= 0 ? "--" : fmtUptime(v));
}

function safeText(id, val, fmt) {
  if (val === null || val === undefined || (typeof val === "number" && isNaN(val))) return;
  const el = document.getElementById(id);
  if (!el) return;
  el.textContent = fmt(val);
}

// ===== 发送消息 =====
sendBtn.addEventListener("click", sendMessage);
msgInput.addEventListener("keydown", (e) => {
  if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); sendMessage(); }
});

async function sendMessage() {
  const text = msgInput.value.trim();
  if (!text) return;

  const emptyState = chatBox.querySelector(".empty-state");
  if (emptyState) emptyState.remove();

  addBubble("user", text);
  msgInput.value = "";
  sendBtn.disabled = true;

  const loadingEl = addBubble("assistant", "");
  loadingEl.classList.add("typing");

  const t0 = performance.now();
  try {
    // /chat 不使用超时（LLM 调用可能需要 60s），但用独立 AbortController
    const resp = await fetch(API + "/chat", {
      method: "POST",
      headers: { "Content-Type": "application/json; charset=utf-8" },
      body: JSON.stringify({ message: text, model: selectedModel }),
    });
    const data = await resp.json();
    loadingEl.classList.remove("typing");
    const elapsed = (performance.now() - t0).toFixed(0);

    if (data.error) {
      loadingEl.className = "msg error";
      loadingEl.textContent = "错误: " + data.error;
      sendBtn.disabled = false;
      return;
    }

    loadingEl.textContent = "";

    const replySpan = document.createElement("span");
    replySpan.textContent = data.reply || "";

    if (data.steps && data.steps.length > 0) {
      const tools = new Set();
      data.steps.forEach((s) => { if (s.action) tools.add(s.action.split("(")[0]); });
      tools.forEach((t) => {
        const tag = document.createElement("span");
        tag.className = "tool-tag " + t;
        if (t === "calculator") tag.textContent = "🧮 调用计算器";
        else if (t === "code_executor") tag.textContent = "🐳 Docker 沙箱执行";
        else tag.textContent = "🔧 " + t;
        replySpan.appendChild(tag);
      });
    }

    const replyLine = document.createElement("div");
    replyLine.appendChild(replySpan);
    loadingEl.appendChild(replyLine);

    const timeNote = document.createElement("div");
    timeNote.style.cssText = "font-size:11px;color:var(--text2);margin-top:4px;";
    timeNote.textContent = "⏱ 响应时间: " + elapsed + " ms";
    loadingEl.appendChild(timeNote);

    if (data.steps && data.steps.length > 0) {
      const chain = document.createElement("div");
      chain.className = "exec-chain";
      chain.innerHTML = "<h4>📋 Agent 执行链路</h4>";

      data.steps.forEach((step, idx) => {
        const card = document.createElement("div");
        card.className = "step-card";
        const icon = document.createElement("span");
        icon.className = "step-icon";
        if (step.action) icon.textContent = "🔧";
        else if (step.thought) icon.textContent = "🤔";
        else icon.textContent = "✅";

        const body = document.createElement("div");
        body.className = "step-body";
        const num = document.createElement("span");
        num.style.cssText = "font-size:11px;color:var(--text2);";
        num.textContent = "步骤 " + (idx + 1);
        body.appendChild(num);
        if (step.thought) { const p = document.createElement("div"); p.className = "step-thought"; p.textContent = step.thought; body.appendChild(p); }
        if (step.action) { const tag = document.createElement("span"); tag.className = "step-action " + step.action.split("(")[0]; tag.textContent = "⚙ " + step.action; body.appendChild(tag); }
        if (step.result) { const p = document.createElement("div"); p.className = "step-result"; p.textContent = step.result; body.appendChild(p); }

        card.appendChild(icon);
        card.appendChild(body);
        chain.appendChild(card);
      });
      loadingEl.appendChild(chain);
    }

    // 使用后端返回的真实 token 计数
    const thisTokens = data.token_count || 0;
    document.getElementById("tokenThis").textContent = thisTokens;
    document.getElementById("tokenTotal").textContent = data.total_tokens || 0;
  } catch (err) {
    loadingEl.classList.remove("typing");
    loadingEl.className = "msg error";
    loadingEl.textContent = "连接失败: " + err.message;
  }

  sendBtn.disabled = false;
  chatBox.scrollTop = chatBox.scrollHeight;
}

// ===== 辅助 =====
function addBubble(role, text) {
  const div = document.createElement("div");
  div.className = "msg " + role;
  if (text) div.textContent = text;
  chatBox.appendChild(div);
  chatBox.scrollTop = chatBox.scrollHeight;
  return div;
}

clearBtn.addEventListener("click", () => {
  chatBox.innerHTML = '<div class="empty-state"><div class="logo-big">⚡</div><p>Go+Rust 混合架构 · ReAct Agent · 多工具调用</p><p class="sub">输入消息开始对话</p></div>';
  document.getElementById("tokenThis").textContent = "0";
  document.getElementById("tokenTotal").textContent = "0";
});

function fmtUptime(sec) {
  const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60);
  return h > 0 ? h + "h " + m + "m" : m + "m " + (sec % 60) + "s";
}

msgInput.addEventListener("input", () => {
  msgInput.style.height = "auto";
  msgInput.style.height = Math.min(msgInput.scrollHeight, 120) + "px";
});
