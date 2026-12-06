/*
 * Copyright (c) 2026, Glenr Technologies (Pvt) Ltd. (https://glenr.io).
 *
 * Glenr Technologies (Pvt) Ltd. licenses this file to you under the Apache License,
 * Version 2.0 (the "License"); you may not use this file except
 * in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing,
 * software distributed under the License is distributed on an
 * "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
 * KIND, either express or implied. See the License for the
 * specific language governing permissions and limitations
 * under the License.
 */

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
