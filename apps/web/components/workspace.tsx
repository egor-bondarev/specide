'use client';

import dynamic from 'next/dynamic';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import {
  Check,
  ChevronDown,
  ChevronRight,
  ChevronsDownUp,
  Circle,
  FileText,
  FilePlus2,
  GitFork,
  FolderOpen,
  FolderPlus,
  FolderTree,
  LoaderCircle,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  Search,
  TriangleAlert,
} from 'lucide-react';
import type {
  DocumentList,
  GitStatus,
  RequirementDocument,
  RequirementMetadata,
  RequirementStatus,
  SaveDocumentRequest,
  DocumentOperation,
  WorkspaceConnection,
} from '@specide/schema';
import {
  api,
  RequestError,
  workspaceStorageKey,
  WORKSPACE_CHANGED_EVENT,
  isWorkspaceStale,
} from '../lib/api';
import {
  ConnectRepositoryDialog,
  CONNECTION_OPERATION_KEY,
} from './connect-repository-dialog';
import { GitPanel, GIT_OPERATION_KEY } from './git-panel';
import {
  CreateDocumentDialog,
  CREATE_OPERATION_KEY,
} from './create-document-dialog';
import { GitSidebar } from './git-sidebar';
import { WorkbenchDropdown } from './workbench-dropdown';
import {
  CreateFolderDialog,
  DocumentTree,
  folderTrail,
  SYSTEM_FOLDER,
} from './document-tree';

const MarkdownEditor = dynamic(() => import('./markdown-editor'), {
  ssr: false,
  loading: () => (
    <div className="state">
      <LoaderCircle className="spin" /> Загрузка редактора…
    </div>
  ),
});
const statusLabels: Record<RequirementStatus, string> = {
  draft: 'Черновик',
  review: 'На проверке',
  approved: 'Согласовано',
  deprecated: 'Устарело',
};
type PendingSave = { id: string; request: SaveDocumentRequest };
type Draft = { metadata: RequirementMetadata; body: string };

export function Workspace() {
  const initial = useQuery({
    queryKey: ['workspace', 'bootstrap'],
    queryFn: () => api<WorkspaceConnection>('/workspace'),
    retry: false,
  });
  if (!initial.data)
    return (
      <div className="state">
        <FolderOpen />
        <p>{initial.error?.message ?? 'Подключение рабочего пространства…'}</p>
        {initial.isError && (
          <button onClick={() => void initial.refetch()}>Повторить</button>
        )}
      </div>
    );
  return <WorkspaceEditor initialWorkspace={initial.data} />;
}

