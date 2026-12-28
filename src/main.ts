import { Cleaner, events } from "./mygo";

const $ = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector)!;

type Finding = {
  path: string;
  type: string; // "dir" | "file"
  size: number;
  files: number;
  reason: string;
};

type DeleteResult = {
  deleted: number;
  failed: { path: string; error: string }[];
};

let findings: (Finding & { checked: boolean })[] = [];
let scanning = false;
let activePath: string | null = null; // 当前行：点击行后固定加强色，直到点其他行

const libList = $("#libList") as HTMLUListElement;
const resultsEl = $("#results") as HTMLUListElement;
const emptyEl = $("#empty") as HTMLElement;
const progressEl = $("#progress") as HTMLElement;
const summaryEl = $("#summary") as HTMLElement;
const addLibBtn = $("#addLibBtn") as HTMLButtonElement;
const deleteBtn = $("#deleteBtn") as HTMLButtonElement;
const checkAllBtn = $("#checkAllBtn") as HTMLButtonElement;

// ---------- 删除确认弹框（在按钮旁边弹出） ----------

const pop = $("#confirmPop") as HTMLDivElement;
const popText = $("#confirmText") as HTMLDivElement;
const popPath = $("#confirmPath") as HTMLDivElement;
const popCancel = $("#confirmCancel") as HTMLButtonElement;
const popOk = $("#confirmOk") as HTMLButtonElement;
let popPaths: string[] | null = null;

function closePop() {
  pop.hidden = true;
  popPaths = null;
}

function showDeleteConfirm(anchor: HTMLElement, paths: string[]) {
  if (scanning || paths.length === 0) return;
  popPaths = paths;
  popText.textContent =
    paths.length === 1 ? "确定永久删除这一项吗？" : `确定永久删除选中的 ${paths.length} 项吗？`;
  popPath.hidden = paths.length !== 1;
  popPath.textContent = paths.length === 1 ? paths[0] ?? "" : "";
  pop.hidden = false;
  // 先渲染出尺寸再定位，右对齐到触发按钮，超出视口则收回
  const r = anchor.getBoundingClientRect();
  pop.style.visibility = "hidden";
  requestAnimationFrame(() => {
    const pw = pop.offsetWidth;
    const ph = pop.offsetHeight;
    let left = r.right - pw;
    left = Math.max(8, Math.min(left, window.innerWidth - pw - 8));
    let top = r.bottom + 6;
    if (top + ph > window.innerHeight - 8) top = Math.max(8, r.top - ph - 6);
    pop.style.left = `${left}px`;
    pop.style.top = `${top}px`;
    pop.style.visibility = "";
  });
  popOk.focus();
}

popCancel.addEventListener("click", closePop);
popOk.addEventListener("click", () => {
  const paths = popPaths;
  closePop();
  if (paths) void doDelete(paths);
});
// 点击弹框外部或按 Esc 关闭；打开按钮自身的 click 在捕获阶段先于其监听器，
// 此时弹框还未打开，不会误关
document.addEventListener("click", (e) => {
  if (!pop.hidden && !pop.contains(e.target as Node)) closePop();
}, true);
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && !pop.hidden) closePop();
});
window.addEventListener("scroll", closePop, true);

// ---------- 媒体库管理 ----------

async function refreshLibs() {
  const libs = await Cleaner.listLibraries();
  libList.innerHTML = "";
  if (libs.length === 0) {
    libList.innerHTML = `<li class="muted">还没有添加媒体库目录</li>`;
    return;
  }
  for (const lib of libs) {
    const li = document.createElement("li");
    const span = document.createElement("span");
    span.textContent = lib;
    const actions = document.createElement("span");
    actions.className = "lib-actions";

    const scanBtn = document.createElement("button");
    scanBtn.textContent = "扫描";
    scanBtn.className = "primary";
    scanBtn.disabled = scanning;
    scanBtn.addEventListener("click", () => runScan(lib));

    const rmBtn = document.createElement("button");
    rmBtn.textContent = "移除";
    rmBtn.className = "remove";
    rmBtn.disabled = scanning;
    rmBtn.addEventListener("click", async () => {
      await Cleaner.removeLibrary(lib);
      await refreshLibs();
    });

    actions.append(scanBtn, rmBtn);
    li.append(span, actions);
    libList.appendChild(li);
  }
}

addLibBtn.addEventListener("click", async () => {
  if (scanning) return;
  addLibBtn.disabled = true;
  try {
    const picked = await Cleaner.pickLibrary();
    if (picked) {
      await Cleaner.addLibrary(picked);
      await refreshLibs();
    }
  } catch (err) {
    progressEl.textContent = String(err);
  }
  addLibBtn.disabled = false;
});

// ---------- 扫描 ----------

events.scanProgress.on((p) => {
  progressEl.textContent = `正在扫描 ${p.current}（已发现 ${p.found} 项）`;
});

function humanSize(n: number): string {
  if (n < 1024) return `${n} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let v = n;
  let i = -1;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(1)} ${units[i]}`;
}

// markActive 把指定行设为当前行（加强色固定在该行，直到点其他行）
function markActive(li: HTMLElement, path: string) {
  if (activePath !== path) {
    activePath = path;
    for (const el of resultsEl.children) el.classList.remove("active");
    li.classList.add("active");
  }
}

