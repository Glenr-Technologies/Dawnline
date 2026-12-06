/* Copyright 2026 The Dawnline Authors. SPDX-License-Identifier: Apache-2.0 */

// Live filtering for forms marked data-live="target-id".
// Without this script the form still works: it submits as a normal GET.
for (const form of document.querySelectorAll("form[data-live]")) {
  const target = document.getElementById(form.dataset.live);
  let timer;

  const refresh = async () => {
    const url = form.action + "?" + new URLSearchParams(new FormData(form));
    const res = await fetch(url, { headers: { "X-Partial": "true" } });
    if (!res.ok) return;
    target.innerHTML = await res.text();
    history.replaceState(null, "", url);
  };

  form.addEventListener("change", refresh);
  form.addEventListener("input", (e) => {
    if (e.target.type !== "search" && e.target.type !== "text") return;
    clearTimeout(timer);
    timer = setTimeout(refresh, 300);
  });
}
