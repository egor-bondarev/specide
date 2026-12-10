import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, errorText, type FileContent, type Status, type User } from "./api/client";
import { buildTree } from "./tree";
import { useSelection, type Selection } from "./url-state";
import { TopBar } from "./components/TopBar";
import { FileTree } from "./components/FileTree";
import { FileView, type Edit, type Mode } from "./components/FileView";
import { ChangesPanel } from "./components/ChangesPanel";
import { Icon } from "./components/Icon";
import { Login } from "./components/Login";

export function App() {
  const queryClient = useQueryClient();
  const me = useQuery({ queryKey: ["me"], queryFn: api.me });

  if (me.isPending) return <p className="status">Загрузка…</p>;
  if (me.error) return <p className="status error" role="alert">{errorText(me.error)}</p>;
  if (!me.data) {
    const signIn = (user: User) => {
      // Nothing of the previous user's workspace is mounted now, so this drops all of their data.
      queryClient.removeQueries({ predicate: (q) => q.queryKey[0] !== "me" });
      queryClient.setQueryData(["me"], user);
    };
    return <Login onSignedIn={signIn} />;
  }

  const logout = async () => {
    await api.logout();
    // Not clear(): it detaches the mounted "me" observer, and the login screen never shows.
    queryClient.setQueryData(["me"], null);
  };
  // key: a different user starts from a clean workspace.
  return <Workspace key={me.data.login} user={me.data} onLogout={logout} />;
}