function WorkspaceEditor({
  initialWorkspace,
}: {
  initialWorkspace: WorkspaceConnection;
}) {
  const pendingKey = workspaceStorageKey('specide.pending-save');
  const allowNavigation = useRef(false);
  const [connectOpen, setConnectOpen] = useState(false);
  const [workspaceChanged, setWorkspaceChanged] = useState(isWorkspaceStale);
  const client = useQueryClient();
  const [selected, setSelected] = useState<string | null>(null);
  const [search, setSearch] = useState('');
  const [draft, setDraft] = useState<Draft | null>(null);
  const [saved, setSaved] = useState<RequirementDocument | null>(null);
  const [description, setDescription] = useState('');
  const [pending, setPending] = useState<PendingSave | null>(null);
  const pendingRef = useRef<PendingSave | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [editorError, setEditorError] = useState('');
  const [reloadRequired, setReloadRequired] = useState(false);
  const [message, setMessage] = useState('');
  const [sidebar, setSidebar] = useState(true);
  const [editorEpoch, setEditorEpoch] = useState(0);
  const [createOpen, setCreateOpen] = useState(false);
  const [folderOpen, setFolderOpen] = useState(false);
  const [folderChoice, setFolderChoice] = useState('');
  const [searchOpen, setSearchOpen] = useState(false);
  const tree = useRef<HTMLElement>(null);
  const [gitOpen, setGitOpen] = useState<{
    tab: 'changes' | 'history';
    path?: string;
  } | null>(null);
  const [repositoryBusy, setRepositoryBusy] = useState(false);
  const git = useQuery({
    queryKey: ['git', 'status'],
    queryFn: () => api<GitStatus>('/git/status'),
    refetchOnWindowFocus: true,
  });
  const workspace = useQuery({
    queryKey: ['workspace', 'system'],
    queryFn: () => api<WorkspaceConnection>('/workspace'),
    initialData: initialWorkspace,
  });
  const listing = useQuery({
    queryKey: ['documents', 'system'],
    queryFn: () => api<DocumentList>('/documents'),
  });
  const document = useQuery({
    queryKey: ['document', selected],
    queryFn: () =>
      api<RequirementDocument>('/documents/' + encodeURIComponent(selected!)),
    enabled: selected !== null && selected.startsWith('SR-'),
    retry: false,
  });
  const dirty =
    !!draft &&
    !!saved &&
    (draft.body !== saved.body ||
      JSON.stringify(draft.metadata) !== JSON.stringify(saved.metadata));
  const locked = busy || pending !== null || workspaceChanged || repositoryBusy;
  const documents = (listing.data?.documents ?? []).filter(
    (doc) => doc.metadata.type === 'system',
  );

  useEffect(() => {
    if (window.matchMedia('(max-width: 600px)').matches) setSidebar(false);
    try {
      if (sessionStorage.getItem(workspaceStorageKey(GIT_OPERATION_KEY)))
        setGitOpen({ tab: 'changes' });
      if (sessionStorage.getItem(workspaceStorageKey(CREATE_OPERATION_KEY)))
        setCreateOpen(true);
      if (sessionStorage.getItem(CONNECTION_OPERATION_KEY))
        setConnectOpen(true);
      const stored = sessionStorage.getItem(pendingKey);
      if (stored) {
        const value = JSON.parse(stored) as PendingSave;
        if (
          typeof value.id === 'string' &&
          typeof value.request?.operationId === 'string'
        ) {
          if (value.request.metadata?.type !== 'system') {
            sessionStorage.setItem(
              pendingKey + '.inactive.' + value.request.operationId,
              stored,
            );
            sessionStorage.removeItem(pendingKey);
            return;
          }
          pendingRef.current = value;
          setPending(value);
          setSelected(value.id);
          setMessage('Результат предыдущего сохранения нужно проверить.');
        }
      }
    } catch {
      sessionStorage.removeItem(pendingKey);
    }
  }, []);

  useEffect(() => {
    const changed = () => setWorkspaceChanged(true);
    window.addEventListener(WORKSPACE_CHANGED_EVENT, changed);
    return () => window.removeEventListener(WORKSPACE_CHANGED_EVENT, changed);
  }, []);

  useEffect(() => {
    if (!listing.data || pendingRef.current?.id === selected) return;
    const available = listing.data.documents.filter(
      (doc) => doc.metadata.type === 'system',
    );
    if (available.some((doc) => doc.metadata.id === selected)) return;
    setSelected(available[0]?.metadata.id ?? null);
    setSaved(null);
    setDraft(null);
    setError('');
    setEditorError('');
    setReloadRequired(false);
    setMessage('');
  }, [listing.data, selected]);

  useEffect(() => {
    if (!document.data || document.data.metadata.type !== 'system') return;
    const doc = document.data;
    setSaved(doc);
    const retained = pendingRef.current;
    setDraft(
      retained?.id === doc.metadata.id
        ? { metadata: retained.request.metadata, body: retained.request.body }
        : { metadata: doc.metadata, body: doc.body },
    );
  }, [document.data]);

  useEffect(() => {
    const warn = (event: BeforeUnloadEvent) => {
      if (!allowNavigation.current && (dirty || pending || repositoryBusy))
        event.preventDefault();
    };
    window.addEventListener('beforeunload', warn);
    return () => window.removeEventListener('beforeunload', warn);
  }, [dirty, pending, repositoryBusy]);

  function remember(value: PendingSave | null) {
    pendingRef.current = value;
    setPending(value);
    if (value) sessionStorage.setItem(pendingKey, JSON.stringify(value));
    else sessionStorage.removeItem(pendingKey);
  }

  function select(id: string) {
    if (id === selected || locked) return;
    if (
      dirty &&
      !window.confirm(
        'Есть несохраненные изменения. Перейти к другому документу и отменить их?',
      )
    )
      return;
    setSelected(id);
    setSaved(null);
    setDraft(null);
    setError('');
    setEditorError('');
    setReloadRequired(false);
    setMessage('');
    if (window.matchMedia('(max-width: 600px)').matches) setSidebar(false);
  }

  async function applyResult(operation: DocumentOperation) {
    if (operation.status === 'succeeded' && operation.document) {
      remember(null);
      setReloadRequired(false);
      const value = operation.document;
      setSaved(value);
      setDraft({ metadata: value.metadata, body: value.body });
      client.setQueryData(['document', value.metadata.id], value);
      await client.invalidateQueries({ queryKey: ['documents'] });
      await client.invalidateQueries({ queryKey: ['git'] });
      setMessage('Сохранено в файл');
      setError('');
      return true;
    } else if (
      operation.status === 'failed' ||
      operation.status === 'needs_review'
    ) {
      remember(null);
      setReloadRequired(operation.status === 'needs_review');
      setMessage('');
      setError(
        operation.error?.message ??
          'Сохранение не выполнено. Ваш текст остался в редакторе.',
      );
    } else {
      setMessage('Результат пока неизвестен. Проверьте сохранение.');
    }
    return false;
  }

  async function submit() {
    if (
      !draft?.metadata.title.trim() ||
      !saved ||
      locked ||
      pendingRef.current ||
      editorError ||
      reloadRequired
    )
      return false;
    const value: PendingSave = {
      id: saved.metadata.id,
      request: {
        operationId: crypto.randomUUID(),
        expectedVersion: saved.version,
        metadata: draft.metadata,
        body: draft.body,
      },
    };
    try {
      remember(value);
    } catch {
      setError(
        'Не удалось сохранить идентификатор операции в браузере. Запрос не отправлен.',
      );
      pendingRef.current = null;
      setPending(null);
      return;
    }
    setBusy(true);
    setError('');
    setMessage('');
    try {
      return await applyResult(
        await api<DocumentOperation>('/documents/' + value.id, {
          method: 'PUT',
          body: JSON.stringify(value.request),
        }),
      );
    } catch (cause) {
      if (cause instanceof RequestError && cause.status < 500) {
        remember(null);
        setReloadRequired(
          cause.code === 'VERSION_CONFLICT' ||
            cause.code === 'RECOVERY_REQUIRED',
        );
        setError(cause.message);
      } else {
        setMessage(
          'Подтверждение не получено. Проверьте результат сохранения.',
        );
      }
    } finally {
      setBusy(false);
    }
  }

  async function checkSave() {
    const value = pendingRef.current;
    if (!value || busy) return;
    setBusy(true);
    setError('');
    try {
      let operation: DocumentOperation;
      try {
        operation = await api<DocumentOperation>(
          '/operations/' + value.request.operationId,
        );
      } catch (cause) {
        if (
          !(cause instanceof RequestError) ||
          cause.code !== 'OPERATION_NOT_FOUND'
        )
          throw cause;
        operation = await api<DocumentOperation>('/documents/' + value.id, {
          method: 'PUT',
          body: JSON.stringify(value.request),
        });
      }
      await applyResult(operation);
    } catch (cause) {
      if (cause instanceof RequestError && cause.status < 500) {
        remember(null);
        setReloadRequired(
          cause.code === 'VERSION_CONFLICT' ||
            cause.code === 'RECOVERY_REQUIRED',
        );
        setMessage('');
      }
      setError(
        cause instanceof Error
          ? cause.message
          : 'Не удалось проверить сохранение.',
      );
    } finally {
      setBusy(false);
    }
  }

  async function reload() {
    if (locked) return;
    if (
      dirty &&
      !window.confirm(
        'Перечитать файл и отменить несохраненные изменения редактора?',
      )
    )
      return;
    setError('');
    setEditorError('');
    setMessage('');
    const result = await document.refetch();
    if (result.data) {
      setReloadRequired(false);
      setSaved(result.data);
      setDraft({ metadata: result.data.metadata, body: result.data.body });
      setEditorEpoch((value) => value + 1);
    }
  }

  function updateMetadata(key: 'title' | 'owner' | 'status', value: string) {
    setDraft((current) =>
      current
        ? { ...current, metadata: { ...current.metadata, [key]: value } }
        : current,
    );
    setMessage('');
  }

  function openCreate() {
    if (locked) return;
    if (
      dirty &&
      !window.confirm(
        'Есть несохраненные изменения. При открытии нового требования они будут отменены. Продолжить?',
      )
    )
      return;
    setCreateOpen(true);
  }

  function openConnection() {
    if (locked) return;
    if (
      dirty &&
      !window.confirm(
        'Есть несохраненные изменения. При подключении другого репозитория они будут отменены. Продолжить?',
      )
    )
      return;
    setConnectOpen(true);
  }

  function created(value: RequirementDocument) {
    client.setQueryData<DocumentList>(['documents', 'system'], (previous) => ({
      documents: [
        ...(previous?.documents ?? []).filter(
          (doc) => doc.metadata.id !== value.metadata.id,
        ),
        { path: value.path, metadata: value.metadata, version: value.version },
      ],
      issues: previous?.issues ?? [],
      folders: previous?.folders ?? [],
    }));
    client.setQueryData(['document', value.metadata.id], value);
    setSelected(value.metadata.id);
    setSaved(value);
    setDraft({ metadata: value.metadata, body: value.body });
    setSearch('');
    setFolderChoice('');
    setError('');
    setEditorError('');
    setReloadRequired(false);
    setMessage('Требование создано');
    setCreateOpen(false);
    setEditorEpoch((epoch) => epoch + 1);
    if (window.matchMedia('(max-width: 600px)').matches) setSidebar(false);
    void client.invalidateQueries({ queryKey: ['documents'] });
    void client.invalidateQueries({ queryKey: ['workspace'] });
    void client.invalidateQueries({ queryKey: ['git'] });
  }

  const filtered = documents.filter((doc) =>
    doc.metadata.title.toLowerCase().includes(search.toLowerCase()),
  );
  const folders = listing.data?.folders ?? [];
  const documentFolder = saved?.path.split('/').slice(0, -1).join('/') ?? '';
  const pickedFolder = folderChoice || documentFolder;
  const initialFolder = folders.includes(pickedFolder)
    ? pickedFolder
    : SYSTEM_FOLDER;
  const titles = Object.fromEntries(
    documents.map((doc) => [doc.path, doc.metadata.title]),
  );

  function reveal(path: string) {
    setFolderChoice(path);
    for (const element of tree.current?.querySelectorAll<HTMLDetailsElement>(
      'details[data-folder]',
    ) ?? []) {
      const folder = element.dataset.folder;
      if (folder && (folder === path || path.startsWith(folder + '/')))
        element.open = true;
    }
  }

  const commitBlocked = dirty
    ? reloadRequired
      ? 'Перечитайте файл перед коммитом.'
      : editorError
        ? 'Исправьте ошибку редактора перед коммитом.'
        : !draft?.metadata.title.trim()
          ? 'Укажите название документа перед коммитом.'
          : undefined
    : undefined;

  async function openCommit() {
    if (locked || commitBlocked) return;
    if (dirty && !(await submit())) return;
    if (!isWorkspaceStale())
      setGitOpen({ tab: 'changes', path: dirty ? saved?.path : undefined });
  }

  return (
    <div className="app-shell specide-workbench">
      <header className="app-header">
        <a className="brand" href="/" aria-label="specIDE">
          <span className="workbench-logo" aria-hidden="true">
            <FileText size={34} />
            <span>
              <GitFork size={17} />
            </span>
          </span>
          <span>specIDE</span>
        </a>
        <button
          className="icon-button"
          title={'Подключить репозиторий: ' + workspace.data.path}
          aria-label="Подключить репозиторий"
          disabled={locked}
          onClick={openConnection}
        >
          <FolderOpen size={17} />
        </button>
        <div className="workbench-save">
          {dirty && !pending && (
            <span
              className="draft-dot"
              title="Есть несохраненные изменения"
              aria-label="Есть несохраненные изменения"
            >
              <Circle size={8} fill="currentColor" />
            </span>
          )}
          {draft && (
            <WorkbenchDropdown
              className="workbench-status"
              label={'Статус документа: ' + statusLabels[draft.metadata.status]}
              disabled={locked || !!editorError}
              trigger={
                <>
                  <span>{statusLabels[draft.metadata.status]}</span>
                  <ChevronDown size={14} />
                </>
              }
            >
              {(close) =>
                Object.entries(statusLabels).map(([value, label]) => (
                  <button
                    type="button"
                    key={value}
                    aria-current={value === draft.metadata.status || undefined}
                    onClick={() => {
                      updateMetadata('status', value);
                      close();
                    }}
                  >
                    <span>{label}</span>
                    {value === draft.metadata.status && <Check size={15} />}
                  </button>
                ))
              }
            </WorkbenchDropdown>
          )}
          {pending ? (
            <button
              className="save-button"
              disabled={busy || workspaceChanged}
              onClick={() => void checkSave()}
            >
              <RefreshCw size={15} />
              Проверить
            </button>
          ) : null}
        </div>
      </header>
      <div className={'workspace-grid ' + (!sidebar ? 'sidebar-hidden' : '')}>
        {sidebar ? (
          <aside
            className="sidebar workbench-tree"
            aria-label="Дерево требований"
          >
            <div className="tree-toolbar">
              <button
                className="icon-button"
                title="Создать требование"
                aria-label="Создать требование"
                disabled={locked}
                onClick={openCreate}
              >
                <FilePlus2 size={17} />
              </button>
              <button
                className="icon-button"
                title="Новая папка"
                aria-label="Новая папка"
                disabled={locked}
                onClick={() => setFolderOpen(true)}
              >
                <FolderPlus size={17} />
              </button>
              <button
                className="icon-button"
                title="Свернуть папки"
                aria-label="Свернуть папки"
                onClick={() =>
                  tree.current
                    ?.querySelectorAll('details')
                    .forEach((el) => (el.open = false))
                }
              >
                <ChevronsDownUp size={16} />
              </button>
              <button
                className="icon-button"
                title="Поиск требований"
                aria-label="Поиск требований"
                aria-expanded={searchOpen}
                onClick={() => {
                  setSearchOpen(!searchOpen);
                  setSearch('');
                }}
              >
                <Search size={16} />
              </button>
              <button
                className="icon-button tree-visibility"
                title="Скрыть дерево"
                aria-label="Скрыть дерево"
                onClick={() => setSidebar(false)}
              >
                <PanelLeftClose size={17} />
              </button>
            </div>
            {searchOpen && (
              <label className="search">
                <Search size={15} />
                <input
                  autoFocus
                  aria-label="Поиск документов"
                  value={search}
                  onChange={(event) => setSearch(event.target.value)}
                  placeholder="Поиск документов"
                />
              </label>
            )}
            <nav ref={tree} aria-label="Папки и документы">
              <DocumentTree
                documents={filtered}
                folders={search ? [] : folders}
                selected={selected}
                selectedFolder={pickedFolder}
                changes={git.data?.changes ?? []}
                disabled={locked}
                onSelect={(id) => {
                  select(id);
                  setFolderChoice('');
                }}
                onFolder={setFolderChoice}
              />
            </nav>
            {listing.isPending && (
              <p className="sidebar-note">Загрузка документов…</p>
            )}
            {listing.isError && (
              <div className="sidebar-error" role="alert">
                Не удалось загрузить документы.
                <button onClick={() => void listing.refetch()}>
                  Повторить
                </button>
              </div>
            )}
            {listing.data && filtered.length === 0 && (
              <p className="sidebar-note">
                {search ? 'Ничего не найдено' : 'Пока нет документов'}
              </p>
            )}
            {!!listing.data?.issues.length && (
              <details className="document-issues">
                <summary>
                  <TriangleAlert size={14} />
                  Проблемы файлов: {listing.data.issues.length}
                </summary>
                {listing.data.issues.map((issue) => (
                  <p key={issue.path}>
                    <b>{issue.path}</b>
                    <br />
                    {issue.message}
                  </p>
                ))}
              </details>
            )}
          </aside>
        ) : (
          <aside
            className="sidebar workbench-tree tree-collapsed"
            aria-label="Дерево требований"
          >
            <button
              className="icon-button"
              title="Показать дерево"
              aria-label="Показать дерево"
              onClick={() => setSidebar(true)}
            >
              <PanelLeftOpen size={17} />
            </button>
          </aside>
        )}
        <main className="main workbench-editor">
          {workspaceChanged && (
            <div className="error-banner" role="alert">
              <TriangleAlert size={17} />
              <span>
                Ветка или репозиторий изменились. Несохраненный текст остался в
                редакторе.
              </span>
              <button onClick={() => window.location.reload()}>
                <RefreshCw size={14} />
                Перезагрузить
              </button>
            </div>
          )}
          {workspace.data.connectionError && (
            <div className="error-banner" role="alert">
              <TriangleAlert size={17} />
              <span>{workspace.data.connectionError}</span>
            </div>
          )}
          {(error || editorError) && (
            <div className="error-banner" role="alert">
              <TriangleAlert size={17} />
              <span>{editorError || error}</span>
              {!locked && (
                <button onClick={() => void reload()}>
                  <RefreshCw size={14} /> Перечитать файл
                </button>
              )}
            </div>
          )}
          {message && (
            <div className="message-banner" role="status">
              <Check size={15} />
              {message}
            </div>
          )}
          {document.isError && (
            <div className="state error-state">
              <TriangleAlert />
              <p>{document.error.message}</p>
              <button onClick={() => void document.refetch()}>Повторить</button>
            </div>
          )}
          {document.isPending && selected && (
            <div className="state">
              <LoaderCircle className="spin" /> Открытие документа…
            </div>
          )}
          {!selected && !listing.isPending && !listing.isError && (
            <div className="state">
              <FolderOpen />
              <p>В рабочем пространстве пока нет доступных требований.</p>
            </div>
          )}
          {draft && saved && !document.isError && (
            <article className="document-canvas">
              <div className="document-heading">
                <nav
                  className="workbench-breadcrumbs"
                  aria-label="Расположение документа"
                >
                  <FolderTree size={14} />
                  <span>Документы</span>
                  {folderTrail(documentFolder).map((part) => (
                    <span key={part.path}>
                      <ChevronRight size={13} />
                      <button
                        type="button"
                        onClick={() => {
                          setSidebar(true);
                          reveal(part.path);
                        }}
                      >
                        {part.name}
                      </button>
                    </span>
                  ))}
                </nav>
                <input
                  className="title-input"
                  aria-label="Название документа"
                  value={draft.metadata.title}
                  disabled={locked || !!editorError}
                  maxLength={200}
                  onChange={(event) =>
                    updateMetadata('title', event.target.value)
                  }
                  placeholder="Название требования"
                />
              </div>
              <MarkdownEditor
                key={saved.path + ':' + saved.version + ':' + editorEpoch}
                markdown={draft.body}
                readOnly={locked || !!editorError}
                onChange={(body) => {
                  setDraft((current) =>
                    current ? { ...current, body } : current,
                  );
                  setMessage('');
                }}
                onError={setEditorError}
              />
            </article>
          )}
        </main>
        <GitSidebar
          status={git.data}
          description={description}
          onDescriptionChange={setDescription}
          loadError={git.error?.message}
          documents={documents}
          disabled={locked}
          dirty={dirty}
          commitBlocked={commitBlocked}
          onCommit={() => void openCommit()}
          onBusy={setRepositoryBusy}
          onOpen={(tab, path) => setGitOpen({ tab, path })}
          onBranchChanged={() => {
            allowNavigation.current = true;
            window.location.reload();
          }}
        />
      </div>
      {createOpen && (
        <CreateDocumentDialog
          folders={folders}
          initialFolder={initialFolder}
          onClose={() => setCreateOpen(false)}
          onCreated={created}
        />
      )}
      {folderOpen && (
        <CreateFolderDialog
          folders={folders}
          initialFolder={initialFolder}
          onClose={() => setFolderOpen(false)}
          onCreated={(path) => {
            setFolderOpen(false);
            setFolderChoice(path);
            client.setQueryData<DocumentList>(
              ['documents', 'system'],
              (previous) => ({
                documents: previous?.documents ?? [],
                issues: previous?.issues ?? [],
                folders: [...new Set([...(previous?.folders ?? []), path])],
              }),
            );
            void client.invalidateQueries({ queryKey: ['documents'] });
          }}
        />
      )}
      {gitOpen && (
        <GitPanel
          initialTab={gitOpen.tab}
          description={description}
          onDescriptionChange={setDescription}
          initialPath={gitOpen.path}
          titles={titles}
          onClose={() => setGitOpen(null)}
          hasUnsavedChanges={dirty}
          onCommitted={() =>
            void client.invalidateQueries({ queryKey: ['git', 'status'] })
          }
        />
      )}
      {connectOpen && (
        <ConnectRepositoryDialog
          current={workspace.data}
          onClose={() => setConnectOpen(false)}
          onConnected={() => {
            allowNavigation.current = true;
            window.location.reload();
          }}
        />
      )}
    </div>
  );
}
