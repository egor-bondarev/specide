// The selected branch and file live in the URL (?branch=…&path=…), so a link
// to a spec can be shared and the back button works.

import { useCallback, useSyncExternalStore } from "react";

export type Selection = { branch: string | null; path: string | null };

function read(): Selection {
  const q = new URLSearchParams(window.location.search);
  return { branch: q.get("branch"), path: q.get("path") };
}

let current = read();
const listeners = new Set<() => void>();

function notify() {
  current = read();
  listeners.forEach((l) => l());
}

window.addEventListener("popstate", notify);

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useSelection(): [Selection, (next: Selection, mode?: "push" | "replace") => void] {
  const selection = useSyncExternalStore(subscribe, () => current);
  const set = useCallback((next: Selection, mode: "push" | "replace" = "push") => {
    const q = new URLSearchParams();
    if (next.branch) q.set("branch", next.branch);
    if (next.path) q.set("path", next.path);
    const url = `${window.location.pathname}${q.size ? `?${q}` : ""}`;
    if (mode === "push") window.history.pushState(null, "", url);
    else window.history.replaceState(null, "", url);
    notify();
  }, []);
  return [selection, set];
}