function render() {
  resultsEl.innerHTML = "";
  for (const f of findings) {
    const li = document.createElement("li");
    li.className = "finding" + (f.path === activePath ? " active" : "");
    // 单击行任意位置切换勾选；行内按钮和勾选框自身除外
    li.addEventListener("click", (e) => {
      const target = e.target as HTMLElement;
      if (target.closest("button") || target === cb) return;
      f.checked = !f.checked;
      cb.checked = f.checked;
      markActive(li, f.path);
      updateControls();
    });

    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = f.checked;
    cb.addEventListener("change", () => {
      f.checked = cb.checked;
      updateControls();
    });

    const info = document.createElement("div");
    info.className = "info";
    const path = document.createElement("div");
    path.className = "path";
    path.textContent = f.path;
    const meta = document.createElement("div");
    meta.className = "meta";
    const badge = document.createElement("span");
    badge.className = f.type === "dir" ? "badge dir" : "badge file";
    badge.textContent = f.type === "dir" ? `目录 · ${f.files} 个文件` : "文件";
    const size = document.createElement("span");
    size.textContent = humanSize(f.size);
    const reason = document.createElement("span");
    reason.className = "reason";
    reason.textContent = f.reason;
    meta.append(badge, size, reason);
    info.append(path, meta);

    const openBtn = document.createElement("button");
    openBtn.textContent = "打开所在目录";
    openBtn.className = "ghost";
    openBtn.addEventListener("click", async () => {
      try {
        await Cleaner.openInExplorer(f.path);
      } catch (err) {
        if (String(err).includes("路径不存在")) {
          // 条目已经没了（多半已被删除）：直接从列表移除
          findings = findings.filter((x) => x.path !== f.path);
          render();
        } else {
          alert(`打开失败：${String(err)}`);
        }
      }
    });

    const delOneBtn = document.createElement("button");
    delOneBtn.textContent = "删除";
    delOneBtn.className = "remove";
    delOneBtn.addEventListener("click", () => showDeleteConfirm(delOneBtn, [f.path]));

    li.append(cb, info, openBtn, delOneBtn);
    resultsEl.appendChild(li);
  }
  emptyEl.hidden = findings.length > 0;
  updateControls();
}

function updateControls() {
  const count = findings.filter((f) => f.checked).length;
  deleteBtn.disabled = scanning || count === 0;
  deleteBtn.textContent = `删除选中项（${count}）`;
  checkAllBtn.hidden = findings.length === 0;
  checkAllBtn.disabled = scanning;
}

// updateSummary 顶部统计行：残留项数量和总大小实时跟随列表，
// 后面拼上最近一次操作（扫描/删除）的说明，常驻不消失。
function updateSummary(action?: string) {
  summaryEl.hidden = false;
  const live =
    findings.length > 0
      ? `当前列表 ${findings.length} 个残留项，共 ${humanSize(
          findings.reduce((s, f) => s + f.size, 0),
        )}`
      : "当前列表没有残留项";
  summaryEl.textContent = action ? `${live} · ${action}` : live;
}

async function runScan(root: string) {
  if (scanning) return;
  scanning = true;
  addLibBtn.disabled = true;
  deleteBtn.disabled = true;
  progressEl.textContent = `正在扫描 ${root}…`;
  try {
    const found = await Cleaner.scan(root);
    // 只保留该库的扫描结果
    findings = found.map((f) => ({ ...f, checked: true }));
    updateSummary(
      findings.length > 0 ? "扫描完成，已默认全选，请确认后删除" : "扫描完成，这个库很干净",
    );
    progressEl.textContent = "";
  } catch (err) {
    findings = [];
    updateSummary("扫描失败");
    progressEl.textContent = `扫描失败：${String(err)}`;
  }
  render();
  scanning = false;
  addLibBtn.disabled = false;
  updateControls();
  await refreshLibs();
}

checkAllBtn.addEventListener("click", () => {
  const all = findings.every((f) => f.checked);
  findings.forEach((f) => (f.checked = !all));
  render();
});

// ---------- 删除 ----------

// doDelete 执行删除（确认已由弹框完成），成功后从列表移除，失败的保留并提示。
async function doDelete(paths: string[]) {
  if (paths.length === 0) return;

  deleteBtn.disabled = true;
  try {
    const res: DeleteResult = await Cleaner.delete(paths);
    const failed = new Set(res.failed.map((f) => f.path));
    findings = findings.filter((f) => !paths.includes(f.path) || failed.has(f.path));
    if (res.failed.length > 0) {
      const msgs = res.failed.map((f) => `${f.path}\n  ${f.error}`).join("\n\n");
      alert(`删除失败 ${res.failed.length} 项：\n\n${msgs}`);
    }
    updateSummary(
      `已删除 ${res.deleted} 项${res.failed.length ? `，失败 ${res.failed.length} 项（保留在列表中）` : ""}`,
    );
  } catch (err) {
    alert(`删除失败：${String(err)}`);
  }
  render();
  updateControls();
}

deleteBtn.addEventListener("click", () => {
  showDeleteConfirm(deleteBtn, findings.filter((f) => f.checked).map((f) => f.path));
});

await refreshLibs();
updateControls();
