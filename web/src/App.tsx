import { useCallback, useEffect, useMemo, useRef } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, errorText, type FileContent, type User } from "./api/client";
import { buildTree } from "./tree";
import { useSelection, type Selection } from "./url-state";
import { TopBar } from "./components/TopBar";
import { FileTree } from "./components/FileTree";
import { FileView, type Edit } from "./components/FileView";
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
  const dirty = useRef(false);
  const onDirty = useCallback((d: boolean) => {
    dirty.current = d;
  }, []);
  // Leaving a file with unsaved edits loses them, so ask first.
  const select = useCallback(
    (next: Selection, how?: "replace") => {
      if (dirty.current && !window.confirm("В файле есть несохранённые правки. Уйти без сохранения?")) return;
      rawSelect(next, how);
    },
    [rawSelect],
  );

  const branches = useQuery({ queryKey: ["branches"], queryFn: api.listBranches });
  const branch = selection.branch ?? branches.data?.defaultBranch ?? null;

  // Without ?branch= in the URL, open the default branch and record it.
  useEffect(() => {
    if (!selection.branch && branches.data) {
      select({ branch: branches.data.defaultBranch, path: selection.path }, "replace");
    }
  }, [selection, branches.data, select]);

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

  const isEditor = user.role === "editor";
  const status = useQuery({ queryKey: ["status"], queryFn: api.status, enabled: isEditor });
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
        onBranch={(name) => select({ branch: name, path: selection.path })}
        readOnlyReason={readOnlyReason}
        user={user}
        onLogout={onLogout}
      />
      <div className="body">
        {/* One panel so far: a label, not a switch. It becomes a button when a second panel arrives. */}
        <div className="railbar">
          <div className="rail on">
            <Icon name="files" />
            Файлы
          </div>
        </div>
        <aside className="panel">
          <div className="phead">Файлы</div>
          <div className="panel-body">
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
          </div>
        </aside>
        <main className="main">
          <FileView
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
          />
        </main>
      </div>
    </div>
  );
}