function Workspace({ user, onLogout }: { user: User; onLogout: () => Promise<void> }) {
  const queryClient = useQueryClient();
  const [selection, rawSelect] = useSelection();
  const [panel, setPanel] = useState<"files" | "changes">("files");
  const [mode, setMode] = useState<Mode>("visual");
  const dirty = useRef(false);
  const [isDirty, setIsDirty] = useState(false);
  const onDirty = useCallback((d: boolean) => {
    dirty.current = d;
    setIsDirty(d);
  }, []);
  // Leaving a file with unsaved edits loses them, so ask first.
  const select = useCallback(
    (next: Selection, how?: "replace") => {
      if (dirty.current && !window.confirm("В файле есть несохранённые правки. Уйти без сохранения?")) return false;
      rawSelect(next, how);
      return true;
    },
    [rawSelect],
  );

  const isEditor = user.role === "editor";
  const branches = useQuery({ queryKey: ["branches"], queryFn: api.listBranches });
  const status = useQuery({ queryKey: ["status"], queryFn: api.status, enabled: isEditor });
  // Fetch on load and every minute, so the counts of commits to pull stay fresh.
  const fetched = useQuery({
    queryKey: ["fetch"],
    queryFn: async () => {
      const st = await api.fetchRemote();
      queryClient.setQueryData(["status"], st);
      return st;
    },
    enabled: isEditor,
    refetchInterval: 60_000,
    retry: false,
  });
  // An editor starts on the branch of their clone, a viewer on the remote default.
  const startBranch = isEditor && !status.error ? status.data?.branch : branches.data?.defaultBranch;
  const branch = selection.branch ?? startBranch ?? null;

  // Without ?branch= in the URL, open the start branch and record it.
  useEffect(() => {
    if (!selection.branch && startBranch) select({ branch: startBranch, path: selection.path }, "replace");
  }, [selection, startBranch, select]);

  const files = useQuery({
    queryKey: ["files", branch],
    queryFn: () => api.listFiles(branch!),
    enabled: branch !== null,
  });
  const tree = useMemo(() => buildTree(files.data?.files.map((f) => f.path) ?? []), [files.data]);

  const file = useQuery({
    queryKey: ["file", branch, selection.path],
    queryFn: () => api.getFile(branch!, selection.path!),
    enabled: branch !== null && selection.path !== null,
  });

  // Only the branch checked out in the editor's clone can be edited.
  const editable = isEditor && status.data !== undefined && status.data.branch === branch;
  const modified = useMemo(
    () => new Set(editable ? status.data!.files.map((f) => f.path) : []),
    [editable, status.data],
  );
  const readOnlyReason = !isEditor
    ? "Править файлы может только редактор"
    : status.data && !editable
      ? `Править можно только ветку ${status.data.branch}`
      : null;

  // Only an editable file has a diff against the clone's last commit.
  const fileMode: Mode = !editable && mode === "changes" ? "visual" : mode;
  const base = useQuery({
    queryKey: ["file", branch, selection.path, "HEAD"],
    queryFn: () => api.getFile(branch!, selection.path!, "HEAD"),
    enabled: editable && selection.path !== null && fileMode === "changes",
  });

  const commit = async (message: string, files: { path: string; blob: string }[]) => {
    try {
      return (await api.commit(message, files)).commit;
    } finally {
      // A commit moves HEAD, a refused one means the status is stale: refresh files, lists and diff bases.
      await queryClient.invalidateQueries({ predicate: (q) => ["status", "file", "files"].includes(q.queryKey[0] as string) });
    }
  };

  // An editor opens a branch by checking it out in the clone; saved edits move along.
  const openBranch = async (name: string) => {
    if (!isEditor || name === status.data?.branch) {
      select({ branch: name, path: selection.path });
      return;
    }
    await changeBranch(() => api.switchBranch(name));
  };
  const changeBranch = async (call: () => Promise<Status>) => {
    if (dirty.current && !window.confirm("В файле есть несохранённые правки. Сменить ветку без сохранения?")) return;
    const st = await call();
    queryClient.setQueryData(["status"], st);
    // The branch is now read from the clone, not the mirror.
    void queryClient.invalidateQueries({ predicate: (q) => ["branches", "file", "files"].includes(q.queryKey[0] as string) });
    rawSelect({ branch: st.branch, path: selection.path });
  };

  // Push updates the mirror (branch list, viewer reads), pull the files themselves.
  const sync = async (call: () => Promise<Status>) => {
    try {
      queryClient.setQueryData(["status"], await call());
    } finally {
      await queryClient.invalidateQueries({ predicate: (q) => ["status", "branches", "file", "files"].includes(q.queryKey[0] as string) });
    }
  };

  const path = selection.path;
  const edit: Edit | null =
    editable && path
      ? {
          modified: modified.has(path),
          save: async (content, baseBlob) => after(await api.saveFile(path, content, baseBlob)),
          restore: async () => after(await api.restoreFile(path)),
        }
      : null;
  function after(saved: FileContent) {
    queryClient.setQueryData(["file", branch, saved.path], saved);
    void queryClient.invalidateQueries({ queryKey: ["status"] });
    return saved;
  }

  return (
    <div className="app">
      <TopBar
        branches={branches.data}
        branch={branch}
        onBranch={openBranch}
        onCreateBranch={isEditor ? (name) => changeBranch(() => api.createBranch(name)) : undefined}
        readOnlyReason={readOnlyReason}
        user={user}
        onLogout={onLogout}
      />
      <div className="body">
        <nav className="railbar" aria-label="Панели">
          {isEditor ? (
            <>
              <button className={`rail ${panel === "files" ? "on" : ""}`} aria-pressed={panel === "files"} onClick={() => setPanel("files")}>
                <Icon name="files" />
                Файлы
              </button>
              <button className={`rail ${panel === "changes" ? "on" : ""}`} aria-pressed={panel === "changes"} onClick={() => setPanel("changes")}>
                <Icon name="commit" />
                Изменения
              </button>
            </>
          ) : (
            // A viewer has one panel: a label, not a switch.
            <div className="rail on">
              <Icon name="files" />
              Файлы
            </div>
          )}
        </nav>
        <aside className="panel">
          <div className="phead">
            {panel === "changes" ? `Изменения${status.data?.files.length ? ` (${status.data.files.length})` : ""}` : "Файлы"}
          </div>
          <div className="panel-body">
            {panel === "changes" ? (
              <ChangesPanel
                status={status.data}
                error={status.error ? errorText(status.error) : null}
                activePath={editable ? selection.path : null}
                dirty={isDirty}
                onOpen={(p) => {
                  if (select({ branch: status.data!.branch, path: p })) setMode("changes");
                }}
                onCommit={commit}
                onPush={() => sync(api.push)}
                onPull={() => sync(api.pull)}
                fetchError={fetched.error ? errorText(fetched.error) : null}
              />
            ) : (
              <>
                {branches.error && <p className="status error" role="alert">{errorText(branches.error)}</p>}
                {files.isPending && branch && <p className="status">Загрузка…</p>}
                {files.error && <p className="status error" role="alert">{errorText(files.error)}</p>}
                {files.data && files.data.files.length === 0 && <p className="status">В ветке нет .md-файлов. Выберите другую ветку в меню сверху.</p>}
                <FileTree
                  key={branch}
                  nodes={tree}
                  activePath={selection.path}
                  modified={modified}
                  onOpen={(path) => select({ branch, path })}
                />
              </>
            )}
          </div>
        </aside>
        <main className="main">
          <FileView
            // A draft belongs to one branch: another branch starts from its own file.
            key={branch}
            path={selection.path}
            file={file.data}
            loading={file.isFetching && !file.data}
            error={file.error ? errorText(file.error) : null}
            onLink={(target) => {
              if (target.kind === "spec") select({ branch, path: target.path });
              else if (target.kind === "external") window.open(target.href, "_blank", "noopener,noreferrer");
            }}
            edit={edit}
            onDirty={onDirty}
            mode={fileMode}
            onMode={setMode}
            base={{ file: base.data, error: base.error ? errorText(base.error) : null }}
          />
        </main>
      </div>
    </div>
  );
}
